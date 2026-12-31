package runtime

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"frthink/internal/core/models"
)

func TestRunQuickDistillUsesWorldModelAndCheckpointStore(t *testing.T) {
	var seenModels []string
	var seenThinkingDisabled int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model           string `json:"model"`
			ReasoningEffort string `json:"reasoning_effort"`
			Thinking        *struct {
				Type string `json:"type"`
			} `json:"thinking"`
			Reasoning *struct {
				Enabled *bool `json:"enabled"`
			} `json:"reasoning"`
			EnableThinking *bool `json:"enable_thinking"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		seenModels = append(seenModels, body.Model)
		if body.ReasoningEffort == "none" ||
			(body.Thinking != nil && body.Thinking.Type == "disabled") ||
			(body.Reasoning != nil && body.Reasoning.Enabled != nil && !*body.Reasoning.Enabled) ||
			(body.EnableThinking != nil && !*body.EnableThinking) {
			seenThinkingDisabled++
		}
		w.Header().Set("Content-Type", "application/json")
		if len(seenModels) == 1 {
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"candidates\":[{\"id\":\"c1\",\"kind\":\"event\",\"name\":\"拔剑\",\"summary\":\"林渊拔剑\",\"quote\":\"林渊拔出青霜剑。\"}],\"evidence_facts\":[{\"id\":\"e1\",\"summary\":\"林渊拔剑\",\"quote\":\"林渊拔出青霜剑。\"}]}"}}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"summary\":\"完成\",\"evidence_facts\":[{\"id\":\"e1\",\"summary\":\"林渊拔剑\",\"quote\":\"林渊拔出青霜剑。\"}]}"}}]}`))
	}))
	defer srv.Close()

	store := NewQuickDistillStore(t.TempDir())
	ai := NewProviderRuntime(nil)
	settings := models.AppSettings{
		PrimaryModel: "primary-model",
		WorldModel:   "world-model",
	}
	res, err := ai.RunQuickDistill(t.Context(), settings, testProviderForServer(srv.URL), "key", QuickDistillInput{
		TaskID:             "task-world-1",
		Manuscript:         "第一章\n林渊拔出青霜剑。",
		BodyRevision:       4,
		DistillInstruction: "关注武器变化",
		IncludeEvidence:    true,
		CheckpointStore:    store,
	}, nil)
	if err != nil {
		t.Fatalf("RunQuickDistill failed: %v", err)
	}
	if len(seenModels) != 2 {
		t.Fatalf("expected 2 requests, got %d (%v)", len(seenModels), seenModels)
	}
	if seenThinkingDisabled != 2 {
		t.Fatalf("expected thinking disabled on both quick distill requests, got %d", seenThinkingDisabled)
	}
	for _, m := range seenModels {
		if m != "world-model" {
			t.Fatalf("expected ModelRoleWorld routing to world-model, got %q", m)
		}
	}
	if !store.HasQuickDistill("task-world-1") {
		t.Fatal("expected checkpoint to be persisted")
	}
	if res.Report.VerifiedCount != 1 || len(res.Facts) != 1 || !res.Facts[0].Verified {
		t.Fatalf("unexpected verified report: %+v", res.Report)
	}
	if err := store.DeleteQuickDistill("task-world-1"); err != nil {
		t.Fatalf("delete checkpoint: %v", err)
	}
	if store.HasQuickDistill("task-world-1") {
		t.Fatal("expected checkpoint deleted")
	}

	// VerifyWorldEvidence smoke check.
	rep := VerifyWorldEvidence("林渊拔出青霜剑。", []models.WorldEvidenceFact{
		{ID: "f1", Quote: "缺失原文"},
	}, 4)
	if rep.UnverifiedCount != 1 || !strings.Contains(strings.Join(rep.Diagnostics, ","), "证据未通过") {
		t.Fatalf("unexpected verify report: %+v", rep)
	}
}
