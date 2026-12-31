package workflow

import (
	"context"
	"errors"
	"strings"
	"testing"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
)

func TestIsLoopbackBaseURL(t *testing.T) {
	for _, raw := range []string{
		"http://127.0.0.1:11434/v1",
		"http://localhost:1234/v1",
		"http://[::1]:8080/v1",
	} {
		if !IsLoopbackBaseURL(raw) {
			t.Fatalf("expected %q to be loopback", raw)
		}
	}
	for _, raw := range []string{
		"https://api.openai.com/v1",
		"://bad-url",
		"",
	} {
		if IsLoopbackBaseURL(raw) {
			t.Fatalf("expected %q not to be loopback", raw)
		}
	}
}

func TestRunDistillationAndNewDistillFunc(t *testing.T) {
	sample := "第一章 初遇\n林渊说道：「你好。」\n苏清点头。"

	t.Run("missing API key rejected for non-loopback", func(t *testing.T) {
		cfg := DistillConfig{
			Provider: models.ProviderSetting{
				ID:      "remote",
				BaseURL: "https://api.example.com/v1",
				Model:   "test-model",
			},
		}
		if _, err := RunDistillation(t.Context(), cfg, sample, nil, nil, nil); err == nil {
			t.Fatal("expected error for missing API key on remote provider")
		}
	})

	t.Run("already processed baseline short-circuits", func(t *testing.T) {
		cfg := DistillConfig{
			Provider: models.ProviderSetting{
				ID:      "local",
				BaseURL: "http://127.0.0.1:11434/v1",
				Model:   "local-model",
			},
			InputBudgetTokens:    16000,
			ReservedOutputTokens: 2048,
			ContextWindowTokens:  32000,
		}
		baseline := &models.DistillationBaseline{
			Cursor: models.DistillationCursor{ProcessedUTF16: models.UTF16Length(sample)},
		}
		patch, err := RunDistillation(t.Context(), cfg, sample, baseline, nil, nil)
		if err != nil {
			t.Fatalf("RunDistillation() error = %v", err)
		}
		if patch.SchemaVersion != models.DistillationPatchSchemaVersion || patch.Cursor.ProcessedUTF16 != models.UTF16Length(sample) {
			t.Fatalf("unexpected short-circuit patch = %+v", patch)
		}
	})

	t.Run("success emits progress and diagnostics", func(t *testing.T) {
		var stages []string
		var diags []models.DiagnosticEvent
		fn := NewDistillFunc(func() (DistillConfig, error) {
			return DistillConfig{
				Provider: models.ProviderSetting{
					ID:      "local",
					BaseURL: "http://localhost:11434/v1",
					Model:   "local-model",
				},
				InputBudgetTokens:    16000,
				ReservedOutputTokens: 2048,
				ContextWindowTokens:  32000,
				NewClient: func(_ models.ProviderSetting, _ string) llm.Client {
					return &stubLLMClient{
						completeFn: func(_ context.Context, req llm.Request) (string, error) {
							if req.MaxTokens < MinCompletionTokens {
								t.Fatalf("MaxTokens = %d, want >= %d", req.MaxTokens, MinCompletionTokens)
							}
							return `{"characters":[{"name":"林渊","identity":"守夜人"}],"plot_events":"初遇苏清"}`, nil
						},
					}
				},
			}, nil
		}, func(ev models.DiagnosticEvent) {
			diags = append(diags, ev)
		})

		patch, err := fn(t.Context(), sample, nil, func(_, _ int, stage string) {
			stages = append(stages, stage)
		})
		if err != nil {
			t.Fatalf("NewDistillFunc() error = %v", err)
		}
		if len(patch.Characters) != 1 || len(patch.PlotEvents) != 1 {
			t.Fatalf("unexpected patch counts: chars=%d events=%d", len(patch.Characters), len(patch.PlotEvents))
		}
		if patch.Imitation == nil || patch.Imitation.QuoteRatio <= 0 {
			t.Fatalf("expected quote ratio populated, got %+v", patch.Imitation)
		}
		if len(patch.Evidences) == 0 {
			t.Fatal("expected chapter evidences populated")
		}
		if len(stages) != 1 || stages[0] != "extracting" {
			t.Fatalf("unexpected progress stages = %v", stages)
		}
		if len(diags) != 1 || diags[0].Stage != "complete" || diags[0].Result != "ok" {
			t.Fatalf("unexpected diagnostics = %+v", diags)
		}
	})

	t.Run("extract error records diagnostic", func(t *testing.T) {
		var diags []models.DiagnosticEvent
		cfg := DistillConfig{
			Provider: models.ProviderSetting{
				ID:      "local",
				BaseURL: "http://127.0.0.1:11434/v1",
				Model:   "local-model",
			},
			InputBudgetTokens:    16000,
			ReservedOutputTokens: 2048,
			ContextWindowTokens:  32000,
			NewClient: func(_ models.ProviderSetting, _ string) llm.Client {
				return &stubLLMClient{
					completeFn: func(_ context.Context, _ llm.Request) (string, error) {
						return "", errors.New("upstream down")
					},
				}
			},
		}
		if _, err := RunDistillation(t.Context(), cfg, sample, nil, nil, func(ev models.DiagnosticEvent) {
			diags = append(diags, ev)
		}); err == nil {
			t.Fatal("expected error from failing client")
		}
		if len(diags) != 1 || diags[0].Stage != "extract" || diags[0].Result != "error" {
			t.Fatalf("unexpected error diagnostics = %+v", diags)
		}
	})

	t.Run("config loader error propagates", func(t *testing.T) {
		fn := NewDistillFunc(func() (DistillConfig, error) {
			return DistillConfig{}, errors.New("no provider")
		}, nil)
		if _, err := fn(t.Context(), sample, nil, nil); err == nil {
			t.Fatal("expected config error to propagate")
		}
	})

	t.Run("uses world model, distill instruction, global persona, and multi-product contract", func(t *testing.T) {
		var captured llm.Request
		cfg := DistillConfig{
			Provider: models.ProviderSetting{
				ID:      "local",
				BaseURL: "http://127.0.0.1:11434/v1",
				Model:   "fallback-model",
			},
			WorldModel:           "world-model-pro",
			SummaryModel:         "summary-model",
			InputBudgetTokens:    16000,
			ReservedOutputTokens: 2048,
			ContextWindowTokens:  32000,
			NewClient: func(_ models.ProviderSetting, _ string) llm.Client {
				return &stubLLMClient{
					completeFn: func(_ context.Context, req llm.Request) (string, error) {
						captured = req
						return `{"characters":[{"name":"林渊"}],"plot_events":"初遇","style_notes":"冷峻短句"}`, nil
					},
				}
			},
		}
		baseline := &models.DistillationBaseline{
			DistillInstruction: "重点关注人物关系与伏笔",
			GlobalPersona:      "冷静克制的文学编辑视角",
		}
		patch, err := RunDistillation(t.Context(), cfg, sample, baseline, nil, nil)
		if err != nil {
			t.Fatalf("RunDistillation() error = %v", err)
		}
		if captured.Model != "world-model-pro" {
			t.Fatalf("model = %q, want %q", captured.Model, "world-model-pro")
		}
		sys := captured.Messages[0].Content
		user := captured.Messages[1].Content
		if !strings.Contains(sys, "plot_events") || !strings.Contains(sys, "style_notes") {
			t.Fatalf("system prompt missing multi-product contract: %s", sys)
		}
		if !strings.Contains(user, "重点关注人物关系与伏笔") || !strings.Contains(user, "冷静克制的文学编辑视角") {
			t.Fatalf("user prompt missing distill instruction or global persona: %s", user)
		}
		if len(patch.Characters) != 1 || len(patch.PlotEvents) != 1 || patch.Imitation == nil {
			t.Fatalf("unexpected multi-product patch: %+v", patch)
		}
	})
}

func TestFinalizeDistillationPatch(t *testing.T) {
	sample := "第一章 初遇\n林渊说道：「你好。」\n苏清点头。"
	results := []models.WorldRefreshPayload{
		{
			Characters: []models.WorldRefreshCharacter{{Name: "林渊", Identity: "守夜人"}},
			PlotEvents: "林渊与苏清初遇。",
		},
	}
	patch := FinalizeDistillationPatch(sample, results, nil, len([]rune(sample)))
	if len(patch.Characters) != 1 || len(patch.PlotEvents) != 1 {
		t.Fatalf("unexpected finalized patch: %+v", patch)
	}
	if patch.Imitation == nil || patch.Imitation.QuoteRatio <= 0 {
		t.Fatalf("expected quote ratio in finalized patch, got %+v", patch.Imitation)
	}
	if len(patch.Evidences) == 0 {
		t.Fatal("expected chapter evidences in finalized patch")
	}
}
