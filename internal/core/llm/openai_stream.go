package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"

	"frthink/internal/core/models"
)

func (c *OpenAI) consumeStream(ctx context.Context, body io.ReadCloser, req Request, events chan<- Event) {
	defer func() { _ = body.Close() }()

	state := newStreamReader(req, events, c.onUsage)
	state.ctx = ctx
	stopped := false
	err := scanSSE(ctx, body, state.noteLine, func(payload string) bool {
		if payload == "[DONE]" {
			state.sawDone = true
			return false
		}
		if !state.consume(payload) {
			stopped = true
			return false
		}
		return true
	})
	if err != nil {
		sendEvent(ctx, events, Event{Type: EventError, Err: err})
		return
	}
	if stopped {
		return
	}
	state.finish()
}

// streamReader accumulates one OpenAI-compatible SSE stream: the visible text,
// the reasoning text, the tool calls that arrive in fragments, the usage
// counters and the finish reason. Splitting it out of consumeStream separates
// reading lines from understanding them, and lets each piece be checked on its
// own.
type streamReader struct {
	ctx      context.Context
	events   chan<- Event
	req      Request
	onUsage  func(int)
	splitter *ThinkSplitter

	finishReason string
	emitted      bool
	sawDone      bool
	undecodable  int
	rawLog       []string

	promptTokens     int
	completionTokens int
	totalTokens      int
	cacheReadTokens  int

	pending      map[int]*models.LLMToolCall
	toolArgs     map[int]*strings.Builder
	maxToolIndex int

	output    strings.Builder
	reasoning strings.Builder
}

func newStreamReader(req Request, events chan<- Event, onUsage func(int)) *streamReader {
	return &streamReader{
		ctx:          context.Background(),
		events:       events,
		req:          req,
		onUsage:      onUsage,
		splitter:     NewThinkSplitter(StartsInsideThink(req.Messages)),
		pending:      map[int]*models.LLMToolCall{},
		toolArgs:     map[int]*strings.Builder{},
		maxToolIndex: -1,
	}
}

func (s *streamReader) send(event Event) bool {
	return sendEvent(s.ctx, s.events, event)
}

const maxRawLogLineBytes = 512

// noteLine keeps the first lines of an unparsable stream for the error report.
func (s *streamReader) noteLine(line string) {
	if s.emitted || s.sawDone || len(s.rawLog) >= 40 || line == "" {
		return
	}
	if len(line) > maxRawLogLineBytes {
		line = truncateUTF8(line, maxRawLogLineBytes) + "…"
	}
	s.rawLog = append(s.rawLog, line)
}

// consume applies one data payload. It returns false when the stream ended with
// an error and the caller must stop reading.
func (s *streamReader) consume(payload string) bool {
	var chunk streamChunk
	if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
		s.undecodable++
		return true
	}
	if chunk.Error != nil {
		detail := chunk.Error.Message
		if detail == "" {
			detail = chunk.Error.Detail
		}
		s.send(Event{Type: EventError, Err: &Error{Kind: ErrStream, Detail: detail}})
		return false
	}
	s.applyUsage(chunk.Usage)
	if len(chunk.Choices) == 0 {
		if chunk.ReasoningContent != "" {
			s.pushReasoning(chunk.ReasoningContent)
		}
		if chunk.Content != "" {
			s.pushText(chunk.Content)
		}
		return true
	}
	s.applyChoice(chunk)
	return true
}

func (s *streamReader) applyUsage(usage *usage) {
	if usage == nil {
		return
	}
	if value := usage.prompt(); value > 0 {
		s.promptTokens = value
	}
	if value := usage.completion(); value > 0 {
		s.completionTokens = value
	}
	if value := usage.total(); value > 0 {
		s.totalTokens = value
	}
	if value := usage.cacheRead(); value > 0 {
		s.cacheReadTokens = value
	}
}

func (s *streamReader) applyChoice(chunk streamChunk) {
	choice := chunk.Choices[0]
	if s.finishReason == "" {
		switch {
		case choice.FinishReason != nil && *choice.FinishReason != "":
			s.finishReason = *choice.FinishReason
		case choice.Delta.StopReason != "":
			s.finishReason = choice.Delta.StopReason
		case chunk.StopReason != "":
			s.finishReason = chunk.StopReason
		}
	}
	if choice.Message != nil {
		s.applyWholeMessage(choice.Message)
		return
	}
	if choice.Delta.ReasoningContent != "" {
		s.pushReasoning(choice.Delta.ReasoningContent)
	}
	if choice.Delta.Reasoning != "" {
		s.pushReasoning(choice.Delta.Reasoning)
	}
	for _, delta := range choice.Delta.ToolCalls {
		s.mergeToolDelta(delta)
	}
	if choice.Delta.Content != "" {
		s.pushText(choice.Delta.Content)
	}
}

// applyWholeMessage handles a provider that sends the message in one chunk
// instead of streaming deltas.
func (s *streamReader) applyWholeMessage(message *completionMessage) {
	if text := message.text(); text != "" {
		s.pushText(text)
	}
	if reasoning := message.reasoning(); reasoning != "" {
		s.pushReasoning(reasoning)
	}
	for _, call := range message.ToolCalls {
		s.emitted = true
		args := strings.TrimSpace(call.Function.Arguments)
		if args == "" {
			args = "{}"
		}
		s.send(Event{Type: EventToolCalls, Calls: []models.LLMToolCall{{
			ID:           call.ID,
			FunctionName: call.Function.Name,
			Arguments:    args,
		}}})
	}
}

// pushText runs visible text through the think splitter and forwards whatever
// it yields.
func (s *streamReader) pushText(text string) {
	s.emitted = true
	for _, event := range s.splitter.Push(text) {
		s.forward(event)
	}
}

func (s *streamReader) pushReasoning(text string) {
	s.emitted = true
	s.reasoning.WriteString(text)
	s.send(Event{Type: EventReasoning, Text: text})
}

func (s *streamReader) forward(event Event) {
	switch event.Type {
	case EventDelta:
		s.output.WriteString(event.Text)
	case EventReasoning:
		s.reasoning.WriteString(event.Text)
	}
	s.send(event)
}

// mergeToolDelta accumulates a tool call that arrives in fragments: the name,
// the id and the JSON arguments each come in separate deltas under one index.
func (s *streamReader) mergeToolDelta(delta toolCallDelta) {
	s.emitted = true
	index := 0
	switch {
	case delta.Index != nil:
		index = *delta.Index
		if index == 0 && s.maxToolIndex >= 0 && delta.ID != "" {
			if existing := s.pending[0]; existing != nil && existing.ID != "" && existing.ID != delta.ID {
				index = s.maxToolIndex + 1
			}
		}
	case (delta.ID != "" || delta.Function.Name != "") && s.maxToolIndex >= 0:
		index = s.maxToolIndex + 1
	case s.maxToolIndex >= 0:
		index = s.maxToolIndex
	}
	s.maxToolIndex = max(s.maxToolIndex, index)
	call := s.pending[index]
	if call == nil {
		call = &models.LLMToolCall{}
		s.pending[index] = call
	}
	if delta.ID != "" {
		call.ID = delta.ID
	}
	if delta.Function.Name != "" {
		call.FunctionName += delta.Function.Name
	}
	if delta.Function.Arguments != "" {
		builder := s.toolArgs[index]
		if builder == nil {
			builder = &strings.Builder{}
			s.toolArgs[index] = builder
		}
		builder.WriteString(delta.Function.Arguments)
	}
}

// finish flushes the splitter, the pending tool calls and the final event,
// reporting an incomplete or empty stream instead of a silent short reply.
func (s *streamReader) finish() {
	for _, event := range s.splitter.Finish() {
		s.forward(event)
	}
	s.emitToolCalls()
	if s.emitted && s.undecodable > 0 && s.finishReason == "" && !s.sawDone {
		s.send(Event{Type: EventError, Err: &Error{
			Kind:   ErrStream,
			Detail: fmt.Sprintf("流中有 %d 行无法解析，且未收到结束标记；本次回复可能不完整。", s.undecodable),
		}})
		return
	}
	if !s.emitted {
		detail := strings.Join(s.rawLog, " / ")
		if detail == "" {
			detail = "（连接建立但没有收到任何 SSE 行）"
		}
		s.send(Event{Type: EventError, Err: &Error{Kind: ErrEmptyResponse, Detail: clip(detail)}})
		return
	}
	usageTotal := ResolveUsage(
		intPtrIfPositive(s.promptTokens),
		intPtrIfPositive(s.completionTokens),
		intPtrIfPositive(s.totalTokens),
		s.req, s.output.String(), s.reasoning.String(), nil, s.emitted,
	)
	if usageTotal > 0 && s.onUsage != nil {
		s.onUsage(usageTotal)
	}
	if s.req.FailOnLength && strings.EqualFold(s.finishReason, "length") {
		s.send(Event{Type: EventError, Err: &Error{Kind: ErrTruncated, Detail: "finish_reason=length"}})
		return
	}
	detail := UsageDetail{
		PromptTokens:     s.promptTokens,
		CompletionTokens: s.completionTokens,
		CacheReadTokens:  s.cacheReadTokens,
		Reported:         s.promptTokens > 0 || s.completionTokens > 0,
	}
	s.send(Event{Type: EventFinished, Reason: s.finishReason, Usage: usageTotal, Detail: detail})
}

func (s *streamReader) emitToolCalls() {
	if len(s.pending) == 0 {
		return
	}
	indices := make([]int, 0, len(s.pending))
	for index := range s.pending {
		indices = append(indices, index)
	}
	sort.Ints(indices)
	calls := make([]models.LLMToolCall, 0, len(indices))
	for _, index := range indices {
		call := *s.pending[index]
		if builder := s.toolArgs[index]; builder != nil {
			call.Arguments = builder.String()
		}
		if strings.TrimSpace(call.FunctionName) == "" {
			continue
		}
		if call.Arguments == "" {
			call.Arguments = "{}"
		}
		calls = append(calls, call)
	}
	if len(calls) > 0 {
		s.emitted = true
		s.send(Event{Type: EventToolCalls, Calls: calls})
	}
}
