package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"frthink/internal/core/models"
)

func TestBaselineTokenEstimate(t *testing.T) {
	weights := []struct {
		name string
		r    rune
		want float64
	}{
		{"ascii letter", 'a', 0.28},
		{"ascii digit", '7', 0.28},
		{"underscore", '_', 0.28},
		{"space", ' ', 0.2},
		{"tab", '\t', 0.2},
		{"latin extended", 'é', 0.6},
		{"han", '中', 1.0},
		{"kana", 'あ', 1.0},
		{"hangul", '한', 1.0},
	}
	for _, tc := range weights {
		t.Run("weight/"+tc.name, func(t *testing.T) {
			if got := Weight(tc.r); got != tc.want {
				t.Fatalf("Weight(%q) = %v, want %v", tc.r, got, tc.want)
			}
		})
	}

	estimates := []struct {
		name string
		text string
		want int
	}{
		{"empty", "", 6},
		{"ascii", "abc", 8},
		{"han", "中文", 9},
	}
	for _, tc := range estimates {
		t.Run("estimate/"+tc.name, func(t *testing.T) {
			if got := Estimate(tc.text); got != tc.want {
				t.Fatalf("Estimate(%q) = %d, want %d", tc.text, got, tc.want)
			}
		})
	}

	if got := EstimateMessages(nil); got != 0 {
		t.Fatalf("EstimateMessages(nil) = %d, want 0", got)
	}
	if got := EstimateMessages([]models.LLMMessage{}); got != 0 {
		t.Fatalf("EstimateMessages(empty) = %d, want 0", got)
	}
	msgs := []models.LLMMessage{{Content: "a"}, {Content: "中"}}
	if got := EstimateMessages(msgs); got != 15 {
		t.Fatalf("EstimateMessages = %d, want 15", got)
	}
}

func TestBaselineContextWindowAndBudget(t *testing.T) {
	windows := []struct {
		model string
		want  int
	}{
		{"", 64_000},
		{"unknown-model", 64_000},
		{"gpt-4o", 128_000},
		{"deepseek-chat", 1_000_000},
		{"claude-sonnet-4", 200_000},
		{"claude-sonnet-5", 1_000_000},
		{"gemini-4-carbon", 1_000_000},
		{"gpt-5-mini", 256_000},
		{"qwen-max", 128_000},
	}
	for _, tc := range windows {
		if got := ContextWindow(tc.model); got != tc.want {
			t.Errorf("ContextWindow(%q) = %d, want %d", tc.model, got, tc.want)
		}
	}
	checkMakeBudgetCases(t)
}

type baselineBudgetCase struct {
	name    string
	sett    models.AppSettings
	model   string
	window  int
	want    Budget
	wantErr bool
}

func checkMakeBudgetCases(t *testing.T) {
	t.Helper()
	budgets := []baselineBudgetCase{
		{
			name:  "zero settings use model window",
			model: "gpt-4",
			want:  Budget{InputBudget: 125_952, OutputBudget: 1024, EffectiveInputBudget: 125_952, ContextWindow: 128_000},
		},
		{
			name:  "unknown model falls back to 64k",
			model: "mystery",
			want:  Budget{InputBudget: 61_952, OutputBudget: 1024, EffectiveInputBudget: 61_952, ContextWindow: 64_000},
		},
		{
			name:   "explicit input and output budgets",
			sett:   models.AppSettings{InputBudgetTokens: 2000, ReservedOutputTokens: 2000},
			window: 10_000,
			want:   Budget{InputBudget: 2000, OutputBudget: 2000, EffectiveInputBudget: 2000, ContextWindow: 10_000},
		},
		{
			name:   "context override clamps to one million",
			sett:   models.AppSettings{InputBudgetTokens: 3_000_000},
			window: 2_000_000,
			want:   Budget{InputBudget: 1_000_000, OutputBudget: 1024, EffectiveInputBudget: 997_952, ContextWindow: 1_000_000},
		},
		{
			name:    "window too small for output and safety margin",
			window:  2048,
			wantErr: true,
		},
		{
			name:    "small window clamps to 1024 and fails",
			window:  500,
			wantErr: true,
		},
	}
	for _, tc := range budgets {
		t.Run(tc.name, func(t *testing.T) {
			checkMakeBudgetCase(t, tc)
		})
	}
}

func checkMakeBudgetCase(t *testing.T, tc baselineBudgetCase) {
	t.Helper()
	got, err := MakeBudget(tc.sett, tc.model, tc.window)
	if tc.wantErr {
		if !errors.Is(err, ErrBudgetTooSmall) {
			t.Fatalf("MakeBudget error = %v, want ErrBudgetTooSmall", err)
		}
		if got != (Budget{}) {
			t.Fatalf("MakeBudget on error = %+v, want zero Budget", got)
		}
		return
	}
	if err != nil {
		t.Fatalf("MakeBudget error = %v", err)
	}
	if got != tc.want {
		t.Fatalf("MakeBudget = %+v, want %+v", got, tc.want)
	}
}

func TestBaselineResolveUsage(t *testing.T) {
	req := Request{Messages: []models.LLMMessage{{Role: "user", Content: "hello"}}}
	cases := []struct {
		name                    string
		prompt, completion, tot *int
		req                     Request
		output, reasoning       string
		calls                   []models.LLMToolCall
		emitted                 bool
		want                    int
	}{
		{"reported total wins", new(10), new(20), new(100), req, "world", "", nil, true, 100},
		{"prompt plus completion", new(10), new(20), nil, req, "", "", nil, false, 30},
		{"zero total falls back to parts", new(10), new(20), new(0), req, "", "", nil, false, 30},
		{"negative total ignored", new(10), new(20), new(-5), req, "", "", nil, false, 30},
		{"missing completion estimated", new(10), nil, nil, req, "world", "", nil, true, 18},
		{"missing prompt estimated from empty request", new(0), new(5), nil, Request{}, "world", "", nil, true, 5},
		{"nothing emitted and nothing reported", nil, nil, nil, req, "", "", nil, false, 0},
		{"estimated prompt and completion", nil, nil, nil, req, "world", "", nil, true, 16},
		{"empty request emitted nothing", nil, nil, nil, Request{}, "", "", nil, true, 0},
		{"negative prompt clamped", new(-5), nil, nil, Request{}, "a", "", nil, true, 7},
		{"whitespace output estimates zero", new(0), new(0), nil, Request{}, " ", "", nil, true, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ResolveUsage(tc.prompt, tc.completion, tc.tot, tc.req, tc.output, tc.reasoning, tc.calls, tc.emitted); got != tc.want {
				t.Fatalf("ResolveUsage = %d, want %d", got, tc.want)
			}
		})
	}
}

type jsonMap map[string]any

func decodeJSONMap(t *testing.T, raw []byte) jsonMap {
	t.Helper()
	var out jsonMap
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal %s: %v", raw, err)
	}
	return out
}

func asMap(t *testing.T, value any) jsonMap {
	t.Helper()
	m, ok := value.(map[string]any)
	if !ok {
		t.Fatalf("value is %T, want object", value)
	}
	return m
}

func asSlice(t *testing.T, value any) []any {
	t.Helper()
	s, ok := value.([]any)
	if !ok {
		t.Fatalf("value is %T, want array", value)
	}
	return s
}

func TestBaselineRequestJSONBody(t *testing.T) {
	t.Run("zero value", checkJSONZeroValue)
	t.Run("openai streaming with stream options", checkJSONOpenAIStreaming)
	t.Run("deepseek streaming omits stream options", checkJSONDeepSeekStreaming)
	t.Run("reasoning models use max_completion_tokens", checkJSONReasoningModel)
	t.Run("forced thinking disabled literal", checkJSONForcedThinkingDisabled)
	t.Run("openrouter reasoning effort", checkJSONOpenRouterReasoning)
	t.Run("messages tools and tool choice", checkJSONMessagesAndTools)
}

func checkJSONZeroValue(t *testing.T) {
	raw, err := (Request{}).JSONBody(false, models.ProviderOpenAICompatible, models.ThinkingOff, models.ReasoningNone)
	if err != nil {
		t.Fatalf("JSONBody error = %v", err)
	}
	body := decodeJSONMap(t, raw)
	if body["model"] != "" || body["stream"] != false || body["max_tokens"] != float64(0) {
		t.Fatalf("unexpected zero request body: %v", body)
	}
	if len(asSlice(t, body["messages"])) != 0 {
		t.Fatalf("messages = %v, want empty", body["messages"])
	}
}

func checkJSONOpenAIStreaming(t *testing.T) {
	req := Request{Model: "gpt-4", Stream: true, SendStreamOptions: true, Temperature: 0.2, MaxTokens: 100}
	raw, err := req.JSONBody(false, models.ProviderOpenAICompatible, models.ThinkingOff, models.ReasoningEffortNone)
	if err != nil {
		t.Fatalf("JSONBody error = %v", err)
	}
	body := decodeJSONMap(t, raw)
	if body["max_tokens"] != float64(100) || body["temperature"] != 0.2 || body["reasoning_effort"] != "none" {
		t.Fatalf("unexpected body: %v", body)
	}
	if asMap(t, body["stream_options"])["include_usage"] != true {
		t.Fatalf("stream_options = %v", body["stream_options"])
	}
}

func checkJSONDeepSeekStreaming(t *testing.T) {
	req := Request{Model: "deepseek-chat", Stream: true, SendStreamOptions: true, MaxTokens: 50}
	raw, err := req.JSONBody(true, models.ProviderOpenAICompatible, models.ThinkingLow, models.ReasoningEffortNone)
	if err != nil {
		t.Fatalf("JSONBody error = %v", err)
	}
	body := decodeJSONMap(t, raw)
	if _, ok := body["stream_options"]; ok {
		t.Fatalf("deepseek body has stream_options: %v", body)
	}
	if body["reasoning_effort"] != "low" || asMap(t, body["thinking"])["type"] != "enabled" {
		t.Fatalf("unexpected thinking fields: %v", body)
	}
}

func checkJSONReasoningModel(t *testing.T) {
	req := Request{Model: "o1-preview", MaxTokens: 77, OmitThinking: true, Temperature: 0.5}
	raw, err := req.JSONBody(false, models.ProviderOpenAICompatible, models.ThinkingOff, models.ReasoningNone)
	if err != nil {
		t.Fatalf("JSONBody error = %v", err)
	}
	body := decodeJSONMap(t, raw)
	if body["max_completion_tokens"] != float64(77) || body["temperature"] != 0.5 {
		t.Fatalf("unexpected body: %v", body)
	}
	if _, ok := body["max_tokens"]; ok {
		t.Fatalf("o1 body still has max_tokens: %v", body)
	}
	if _, ok := body["reasoning_effort"]; ok {
		t.Fatalf("OmitThinking body has reasoning_effort: %v", body)
	}
}

func checkJSONForcedThinkingDisabled(t *testing.T) {
	req := Request{Model: "glm-4", ForceThinkingDisabledLiteral: true, Temperature: 0.3}
	raw, err := req.JSONBody(false, models.ProviderOpenAICompatible, models.ThinkingHigh, models.ReasoningEffortNone)
	if err != nil {
		t.Fatalf("JSONBody error = %v", err)
	}
	body := decodeJSONMap(t, raw)
	if asMap(t, body["thinking"])["type"] != "disabled" || body["temperature"] != 0.3 {
		t.Fatalf("unexpected body: %v", body)
	}
	if _, ok := body["reasoning_effort"]; ok {
		t.Fatalf("forced literal body has reasoning_effort: %v", body)
	}
}

func checkJSONOpenRouterReasoning(t *testing.T) {
	req := Request{Model: "m"}
	raw, err := req.JSONBody(false, models.ProviderOpenRouter, models.ThinkingMedium, models.ReasoningNone)
	if err != nil {
		t.Fatalf("JSONBody error = %v", err)
	}
	body := decodeJSONMap(t, raw)
	if asMap(t, body["reasoning"])["effort"] != "medium" {
		t.Fatalf("reasoning = %v", body["reasoning"])
	}
}

func checkJSONMessagesAndTools(t *testing.T) {
	req := Request{
		Model:             "deepseek-chat",
		OmitThinking:      true,
		ToolChoiceName:    "f",
		ParallelToolCalls: new(bool),
		Messages: []models.LLMMessage{
			{Role: "user", Content: "hi"},
			{
				Role:             "assistant",
				Content:          "calling",
				ReasoningContent: "why",
				ToolCalls:        []models.LLMToolCall{{ID: "c1", FunctionName: "f", Arguments: "{}"}},
			},
			{Role: "tool", Content: "result", ToolCallID: "c1"},
		},
		Tools: []models.LLMToolDefinition{
			{Name: "f", Description: "desc", ParametersJSON: `{"type":"object"}`},
			{Name: "broken", Description: "bad", ParametersJSON: `{`},
		},
	}
	raw, err := req.JSONBody(false, models.ProviderOpenAICompatible, models.ThinkingOff, models.ReasoningNone)
	if err != nil {
		t.Fatalf("JSONBody error = %v", err)
	}
	body := decodeJSONMap(t, raw)
	messages := asSlice(t, body["messages"])
	if len(messages) != 3 {
		t.Fatalf("messages = %d, want 3", len(messages))
	}
	assistant := asMap(t, messages[1])
	if assistant["reasoning_content"] != "why" || len(asSlice(t, assistant["tool_calls"])) != 1 {
		t.Fatalf("assistant message = %v", assistant)
	}
	toolMessage := asMap(t, messages[2])
	if toolMessage["tool_call_id"] != "c1" {
		t.Fatalf("tool message = %v", toolMessage)
	}
	if _, ok := toolMessage["tool_calls"]; ok {
		t.Fatalf("tool message has tool_calls: %v", toolMessage)
	}
	tools := asSlice(t, body["tools"])
	if len(tools) != 1 {
		t.Fatalf("tools = %d, want 1 valid tool", len(tools))
	}
	if asMap(t, asMap(t, tools[0])["function"])["name"] != "f" {
		t.Fatalf("tools = %v", tools)
	}
	if asMap(t, body["tool_choice"])["type"] != "function" || body["parallel_tool_calls"] != false {
		t.Fatalf("tool_choice = %v parallel = %v", body["tool_choice"], body["parallel_tool_calls"])
	}
}

func TestBaselineErrorAndFault(t *testing.T) {
	checkErrorMessageCases(t)
	t.Run("error json roundtrip excludes cause", checkErrorJSONRoundTrip)
	checkIsCancelledCases(t)
	checkFormatCauseChainCases(t)
	checkClassifyFaultCases(t)
}

func checkErrorMessageCases(t *testing.T) {
	t.Helper()
	messages := []struct {
		name string
		err  *Error
		want string
	}{
		{"not configured", &Error{Kind: ErrNotConfigured}, "暂无可用的 AI 服务商，请先在设置中填写服务地址与 API Key。"},
		{"missing key", &Error{Kind: ErrMissingAPIKey, Detail: "DeepSeek"}, "尚未填写 DeepSeek 的 API Key。"},
		{"bad url", &Error{Kind: ErrBadURL, Detail: "x"}, "服务地址不合法：x"},
		{"http", &Error{Kind: ErrHTTP, Status: 500, Body: "bad things"}, "请求失败（HTTP 500）：bad things"},
		{"decoding", &Error{Kind: ErrDecoding, Detail: "bad"}, "响应解析失败：bad"},
		{"cancelled", &Error{Kind: ErrCancelled}, "已取消。"},
		{"timeout", &Error{Kind: ErrTimeout}, "请求超时，请检查网络，或缩短单次输出上限后重试。"},
		{"empty default", &Error{Kind: ErrEmptyResponse}, "模型返回了空响应，请检查模型兼容性或切换流式模式。"},
		{"empty detail", &Error{Kind: ErrEmptyResponse, Detail: "raw"}, "模型返回了空响应。服务端原始返回：raw"},
		{"truncated", &Error{Kind: ErrTruncated}, "模型输出触及上限，响应被截断；本段未应用。"},
		{"stream", &Error{Kind: ErrStream, Detail: "cut"}, "生成中断：cut"},
		{"unknown", &Error{Kind: "other", Detail: "detail"}, "detail"},
	}
	for _, tc := range messages {
		t.Run("message/"+tc.name, func(t *testing.T) {
			if got := tc.err.Error(); got != tc.want {
				t.Fatalf("Error() = %q, want %q", got, tc.want)
			}
		})
	}
}

func checkErrorJSONRoundTrip(t *testing.T) {
	original := &Error{Kind: ErrHTTP, Status: 429, Body: "slow down", Detail: "d", Err: errors.New("cause")}
	raw, err := json.Marshal(original)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if strings.Contains(string(raw), "cause") {
		t.Fatalf("marshaled error contains unwrapped cause: %s", raw)
	}
	var decoded Error
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if decoded.Kind != original.Kind || decoded.Status != original.Status || decoded.Body != original.Body || decoded.Detail != original.Detail {
		t.Fatalf("decoded = %+v, want %+v", decoded, original)
	}
	if decoded.Err != nil {
		t.Fatalf("decoded cause = %v, want nil", decoded.Err)
	}
}

func checkIsCancelledCases(t *testing.T) {
	t.Helper()
	cancelCases := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"context canceled", context.Canceled, true},
		{"wrapped context canceled", fmt.Errorf("wrap: %w", context.Canceled), true},
		{"classified cancel", &Error{Kind: ErrCancelled}, true},
		{"classified timeout", &Error{Kind: ErrTimeout}, false},
		{"plain text", errors.New("cancelled"), false},
	}
	for _, tc := range cancelCases {
		if got := IsCancelled(tc.err); got != tc.want {
			t.Errorf("IsCancelled(%s) = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func checkFormatCauseChainCases(t *testing.T) {
	t.Helper()
	if got := FormatCauseChain(nil); got != "" {
		t.Fatalf("FormatCauseChain(nil) = %q", got)
	}
	inner := errors.New("a")
	wrapped := fmt.Errorf("b: %w", fmt.Errorf("c: %w", inner))
	if got, want := FormatCauseChain(wrapped), "b: c: a → c: a → a"; got != want {
		t.Fatalf("FormatCauseChain = %q, want %q", got, want)
	}
	if got := FormatCauseChain(fmt.Errorf("%w", errors.New("same"))); got != "same" {
		t.Fatalf("FormatCauseChain dedupe = %q, want %q", got, "same")
	}
}

func checkClassifyFaultCases(t *testing.T) {
	t.Helper()
	faults := []struct {
		name      string
		err       error
		category  FailureCategory
		status    int
		retryable bool
	}{
		{"nil", nil, FailureUnknown, 0, false},
		{"context canceled", context.Canceled, FailureIncomplete, 0, false},
		{"classified cancel", &Error{Kind: ErrCancelled}, FailureIncomplete, 0, false},
		{"http 413", &Error{Kind: ErrHTTP, Status: 413}, FailureContextLimit, 413, false},
		{"context text", &Error{Kind: ErrHTTP, Status: 400, Body: "maximum context length exceeded"}, FailureContextLimit, 400, false},
		{"deadline", context.DeadlineExceeded, FailureTimeout, 0, true},
		{"classified timeout", &Error{Kind: ErrTimeout}, FailureTimeout, 0, true},
		{"http 401", &Error{Kind: ErrHTTP, Status: 401}, FailureAuth, 401, false},
		{"http 403", &Error{Kind: ErrHTTP, Status: 403}, FailureAuth, 403, false},
		{"http 429", &Error{Kind: ErrHTTP, Status: 429}, FailureRateLimit, 429, true},
		{"http 400", &Error{Kind: ErrHTTP, Status: 400}, FailureBadRequest, 400, false},
		{"http 500", &Error{Kind: ErrHTTP, Status: 500}, FailureProvider, 500, true},
		{"http 408", &Error{Kind: ErrHTTP, Status: 408}, FailureProvider, 408, true},
		{"unexpected eof", io.ErrUnexpectedEOF, FailureIncomplete, 0, true},
		{"dns", &net.DNSError{Err: "no such host", Name: "example.invalid"}, FailureNetwork, 0, true},
		{"stream error", &Error{Kind: ErrStream}, FailureIncomplete, 0, true},
		{"truncated", &Error{Kind: ErrTruncated}, FailureIncomplete, 0, false},
		{"plain", errors.New("something odd"), FailureUnknown, 0, false},
	}
	for _, tc := range faults {
		t.Run("fault/"+tc.name, func(t *testing.T) {
			got := ClassifyFault(tc.err)
			if got.Category != tc.category || got.HTTPStatus != tc.status || got.Retryable != tc.retryable {
				t.Fatalf("ClassifyFault = %+v, want category=%s status=%d retryable=%v", got, tc.category, tc.status, tc.retryable)
			}
			if got.Summary == "" {
				t.Fatalf("ClassifyFault summary is empty")
			}
		})
	}
	if got := ClassifyFault(nil); got.Summary != "模型请求失败" {
		t.Fatalf("nil fault summary = %q", got.Summary)
	}
}

func TestBaselineStreamRetryAndFinish(t *testing.T) {
	checkStreamClassCases(t)
	checkStreamRetryPolicy(t)
	checkStreamBackoff(t)
	checkFinishReasons(t)
}

func checkStreamClassCases(t *testing.T) {
	t.Helper()
	classCases := []struct {
		name string
		err  error
		want StreamFailureClass
	}{
		{"nil", nil, StreamFailureFatal},
		{"canceled", context.Canceled, StreamFailureCanceled},
		{"deadline", context.DeadlineExceeded, StreamFailureTimeout},
		{"classified cancel", &Error{Kind: ErrCancelled}, StreamFailureCanceled},
		{"classified timeout", &Error{Kind: ErrTimeout}, StreamFailureTimeout},
		{"http 429", &Error{Kind: ErrHTTP, Status: 429}, StreamFailureTransient},
		{"http 500", &Error{Kind: ErrHTTP, Status: 500}, StreamFailureTransient},
		{"http 400", &Error{Kind: ErrHTTP, Status: 400}, StreamFailureFatal},
		{"stream", &Error{Kind: ErrStream}, StreamFailureTransient},
		{"eof", io.EOF, StreamFailureTransient},
		{"plain", errors.New("x"), StreamFailureFatal},
	}
	for _, tc := range classCases {
		if got := ClassifyStreamError(tc.err); got != tc.want {
			t.Errorf("ClassifyStreamError(%s) = %s, want %s", tc.name, got, tc.want)
		}
	}
}

func checkStreamRetryPolicy(t *testing.T) {
	t.Helper()
	retry := StreamRetryPolicy{MaxAttempts: 3}
	if retry.ShouldRetry(0, nil) || retry.ShouldRetry(0, errors.New("fatal")) {
		t.Fatalf("ShouldRetry accepted nil or fatal error")
	}
	if !retry.ShouldRetry(0, io.EOF) || !retry.ShouldRetry(1, io.EOF) {
		t.Fatalf("ShouldRetry rejected retryable attempts")
	}
	if retry.ShouldRetry(2, io.EOF) {
		t.Fatalf("ShouldRetry allowed attempt beyond max")
	}
	defaultPolicy := StreamRetryPolicy{}
	if !defaultPolicy.ShouldRetry(0, io.EOF) || defaultPolicy.ShouldRetry(1, io.EOF) {
		t.Fatalf("zero MaxAttempts did not default to two attempts")
	}
}

func checkStreamBackoff(t *testing.T) {
	t.Helper()
	backoffs := []struct {
		attempt int
		want    time.Duration
	}{
		{-1, time.Second},
		{0, time.Second},
		{1, 2 * time.Second},
		{4, 15 * time.Second},
		{99, 15 * time.Second},
	}
	for _, tc := range backoffs {
		if got := StreamBackoffDelay(tc.attempt); got != tc.want {
			t.Errorf("StreamBackoffDelay(%d) = %v, want %v", tc.attempt, got, tc.want)
		}
	}
}

func checkFinishReasons(t *testing.T) {
	t.Helper()
	finishes := []struct {
		raw       string
		reason    string
		kind      FinishKind
		truncated bool
	}{
		{"length", "length", FinishKindLength, true},
		{"MAX_TOKENS", "length", FinishKindLength, true},
		{"max_completion_tokens", "length", FinishKindLength, true},
		{"end_turn", "stop", FinishKindStop, false},
		{"stop", "stop", FinishKindStop, false},
		{"response.completed", "stop", FinishKindStop, false},
		{"error", "error", FinishKindError, false},
		{" weird ", "weird", FinishKindOther, false},
		{"", "", FinishKindOther, false},
	}
	for _, tc := range finishes {
		got := normalizeFinishReason(tc.raw)
		if got.String() != tc.reason || got.Kind() != tc.kind || got.Truncated() != tc.truncated {
			t.Errorf("normalizeFinishReason(%q) = %q/%d/%v, want %q/%d/%v", tc.raw, got.String(), got.Kind(), got.Truncated(), tc.reason, tc.kind, tc.truncated)
		}
	}
	if err := truncationError(Request{FailOnLength: true}, normalizeFinishReason("length")); err == nil {
		t.Fatalf("truncationError returned nil for fail-on-length")
	} else if apiErr, ok := errors.AsType[*Error](err); !ok || apiErr.Kind != ErrTruncated {
		t.Fatalf("truncationError = %v, want ErrTruncated", err)
	}
	if err := truncationError(Request{FailOnLength: true}, normalizeFinishReason("stop")); err != nil {
		t.Fatalf("truncationError(stop) = %v, want nil", err)
	}
	if err := truncationError(Request{}, normalizeFinishReason("length")); err != nil {
		t.Fatalf("truncationError(disabled) = %v, want nil", err)
	}
}

func TestBaselineThinkSplitter(t *testing.T) {
	cases := []struct {
		name              string
		text              string
		startsInsideThink bool
		prose             string
		reasoning         string
	}{
		{"empty", "", false, "", ""},
		{"plain prose", "hello", false, "hello", ""},
		{"complete think block", "a<think>b</think>c", false, "ac", "b"},
		{"unclosed think at end", "a<think>b", false, "a", "b"},
		{"starts inside think", "a</think>b", true, "b", "a"},
		{"starts inside strips duplicate open tag", "<think>a</think>b", true, "b", "a"},
		{"newline after close tag trimmed", "a<think>b</think>\nc", false, "ac", "b"},
		{"multiple blocks", "<think>a</think>b<think>c</think>d", false, "bd", "ac"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			prose, reasoning := StripThinkTags(tc.text, tc.startsInsideThink)
			if prose != tc.prose || reasoning != tc.reasoning {
				t.Fatalf("StripThinkTags = (%q, %q), want (%q, %q)", prose, reasoning, tc.prose, tc.reasoning)
			}
		})
	}

	splitter := NewThinkSplitter(false)
	if events := splitter.Push(""); events != nil {
		t.Fatalf("Push(empty) = %v, want nil", events)
	}
	if events := splitter.Finish(); events != nil {
		t.Fatalf("Finish(empty) = %v, want nil", events)
	}

	splitter = NewThinkSplitter(false)
	var events []Event
	events = append(events, splitter.Push("pro<thi")...)
	events = append(events, splitter.Push("nk>reason</thi")...)
	events = append(events, splitter.Push("nk>tail")...)
	events = append(events, splitter.Finish()...)
	var prose, reasoning strings.Builder
	for _, ev := range events {
		switch ev.Type {
		case EventDelta:
			prose.WriteString(ev.Text)
		case EventReasoning:
			reasoning.WriteString(ev.Text)
		default:
		}
	}
	if prose.String() != "protail" || reasoning.String() != "reason" {
		t.Fatalf("streamed split = (%q, %q), want (protail, reason)", prose.String(), reasoning.String())
	}

	startsInside := []struct {
		name string
		msgs []models.LLMMessage
		want bool
	}{
		{"nil", nil, false},
		{"empty", []models.LLMMessage{}, false},
		{"user only", []models.LLMMessage{{Role: "user", Content: "<think>"}}, false},
		{"open assistant prefill", []models.LLMMessage{{Role: "assistant", Content: "x<think>"}}, true},
		{"closed assistant", []models.LLMMessage{{Role: "assistant", Content: "<think>x</think>"}}, false},
	}
	for _, tc := range startsInside {
		if got := StartsInsideThink(tc.msgs); got != tc.want {
			t.Errorf("StartsInsideThink(%s) = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func sseEventData(events []SSEEvent) []string {
	out := make([]string, len(events))
	for i, ev := range events {
		out[i] = ev.Data
	}
	return out
}

func drainSSE(ctx context.Context, decoder *SSEDecoder) ([]SSEEvent, error) {
	var events []SSEEvent
	for {
		ev, err := decoder.Next(ctx)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return events, nil
			}
			return events, err
		}
		events = append(events, ev)
	}
}

func TestBaselineSSEDecoder(t *testing.T) {
	checkSSECases(t)
	t.Run("non-positive limits fall back to defaults", checkSSEDefaultLimits)
	t.Run("canceled context", checkSSECanceledContext)
	t.Run("expired deadline", checkSSEExpiredDeadline)
	t.Run("decode stops when yield returns false", checkSSEDecodeStops)
	t.Run("decode returns nil on clean eof", checkSSEDecodeCleanEOF)
}

type baselineSSECase struct {
	name      string
	input     string
	eventMax  int
	totalMax  int
	wantData  []string
	wantKind  ErrorKind
	wantCause error
}

func checkSSECases(t *testing.T) {
	t.Helper()
	cases := []baselineSSECase{
		{name: "empty stream", input: "", wantData: nil},
		{name: "blank lines only", input: "\n\n\n", wantData: nil},
		{name: "single event", input: "data: hello\n\n", wantData: []string{"hello"}},
		{name: "no space after colon", input: "data:no-space\n\n", wantData: []string{"no-space"}},
		{name: "single leading space stripped", input: "data:  two\n\n", wantData: []string{" two"}},
		{name: "multiline data joins with newline", input: "data: a\r\ndata: b\r\n\r\n", wantData: []string{"a\nb"}},
		{name: "other fields ignored", input: ": keepalive\nid: 1\nevent: message\ndata: ok\n\n", wantData: []string{"ok"}},
		{name: "eof flushes final event", input: "data: tail", wantData: []string{"tail"}},
		{name: "done ends decoding", input: "data: hello\n\ndata: [DONE]\n\ndata: after\n\n", wantData: []string{"hello", "[DONE]"}},
		{name: "two events", input: "data: a\n\ndata: b\n\n", wantData: []string{"a", "b"}},
		{
			name:      "invalid utf8",
			input:     "data: \xff\n\n",
			wantKind:  ErrDecoding,
			wantCause: errInvalidSSEUTF8,
		},
		{
			name:      "truncated crlf",
			input:     "data: x\r",
			wantKind:  ErrDecoding,
			wantCause: errTruncatedSSELine,
		},
		{
			name:     "event byte limit",
			input:    "data: abcd\n\n",
			eventMax: 3,
			wantKind: ErrStream,
		},
		{
			name:     "total stream byte limit",
			input:    "data: a\n\n",
			totalMax: 5,
			wantKind: ErrStream,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			checkSSECase(t, tc)
		})
	}
}

func checkSSECase(t *testing.T, tc baselineSSECase) {
	t.Helper()
	var decoder *SSEDecoder
	if tc.eventMax != 0 || tc.totalMax != 0 {
		decoder = NewSSEDecoderWithLimits(strings.NewReader(tc.input), tc.eventMax, tc.totalMax)
	} else {
		decoder = NewSSEDecoder(strings.NewReader(tc.input))
	}
	events, err := drainSSE(t.Context(), decoder)
	if tc.wantKind != "" {
		checkSSEError(t, err, tc)
		return
	}
	if err != nil {
		t.Fatalf("Next error = %v", err)
	}
	got := sseEventData(events)
	if fmt.Sprint(got) != fmt.Sprint(tc.wantData) {
		t.Fatalf("events = %#v, want %#v", got, tc.wantData)
	}
}

func checkSSEError(t *testing.T, err error, tc baselineSSECase) {
	t.Helper()
	apiErr, ok := errors.AsType[*Error](err)
	if !ok || apiErr.Kind != tc.wantKind {
		t.Fatalf("error = %v, want kind %s", err, tc.wantKind)
	}
	if tc.wantCause != nil && !errors.Is(err, tc.wantCause) {
		t.Fatalf("error = %v, want cause %v", err, tc.wantCause)
	}
}

func checkSSEDefaultLimits(t *testing.T) {
	decoder := NewSSEDecoderWithLimits(strings.NewReader("data: ok\n\n"), 0, -1)
	events, err := drainSSE(t.Context(), decoder)
	if err != nil || fmt.Sprint(sseEventData(events)) != "[ok]" {
		t.Fatalf("events = %#v, err = %v", sseEventData(events), err)
	}
}

func checkSSECanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := NewSSEDecoder(strings.NewReader("data: ok\n\n")).Next(ctx)
	apiErr, ok := errors.AsType[*Error](err)
	if !ok || apiErr.Kind != ErrCancelled || !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want ErrCancelled wrapping context.Canceled", err)
	}
}

func checkSSEExpiredDeadline(t *testing.T) {
	ctx, cancel := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer cancel()
	_, err := NewSSEDecoder(strings.NewReader("data: ok\n\n")).Next(ctx)
	apiErr, ok := errors.AsType[*Error](err)
	if !ok || apiErr.Kind != ErrTimeout || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want ErrTimeout wrapping DeadlineExceeded", err)
	}
}

func checkSSEDecodeStops(t *testing.T) {
	decoder := NewSSEDecoder(strings.NewReader("data: a\n\ndata: b\n\ndata: [DONE]\n\n"))
	var seen []string
	err := decoder.Decode(t.Context(), func(ev SSEEvent) bool {
		seen = append(seen, ev.Data)
		return false
	})
	if err != nil {
		t.Fatalf("Decode error = %v", err)
	}
	if fmt.Sprint(seen) != "[a]" {
		t.Fatalf("seen = %v, want [a]", seen)
	}
}

func checkSSEDecodeCleanEOF(t *testing.T) {
	decoder := NewSSEDecoder(strings.NewReader("data: tail"))
	var seen []string
	err := decoder.Decode(t.Context(), func(ev SSEEvent) bool {
		seen = append(seen, ev.Data)
		return true
	})
	if err != nil || fmt.Sprint(seen) != "[tail]" {
		t.Fatalf("seen = %v, err = %v", seen, err)
	}
}
