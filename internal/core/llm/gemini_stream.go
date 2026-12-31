package llm

import (
	"context"
	"encoding/json"

	"frthink/internal/core/models"
)

// geminiStreamReader owns only Gemini payload parsing; semantic stream state
// is held by streamState.
type geminiStreamReader struct {
	state            *streamState
	promptTokens     int
	completionTokens int
	totalTokens      int
	cacheReadTokens  int
	calls            []models.LLMToolCall
}

func newGeminiStream(ctx context.Context, req Request, events chan<- Event, onUsage func(int)) *geminiStreamReader {
	return &geminiStreamReader{
		state: newStreamState(ctx, req, events, onUsage, false),
	}
}

// consume applies one generateContent event. It returns false when a provider
// error makes further reading pointless.
func (s *geminiStreamReader) consume(payload string) bool {
	var chunk geminiResponse
	if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
		s.state.noteUndecodable()
		return true
	}
	if chunk.Error != nil {
		s.state.fail(&Error{Kind: ErrStream, Detail: chunk.Error.detail()})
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
	if candidate.Content != nil {
		for _, part := range candidate.Content.Parts {
			s.applyPart(part)
		}
	}
	if candidate.FinishReason != "" {
		s.state.markTerminal(candidate.FinishReason)
	}
}

func (s *geminiStreamReader) applyPart(part geminiPart) {
	if part.FunctionCall != nil {
		s.calls = append(s.calls, models.LLMToolCall{
			ID:           models.NewID(),
			FunctionName: part.FunctionCall.Name,
			Arguments:    normalizeToolArgs(string(part.FunctionCall.Args)),
		})
	}
	if part.Text == "" {
		return
	}
	if part.Thought {
		s.state.pushReasoning(part.Text)
		return
	}
	s.state.pushContent(part.Text)
}

func (s *geminiStreamReader) finish() {
	s.state.emit(s.state.finalize(streamFinalization{
		PromptTokens:     s.promptTokens,
		CompletionTokens: s.completionTokens,
		TotalTokens:      s.totalTokens,
		CacheReadTokens:  s.cacheReadTokens,
		ToolCalls:        s.calls,
		EmptyDetail:      "（连接建立但没有收到任何文本）",
	}))
}
