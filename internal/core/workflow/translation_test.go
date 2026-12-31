package workflow

import (
	"context"
	"errors"
	"strings"
	"testing"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/core/prompts"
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
		Ctx:         t.Context(),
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
		Ctx:         t.Context(),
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
		Ctx:         t.Context(),
		Client:      cancelClient,
		RequestBase: base,
		Targets:     targets,
	})
	if !done {
		t.Fatal("expected cancelled batch to return true")
	}
}

func TestRunTranslationBatchInjectsGlossaryPerSegment(t *testing.T) {
	provider := models.NewProviderSetting(models.ProviderOpenAICompatible)
	provider.Model = "trans-model"
	base := BuildTranslationRequest(provider)

	glossary := []models.TranslationGlossaryEntry{
		{ID: "1", Source: "Alice", Target: "爱丽丝"},
		{ID: "2", Source: "Bob", Target: "鲍勃"},
	}
	targets := []models.PlannedTranslation{
		{Index: 0, Hash: "h0", Text: "Alice walked home."},
		{Index: 1, Hash: "h1", Text: "Bob waited."},
	}
	var seen []llm.Request
	client := &stubLLMClient{
		completeFn: func(_ context.Context, req llm.Request) (string, error) {
			expectedSystem := prompts.TranslationSystemWithGlossary(req.Messages[1].Content, glossary)
			if err := prompts.ValidateDedicatedMessages(prompts.PurposeTranslation, req.Messages, expectedSystem); err != nil {
				return "", err
			}
			seen = append(seen, req)
			return "ok", nil
		},
	}
	done := RunTranslationBatch(TranslationBatchJob{
		Ctx:         t.Context(),
		Client:      client,
		RequestBase: base,
		Targets:     targets,
		Glossary:    glossary,
	})
	if !done || len(seen) != 2 {
		t.Fatalf("done=%v seen=%d, want (true, 2)", done, len(seen))
	}
	if !strings.Contains(seen[0].Messages[0].Content, "Alice → 爱丽丝") || strings.Contains(seen[0].Messages[0].Content, "Bob") {
		t.Fatalf("segment 0 glossary mismatch: %q", seen[0].Messages[0].Content)
	}
	if seen[0].Messages[1].Content != "Alice walked home." {
		t.Fatalf("segment 0 user message should stay verbatim, got %q", seen[0].Messages[1].Content)
	}
	if !strings.Contains(seen[1].Messages[0].Content, "Bob → 鲍勃") || strings.Contains(seen[1].Messages[0].Content, "Alice") {
		t.Fatalf("segment 1 glossary mismatch: %q", seen[1].Messages[0].Content)
	}
	if seen[1].Messages[1].Content != "Bob waited." {
		t.Fatalf("segment 1 user message should stay verbatim, got %q", seen[1].Messages[1].Content)
	}
}
