package llm

import (
	"cmp"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"frthink/internal/core/models"
)

// Stream sends a streaming Responses API request.
func (c *OpenAIResponses) Stream(ctx context.Context, req Request) <-chan Event {
	events := make(chan Event, 32)
	go func() {
		defer close(events)
		c.runStream(ctx, req, events)
	}()
	return events
}

func (c *OpenAIResponses) runStream(ctx context.Context, request Request, events chan<- Event) {
	req := request
	req.Stream = true
	var resp *http.Response
	var lastErr error
	for range 4 {
		body, err := req.ResponsesJSONBody(c.provider.ClampThinkingLevel(c.provider.EffectiveThinkingLevel()), c.provider.EffectiveReasoningOffStyle())
		if err != nil {
			sendStreamError(ctx, events, streamErrorEvent(err, "", ""))
			return
		}
		httpReq, err := c.makeRequest(ctx, "/responses", body, "text/event-stream", req.AttemptID)
		if err != nil {
			sendStreamError(ctx, events, streamErrorEvent(err, "", ""))
			return
		}
		resp, err = c.httpClient.Do(httpReq)
		if err != nil {
			sendStreamError(ctx, events, streamErrorEvent(normalizeError(err), "", ""))
			return
		}
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			lastErr = nil
			break
		}
		apiErr := readHTTPError(ctx, resp)
		_ = resp.Body.Close()
		lastErr = apiErr
		if apiErr.Kind != ErrHTTP || !retryResponsesRequest(&req, resp.StatusCode, apiErr.Body) {
			sendStreamError(ctx, events, streamErrorEvent(apiErr, "", ""))
			return
		}
	}
	if lastErr != nil {
		sendStreamError(ctx, events, streamErrorEvent(lastErr, "", ""))
		return
	}
	c.consumeStream(ctx, resp.Body, req, events)
	_ = resp.Body.Close()
}

// responsesStreamReader owns only Responses payload parsing and fragment
// assembly. Semantic stream state lives exclusively in streamState.
type responsesStreamReader struct {
	state       *streamState
	inTokens    *int
	outTokens   *int
	totalTokens *int
	cached      *int
	toolOrder   []string
	pending     map[string]*responsesToolEntry
}

type responsesToolEntry struct {
	callID    string
	name      string
	arguments strings.Builder
}

func (c *OpenAIResponses) consumeStream(ctx context.Context, body io.ReadCloser, req Request, events chan<- Event) {
	reader := &responsesStreamReader{
		state:   newStreamState(ctx, req, events, c.onUsage, false),
		pending: make(map[string]*responsesToolEntry),
	}
	err := NewSSEDecoder(body).Decode(ctx, func(event SSEEvent) bool {
		if event.Done {
			reader.state.markDone()
			return true
		}
		return reader.consume(event.Data)
	})
	if err != nil {
		reader.state.fail(err)
	}
	reader.finish()
}

func (s *responsesStreamReader) consume(payload string) bool {
	var env responsesSSEEnvelope
	if err := json.Unmarshal([]byte(payload), &env); err != nil {
		s.state.noteUndecodable()
		return true
	}
	return s.dispatchEvent(&env)
}

func (s *responsesStreamReader) dispatchEvent(env *responsesSSEEnvelope) bool {
	switch env.Type {
	case "response.output_text.delta":
		if env.Delta != "" {
			s.state.pushContent(env.Delta)
		}
	case "response.reasoning_summary_text.delta", "response.reasoning_text.delta":
		if env.Delta != "" {
			s.state.pushReasoning(env.Delta)
		}
	case "response.output_item.added", "response.output_item.done",
		"response.function_call_arguments.delta", "response.function_call_arguments.done":
		s.handleToolEvent(env)
	case "response.completed", "response.incomplete":
		s.handleCompletionEvent(env.Type, env.Response)
	case "response.failed":
		s.state.fail(&Error{Kind: ErrStream, Detail: extractResponsesError(env.Response, env.Error, env.Message)})
		return false
	case "error":
		s.state.fail(&Error{Kind: ErrStream, Detail: extractResponsesError(nil, env.Error, env.Message)})
		return false
	}
	return true
}

func (s *responsesStreamReader) ensureTool(key string) *responsesToolEntry {
	if entry, ok := s.pending[key]; ok {
		return entry
	}
	entry := &responsesToolEntry{}
	s.pending[key] = entry
	s.toolOrder = append(s.toolOrder, key)
	return entry
}

func (s *responsesStreamReader) collectedCalls() []models.LLMToolCall {
	calls := make([]models.LLMToolCall, 0, len(s.toolOrder))
	for _, key := range s.toolOrder {
		entry := s.pending[key]
		if entry == nil || entry.name == "" {
			continue
		}
		id := cmp.Or(entry.callID, key)
		calls = append(calls, models.LLMToolCall{
			ID:           id,
			FunctionName: entry.name,
			Arguments:    normalizeToolArgs(entry.arguments.String()),
		})
	}
	return calls
}

type responsesSSEEnvelope struct {
	Type     string          `json:"type"`
	Delta    string          `json:"delta"`
	ItemID   string          `json:"item_id"`
	Args     string          `json:"arguments"`
	Item     *responsesItem  `json:"item"`
	Response *responsesReply `json:"response"`
	Error    *responsesErr   `json:"error"`
	Message  string          `json:"message"`
}

type responsesItem struct {
	ID        string               `json:"id"`
	Type      string               `json:"type"`
	CallID    string               `json:"call_id"`
	Name      string               `json:"name"`
	Arguments string               `json:"arguments"`
	Content   []responsesContentPt `json:"content"`
}

type responsesContentPt struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type responsesReply struct {
	Status            string          `json:"status"`
	Output            []responsesItem `json:"output"`
	OutputText        string          `json:"output_text"`
	IncompleteDetails *struct {
		Reason string `json:"reason"`
	} `json:"incomplete_details"`
	Usage *responsesUsage `json:"usage"`
	Error *responsesErr   `json:"error"`
}

type responsesUsage struct {
	InputTokens        *int `json:"input_tokens"`
	OutputTokens       *int `json:"output_tokens"`
	TotalTokens        *int `json:"total_tokens"`
	InputTokensDetails *struct {
		CachedTokens *int `json:"cached_tokens"`
	} `json:"input_tokens_details"`
}

type responsesErr struct {
	Message string `json:"message"`
	Code    string `json:"code"`
}

func (s *responsesStreamReader) toolKeyOrLast(itemID string) string {
	if itemID != "" {
		return itemID
	}
	if len(s.toolOrder) > 0 {
		return s.toolOrder[len(s.toolOrder)-1]
	}
	return "call_0"
}

func (s *responsesStreamReader) handleToolEvent(env *responsesSSEEnvelope) {
	switch env.Type {
	case "response.output_item.added", "response.output_item.done":
		s.handleToolItem(env)
	case "response.function_call_arguments.delta":
		if env.Delta != "" {
			s.ensureTool(s.toolKeyOrLast(env.ItemID)).arguments.WriteString(env.Delta)
		}
	case "response.function_call_arguments.done":
		if env.Args != "" {
			entry := s.ensureTool(s.toolKeyOrLast(env.ItemID))
			entry.arguments.Reset()
			entry.arguments.WriteString(env.Args)
		}
	}
}

func (s *responsesStreamReader) handleToolItem(env *responsesSSEEnvelope) {
	if env.Item == nil || env.Item.Type != "function_call" {
		return
	}
	key := cmp.Or(env.Item.ID, env.Item.CallID, models.NewID())
	entry := s.ensureTool(key)
	if env.Item.CallID != "" {
		entry.callID = env.Item.CallID
	}
	if env.Item.Name != "" {
		entry.name = env.Item.Name
	}
	if env.Item.Arguments != "" && (env.Type == "response.output_item.done" || entry.arguments.Len() == 0) {
		entry.arguments.Reset()
		entry.arguments.WriteString(env.Item.Arguments)
	}
}

func (s *responsesStreamReader) handleCompletionEvent(eventType string, reply *responsesReply) {
	if reply == nil {
		s.state.markTerminal(eventType)
		return
	}
	if !s.state.hasContent() && len(s.pending) == 0 {
		s.emitFallbackOutput(reply)
	}
	s.state.markTerminal(responsesCompletionReason(eventType, reply))
	s.applyCompletionUsage(reply)
}

func responsesCompletionReason(eventType string, reply *responsesReply) string {
	if reply == nil {
		return eventType
	}
	if reply.IncompleteDetails != nil && reply.IncompleteDetails.Reason != "" {
		return reply.IncompleteDetails.Reason
	}
	if reply.Status != "" {
		return reply.Status
	}
	return eventType
}

func (s *responsesStreamReader) emitFallbackOutput(reply *responsesReply) {
	for _, item := range reply.Output {
		switch item.Type {
		case "message":
			for _, part := range item.Content {
				if (part.Type == "output_text" || part.Type == "text") && part.Text != "" {
					s.state.pushContent(part.Text)
				}
			}
		case "function_call":
			s.recordFunctionCallOutput(item)
		}
	}
	if s.state.hasContent() || len(s.pending) > 0 || reply.OutputText == "" {
		return
	}
	s.state.pushContent(reply.OutputText)
}

func (s *responsesStreamReader) recordFunctionCallOutput(item responsesItem) {
	if strings.TrimSpace(item.Name) == "" {
		return
	}
	key := cmp.Or(item.ID, item.CallID, models.NewID())
	entry := s.ensureTool(key)
	if item.CallID != "" {
		entry.callID = item.CallID
	}
	entry.name = item.Name
	if item.Arguments != "" {
		entry.arguments.Reset()
		entry.arguments.WriteString(item.Arguments)
	}
}

func (s *responsesStreamReader) applyCompletionUsage(reply *responsesReply) {
	if reply.Usage == nil {
		return
	}
	s.inTokens = reply.Usage.InputTokens
	s.outTokens = reply.Usage.OutputTokens
	s.totalTokens = reply.Usage.TotalTokens
	if reply.Usage.InputTokensDetails != nil {
		s.cached = reply.Usage.InputTokensDetails.CachedTokens
	}
}

func (s *responsesStreamReader) finish() {
	fin := streamFinalization{
		Reported:    s.inTokens != nil || s.outTokens != nil,
		ToolCalls:   s.collectedCalls(),
		EmptyDetail: "Responses API 未返回任何内容",
	}
	if s.inTokens != nil {
		fin.PromptTokens = *s.inTokens
	}
	if s.outTokens != nil {
		fin.CompletionTokens = *s.outTokens
	}
	if s.totalTokens != nil {
		fin.TotalTokens = *s.totalTokens
	}
	if s.cached != nil {
		fin.CacheReadTokens = *s.cached
	}
	s.state.emit(s.state.finalize(fin))
}
