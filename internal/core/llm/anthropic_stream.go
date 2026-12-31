package llm

import (
	"context"
	"encoding/json"
	"maps"
	"slices"

	"frthink/internal/core/models"
)

// anthropicStreamReader owns only Messages payload parsing; semantic stream
// state is held by streamState.
type anthropicStreamReader struct {
	state            *streamState
	pending          map[int]*anthropicPendingCall
	promptTokens     int
	completionTokens int
	cacheReadTokens  int
	cacheWriteTokens int
}

func newAnthropicStream(ctx context.Context, req Request, events chan<- Event, onUsage func(int)) *anthropicStreamReader {
	return &anthropicStreamReader{
		state:   newStreamState(ctx, req, events, onUsage, StartsInsideThink(req.Messages)),
		pending: map[int]*anthropicPendingCall{},
	}
}

// consume applies one Messages event. It returns false when a provider error
// makes further reading pointless.
func (s *anthropicStreamReader) consume(payload string) bool {
	var event anthropicEvent
	if err := json.Unmarshal([]byte(payload), &event); err != nil {
		s.state.noteUndecodable()
		return true
	}
	if event.Error != nil {
		s.state.fail(&Error{Kind: ErrStream, Detail: event.Error.detail()})
		return false
	}
	s.applyUsage(event)
	switch event.Type {
	case "content_block_start":
		if event.ContentBlock != nil && event.ContentBlock.Type == "tool_use" {
			s.pending[event.Index] = &anthropicPendingCall{ID: event.ContentBlock.ID, Name: event.ContentBlock.Name}
		}
	case "content_block_delta":
		s.applyDelta(event)
	case "message_delta":
		if event.Delta != nil {
			s.state.noteFinishReason(event.Delta.StopReason)
		}
	case "message_stop":
		s.state.markTerminal("stop")
	}
	return true
}

func (s *anthropicStreamReader) applyUsage(event anthropicEvent) {
	if event.Message != nil && event.Message.Usage != nil {
		s.applyUsageCounts(event.Message.Usage)
	}
	if event.Usage != nil {
		s.applyUsageCounts(event.Usage)
	}
}

func (s *anthropicStreamReader) applyUsageCounts(usage *anthropicUsage) {
	s.promptTokens = max(s.promptTokens, usage.prompt())
	s.completionTokens = max(s.completionTokens, usage.completion())
	s.cacheReadTokens = max(s.cacheReadTokens, usage.CacheReadInputTokens)
	s.cacheWriteTokens = max(s.cacheWriteTokens, usage.CacheCreationInputTokens)
}

func (s *anthropicStreamReader) applyDelta(event anthropicEvent) {
	if event.Delta == nil {
		return
	}
	if event.Delta.Thinking != "" {
		s.state.pushReasoning(event.Delta.Thinking)
	}
	if event.Delta.Text != "" {
		s.state.pushContent(event.Delta.Text)
	}
	if event.Delta.PartialJSON != "" {
		if call := s.pending[event.Index]; call != nil {
			call.Arguments.WriteString(event.Delta.PartialJSON)
		}
	}
}

func (s *anthropicStreamReader) finish() {
	s.state.emit(s.state.finalize(streamFinalization{
		PromptTokens:     s.promptTokens,
		CompletionTokens: s.completionTokens,
		CacheReadTokens:  s.cacheReadTokens,
		CacheWriteTokens: s.cacheWriteTokens,
		ToolCalls:        s.collectToolCalls(),
		EmptyDetail:      "（连接建立但没有收到任何文本）",
	}))
}

func (s *anthropicStreamReader) collectToolCalls() []models.LLMToolCall {
	calls := make([]models.LLMToolCall, 0, len(s.pending))
	for _, index := range slices.Sorted(maps.Keys(s.pending)) {
		call := s.pending[index]
		if call.Name == "" {
			continue
		}
		calls = append(calls, models.LLMToolCall{
			ID:           call.ID,
			FunctionName: call.Name,
			Arguments:    normalizeToolArgs(call.Arguments.String()),
		})
	}
	return calls
}
