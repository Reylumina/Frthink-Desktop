package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"frthink/internal/core/models"
	"frthink/internal/textutil"
)

// EventType is the kind of a stream event.
type EventType int

// The kinds of event a stream emits.
const (
	EventDelta EventType = iota
	EventReasoning
	EventToolCalls
	EventFinished
	EventError
)

// Event is one item of a streaming response.
type Event struct {
	Type   EventType
	Text   string
	Calls  []models.LLMToolCall
	Reason string
	Err    error
	Usage  int
	// PartialReasoning carries the accumulated thinking text when an error
	// event preserves a partially streamed reply. Text carries the visible
	// partial output in that case.
	PartialReasoning string
	// FailureClass classifies an EventError so callers can distinguish
	// transient interruptions from timeouts, cancellation and fatal errors.
	FailureClass StreamFailureClass
	// Detail carries the split usage a provider reported, when it reports
	// one. Usage stays the total so existing accounting is unchanged.
	Detail UsageDetail
}

// UsageDetail is what one request cost, as the provider reported it. Prompt
// tokens include cached ones, which is how Anthropic, DeepSeek and OpenAI
// count them; CacheRead is the part served from the prompt cache.
type UsageDetail struct {
	PromptTokens     int
	CompletionTokens int
	CacheReadTokens  int
	CacheWriteTokens int
	Reported         bool
}

// Request is one LLM call.
type Request struct {
	Model                        string
	Messages                     []models.LLMMessage
	Stream                       bool
	Temperature                  float64
	MaxTokens                    int
	Thinking                     *bool
	SendStreamOptions            bool
	AttemptID                    string
	FailOnLength                 bool
	Tools                        []models.LLMToolDefinition
	ToolChoiceName               string
	ParallelToolCalls            *bool
	OmitThinking                 bool
	OmitTemperature              bool
	ForceThinkingDisabledLiteral bool
}

// NewRequest returns a request with the original defaults.
func NewRequest(model string, messages []models.LLMMessage) Request {
	return Request{
		Model:             model,
		Messages:          messages,
		Stream:            true,
		Temperature:       0.2,
		MaxTokens:         4096,
		SendStreamOptions: true,
	}
}

// Client is the protocol surface shared by every provider.
type Client interface {
	Stream(ctx context.Context, req Request) <-chan Event
	Complete(ctx context.Context, req Request) (string, error)
	CompleteToolCall(ctx context.Context, req Request) ([]models.LLMToolCall, error)
	ListModels(ctx context.Context) ([]string, error)
	TestConnection(ctx context.Context) error
}

// TurnResult is one non-streaming assistant turn that may contain both prose
// and tool calls. CompleteTurn is separate from Client so existing providers
// and tests do not need a breaking interface change.
type TurnResult struct {
	Text      string
	Reasoning string
	Calls     []models.LLMToolCall
	raw       string
}

// TurnClient is implemented by providers that can return prose and tool calls
// in the same response, which is required for a native read-tool loop.
type TurnClient interface {
	CompleteTurn(ctx context.Context, req Request) (TurnResult, error)
}

// ErrorKind classifies an LLM failure.
type ErrorKind string

// The classified failure kinds a client reports.
const (
	ErrNotConfigured ErrorKind = "notConfigured"
	ErrMissingAPIKey ErrorKind = "missingAPIKey"
	ErrBadURL        ErrorKind = "badURL"
	ErrHTTP          ErrorKind = "http"
	ErrDecoding      ErrorKind = "decoding"
	ErrCancelled     ErrorKind = "canceled"
	ErrTimeout       ErrorKind = "timeout"
	ErrEmptyResponse ErrorKind = "emptyResponse"
	ErrTruncated     ErrorKind = "truncated"
	ErrStream        ErrorKind = "streamError"
)

// Error is a classified LLM error with the original Chinese messages.
type Error struct {
	Kind   ErrorKind
	Status int
	Body   string
	Detail string
	Err    error `json:"-"`
}

// Unwrap returns the underlying error cause, if any.
func (e *Error) Unwrap() error {
	return e.Err
}

// Error implements error.
func (e *Error) Error() string {
	switch e.Kind {
	case ErrNotConfigured:
		return "暂无可用的 AI 服务商，请先在设置中填写服务地址与 API Key。"
	case ErrMissingAPIKey:
		return "尚未填写 " + e.Detail + " 的 API Key。"
	case ErrBadURL:
		return "服务地址不合法：" + e.Detail
	case ErrHTTP:
		body := textutil.HeadRunes(sanitizeErrorText(e.Body), 300)
		return fmt.Sprintf("请求失败（HTTP %d）：%s", e.Status, body)
	case ErrDecoding:
		return "响应解析失败：" + e.Detail
	case ErrCancelled:
		return "已取消。"
	case ErrTimeout:
		return "请求超时，请检查网络，或缩短单次输出上限后重试。"
	case ErrEmptyResponse:
		if e.Detail == "" {
			return "模型返回了空响应，请检查模型兼容性或切换流式模式。"
		}
		return "模型返回了空响应。服务端原始返回：" + sanitizeErrorText(e.Detail)
	case ErrTruncated:
		return "模型输出触及上限，响应被截断；本段未应用。" + sanitizeErrorText(e.Detail)
	case ErrStream:
		return "生成中断：" + sanitizeErrorText(e.Detail)
	default:
		return e.Detail
	}
}

// IsCancelled reports whether err is a user cancellation.
func IsCancelled(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) {
		return true
	}
	if apiErr, ok := errors.AsType[*Error](err); ok {
		return apiErr.Kind == ErrCancelled
	}
	return false
}

// JSONBody serializes the OpenAI-compatible request body. Map keys are
// sorted by encoding/json, which keeps the prefix stable for KV caches.
func (r Request) JSONBody(isDeepSeek bool, kind models.ProviderKind, providerLevel models.ThinkingLevel, offStyle models.ReasoningOffStyle) ([]byte, error) {
	body := r.chatBody(thinkingSettings{
		deepSeek:      isDeepSeek,
		kind:          kind,
		providerLevel: providerLevel,
		offStyle:      offStyle,
	})
	applyChatTools(body, r)
	applyChatTokenLimit(body, r)
	return json.Marshal(body)
}

type thinkingSettings struct {
	deepSeek      bool
	kind          models.ProviderKind
	providerLevel models.ThinkingLevel
	offStyle      models.ReasoningOffStyle
}

func (r Request) chatBody(settings thinkingSettings) map[string]any {
	body := map[string]any{
		"model":    r.Model,
		"messages": serializeMessages(r.Messages, models.DialectFor(settings.deepSeek, r.Model)),
		"stream":   r.Stream,
	}
	if r.Stream && r.SendStreamOptions && !settings.deepSeek && settings.kind != models.ProviderOpenCodeGo {
		body["stream_options"] = map[string]any{"include_usage": true}
	}
	applyThinking(body, r, settings)
	return body
}

func serializeMessages(messages []models.LLMMessage, dialect models.ReasoningDialect) []map[string]any {
	serialized := make([]map[string]any, 0, len(messages))
	for _, message := range messages {
		serialized = append(serialized, serializeMessage(message, dialect))
	}
	return serialized
}

func applyChatTools(body map[string]any, r Request) {
	if len(r.Tools) == 0 {
		return
	}
	tools := make([]map[string]any, 0, len(r.Tools))
	for _, tool := range r.Tools {
		var params any
		if err := json.Unmarshal([]byte(tool.ParametersJSON), &params); err != nil {
			continue
		}
		tools = append(tools, map[string]any{
			"type": "function",
			"function": map[string]any{
				"name":        tool.Name,
				"description": tool.Description,
				"parameters":  params,
			},
		})
	}
	if len(tools) == 0 {
		return
	}
	body["tools"] = tools
	if r.ToolChoiceName != "" {
		body["tool_choice"] = map[string]any{
			"type":     "function",
			"function": map[string]any{"name": r.ToolChoiceName},
		}
	}
	if r.ParallelToolCalls != nil {
		body["parallel_tool_calls"] = *r.ParallelToolCalls
	}
}

func applyChatTokenLimit(body map[string]any, r Request) {
	// OpenAI's reasoning families reject max_tokens and take the newer name.
	limitField := "max_tokens"
	if usesMaxCompletionTokens(r.Model) {
		limitField = "max_completion_tokens"
	}
	body[limitField] = r.MaxTokens
}

// usesMaxCompletionTokens reports the models whose Chat Completions endpoint
// replaced max_tokens with max_completion_tokens.
func usesMaxCompletionTokens(model string) bool {
	name := strings.ToLower(strings.TrimSpace(model))
	for _, prefix := range []string{"o1", "o3", "o4", "gpt-5", "gpt-6"} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

func serializeMessage(message models.LLMMessage, dialect models.ReasoningDialect) map[string]any {
	dict := map[string]any{"role": message.Role, "content": message.Content}
	if message.Role == "tool" && message.ToolCallID != "" {
		dict["tool_call_id"] = message.ToolCallID
		return dict
	}
	if message.Role != "assistant" {
		return dict
	}
	if dialect.SupportsReasoningContent() && message.ReasoningContent != "" {
		dict["reasoning_content"] = message.ReasoningContent
	}
	if len(message.ToolCalls) > 0 {
		calls := make([]map[string]any, 0, len(message.ToolCalls))
		for _, call := range message.ToolCalls {
			calls = append(calls, map[string]any{
				"id":   call.ID,
				"type": "function",
				"function": map[string]any{
					"name":      call.FunctionName,
					"arguments": call.Arguments,
				},
			})
		}
		dict["tool_calls"] = calls
	}
	if message.IsPrefix {
		if key := dialect.PrefixKey(); key != "" {
			dict[key] = true
		}
	}
	return dict
}

func applyThinking(body map[string]any, r Request, settings thinkingSettings) {
	if r.ForceThinkingDisabledLiteral {
		body["thinking"] = map[string]any{"type": "disabled"}
		body["temperature"] = r.Temperature
		return
	}
	if r.OmitThinking {
		body["temperature"] = r.Temperature
		return
	}
	level, resolvedOff, off := resolveThinking(r, settings)
	if off {
		applyThinkingOff(body, resolvedOff, r.Temperature)
		return
	}
	applyThinkingOn(body, level, settings)
}

func resolveThinking(
	r Request,
	settings thinkingSettings,
) (models.ThinkingLevel, models.ReasoningOffStyle, bool) {
	level := settings.providerLevel
	if r.Thinking != nil {
		if *r.Thinking {
			if settings.providerLevel.Rank() < models.ThinkingHigh.Rank() {
				level = models.ThinkingHigh
			}
		} else {
			level = models.ThinkingOff
		}
	}
	if level != models.ThinkingOff {
		return level, settings.offStyle, false
	}
	if settings.deepSeek {
		return level, models.ReasoningThinkingDisabled, true
	}
	return level, settings.offStyle, true
}

func applyThinkingOff(body map[string]any, offStyle models.ReasoningOffStyle, temperature float64) {
	switch offStyle {
	case models.ReasoningEffortNone:
		body["reasoning_effort"] = "none"
	case models.ReasoningThinkingDisabled:
		body["thinking"] = map[string]any{"type": "disabled"}
	case models.ReasoningDisabled:
		body["reasoning"] = map[string]any{"enabled": false}
	case models.ReasoningEnableThinkingFalse:
		body["enable_thinking"] = false
	default:
	}
	body["temperature"] = temperature
}

func applyThinkingOn(
	body map[string]any,
	level models.ThinkingLevel,
	settings thinkingSettings,
) {
	switch {
	case settings.deepSeek:
		// DeepSeek takes the switch plus a strength of low, high or max.
		body["thinking"] = map[string]any{"type": "enabled"}
		body["reasoning_effort"] = string(level)
	case settings.kind == models.ProviderOpenRouter:
		// OpenRouter's unified field: effort is minimal through max.
		body["reasoning"] = map[string]any{"effort": string(level)}
	case settings.offStyle == models.ReasoningThinkingDisabled:
		// The vendors that switch reasoning with thinking.type (Zhipu, Kimi)
		// turn it on with the same field.
		body["thinking"] = map[string]any{"type": "enabled"}
	case settings.offStyle == models.ReasoningEnableThinkingFalse:
		// Qwen switches reasoning with enable_thinking.
		body["enable_thinking"] = true
	case settings.offStyle == models.ReasoningDisabled:
		body["reasoning"] = map[string]any{"enabled": true}
	default:
		body["reasoning_effort"] = string(level)
	}
}
