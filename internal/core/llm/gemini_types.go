package llm

import (
	"encoding/json"
	"strings"
)

type geminiContent struct {
	Role  string           `json:"role"`
	Parts []map[string]any `json:"parts"`
}

type geminiUsage struct {
	PromptTokenCount        int `json:"promptTokenCount"`
	CandidatesTokenCount    int `json:"candidatesTokenCount"`
	ThoughtsTokenCount      int `json:"thoughtsTokenCount"`
	TotalTokenCount         int `json:"totalTokenCount"`
	CachedContentTokenCount int `json:"cachedContentTokenCount"`
}

func (u *geminiUsage) completion() int {
	if u == nil {
		return 0
	}
	return u.CandidatesTokenCount + u.ThoughtsTokenCount
}

type geminiAPIError struct {
	Message string `json:"message"`
	Status  string `json:"status"`
}

func (e *geminiAPIError) detail() string {
	if e == nil {
		return "未知 Gemini 错误"
	}
	if strings.TrimSpace(e.Message) != "" {
		return sanitizeErrorText(e.Message)
	}
	if e.Status != "" {
		return sanitizeErrorText(e.Status)
	}
	return "未知 Gemini 错误"
}

type geminiPart struct {
	Text         string              `json:"text"`
	Thought      bool                `json:"thought"`
	FunctionCall *geminiFunctionCall `json:"functionCall"`
}

type geminiFunctionCall struct {
	Name string          `json:"name"`
	Args json.RawMessage `json:"args"`
}

type geminiResponse struct {
	Candidates    []geminiCandidate `json:"candidates"`
	UsageMetadata *geminiUsage      `json:"usageMetadata"`
	Error         *geminiAPIError   `json:"error"`
}

// geminiCandidate is one streamed answer: its parts and why it stopped.
type geminiCandidate struct {
	Content *struct {
		Parts []geminiPart `json:"parts"`
	} `json:"content"`
	FinishReason string `json:"finishReason"`
}
