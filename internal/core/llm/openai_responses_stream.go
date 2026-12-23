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
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		_ = resp.Body.Close()
		text := string(errBody)
		lastErr = &Error{Kind: ErrHTTP, Status: resp.StatusCode, Body: text}
		if !retryResponsesRequest(&req, resp.StatusCode, text) {
			sendStreamError(ctx, events, streamErrorEvent(lastErr, "", ""))
			return
		}
	}
	if lastErr != nil {
		sendStreamError(ctx, events, streamErrorEvent(lastErr, "", ""))
		return
	}
	c.consumeStream(ctx, resp.Body, req, events)
}

type responsesStreamState struct {
	ctx         context.Context
	splitter    *ThinkSplitter
	emitted     bool
	finish      string
	output      strings.Builder
	reasoning   strings.Builder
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
	defer func() { _ = body.Close() }()
	state := responsesStreamState{
		ctx:      ctx,
		splitter: NewThinkSplitter(false),
		pending:  make(map[string]*responsesToolEntry),
	}
	var streamErr error
	err := scanSSE(ctx, body, nil, func(payload string) bool {
		if payload == "[DONE]" {
			return false
		}
		if err := state.handleEvent(payload, events); err != nil {
			streamErr = err
			return false
		}
		return true
	})
	if streamErr != nil {
		sendStreamError(ctx, events, state.partialError(streamErr, events))
		return
	}
	if err != nil {
		sendStreamError(ctx, events, state.partialError(err, events))
		return
	}

	for _, ev := range state.splitter.Finish() {
		state.emitSplit(ev, events)
	}
	calls := state.collectedCalls()
	if len(calls) > 0 {
		state.send(events, Event{Type: EventToolCalls, Calls: calls})
	}
	if req.FailOnLength && state.finish == "max_output_tokens" {
		sendStreamError(ctx, events, streamErrorEvent(
			&Error{Kind: ErrTruncated, Detail: "输出触及 max_output_tokens 上限被截断"},
			state.output.String(), state.reasoning.String(),
		))
		return
	}
	if !state.emitted && len(calls) == 0 {
		sendStreamError(ctx, events, streamErrorEvent(
			&Error{Kind: ErrEmptyResponse, Detail: "Responses API 未返回任何内容"}, "", "",
		))
		return
	}
	total := ResolveUsage(state.inTokens, state.outTokens, state.totalTokens, req, state.output.String(), state.reasoning.String(), calls, state.emitted)
	if total > 0 && c.onUsage != nil {
		c.onUsage(total)
	}
	var detail UsageDetail
	if state.inTokens != nil || state.outTokens != nil {
		detail.Reported = true
		if state.inTokens != nil {
			detail.PromptTokens = *state.inTokens
		}
		if state.outTokens != nil {
			detail.CompletionTokens = *state.outTokens
		}
		if state.cached != nil {
			detail.CacheReadTokens = *state.cached
		}
	}
	state.send(events, Event{Type: EventFinished, Reason: state.finish, Usage: total, Detail: detail})
}

func (s *responsesStreamState) send(events chan<- Event, ev Event) bool {
	return sendEvent(s.ctx, events, ev)
}

func (s *responsesStreamState) emitSplit(ev Event, events chan<- Event) {
	switch ev.Type {
	case EventDelta:
		s.output.WriteString(ev.Text)
	case EventReasoning:
		s.reasoning.WriteString(ev.Text)
	}
	s.send(events, ev)
}

// partialError flushes text still buffered in the think splitter and returns
// the terminal error event carrying all output accumulated before the failure.
func (s *responsesStreamState) partialError(err error, events chan<- Event) Event {
	for _, ev := range s.splitter.Finish() {
		s.emitSplit(ev, events)
	}
	return streamErrorEvent(err, s.output.String(), s.reasoning.String())
}

func (s *responsesStreamState) ensureTool(key string) *responsesToolEntry {
	if entry, ok := s.pending[key]; ok {
		return entry
	}
	entry := &responsesToolEntry{}
	s.pending[key] = entry
	s.toolOrder = append(s.toolOrder, key)
	return entry
}

func (s *responsesStreamState) collectedCalls() []models.LLMToolCall {
	calls := make([]models.LLMToolCall, 0, len(s.toolOrder))
	for _, key := range s.toolOrder {
		entry := s.pending[key]
		if entry == nil || entry.name == "" {
			continue
		}
		id := entry.callID
		if id == "" {
			id = key
		}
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

func (s *responsesStreamState) handleEvent(payload string, events chan<- Event) error {
	var env responsesSSEEnvelope
	if err := json.Unmarshal([]byte(payload), &env); err == nil && env.Type != "" {
		return s.dispatchEvent(&env, events)
	}
	return nil
}

func (s *responsesStreamState) dispatchEvent(env *responsesSSEEnvelope, events chan<- Event) error {
	switch env.Type {
	case "response.output_text.delta":
		if env.Delta != "" {
			s.emitted = true
			for _, ev := range s.splitter.Push(env.Delta) {
				s.emitSplit(ev, events)
			}
		}
	case "response.reasoning_summary_text.delta", "response.reasoning_text.delta":
		if env.Delta != "" {
			s.emitted = true
			s.reasoning.WriteString(env.Delta)
			s.send(events, Event{Type: EventReasoning, Text: env.Delta})
		}
	case "response.output_item.added", "response.output_item.done",
		"response.function_call_arguments.delta", "response.function_call_arguments.done":
		s.handleToolEvent(env)
	case "response.completed", "response.incomplete":
		s.handleCompletionEvent(env.Response, events)
	case "response.failed":
		return &Error{Kind: ErrStream, Detail: extractResponsesError(env.Response, env.Error, env.Message)}
	case "error":
		return &Error{Kind: ErrStream, Detail: extractResponsesError(nil, env.Error, env.Message)}
	}
	return nil
}

func (s *responsesStreamState) toolKeyOrLast(itemID string) string {
	if itemID != "" {
		return itemID
	}
	if len(s.toolOrder) > 0 {
		return s.toolOrder[len(s.toolOrder)-1]
	}
	return "call_0"
}

func (s *responsesStreamState) handleToolEvent(env *responsesSSEEnvelope) {
	switch env.Type {
	case "response.output_item.added", "response.output_item.done":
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
		s.emitted = true
	case "response.function_call_arguments.delta":
		if env.Delta != "" {
			s.ensureTool(s.toolKeyOrLast(env.ItemID)).arguments.WriteString(env.Delta)
			s.emitted = true
		}
	case "response.function_call_arguments.done":
		if env.Args != "" {
			entry := s.ensureTool(s.toolKeyOrLast(env.ItemID))
			entry.arguments.Reset()
			entry.arguments.WriteString(env.Args)
			s.emitted = true
		}
	}
}

func (s *responsesStreamState) handleCompletionEvent(reply *responsesReply, events chan<- Event) {
	if reply == nil {
		return
	}
	if !s.emitted && len(s.pending) == 0 {
		s.emitFallbackOutput(reply, events)
	}
	s.applyCompletionStatus(reply)
	s.applyCompletionUsage(reply)
}

func (s *responsesStreamState) emitFallbackOutput(reply *responsesReply, events chan<- Event) {
	for _, item := range reply.Output {
		switch item.Type {
		case "message":
			s.emitMessageOutput(item, events)
		case "function_call":
			s.recordFunctionCallOutput(item)
		}
	}
	if s.emitted || reply.OutputText == "" {
		return
	}
	s.emitted = true
	for _, ev := range s.splitter.Push(reply.OutputText) {
		s.emitSplit(ev, events)
	}
}

func (s *responsesStreamState) emitMessageOutput(item responsesItem, events chan<- Event) {
	for _, part := range item.Content {
		if (part.Type == "output_text" || part.Type == "text") && part.Text != "" {
			s.emitted = true
			for _, ev := range s.splitter.Push(part.Text) {
				s.emitSplit(ev, events)
			}
		}
	}
}

func (s *responsesStreamState) recordFunctionCallOutput(item responsesItem) {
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
	s.emitted = true
}

func (s *responsesStreamState) applyCompletionStatus(reply *responsesReply) {
	switch {
	case reply.IncompleteDetails != nil && reply.IncompleteDetails.Reason != "":
		s.finish = reply.IncompleteDetails.Reason
	case reply.Status == "completed":
		s.finish = "stop"
	case reply.Status != "":
		s.finish = reply.Status
	}
}

func (s *responsesStreamState) applyCompletionUsage(reply *responsesReply) {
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
