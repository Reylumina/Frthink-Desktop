package llm

import (
	"testing"

	"frthink/internal/core/models"
)

func TestRequestPayloadGolden(t *testing.T) {
	high := models.ThinkingHigh
	parallelFalse := false
	tools := []models.LLMToolDefinition{
		{Name: "lookup", Description: "find", ParametersJSON: `{"type":"object","properties":{"q":{"type":"string"}}}`},
		{Name: "bad", Description: "broken", ParametersJSON: `{bad`},
	}
	fixture := struct {
		gemini       *Gemini
		anthropic    *Anthropic
		geminiReq    Request
		anthropicReq Request
		responsesReq Request
	}{
		gemini: &Gemini{
			baseURL: "https://gemini.example/v1beta",
			provider: models.ProviderSetting{
				ID: "prov-1", Kind: models.ProviderGemini, Model: "gemini-2.5-pro", ThinkingLevel: &high,
			},
		},
		anthropic: &Anthropic{
			baseURL: "https://ant.example",
			provider: models.ProviderSetting{
				ID: "prov-2", Kind: models.ProviderAnthropic, Model: "claude-x", ThinkingLevel: &high,
			},
		},
		geminiReq: Request{
			Model: "gemini-2.5-pro", Stream: true, Temperature: -1, MaxTokens: 0,
			ToolChoiceName: "lookup", Tools: tools,
			Messages: []models.LLMMessage{
				{Role: "system", Content: "sys1"},
				{Role: "system", Content: "   "},
				{Role: "user", Content: "hello"},
				{Role: "assistant", Content: "calling", ToolCalls: []models.LLMToolCall{
					{ID: "call_1", FunctionName: "lookup", Arguments: `{"q":"x"}`},
					{ID: "call_2", FunctionName: "bad", Arguments: `{bad`},
					{ID: "call_3", FunctionName: "blank", Arguments: "  "},
				}},
				{Role: "tool", ToolCallID: "call_1", Content: "result1"},
				{Role: "tool", ToolCallID: "missing", Content: "r2"},
				{Role: "assistant", Content: "  "},
				{Role: "user", Content: "   "},
				{Role: "user", Content: "again"},
			},
		},
		anthropicReq: Request{
			Model: "claude-x", Stream: false, MaxTokens: 500, ToolChoiceName: "lookup", ParallelToolCalls: &parallelFalse,
			Tools: tools,
			Messages: []models.LLMMessage{
				{Role: "system", Content: "sys1"},
				{Role: "user", Content: "hello"},
				{Role: "assistant", Content: "calling", ToolCalls: []models.LLMToolCall{
					{ID: "call_1", FunctionName: "lookup", Arguments: `{"q":"x"}`},
					{ID: "call_2", FunctionName: "bad", Arguments: `{bad`},
				}},
				{Role: "tool", ToolCallID: "call_1", Content: "result1"},
				{Role: "assistant", Content: "done"},
			},
		},
		responsesReq: Request{
			Model: "gpt-5", Stream: true, Temperature: 0.7, MaxTokens: 0,
			ToolChoiceName: "lookup", ParallelToolCalls: &parallelFalse, Tools: tools,
			Messages: []models.LLMMessage{
				{Role: "system", Content: "sys1"},
				{Role: "system", Content: "  "},
				{Role: "system", Content: "sys2"},
				{Role: "user", Content: "hello"},
				{Role: "tool", ToolCallID: "call_1", Content: "result1"},
				{Role: "assistant", Content: "calling", ToolCalls: []models.LLMToolCall{
					{ID: "call_1", FunctionName: "lookup", Arguments: "null"},
					{ID: "call_2", FunctionName: "bad", Arguments: `{"a":1}`},
				}},
				{Role: "assistant", Content: "plain assistant"},
				{Role: "weird", Content: "other role"},
			},
		},
	}
	cases := []struct {
		name  string
		build func() ([]byte, error)
		want  string
	}{
		{"gemini full", func() ([]byte, error) { return fixture.gemini.requestBody(fixture.geminiReq, "") }, `{"contents":[{"role":"user","parts":[{"text":"hello"}]},{"role":"model","parts":[{"text":"calling"},{"functionCall":{"args":{"q":"x"},"name":"lookup"}},{"functionCall":{"args":{},"name":"bad"}},{"functionCall":{"args":{},"name":"blank"}}]},{"role":"user","parts":[{"functionResponse":{"name":"lookup","response":{"result":"result1"}}},{"functionResponse":{"name":"tool","response":{"result":"r2"}}},{"text":"again"}]}],"generationConfig":{"maxOutputTokens":1,"temperature":0},"systemInstruction":{"parts":[{"text":"sys1"}]},"toolConfig":{"functionCallingConfig":{"allowedFunctionNames":["lookup"],"mode":"ANY"}},"tools":[{"functionDeclarations":[{"description":"find","name":"lookup","parameters":{"properties":{"q":{"type":"string"}},"type":"object"}}]}]}`},
		{"gemini cached", func() ([]byte, error) { return fixture.gemini.requestBody(fixture.geminiReq, "cachedContents/abc") }, `{"cachedContent":"cachedContents/abc","contents":[{"role":"user","parts":[{"text":"hello"}]},{"role":"model","parts":[{"text":"calling"},{"functionCall":{"args":{"q":"x"},"name":"lookup"}},{"functionCall":{"args":{},"name":"bad"}},{"functionCall":{"args":{},"name":"blank"}}]},{"role":"user","parts":[{"functionResponse":{"name":"lookup","response":{"result":"result1"}}},{"functionResponse":{"name":"tool","response":{"result":"r2"}}},{"text":"again"}]}],"generationConfig":{"maxOutputTokens":1,"temperature":0}}`},
		{"anthropic short system", func() ([]byte, error) { return fixture.anthropic.requestBody(fixture.anthropicReq) }, `{"max_tokens":500,"messages":[{"role":"user","content":[{"text":"hello","type":"text"}]},{"role":"assistant","content":[{"text":"calling","type":"text"},{"id":"call_1","input":{"q":"x"},"name":"lookup","type":"tool_use"},{"id":"call_2","input":{},"name":"bad","type":"tool_use"}]},{"role":"user","content":[{"content":"result1","tool_use_id":"call_1","type":"tool_result"}]},{"role":"assistant","content":[{"text":"done","type":"text"}]}],"model":"claude-x","stream":false,"system":"sys1","tool_choice":{"disable_parallel_tool_use":true,"name":"lookup","type":"tool"},"tools":[{"description":"find","input_schema":{"properties":{"q":{"type":"string"}},"type":"object"},"name":"lookup"}]}`},
		{"anthropic thinking prefill", func() ([]byte, error) {
			return fixture.anthropic.requestBody(Request{
				Model: "claude-x", MaxTokens: 4096,
				Messages: []models.LLMMessage{{Role: "assistant", Content: "prefill"}},
			})
		}, `{"max_tokens":4096,"messages":[{"role":"user","content":[{"text":" ","type":"text"}]},{"role":"assistant","content":[{"text":"prefill","type":"text"}]}],"model":"claude-x","output_config":{"effort":"high"},"stream":false,"thinking":{"display":"summarized","type":"adaptive"}}`},
		{"responses thinking tools", func() ([]byte, error) {
			return fixture.responsesReq.ResponsesJSONBody(models.ThinkingHigh, models.ReasoningNone)
		}, `{"input":[{"content":[{"text":"hello","type":"input_text"}],"role":"user","type":"message"},{"call_id":"call_1","output":"result1","type":"function_call_output"},{"content":[{"text":"calling","type":"output_text"}],"role":"assistant","type":"message"},{"arguments":"{}","call_id":"call_1","name":"lookup","type":"function_call"},{"arguments":"{\"a\":1}","call_id":"call_2","name":"bad","type":"function_call"},{"content":[{"text":"plain assistant","type":"output_text"}],"role":"assistant","type":"message"},{"content":[{"text":"other role","type":"input_text"}],"role":"user","type":"message"}],"instructions":"sys1\n\nsys2","max_output_tokens":1,"model":"gpt-5","parallel_tool_calls":false,"reasoning":{"effort":"high","summary":"auto"},"store":false,"stream":true,"tool_choice":{"name":"lookup","type":"function"},"tools":[{"description":"find","name":"lookup","parameters":{"properties":{"q":{"type":"string"}},"type":"object"},"type":"function"}]}`},
		{"responses off effort none", func() ([]byte, error) {
			return fixture.responsesReq.ResponsesJSONBody(models.ThinkingOff, models.ReasoningEffortNone)
		}, `{"input":[{"content":[{"text":"hello","type":"input_text"}],"role":"user","type":"message"},{"call_id":"call_1","output":"result1","type":"function_call_output"},{"content":[{"text":"calling","type":"output_text"}],"role":"assistant","type":"message"},{"arguments":"{}","call_id":"call_1","name":"lookup","type":"function_call"},{"arguments":"{\"a\":1}","call_id":"call_2","name":"bad","type":"function_call"},{"content":[{"text":"plain assistant","type":"output_text"}],"role":"assistant","type":"message"},{"content":[{"text":"other role","type":"input_text"}],"role":"user","type":"message"}],"instructions":"sys1\n\nsys2","max_output_tokens":1,"model":"gpt-5","parallel_tool_calls":false,"reasoning":{"effort":"none"},"store":false,"stream":true,"temperature":0.7,"tool_choice":{"name":"lookup","type":"function"},"tools":[{"description":"find","name":"lookup","parameters":{"properties":{"q":{"type":"string"}},"type":"object"},"type":"function"}]}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.build()
			if err != nil {
				t.Fatalf("build body: %v", err)
			}
			if string(got) != tc.want {
				t.Fatalf("body = %s\nwant %s", got, tc.want)
			}
		})
	}
}
