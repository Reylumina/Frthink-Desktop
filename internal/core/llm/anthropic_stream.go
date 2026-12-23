package llm

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"frthink/internal/core/models"
)

// anthropicStreamReader accumulates one Messages stream: text through the think
// splitter, thinking blocks, tool calls that arrive as partial JSON, the usage
// counters and the stop reason.
type anthropicStreamReader struct {
	ctx      context.Context
	events   chan<- Event
	req      Request
	onUsage  func(int)
	splitter *ThinkSplitter

	output    strings.Builder
	reasoning strings.Builder
	calls     []models.LLMToolCall
	pending   map[int]*anthropicPendingCall

	promptTokens     int
	completionTokens int
	cacheReadTokens  int
	cacheWriteTokens int
	emitted          bool
	sawStop          bool
	undecodable      int
	stopReason       string
	terminalErr      error
}

func newAnthropicStream(req Request, events chan<- Event, onUsage func(int)) *anthropicStreamReader {
	return &anthropicStreamReader{
		ctx:      context.Background(),
		events:   events,
		req:      req,
		onUsage:  onUsage,
		splitter: NewThinkSplitter(StartsInsideThink(req.Messages)),
		pending:  map[int]*anthropicPendingCall{},
	}
}

func (s *anthropicStreamReader) send(event Event) bool {
	return sendEvent(s.ctx, s.events, event)
}

// consume applies one event payload. It returns false when the stream reported
// an error and the caller must stop reading.
func (s *anthropicStreamReader) consume(payload string) bool {
	var event anthropicEvent
	if err := json.Unmarshal([]byte(payload), &event); err != nil {
		s.undecodable++
		return true
	}
	if event.Error != nil {
		s.terminalErr = &Error{Kind: ErrStream, Detail: event.Error.detail()}
		return false
	}
	s.applyUsage(event)
	switch event.Type {
	case "content_block_start":
		if event.ContentBlock != nil && event.ContentBlock.Type == "tool_use" {
			s.pending[event.Index] = &anthropicPendingCall{ID: event.ContentBlock.ID, Name: event.ContentBlock.Name}
			s.emitted = true
		}
	case "content_block_delta":
		s.applyDelta(event)
	case "message_delta":
		if event.Delta != nil && event.Delta.StopReason != "" {
			s.stopReason = event.Delta.StopReason
			if s.stopReason == "max_tokens" {
				s.stopReason = "length"
			}
		}
	case "message_stop":
		s.sawStop = true
	}
	return true
}

// applyUsage keeps the largest count seen, because Anthropic repeats the input
// count on every event and adds the output total at the end.
func (s *anthropicStreamReader) applyUsage(event anthropicEvent) {
	if event.Message != nil && event.Message.Usage != nil {
		s.promptTokens = max(s.promptTokens, event.Message.Usage.prompt())
		s.completionTokens = max(s.completionTokens, event.Message.Usage.completion())
		s.cacheReadTokens = max(s.cacheReadTokens, event.Message.Usage.CacheReadInputTokens)
		s.cacheWriteTokens = max(s.cacheWriteTokens, event.Message.Usage.CacheCreationInputTokens)
	}
	if event.Usage != nil {
		s.promptTokens = max(s.promptTokens, event.Usage.prompt())
		s.completionTokens = max(s.completionTokens, event.Usage.completion())
		s.cacheReadTokens = max(s.cacheReadTokens, event.Usage.CacheReadInputTokens)
		s.cacheWriteTokens = max(s.cacheWriteTokens, event.Usage.CacheCreationInputTokens)
	}
}

func (s *anthropicStreamReader) applyDelta(event anthropicEvent) {
	if event.Delta == nil {
		return
	}
	if event.Delta.Thinking != "" {
		s.emitted = true
		s.reasoning.WriteString(event.Delta.Thinking)
		s.send(Event{Type: EventReasoning, Text: event.Delta.Thinking})
	}
	if event.Delta.Text != "" {
		s.emitted = true
		for _, split := range s.splitter.Push(event.Delta.Text) {
			s.forward(split)
		}
	}
	if event.Delta.PartialJSON != "" {
		s.emitted = true
		if call, ok := s.pending[event.Index]; ok {
			call.Arguments.WriteString(event.Delta.PartialJSON)
		}
	}
}

func (s *anthropicStreamReader) forward(event Event) {
	switch event.Type {
	case EventDelta:
		s.output.WriteString(event.Text)
	case EventReasoning:
		s.reasoning.WriteString(event.Text)
	}
	s.send(event)
}

// partialError flushes text still buffered in the think splitter and returns
// the terminal error event carrying all output accumulated before the failure.
func (s *anthropicStreamReader) partialError(err error) Event {
	for _, split := range s.splitter.Finish() {
		s.forward(split)
	}
	return streamErrorEvent(err, s.output.String(), s.reasoning.String())
}

// finish flushes the splitter and the tool calls, then reports the outcome:
// a stream with nothing to show is an error, not an empty success.
func (s *anthropicStreamReader) finish() {
	for _, split := range s.splitter.Finish() {
		s.emitted = true
		s.forward(split)
	}
	s.collectToolCalls()
	if len(s.calls) > 0 {
		s.emitted = true
		s.send(Event{Type: EventToolCalls, Calls: s.calls})
	}
	if !s.emitted && s.undecodable == 0 {
		s.send(streamErrorEvent(&Error{Kind: ErrEmptyResponse, Detail: "（连接建立但没有收到任何文本）"}, s.output.String(), s.reasoning.String()))
		return
	}
	if !s.emitted && !s.sawStop && s.stopReason == "" {
		s.send(streamErrorEvent(&Error{Kind: ErrStream, Detail: "流中没有可解析的内容，且未收到结束标记；本次回复可能不完整。"}, s.output.String(), s.reasoning.String()))
		return
	}
	if s.req.FailOnLength && strings.EqualFold(s.stopReason, "length") {
		s.send(streamErrorEvent(&Error{Kind: ErrTruncated, Detail: "模型输出达到长度上限"}, s.output.String(), s.reasoning.String()))
		return
	}
	total := ResolveUsage(
		intPtrIfPositive(s.promptTokens),
		intPtrIfPositive(s.completionTokens),
		nil,
		s.req, s.output.String(), s.reasoning.String(), s.calls, s.emitted,
	)
	if total > 0 && s.onUsage != nil {
		s.onUsage(total)
	}
	detail := UsageDetail{
		PromptTokens:     s.promptTokens,
		CompletionTokens: s.completionTokens,
		CacheReadTokens:  s.cacheReadTokens,
		CacheWriteTokens: s.cacheWriteTokens,
		Reported:         s.promptTokens > 0 || s.completionTokens > 0,
	}
	s.send(Event{Type: EventFinished, Reason: s.stopReason, Usage: total, Detail: detail})
}

func (s *anthropicStreamReader) collectToolCalls() {
	if len(s.pending) == 0 {
		return
	}
	for _, index := range slices.Sorted(maps.Keys(s.pending)) {
		call := s.pending[index]
		if call.Name == "" {
			continue
		}
		s.calls = append(s.calls, models.LLMToolCall{ID: call.ID, FunctionName: call.Name, Arguments: normalizeToolArgs(call.Arguments.String())})
	}
}
