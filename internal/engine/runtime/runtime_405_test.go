package runtime

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"frthink/internal/core/models"
	"frthink/internal/core/prompts"
)

func TestBuildChatDiagnosticsAndFaults(t *testing.T) {
	diagOK := BuildChatCompleteDiagnostic("m1", 256, ChatDiagnosticStats{
		ElapsedMs:       120,
		InputTokens:     50,
		OutputTokens:    30,
		VisibleChunks:   4,
		ReasoningChunks: 2,
		RetryCount:      2,
		FinishReason:    "length",
	})
	if diagOK.TaskState != "completed" || diagOK.Finish != "length" || diagOK.RetryCount != 2 {
		t.Fatalf("unexpected complete diagnostic: %#v", diagOK)
	}

	diagErr := BuildChatErrorDiagnostic("m1", errors.New("connection reset by peer"), ChatDiagnosticStats{
		VisibleChunks: 1,
		RetryCount:    3,
	})
	if diagErr.TaskState != "failed" || diagErr.RetryCount != 3 || diagErr.FailureCategory == "" || diagErr.TransportDetail == "" {
		t.Fatalf("unexpected error diagnostic: %#v", diagErr)
	}

	if got := FormatCauseChain(errors.New("boom")); got != "boom" {
		t.Fatalf("FormatCauseChain = %q, want %q", got, "boom")
	}
}

func TestRunGenerationOnRetryWithZeroBackoff(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) == 1 {
			http.Error(w, "temporary", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"recovered\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"))
	}))
	defer srv.Close()

	ai := NewProviderRuntime(nil)
	var retries int
	var gotText string
	var gotErr error
	RunGeneration(context.Background(), ai, GenerationJob{
		TaskRef: "m1",
		RetryPolicy: StreamPolicy{
			MaxAttempts: 3,
			Backoff:     func(int) time.Duration { return 0 },
		},
		Params: ChatParams{
			Provider: testProviderForServer(srv.URL),
			APIKey:   "test-key",
			Model:    "gpt-test",
			Messages: []models.LLMMessage{models.UserMessage("hi")},
			Stream:   true,
		},
	}, GenerationCallbacks{
		OnDelta: func(s string) { gotText += s },
		OnRetry: func(attempt int, maxAttempts int, _ time.Duration, _ RequestFault) {
			retries++
		},
		OnError: func(err error) { gotErr = err },
	})
	if gotErr != nil {
		t.Fatalf("unexpected error: %v", gotErr)
	}
	if retries != 1 || gotText != "recovered" {
		t.Fatalf("retries=%d gotText=%q", retries, gotText)
	}
}

func TestRunGenerationNoRetryAfterVisibleDelta(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"partial\"}}]}\n\ndata: {\"error\":{\"message\":\"mid-stream drop\"}}\n\n"))
	}))
	defer srv.Close()

	ai := NewProviderRuntime(nil)
	var retries int
	var gotText string
	var gotErr error
	RunGeneration(context.Background(), ai, GenerationJob{
		TaskRef: "m1",
		RetryPolicy: StreamPolicy{
			MaxAttempts: 3,
			Backoff:     func(int) time.Duration { return 0 },
		},
		Params: ChatParams{
			Provider: testProviderForServer(srv.URL),
			APIKey:   "test-key",
			Model:    "gpt-test",
			Messages: []models.LLMMessage{models.UserMessage("hi")},
			Stream:   true,
		},
	}, GenerationCallbacks{
		OnDelta: func(s string) { gotText += s },
		OnRetry: func(int, int, time.Duration, RequestFault) { retries++ },
		OnError: func(err error) { gotErr = err },
	})
	if gotErr == nil {
		t.Fatal("expected mid-stream error")
	}
	if gotText != "partial" || retries != 0 || attempts.Load() != 1 {
		t.Fatalf("gotText=%q retries=%d attempts=%d", gotText, retries, attempts.Load())
	}
}

func TestAssembleChatPromptPOVResolution(t *testing.T) {
	in := PromptInputs{
		World: models.WorldBook{
			Characters: []models.CharacterCard{
				{ID: "c1", Name: "林晚", Enabled: new(true)},
				{ID: "c2", Name: "陈默", Enabled: new(false)},
			},
		},
		History: []models.ChatMessage{
			{
				ID:       "u1",
				Role:     models.RoleUser,
				Variants: []string{"请以林晚的视角继续写这一段。"},
			},
		},
	}
	out := AssembleChatPrompt(in)
	if out.POVResolution.Kind != prompts.POVResolved {
		t.Fatalf("POVResolution.Kind = %q, want %q", out.POVResolution.Kind, prompts.POVResolved)
	}
	if out.POVResolution.Character == nil || out.POVResolution.Character.Name != "林晚" {
		t.Fatalf("unexpected POV character: %#v", out.POVResolution.Character)
	}
	if !slices.Contains(out.SourceIDs, "task:writing-pov") {
		t.Fatalf("expected task:writing-pov in SourceIDs, got %v", out.SourceIDs)
	}
	if len(out.Messages) == 0 || !strings.Contains(out.Messages[0].Content, "林晚") {
		t.Fatalf("expected POV instruction in system message, got %#v", out.Messages)
	}

	// Disabled character card must not resolve as an active POV target.
	in.History[0].Variants = []string{"请以陈默的视角继续写。"}
	disabledOut := AssembleChatPrompt(in)
	if disabledOut.POVResolution.Kind != prompts.POVUnresolved {
		t.Fatalf("disabled character POVResolution.Kind = %q, want %q", disabledOut.POVResolution.Kind, prompts.POVUnresolved)
	}
}

func TestResolveRoleModel(t *testing.T) {
	provider := models.NewProviderSetting(models.ProviderOpenAICompatible)
	provider.Model = "default-model"

	if got := ResolveRoleModel(models.AppSettings{}, provider, models.ModelRoleSummary); got != "default-model" {
		t.Fatalf("ResolveRoleModel fallback = %q, want %q", got, "default-model")
	}

	settings := models.AppSettings{
		SummaryModel:   "summary-fast",
		StyleEditModel: "style-pro",
		WorldModel:     "world-deep",
	}
	if got := ResolveRoleModel(settings, provider, models.ModelRoleSummary); got != "summary-fast" {
		t.Fatalf("ResolveRoleModel summary = %q, want %q", got, "summary-fast")
	}
	if got := ResolveRoleModel(settings, provider, models.ModelRoleStyleEdit); got != "style-pro" {
		t.Fatalf("ResolveRoleModel style_edit = %q, want %q", got, "style-pro")
	}
	if got := ResolveRoleModel(settings, provider, models.ModelRoleWorld); got != "world-deep" {
		t.Fatalf("ResolveRoleModel world = %q, want %q", got, "world-deep")
	}
}

func TestAssembleChatPromptRespectsBlockPreferences(t *testing.T) {
	base := PromptInputs{
		Settings: models.AppSettings{
			GlobalPresetItems: []models.GlobalPresetItem{
				{ID: "p1", Title: "Preset", Content: "预设内容", Enabled: true},
			},
			AIFlavorRuleItems: []models.AIFlavorRule{
				{ID: "r1", Text: "禁用排比", Enabled: true, Kind: "rule"},
			},
		},
		World: models.WorldBook{
			Characters: []models.CharacterCard{
				{ID: "c1", Name: "林晚", Enabled: new(true)},
			},
		},
	}

	// Disable AI flavor rules category and reorder Character before Preset.
	in := base
	in.Settings.PromptBlockPreferences = []models.PromptBlockPreference{
		{Category: string(prompts.CategoryCharacter), Enabled: true, Order: 10},
		{Category: string(prompts.CategoryPreset), Enabled: true, Order: 20},
		{Category: string(prompts.CategoryAIFlavorRules), Enabled: false, Order: 30},
	}
	out := AssembleChatPrompt(in)
	if slices.Contains(out.SourceIDs, "rules:ai-flavor") {
		t.Fatalf("disabled category rules:ai-flavor should be omitted, got %v", out.SourceIDs)
	}
	charIdx := slices.Index(out.SourceIDs, "character:c1")
	presetIdx := slices.Index(out.SourceIDs, "preset:global")
	if charIdx < 0 || presetIdx < 0 || charIdx >= presetIdx {
		t.Fatalf("expected character:c1 before preset:global, got SourceIDs=%v", out.SourceIDs)
	}
}
