package llm

import (
	"encoding/json"
	"strings"
)

type anthropicMessage struct {
	Role    string           `json:"role"`
	Content []map[string]any `json:"content"`
}

type anthropicUsage struct {
	InputTokens              int `json:"input_tokens"`
	OutputTokens             int `json:"output_tokens"`
	CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
	CacheReadInputTokens     int `json:"cache_read_input_tokens"`
}

func (u *anthropicUsage) prompt() int {
	if u == nil {
		return 0
	}
	return u.InputTokens + u.CacheCreationInputTokens + u.CacheReadInputTokens
}

func (u *anthropicUsage) completion() int {
	if u == nil {
		return 0
	}
	return u.OutputTokens
}

type anthropicAPIError struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

func (e *anthropicAPIError) detail() string {
	if e == nil {
		return "服务端返回了错误"
	}
	message := strings.TrimSpace(e.Message)
	if message != "" {
		if e.Type != "" {
			return sanitizeErrorText(e.Type + "：" + message)
		}
		return sanitizeErrorText(message)
	}
	if e.Type != "" {
		return sanitizeErrorText(e.Type)
	}
	return "服务端返回了错误"
}

type anthropicPendingCall struct {
	ID        string
	Name      string
	Arguments strings.Builder
}

type anthropicEvent struct {
	Type         string `json:"type"`
	Index        int    `json:"index"`
	ContentBlock *struct {
		Type string `json:"type"`
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"content_block"`
	Delta *struct {
		Type        string `json:"type"`
		Text        string `json:"text"`
		Thinking    string `json:"thinking"`
		PartialJSON string `json:"partial_json"`
		StopReason  string `json:"stop_reason"`
	} `json:"delta"`
	Message *struct {
		Usage *anthropicUsage `json:"usage"`
	} `json:"message"`
	Usage *anthropicUsage    `json:"usage"`
	Error *anthropicAPIError `json:"error"`
}

type anthropicResponse struct {
	Content []struct {
		Type     string          `json:"type"`
		Text     string          `json:"text"`
		Thinking string          `json:"thinking"`
		ID       string          `json:"id"`
		Name     string          `json:"name"`
		Input    json.RawMessage `json:"input"`
	} `json:"content"`
	StopReason string             `json:"stop_reason"`
	Usage      *anthropicUsage    `json:"usage"`
	Error      *anthropicAPIError `json:"error"`
}
