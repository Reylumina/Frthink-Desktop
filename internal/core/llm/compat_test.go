package llm

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"frthink/internal/core/models"
)

// A 4xx that names a field the server does not accept is the difference between a
// retry that works and a reply the author loses, so the classification has to read
// both the status and the wording of the body.
func TestRejectedFieldNeedsA4xxAndANamedField(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		want   bool
	}{
		{"openai names the tool field", 400, `{"error":{"message":"Unrecognized request argument supplied: tools"}}`, true},
		{"server says functions are not supported", 422, `functions is not supported for this model`, true},
		{"chinese wording", 400, `不支持的参数：tool_choice`, true},
		{"a different field is rejected", 400, `{"error":"invalid value for temperature"}`, false},
		{"a 500 that mentions tools is a failure, not a rejection", 500, `tool execution failed`, false},
		{"a 4xx with no wording is not a rejection", 400, `bad request`, false},
		{"success", 200, `tools are fine`, false},
		{"thinking mode tool_choice conflict is not unsupported tools", 400, `Thinking mode does not support tool_choice`, false},
		{"thinking tool-choice conflict is not unsupported tools", 400, `Invalid request: thinking cannot be used with tool-choice`, false},
		{"thinking tool choice conflict is not unsupported tools", 400, `Unsupported combination: thinking mode with tool choice`, false},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got := isUnsupportedTools(testCase.status, testCase.body)
			if got != testCase.want {
				t.Fatalf("isUnsupportedTools(%d, %q) = %v, want %v", testCase.status, testCase.body, got, testCase.want)
			}
		})
	}
	if !isUnsupportedPrefill(400, `assistant prefill is not supported`) {
		t.Fatalf("a rejected prefill went unnoticed")
	}
	if !isUnsupportedStreamOptions(400, `unknown field stream_options`) {
		t.Fatalf("a rejected stream_options went unnoticed")
	}
	if isUnsupportedPrefill(400, `unknown field temperature`) {
		t.Fatalf("a different rejection was read as a prefill")
	}
}

// Some servers refuse an assistant message as the last one, so the retry has to drop
// exactly that message and nothing else.
func TestStripTrailingPrefillRemovesOnlyAPrefill(t *testing.T) {
	prefill := models.AssistantMessage("某人推门")
	prefill.IsPrefix = true
	messages := []models.LLMMessage{models.UserMessage("接着写"), prefill}

	stripped, ok := stripTrailingPrefill(messages)
	if !ok || len(stripped) != 1 || stripped[0].Role != "user" {
		t.Fatalf("stripped = %+v, ok = %v", stripped, ok)
	}
	if len(messages) != 2 {
		t.Fatalf("the input slice was modified")
	}

	// A normal assistant message and an empty list both stay as they are.
	normal := []models.LLMMessage{models.UserMessage("接着写"), models.AssistantMessage("回答")}
	if _, ok := stripTrailingPrefill(normal); ok {
		t.Fatalf("a complete assistant message was stripped")
	}
	if _, ok := stripTrailingPrefill(nil); ok {
		t.Fatalf("an empty list reported a strip")
	}
}

// A canceled request must stay a cancellation; only a real transport failure is
// reported as an interrupted exchange, because the two produce different UI.
func TestNormalizeErrorKeepsCancellationAndWrapsTransportFailures(t *testing.T) {
	if got := normalizeError(context.Canceled); got == nil || got.Kind != ErrCancelled {
		t.Fatalf("cancel = %+v", got)
	}
	if got := normalizeError(context.DeadlineExceeded); got == nil || got.Kind != ErrTimeout {
		t.Fatalf("deadline = %+v", got)
	}
	apiErr := &Error{Kind: ErrTruncated, Detail: "cut"}
	if got := normalizeError(apiErr); got != apiErr {
		t.Fatalf("an api error was replaced: %+v", got)
	}
	transport := normalizeError(errors.New("dial tcp: i/o timeout"))
	if transport == nil || transport.Kind != ErrStream || !strings.Contains(transport.Detail, "i/o timeout") {
		t.Fatalf("transport = %+v", transport)
	}
	if got := normalizeError(nil); got != nil {
		t.Fatalf("nil produced %+v", got)
	}
}

// A stream has no total client timeout: a long chapter may run for far longer
// than the old 15 minute ceiling, and the author stops it through the request
// context instead.
func TestStreamingClientHasNoTotalTimeout(t *testing.T) {
	client := newHTTPClient()
	if client.Timeout != 0 {
		t.Fatalf("client timeout = %v, want no total timeout", client.Timeout)
	}
	if sharedTransport.ResponseHeaderTimeout <= 0 {
		t.Fatal("the transport has no response header timeout")
	}
	if IsCancelled(&Error{Kind: ErrTimeout}) {
		t.Fatal("a timeout is reported as a user cancellation")
	}
}

// Gemini's Schema message has no additionalProperties field, and protobuf JSON
// rejects unknown fields instead of ignoring them.
func TestGeminiToolSchemaDropsUnsupportedKeywords(t *testing.T) {
	tools := geminiTools([]models.LLMToolDefinition{{
		Name:           "create_character_card",
		ParametersJSON: `{"type":"object","additionalProperties":false,"properties":{"name":{"type":"string","additionalProperties":false}},"required":["name"]}`,
	}})
	if len(tools) != 1 {
		t.Fatalf("tools = %+v", tools)
	}
	data, err := json.Marshal(tools[0])
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "additionalProperties") {
		t.Fatalf("unsupported keyword survived: %s", data)
	}
	if !strings.Contains(string(data), `"name"`) || !strings.Contains(string(data), `"required"`) {
		t.Fatalf("the schema lost its shape: %s", data)
	}
}

// A server body is attached to the error message, so it is cut to a readable length
// without splitting a character.
func TestClipKeepsTheMessageReadable(t *testing.T) {
	if got := clip(" 短 "); got != "短" {
		t.Fatalf("clip = %q", got)
	}
	long := strings.Repeat("雨", 500)
	clipped := clip(long)
	if runes := []rune(clipped); len(runes) != 401 || runes[400] != '…' {
		t.Fatalf("clipped length = %d", len([]rune(clipped)))
	}
	if !strings.HasPrefix(clipped, "雨雨") {
		t.Fatalf("clipped text is not the head of the body")
	}
}

func TestCompatReasoningAndPrefillNarrowing(t *testing.T) {
	if !isUnsupportedReasoning(400, `unknown field thinking`) {
		t.Fatal("expected thinking to be detected as unsupported reasoning")
	}
	if !isUnsupportedReasoning(400, `unsupported parameter: enable_thinking`) {
		t.Fatal("expected enable_thinking to be detected as unsupported reasoning")
	}
	if isUnsupportedPrefill(400, `{"error":"invalid assistant message content"}`) {
		t.Fatal("unrelated invalid assistant message should not be treated as unsupported prefill")
	}
	if !isUnsupportedPrefill(400, `assistant cannot be the last message, not supported`) {
		t.Fatal("expected trailing assistant rejection to be treated as unsupported prefill")
	}
}

func TestOpenAIStreamFixes(t *testing.T) {
	events := make(chan Event, 16)
	reader := newStreamReader(Request{}, events, nil)
	if !reader.consume(`{"choices":[],"reasoning_content":"思考中","content":"正文"}`) {
		t.Fatal("consume returned false")
	}
	if !reader.consume(`{"choices":[{"delta":{},"message":{"content":"","tool_calls":[{"id":"c1","function":{"name":"ping","arguments":""}}]}}]}`) {
		t.Fatal("consume returned false for whole message")
	}
	reader.mergeToolDelta(toolCallDelta{ID: "call_1", Function: struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	}{Name: "first"}})
	reader.mergeToolDelta(toolCallDelta{Function: struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	}{Arguments: `{"a":1}`}})
	reader.mergeToolDelta(toolCallDelta{ID: "call_2", Function: struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	}{Name: "second", Arguments: `{"b":2}`}})
	reader.finish()
	close(events)

	var gotReasoning, gotDelta string
	var gotCalls []models.LLMToolCall
	for ev := range events {
		switch ev.Type {
		case EventReasoning:
			gotReasoning += ev.Text
		case EventDelta:
			gotDelta += ev.Text
		case EventToolCalls:
			gotCalls = append(gotCalls, ev.Calls...)
		}
	}
	if gotReasoning != "思考中" || gotDelta != "正文" {
		t.Fatalf("reasoning=%q delta=%q", gotReasoning, gotDelta)
	}
	if len(gotCalls) != 3 || gotCalls[0].Arguments != "{}" || gotCalls[1].ID != "call_1" || gotCalls[1].Arguments != `{"a":1}` || gotCalls[2].ID != "call_2" {
		t.Fatalf("calls = %+v", gotCalls)
	}
}

func TestOpenAICompleteToolCallSkipsForceLiteralWhenOmitOrThinkingRejected(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"message":"unknown parameter thinking"}}`))
	}))
	t.Cleanup(server.Close)

	client := NewOpenAI(server.URL, "k", models.NewProviderSetting(models.ProviderDeepSeek), nil)
	req := NewRequest("deepseek-chat", []models.LLMMessage{models.UserMessage("hi")})
	req.OmitThinking = true
	if _, err := client.CompleteToolCall(t.Context(), req); err == nil {
		t.Fatal("expected error")
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1 (should not retry with ForceThinkingDisabledLiteral)", calls)
	}
}

func TestAnthropicCompleteTurnRetriesWithoutThinking(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if _, hasThinking := body["thinking"]; hasThinking {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"message":"thinking is not supported"}}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"content":[{"type":"text","text":"ok"}],"stop_reason":"end_turn"}`))
	}))
	t.Cleanup(server.Close)

	provider := models.NewProviderSetting(models.ProviderAnthropic)
	provider.Thinking = new(true)
	client := NewAnthropic(server.URL, "k", provider, nil)
	turn, err := client.CompleteTurn(t.Context(), NewRequest("claude", []models.LLMMessage{models.UserMessage("hi")}))
	if err != nil {
		t.Fatalf("CompleteTurn err = %v", err)
	}
	if attempts != 2 || turn.Text != "ok" {
		t.Fatalf("attempts=%d turn=%+v", attempts, turn)
	}
}

func TestGeminiCacheCancelDoesNotRecordFailureAndCapsSize(t *testing.T) {
	geminiCacheRegistry.mu.Lock()
	clear(geminiCacheRegistry.items)
	geminiCacheRegistry.itemKeys = nil
	clear(geminiCacheRegistry.expiries)
	clear(geminiCacheRegistry.failures)
	geminiCacheRegistry.mu.Unlock()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	t.Cleanup(server.Close)

	provider := models.NewProviderSetting(models.ProviderGemini)
	provider.ID = "g1"
	client := NewGemini(server.URL, "k", provider, nil)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	req := NewRequest("gemini-2.5-pro", []models.LLMMessage{
		models.SystemMessage(strings.Repeat("系统设定背景规则。", 1200)),
		models.UserMessage("hi"),
	})
	_, name := client.resolveExplicitCacheName(ctx, req)
	if name != "" {
		t.Fatalf("expected empty cache name on canceled ctx, got %q", name)
	}
	geminiCacheRegistry.mu.Lock()
	failCount := len(geminiCacheRegistry.failures)
	geminiCacheRegistry.mu.Unlock()
	if failCount != 0 {
		t.Fatalf("failures recorded on canceled ctx: %d", failCount)
	}

	for i := range geminiCacheMaxEntries + 10 {
		recordGeminiCacheFailure(strings.Repeat("k", 1) + string(rune('a'+i%26)) + string(rune('0'+i/26)))
	}
	geminiCacheRegistry.mu.Lock()
	bounded := len(geminiCacheRegistry.failures) <= geminiCacheMaxEntries
	geminiCacheRegistry.mu.Unlock()
	if !bounded {
		t.Fatal("geminiCacheRegistry.failures exceeded cap")
	}
}

func TestOpenAICompleteToolCallRetriesWithoutThinkingOnReasoningOnly(t *testing.T) {
	var attempts int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		thinking, _ := body["thinking"].(map[string]any)
		if thinking["type"] == "enabled" {
			_, _ = w.Write([]byte(`{"choices":[{"finish_reason":"length","message":{"role":"assistant","content":"","reasoning_content":"still thinking..."}}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"finish_reason":"tool_calls","message":{"role":"assistant","content":"","tool_calls":[{"id":"call_1","type":"function","function":{"name":"create_character_card","arguments":"{\"name\":\"林渊\"}"}}]}}]}`))
	}))
	t.Cleanup(server.Close)

	provider := models.NewProviderSetting(models.ProviderDeepSeek)
	provider.ThinkingLevel = new(models.ThinkingHigh)
	client := NewOpenAI(server.URL, "k", provider, nil)
	req := NewRequest("deepseek-flash", []models.LLMMessage{models.UserMessage("hi")})
	req.Tools = []models.LLMToolDefinition{{Name: "create_character_card", ParametersJSON: `{"type":"object"}`}}
	req.ToolChoiceName = "create_character_card"
	req.FailOnLength = true

	calls, err := client.CompleteToolCall(t.Context(), req)
	if err != nil {
		t.Fatalf("CompleteToolCall error = %v", err)
	}
	if attempts != 2 {
		t.Fatalf("attempts = %d, want 2", attempts)
	}
	if len(calls) != 1 || calls[0].FunctionName != "create_character_card" {
		t.Fatalf("calls = %+v", calls)
	}
}

func TestOpenAICompleteToolCallReportsReasoningOnlyAndLengthErrors(t *testing.T) {
	for _, tc := range []struct {
		name      string
		body      string
		wantKind  ErrorKind
		wantMatch string
	}{
		{
			name:      "reasoning only without tool_calls",
			body:      `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"","reasoning_content":"思考过程"}}]}`,
			wantKind:  ErrEmptyResponse,
			wantMatch: "仅返回思考内容（4 字），未返回 tool_calls。",
		},
		{
			name:      "truncated without tool_calls",
			body:      `{"choices":[{"finish_reason":"length","message":{"role":"assistant","content":"","reasoning_content":"思考过程"}}]}`,
			wantKind:  ErrTruncated,
			wantMatch: "finish_reason=length",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(tc.body))
			}))
			t.Cleanup(server.Close)

			provider := models.NewProviderSetting(models.ProviderDeepSeek)
			client := NewOpenAI(server.URL, "k", provider, nil)
			req := NewRequest("deepseek-flash", []models.LLMMessage{models.UserMessage("hi")})
			req.Thinking = new(false)

			_, err := client.CompleteToolCall(t.Context(), req)
			apiErr, ok := errors.AsType[*Error](err)
			if !ok {
				t.Fatalf("err = %v, want *Error", err)
			}
			if apiErr.Kind != tc.wantKind || !strings.Contains(apiErr.Error(), tc.wantMatch) {
				t.Fatalf("err = (%q, %q), want kind %q containing %q", apiErr.Kind, apiErr.Error(), tc.wantKind, tc.wantMatch)
			}
		})
	}
}
