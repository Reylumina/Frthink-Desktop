package llm

import (
	"fmt"
	"math"
	"strings"

	"frthink/internal/core/models"
)

// Weight returns the token weight of one code point. The values are copied
// from the original app's estimator (L1/e3.java:253-271).
func Weight(r rune) float64 {
	v := uint32(r)
	switch {
	case isHan(v) || isKana(v) || isHangul(v):
		return 1.0
	case isSpace(r):
		return 0.2
	case v >= 128 || !isASCIISafe(v):
		return 0.6
	default:
		return 0.28
	}
}

func isASCIISafe(v uint32) bool {
	return (v >= 0x30 && v <= 0x39) ||
		(v >= 0x41 && v <= 0x5A) ||
		(v >= 0x61 && v <= 0x7A) ||
		v == 0x5F
}

func isHan(v uint32) bool {
	return (v >= 0x3400 && v <= 0x4DBF) ||
		(v >= 0x4E00 && v <= 0x9FFF) ||
		(v >= 0xF900 && v <= 0xFAFF) ||
		(v >= 0x20000 && v <= 0x2FA1F)
}

func isKana(v uint32) bool {
	return (v >= 0x3040 && v <= 0x309F) ||
		(v >= 0x30A0 && v <= 0x30FF) ||
		(v >= 0x31F0 && v <= 0x31FF)
}

func isHangul(v uint32) bool {
	return (v >= 0x1100 && v <= 0x11FF) ||
		(v >= 0x3130 && v <= 0x318F) ||
		(v >= 0xA960 && v <= 0xA97F) ||
		(v >= 0xAC00 && v <= 0xD7AF)
}

func isSpace(r rune) bool {
	switch r {
	case ' ', '\t', '\n', '\r', '\v', '\f', 0x85, 0xA0, 0x1680,
		0x2000, 0x2001, 0x2002, 0x2003, 0x2004, 0x2005, 0x2006,
		0x2007, 0x2008, 0x2009, 0x200A, 0x2028, 0x2029, 0x202F,
		0x205F, 0x3000:
		return true
	default:
		return false
	}
}

// Estimate returns ceil(sum(weights)*1.2)+6, or 6 for an empty string.
func Estimate(text string) int {
	if text == "" {
		return 6
	}
	sum := 0.0
	for _, r := range text {
		sum += Weight(r)
	}
	return int(math.Ceil(sum*1.2)) + 6
}

// EstimateMessages sums each message's content estimate.
func EstimateMessages(messages []models.LLMMessage) int {
	total := 0
	for _, message := range messages {
		total += Estimate(message.Content)
	}
	return total
}

// ContextWindow returns the known or estimated window for a model.
func ContextWindow(model string) int {
	if known := (models.ModelCatalog{}).ContextWindow(model); known > 0 {
		return known
	}
	lower := strings.ToLower(model)
	switch {
	case strings.Contains(lower, "deepseek"):
		return 128_000
	case strings.Contains(lower, "claude"):
		return 200_000
	case strings.Contains(lower, "gemini"):
		return 1_000_000
	case strings.Contains(lower, "gpt-5"):
		return 256_000
	case strings.Contains(lower, "gpt-4"):
		return 128_000
	case strings.Contains(lower, "qwen"):
		return 128_000
	case strings.Contains(lower, "glm"):
		return 128_000
	default:
		return 64_000
	}
}

// TrimTail keeps the longest suffix whose estimate fits the budget.
func TrimTail(text string, budget int) string {
	if budget <= 0 {
		return ""
	}
	if Estimate(text) <= budget {
		return text
	}
	runes := []rune(text)
	low, high := 0, len(runes)
	best := ""
	for low <= high {
		mid := (low + high) / 2
		candidate := string(runes[len(runes)-mid:])
		if Estimate(candidate) <= budget {
			best = candidate
			low = mid + 1
		} else {
			high = mid - 1
		}
	}
	return best
}

// Budget is the derived input/output budget of one request.
type Budget struct {
	InputBudget          int
	OutputBudget         int
	EffectiveInputBudget int
	ContextWindow        int
}

// ErrBudgetTooSmall is returned when the window cannot hold output plus the
// 1024-token safety margin. The message matches the original app.
var ErrBudgetTooSmall = fmt.Errorf("模型上下文窗不足以同时预留输出和安全空间；没有发送请求。")

// MakeBudget derives the request budget from settings.
func MakeBudget(settings models.AppSettings, model string, contextWindowOverride int) (Budget, error) {
	rawWindow := contextWindowOverride
	if rawWindow <= 0 {
		rawWindow = ContextWindow(model)
	}
	window := rawWindow
	if window > 0 {
		window = min(max(window, 1024), 1_000_000)
	}
	outputBudget := min(max(settings.ReservedOutputTokens, 1024), 100_000)
	configured := settings.InputBudgetTokens
	var inputBudget int
	if configured <= 0 {
		if window > 0 {
			inputBudget = max(1024, window-outputBudget-1024)
		} else {
			inputBudget = 32768
		}
	} else {
		inputBudget = min(max(configured, 1024), 1_000_000)
	}

	effective := inputBudget
	if window > 0 {
		available := window - (outputBudget + 1024)
		if available < 1024 {
			return Budget{}, ErrBudgetTooSmall
		}
		effective = min(inputBudget, available)
		outputBudget = min(outputBudget, max(0, window))
	}
	return Budget{
		InputBudget:          inputBudget,
		OutputBudget:         outputBudget,
		EffectiveInputBudget: effective,
		ContextWindow:        window,
	}, nil
}

// ResolveUsage picks the reported total, or fills the missing side by
// estimate, as the original app does.
func ResolveUsage(reportedPrompt, reportedCompletion, reportedTotal *int, req Request, outputText, reasoningText string, toolCalls []models.LLMToolCall, emittedAnything bool) int {
	if reportedTotal != nil && *reportedTotal > 0 {
		return *reportedTotal
	}
	p, c := 0, 0
	if reportedPrompt != nil {
		p = max(0, *reportedPrompt)
	}
	if reportedCompletion != nil {
		c = max(0, *reportedCompletion)
	}
	if p > 0 && c > 0 {
		return p + c
	}
	if !emittedAnything && p == 0 && c == 0 {
		return 0
	}
	promptTokens := p
	if promptTokens == 0 {
		promptTokens = estimatePromptTokens(req)
	}
	completionTokens := c
	if completionTokens == 0 {
		completionTokens = estimateCompletionTokens(outputText, reasoningText, toolCalls)
	}
	return max(0, promptTokens+completionTokens)
}

func estimatePromptTokens(req Request) int {
	total := 0
	for _, message := range req.Messages {
		count := 4
		if message.Content != "" {
			count = Estimate(message.Content)
		}
		if message.ReasoningContent != "" {
			count += Estimate(message.ReasoningContent)
		}
		for _, call := range message.ToolCalls {
			count += Estimate(call.FunctionName + "\n" + call.Arguments)
		}
		total += count
	}
	for _, tool := range req.Tools {
		total += Estimate(tool.Name + "\n" + tool.Description + "\n" + tool.ParametersJSON)
	}
	return max(0, total)
}

func estimateCompletionTokens(outputText, reasoningText string, toolCalls []models.LLMToolCall) int {
	parts := make([]string, 0, 2+len(toolCalls))
	if outputText != "" {
		parts = append(parts, outputText)
	}
	if reasoningText != "" {
		parts = append(parts, reasoningText)
	}
	for _, call := range toolCalls {
		parts = append(parts, call.FunctionName+"\n"+call.Arguments)
	}
	joined := strings.Join(parts, "\n")
	if strings.TrimSpace(joined) == "" {
		return 0
	}
	return Estimate(joined)
}
