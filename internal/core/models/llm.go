package models

import "strings"

// LLMMessage is one message actually sent to a model. ChatMessage is the
// editable UI entity; this type carries only role and content.
type LLMMessage struct {
	Role             string        `json:"role"`
	Content          string        `json:"content"`
	ReasoningContent string        `json:"reasoningContent,omitempty"`
	IsPrefix         bool          `json:"isPrefix,omitempty"`
	ToolCalls        []LLMToolCall `json:"toolCalls,omitempty"`
	ToolCallID       string        `json:"toolCallID,omitempty"`
}

// SystemMessage builds a system message.
func SystemMessage(content string) LLMMessage {
	return LLMMessage{Role: "system", Content: content}
}

// UserMessage builds a user message.
func UserMessage(content string) LLMMessage {
	return LLMMessage{Role: "user", Content: content}
}

// AssistantMessage builds an assistant message.
func AssistantMessage(content string) LLMMessage {
	return LLMMessage{Role: "assistant", Content: content}
}

// ToolResultMessage builds a tool result message.
func ToolResultMessage(callID, content string) LLMMessage {
	return LLMMessage{Role: "tool", Content: content, ToolCallID: callID}
}

// LLMToolDefinition is one function offered to the model.
type LLMToolDefinition struct {
	Name           string
	Description    string
	ParametersJSON string
}

// LLMToolCall is one function call returned by the model.
type LLMToolCall struct {
	ID           string `json:"id"`
	FunctionName string `json:"functionName"`
	Arguments    string `json:"arguments"`
}

// ReasoningDialect describes how a provider expects reasoning content and
// the assistant prefill key.
type ReasoningDialect string

// The reasoning dialect a model family speaks.
const (
	DialectDeepSeek ReasoningDialect = "deepseek"
	DialectKimi     ReasoningDialect = "kimi"
	DialectGLM      ReasoningDialect = "glm"
	DialectStandard ReasoningDialect = "standard"
)

// DialectFor picks the dialect from the provider and model name.
func DialectFor(isDeepSeek bool, model string) ReasoningDialect {
	if isDeepSeek {
		return DialectDeepSeek
	}
	lower := strings.ToLower(model)
	switch {
	case strings.Contains(lower, "deepseek"):
		return DialectDeepSeek
	case strings.Contains(lower, "kimi") || strings.Contains(lower, "moonshot"):
		return DialectKimi
	case strings.Contains(lower, "glm"):
		return DialectGLM
	default:
		return DialectStandard
	}
}

// SupportsReasoningContent reports whether the dialect sends reasoning text
// back to the model.
func (d ReasoningDialect) SupportsReasoningContent() bool {
	return d != DialectStandard
}

// PrefixKey is the field used to mark an assistant prefill.
func (d ReasoningDialect) PrefixKey() string {
	switch d {
	case DialectDeepSeek, DialectGLM:
		return "prefix"
	case DialectKimi:
		return "partial"
	default:
		return ""
	}
}
