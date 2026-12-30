package workflow

import (
	"context"
	"errors"
	"testing"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
)

func TestSelectTranslationTargets(t *testing.T) {
	plan := []models.PlannedTranslation{
		{Index: 0, Hash: "h0", Text: "first"},
		{Index: 1, Hash: "h1", Text: "second"},
	}
	cache := map[string]string{"h0": "已译"}

	targets, reason := SelectTranslationTargets(plan, cache, nil, false)
	if len(targets) != 0 || reason != "没有需要翻译的段落" {
		t.Fatalf("empty = (%+v, %q)", targets, reason)
	}

	targets, reason = SelectTranslationTargets(plan, cache, []int{0}, false)
	if len(targets) != 0 || reason != "没有新的段落需要翻译" {
		t.Fatalf("cached = (%+v, %q)", targets, reason)
	}

	targets, reason = SelectTranslationTargets(plan, cache, []int{0, 1}, false)
	if len(targets) != 1 || targets[0].Index != 1 || reason != "" {
		t.Fatalf("pending = (%+v, %q)", targets, reason)
	}

	targets, reason = SelectTranslationTargets(plan, cache, []int{0, 1}, true)
	if len(targets) != 2 || reason != "" {
		t.Fatalf("forced = (%+v, %q)", targets, reason)
	}
}

func TestRunTranslationBatch(t *testing.T) {
	provider := models.NewProviderSetting(models.ProviderOpenAICompatible)
	provider.Model = "trans-model"
	provider.MaxTokens = 0
	base := BuildTranslationRequest(provider)
	if base.Stream || base.MaxTokens != 4096 || !base.FailOnLength {
		t.Fatalf("unexpected base request: stream=%v maxTokens=%d failOnLen=%v", base.Stream, base.MaxTokens, base.FailOnLength)
	}

	targets := []models.PlannedTranslation{
		{Index: 0, Hash: "h0", Text: "Hello"},
		{Index: 1, Hash: "h1", Text: "World"},
	}
	var translated []string
	okClient := &stubLLMClient{
		completeFn: func(_ context.Context, req llm.Request) (string, error) {
			return "  译:" + req.Messages[len(req.Messages)-1].Content + "  ", nil
		},
	}
	done := RunTranslationBatch(TranslationBatchJob{
		Ctx:         context.Background(),
		Client:      okClient,
		RequestBase: base,
		Targets:     targets,
		OnTranslated: func(_ models.PlannedTranslation, text string) bool {
			translated = append(translated, text)
			return true
		},
	})
	if !done || len(translated) != 2 {
		t.Fatalf("done=%v translated=%+v", done, translated)
	}

	failedIdx := -1
	errClient := &stubLLMClient{
		completeFn: func(_ context.Context, _ llm.Request) (string, error) {
			return "", errors.New("rate limit")
		},
	}
	done = RunTranslationBatch(TranslationBatchJob{
		Ctx:         context.Background(),
		Client:      errClient,
		RequestBase: base,
		Targets:     targets,
		OnItemError: func(item models.PlannedTranslation, _ error) {
			failedIdx = item.Index
		},
	})
	if done || failedIdx != 0 {
		t.Fatalf("error run: done=%v failedIdx=%d", done, failedIdx)
	}

	cancelClient := &stubLLMClient{
		completeFn: func(_ context.Context, _ llm.Request) (string, error) {
			return "", context.Canceled
		},
	}
	done = RunTranslationBatch(TranslationBatchJob{
		Ctx:         context.Background(),
		Client:      cancelClient,
		RequestBase: base,
		Targets:     targets,
	})
	if !done {
		t.Fatal("expected cancelled batch to return true")
	}
}
