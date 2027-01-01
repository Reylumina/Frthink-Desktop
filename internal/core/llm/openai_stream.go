package llm

import (
	"context"
	"encoding/json"
	"io"
	"maps"
	"slices"
	"strings"

	"frthink/internal/core/models"
)

func (c *OpenAI) consumeStream(ctx context.Context, body io.ReadCloser, req Request, events chan<- Event) {
	reader := newStreamReader(ctx, req, events, c.onUsage)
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

// streamReader owns only OpenAI-compatible payload parsing and fragment
// assembly. Semantic stream state lives exclusively in streamState.
type streamReader struct {
	state *streamState

	promptTokens     int
	completionTokens int
	totalTokens      int
	cacheReadTokens  int

	pending      map[int]*models.LLMToolCall
	toolArgs     map[int]*strings.Builder
	maxToolIndex int
	readyCalls   []models.LLMToolCall
}

func newStreamReader(ctx context.Context, req Request, events chan<- Event, onUsage func(int)) *streamReader {
	return &streamReader{
		state:        newStreamState(ctx, req, events, onUsage, StartsInsideThink(req.Messages)),
		pending:      map[int]*models.LLMToolCall{},
		toolArgs:     map[int]*strings.Builder{},
		maxToolIndex: -1,
	}
}

// consume applies one data payload. It returns false when the stream reported
// a provider error and the caller must stop reading.
func (s *streamReader) consume(payload string) bool {
	var chunk streamChunk
	if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
		s.state.noteUndecodable()
		return true
	}
	if chunk.Error != nil {
		detail := chunk.Error.Message
		if detail == "" {
			detail = chunk.Error.Detail
		}
		s.state.fail(&Error{Kind: ErrStream, Detail: sanitizeErrorText(detail)})
		return false
	}
	s.applyUsage(chunk.Usage)
	if len(chunk.Choices) == 0 {
		if chunk.ReasoningContent != "" {
			s.state.pushReasoning(chunk.ReasoningContent)
		}
		if chunk.Content != "" {
			s.state.pushContent(chunk.Content)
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
	switch {
	case choice.FinishReason != nil && *choice.FinishReason != "":
		s.state.noteFinishReason(*choice.FinishReason)
	case choice.Delta.StopReason != "":
		s.state.noteFinishReason(choice.Delta.StopReason)
	case chunk.StopReason != "":
		s.state.noteFinishReason(chunk.StopReason)
	}
	if choice.Message != nil {
		s.applyWholeMessage(choice.Message)
		return
	}
	if choice.Delta.ReasoningContent != "" {
		s.state.pushReasoning(choice.Delta.ReasoningContent)
	}
	if choice.Delta.Reasoning != "" {
		s.state.pushReasoning(choice.Delta.Reasoning)
	}
	for _, delta := range choice.Delta.ToolCalls {
		s.mergeToolDelta(delta)
	}
	if choice.Delta.Content != "" {
		s.state.pushContent(choice.Delta.Content)
	}
}

// applyWholeMessage handles a provider that sends the message in one chunk
// instead of streaming deltas.
func (s *streamReader) applyWholeMessage(message *completionMessage) {
	if text := message.text(); text != "" {
		s.state.pushContent(text)
	}
	if reasoning := message.reasoning(); reasoning != "" {
		s.state.pushReasoning(reasoning)
	}
	for _, call := range message.ToolCalls {
		s.readyCalls = append(s.readyCalls, models.LLMToolCall{
			ID:           call.ID,
			FunctionName: call.Function.Name,
			Arguments:    normalizeToolArgs(call.Function.Arguments),
		})
	}
}

// mergeToolDelta accumulates a tool call that arrives in fragments: the name,
// the id and the JSON arguments each come in separate deltas under one index.
func (s *streamReader) mergeToolDelta(delta toolCallDelta) {
	index := s.toolDeltaIndex(delta)
	s.maxToolIndex = max(s.maxToolIndex, index)
	call, ok := s.pending[index]
	if !ok || call == nil {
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
		builder, ok := s.toolArgs[index]
		if !ok || builder == nil {
			builder = &strings.Builder{}
			s.toolArgs[index] = builder
		}
		builder.WriteString(delta.Function.Arguments)
	}
}

func (s *streamReader) toolDeltaIndex(delta toolCallDelta) int {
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
	return index
}

func (s *streamReader) finish() {
	s.state.emit(s.state.finalize(streamFinalization{
		PromptTokens:     s.promptTokens,
		CompletionTokens: s.completionTokens,
		TotalTokens:      s.totalTokens,
		CacheReadTokens:  s.cacheReadTokens,
		ToolCalls:        s.collectToolCalls(),
		EmptyDetail:      "（连接建立但没有收到任何 SSE 行）",
	}))
}

func (s *streamReader) collectToolCalls() []models.LLMToolCall {
	calls := slices.Clone(s.readyCalls)
	if len(s.pending) == 0 {
		return calls
	}
	indices := slices.Sorted(maps.Keys(s.pending))
	calls = slices.Grow(calls, len(indices))
	for _, index := range indices {
		call := *s.pending[index]
		if builder := s.toolArgs[index]; builder != nil {
			call.Arguments = builder.String()
		}
		if strings.TrimSpace(call.FunctionName) == "" {
			continue
		}
		call.Arguments = normalizeToolArgs(call.Arguments)
		calls = append(calls, call)
	}
	return calls
}
