package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"frthink/internal/core/models"
)

func TestOpenAIResponsesRequestBodyAndStream(t *testing.T) {
	var captured map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/responses" {
			t.Errorf("path = %q, want /responses", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer sk-resp" {
			t.Errorf("auth = %q", got)
		}
		if got := r.Header.Get("Idempotency-Key"); got != "attempt-1" {
			t.Errorf("idempotency = %q", got)
		}
		if err := json.NewDecoder(r.Body).Decode(&captured); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte(strings.Join([]string{
			`data: {"type":"response.reasoning_summary_text.delta","delta":"先构思"}`,
			``,
			`data: {"type":"response.output_text.delta","delta":"正文第一句。"}`,
			``,
			`data: {"type":"response.output_item.added","item":{"id":"fc_1","type":"function_call","call_id":"call_1","name":"grep_manuscript"}}`,
			``,
			`data: {"type":"response.function_call_arguments.delta","item_id":"fc_1","delta":"{\"q\":\"月\"}"}`,
			``,
			`data: {"type":"response.completed","response":{"status":"completed","usage":{"input_tokens":120,"output_tokens":30,"total_tokens":150,"input_tokens_details":{"cached_tokens":80}}}}`,
			``,
			`data: [DONE]`,
			``,
		}, "\n")))
	}))
	t.Cleanup(server.Close)

	var totalUsage int
	wire := models.WireResponses
	level := models.ThinkingHigh
	provider := models.ProviderSetting{
		Kind:          models.ProviderOpenAICompatible,
		Model:         "gpt-5",
		ThinkingLevel: &level,
		WireProtocol:  &wire,
	}
	client := NewClient(server.URL, "sk-resp", provider, func(tokens int) {
		totalUsage += tokens
	})
	if _, ok := client.(*OpenAIResponses); !ok {
		t.Fatalf("expected *OpenAIResponses, got %T", client)
	}

	req := NewRequest("gpt-5", []models.LLMMessage{
		{Role: "system", Content: "系统规则"},
		{Role: "user", Content: "写一段"},
	})
	req.AttemptID = "attempt-1"

	var reasoning, prose strings.Builder
	var calls []models.LLMToolCall
	var detail UsageDetail
	for ev := range client.Stream(context.Background(), req) {
		switch ev.Type {
		case EventReasoning:
			reasoning.WriteString(ev.Text)
		case EventDelta:
			prose.WriteString(ev.Text)
		case EventToolCalls:
			calls = ev.Calls
		case EventFinished:
			detail = ev.Detail
		case EventError:
			t.Fatalf("unexpected error: %v", ev.Err)
		}
	}

	if captured["store"] != false {
		t.Errorf("store = %v, want false", captured["store"])
	}
	if captured["instructions"] != "系统规则" {
		t.Errorf("instructions = %v", captured["instructions"])
	}
	if _, hasTemp := captured["temperature"]; hasTemp {
		t.Errorf("temperature should be omitted when reasoning is active")
	}
	if reasoning.String() != "先构思" || prose.String() != "正文第一句。" {
		t.Fatalf("reasoning=%q prose=%q", reasoning.String(), prose.String())
	}
	if len(calls) != 1 || calls[0].ID != "call_1" || calls[0].FunctionName != "grep_manuscript" {
		t.Fatalf("calls = %+v", calls)
	}
	if totalUsage != 150 || !detail.Reported || detail.CacheReadTokens != 80 {
		t.Fatalf("usage=%d detail=%+v", totalUsage, detail)
	}
}

func TestOpenAIResponsesCompleteTurnAndDispatch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/responses":
			_, _ = w.Write([]byte(`{
				"output":[
					{"type":"message","content":[{"type":"output_text","text":"完成段落"}]},
					{"type":"function_call","call_id":"call_2","name":"read_entity_page","arguments":"{\"name\":\"林风\"}"}
				],
				"usage":{"input_tokens":50,"output_tokens":10,"total_tokens":60}
			}`))
		case "/v1/models":
			_, _ = w.Write([]byte(`{"data":[{"id":"gpt-5"}]}`))
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
		}
	}))
	t.Cleanup(server.Close)

	wire := models.WireResponses
	provider := models.ProviderSetting{
		Kind:         models.ProviderOpenAICompatible,
		Model:        "gpt-5",
		WireProtocol: &wire,
	}
	client := NewClient(server.URL+"/v1", "sk-resp", provider, nil)
	turnClient, ok := client.(TurnClient)
	if !ok {
		t.Fatalf("OpenAIResponses must implement TurnClient")
	}
	turn, err := turnClient.CompleteTurn(context.Background(), NewRequest("gpt-5", []models.LLMMessage{{Role: "user", Content: "hi"}}))
	if err != nil {
		t.Fatal(err)
	}
	if turn.Text != "完成段落" || len(turn.Calls) != 1 || turn.Calls[0].FunctionName != "read_entity_page" {
		t.Fatalf("turn = %+v", turn)
	}
	list, err := client.ListModels(context.Background())
	if err != nil || len(list) != 1 || list[0] != "gpt-5" {
		t.Fatalf("list = %v, err = %v", list, err)
	}
	if err := client.TestConnection(context.Background()); err != nil {
		t.Fatalf("TestConnection: %v", err)
	}

	anthWire := models.WireAnthropicMessages
	anthProvider := models.ProviderSetting{Kind: models.ProviderOpenAICompatible, WireProtocol: &anthWire}
	if _, ok := NewClient(server.URL, "k", anthProvider, nil).(*Anthropic); !ok {
		t.Fatalf("expected *Anthropic for WireAnthropicMessages")
	}
}

func TestResponsesFallback(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode: %v", err)
		}
		attempts++
		if _, hasReasoning := body["reasoning"]; hasReasoning {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"message":"Unsupported parameter: 'reasoning.effort' is not supported with this model"}}`))
			return
		}
		if _, hasTemp := body["temperature"]; hasTemp {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"message":"Unsupported parameter: 'temperature' is not supported with this model"}}`))
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"type\":\"response.completed\",\"response\":{\"status\":\"completed\",\"output_text\":\"ok\"}}\n\ndata: [DONE]\n\n"))
	}))
	t.Cleanup(server.Close)

	wire := models.WireResponses
	preset := models.PresetGrok
	provider := models.ProviderSetting{
		Kind:         models.ProviderOpenAICompatible,
		Preset:       &preset,
		Model:        "grok-4",
		WireProtocol: &wire,
	}
	client := NewClient(server.URL, "sk-grok", provider, nil)
	req := NewRequest("grok-4", []models.LLMMessage{{Role: "user", Content: "hi"}})
	var out strings.Builder
	for ev := range client.Stream(context.Background(), req) {
		switch ev.Type {
		case EventDelta:
			out.WriteString(ev.Text)
		case EventError:
			t.Fatalf("unexpected error: %v", ev.Err)
		}
	}
	if attempts != 3 || out.String() != "ok" {
		t.Fatalf("attempts=%d out=%q", attempts, out.String())
	}
}

func TestResponsesJSONBodyMapsAllThinkingLevels(t *testing.T) {
	req := NewRequest("gpt-5", []models.LLMMessage{models.UserMessage("hi")})
	for _, level := range []models.ThinkingLevel{
		models.ThinkingMinimal, models.ThinkingLow, models.ThinkingMedium,
		models.ThinkingHigh, models.ThinkingXHigh, models.ThinkingMax,
	} {
		raw, err := req.ResponsesJSONBody(level, models.ReasoningEffortNone)
		if err != nil {
			t.Fatal(err)
		}
		var body map[string]any
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Fatal(err)
		}
		reasoning, _ := body["reasoning"].(map[string]any)
		if reasoning["effort"] != string(level) {
			t.Fatalf("level %q -> effort %v", level, reasoning["effort"])
		}
	}
}

func TestResponsesCompleteDiagnosticsAndEmptyToolCalls(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"output":[{"type":"message","content":[{"type":"output_text","text":"<think>先想一想</think>"}]}]}`))
	}))
	t.Cleanup(server.Close)

	wire := models.WireResponses
	provider := models.ProviderSetting{Kind: models.ProviderOpenAICompatible, WireProtocol: &wire, Model: "gpt-5"}
	client := NewClient(server.URL, "k", provider, nil).(*OpenAIResponses)
	req := NewRequest("gpt-5", []models.LLMMessage{models.UserMessage("hi")})

	if _, err := client.Complete(context.Background(), req); err == nil || !strings.Contains(err.Error(), "仅返回思考内容") {
		t.Fatalf("Complete err = %v, want thinking-only diagnostic", err)
	}
	if _, err := client.CompleteToolCall(context.Background(), req); err == nil {
		t.Fatal("CompleteToolCall expected ErrEmptyResponse when zero tool calls returned")
	} else if apiErr, ok := err.(*Error); !ok || apiErr.Kind != ErrEmptyResponse {
		t.Fatalf("CompleteToolCall err = %v, want ErrEmptyResponse", err)
	}
}
