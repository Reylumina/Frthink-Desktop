package llm

import (
	"context"
	"encoding/json"
	"strings"

	"frthink/internal/core/models"
)

// geminiStreamReader accumulates one generateContent stream: text through the
// think splitter, thought parts, function calls, the usage counts and the finish
// reason.
type geminiStreamReader struct {
	ctx      context.Context
	events   chan<- Event
	req      Request
	onUsage  func(int)
	splitter *ThinkSplitter

	output    strings.Builder
	reasoning strings.Builder
	calls     []models.LLMToolCall

	promptTokens     int
	completionTokens int
	totalTokens      int
	cacheReadTokens  int
	finishReason     string
	emitted          bool
	undecodable      int
	terminalErr      error
}

func newGeminiStream(req Request, events chan<- Event, onUsage func(int)) *geminiStreamReader {
	return &geminiStreamReader{
		ctx:      context.Background(),
		events:   events,
		req:      req,
		onUsage:  onUsage,
		splitter: NewThinkSplitter(false),
	}
}

func (s *geminiStreamReader) send(event Event) bool {
	return sendEvent(s.ctx, s.events, event)
}

// consume applies one response payload. It returns false when the stream
// reported an error and the caller must stop reading.
func (s *geminiStreamReader) consume(payload string) bool {
	var chunk geminiResponse
	if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
		s.undecodable++
		return true
	}
	if chunk.Error != nil {
		s.terminalErr = &Error{Kind: ErrStream, Detail: chunk.Error.detail()}
		return false
	}
	if usage := chunk.UsageMetadata; usage != nil {
		if usage.PromptTokenCount > 0 {
			s.promptTokens = usage.PromptTokenCount
		}
		if usage.completion() > 0 {
			s.completionTokens = usage.completion()
		}
		if usage.TotalTokenCount > 0 {
			s.totalTokens = usage.TotalTokenCount
		}
		if usage.CachedContentTokenCount > 0 {
			s.cacheReadTokens = usage.CachedContentTokenCount
		}
	}
	if len(chunk.Candidates) == 0 {
		return true
	}
	s.applyCandidate(chunk.Candidates[0])
	return true
}

func (s *geminiStreamReader) applyCandidate(candidate geminiCandidate) {
	if candidate.FinishReason != "" {
		s.finishReason = candidate.FinishReason
		if s.finishReason == "MAX_TOKENS" {
			s.finishReason = "length"
		} else {
			s.finishReason = strings.ToLower(s.finishReason)
		}
	}
	if candidate.Content == nil {
		return
	}
	for _, part := range candidate.Content.Parts {
		s.applyPart(part)
	}
}

func (s *geminiStreamReader) applyPart(part geminiPart) {
	if part.FunctionCall != nil {
		s.calls = append(s.calls, models.LLMToolCall{
			ID:           models.NewID(),
			FunctionName: part.FunctionCall.Name,
			Arguments:    normalizeToolArgs(string(part.FunctionCall.Args)),
		})
		s.emitted = true
	}
	if part.Text == "" {
		return
	}
	s.emitted = true
	if part.Thought {
		s.reasoning.WriteString(part.Text)
		s.send(Event{Type: EventReasoning, Text: part.Text})
		return
	}
	for _, split := range s.splitter.Push(part.Text) {
		s.forward(split)
	}
}

func (s *geminiStreamReader) forward(event Event) {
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
func (s *geminiStreamReader) partialError(err error) Event {
	for _, split := range s.splitter.Finish() {
		s.forward(split)
	}
	return streamErrorEvent(err, s.output.String(), s.reasoning.String())
}

// finish flushes the splitter and the calls, then reports the outcome: a stream
// with nothing to show is an error, not an empty success.
func (s *geminiStreamReader) finish() {
	for _, split := range s.splitter.Finish() {
		s.emitted = true
		s.forward(split)
	}
	if len(s.calls) > 0 {
		s.send(Event{Type: EventToolCalls, Calls: s.calls})
	}
	if !s.emitted && s.undecodable == 0 {
		s.send(streamErrorEvent(&Error{Kind: ErrEmptyResponse, Detail: "（连接建立但没有收到任何文本）"}, s.output.String(), s.reasoning.String()))
		return
	}
	if !s.emitted {
		s.send(streamErrorEvent(&Error{Kind: ErrStream, Detail: "流中没有可解析的内容，且未收到结束标记；本次回复可能不完整。"}, s.output.String(), s.reasoning.String()))
		return
	}
	if s.req.FailOnLength && strings.EqualFold(s.finishReason, "length") {
		s.send(streamErrorEvent(&Error{Kind: ErrTruncated, Detail: "模型输出达到长度上限"}, s.output.String(), s.reasoning.String()))
		return
	}
	total := ResolveUsage(
		intPtrIfPositive(s.promptTokens),
		intPtrIfPositive(s.completionTokens),
		intPtrIfPositive(s.totalTokens),
		s.req, s.output.String(), s.reasoning.String(), s.calls, s.emitted,
	)
	if total > 0 && s.onUsage != nil {
		s.onUsage(total)
	}
	detail := UsageDetail{
		PromptTokens:     s.promptTokens,
		CompletionTokens: s.completionTokens,
		CacheReadTokens:  s.cacheReadTokens,
		Reported:         s.promptTokens > 0 || s.completionTokens > 0,
	}
	s.send(Event{Type: EventFinished, Reason: s.finishReason, Usage: total, Detail: detail})
}
