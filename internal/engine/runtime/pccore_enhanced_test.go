package runtime

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"frthink/internal/core/enhance"
	"frthink/internal/core/pccore"
)

func TestSelectBodyRangeCustomAndClamp(t *testing.T) {
	text := "一二三四五六七八九十" // 10 runes
	start, end := 2, 6
	body, br, _, _, err := SelectBodyRange(PromptInputs{
		BodyText:                 text,
		BodyPromptStartCodePoint: &start,
		BodyPromptEndCodePoint:   &end,
	})
	if err != nil {
		t.Fatalf("SelectBodyRange custom: %v", err)
	}
	if body != "三四五六" {
		t.Fatalf("custom body = %q, want 三四五六", body)
	}
	if br.Kind != "range" || br.Count != 4 {
		t.Fatalf("custom bodyRange = %+v, want kind=range count=4", br)
	}

	// End past total runes clamps to length.
	start2, end2 := 7, 999
	body2, br2, _, _, err := SelectBodyRange(PromptInputs{
		BodyText:                 text,
		BodyPromptStartCodePoint: &start2,
		BodyPromptEndCodePoint:   &end2,
	})
	if err != nil || body2 != "八九十" || br2.Count != 3 {
		t.Fatalf("clamped custom = (%q, %+v, %v)", body2, br2, err)
	}

	// totalRunes <= tail returns full text and "全文" label.
	body3, br3, _, _, err := SelectBodyRange(PromptInputs{
		BodyText:                 text,
		BodyPromptTailCodePoints: 100,
	})
	if err != nil || body3 != text || br3.Label() != "全文" {
		t.Fatalf("short tail = (%q, %q, %v)", body3, br3.Label(), err)
	}

	// Tail > 1_000_000 clamps without error.
	body4, br4, _, _, err := SelectBodyRange(PromptInputs{
		BodyText:                 text,
		BodyPromptTailCodePoints: 2_000_000,
	})
	if err != nil || body4 != text || br4.Label() != "全文" {
		t.Fatalf("huge tail = (%q, %q, %v)", body4, br4.Label(), err)
	}
}

func TestRunRemoteEnhancedWritingSuccess(t *testing.T) {
	var polls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret-tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/writing/enhanced/jobs":
			var req pccore.EnhancedJobRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Errorf("decode create req: %v", err)
			}
			if req.ProjectID != "proj-1" || req.WritingModel != "core-local/qwen" {
				t.Errorf("unexpected req: %+v", req)
			}
			_ = json.NewEncoder(w).Encode(pccore.EnhancedJob{
				ID:    "job-42",
				State: "running",
				Steps: []pccore.EnhancedStep{{ID: "draft", Label: "生成初稿", Status: "RUNNING"}},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/writing/enhanced/jobs/job-42":
			polls.Add(1)
			_ = json.NewEncoder(w).Encode(pccore.EnhancedJob{
				ID:              "job-42",
				State:           "completed",
				FinalText:       "远端定稿正文。",
				AdoptedRevision: true,
				StatusNote:      "ok",
				WritingModel:    "core-local/qwen",
				Steps:           []pccore.EnhancedStep{{ID: "draft", Label: "生成初稿", Status: "DONE"}},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	rt := NewProviderRuntime(nil)
	rt.SetRemoteCore(srv.URL, "secret-tok", true)
	var stepCounts []int
	res, err := rt.RunRemoteEnhancedWriting(context.Background(), "proj-1", enhance.Input{
		Mode:          enhance.ModeFaithful,
		UserPrompt:    "继续写",
		RecentContext: "上文",
	}, "core-local/qwen", "core-local/review", func(steps []enhance.Step) {
		stepCounts = append(stepCounts, len(steps))
	})
	if err != nil {
		t.Fatalf("RunRemoteEnhancedWriting: %v", err)
	}
	if strings.TrimSpace(res.FinalText) != "远端定稿正文。" || !res.AdoptedRevision || polls.Load() < 1 {
		t.Fatalf("unexpected result: %+v polls=%d", res, polls.Load())
	}
	if len(stepCounts) < 2 {
		t.Fatalf("expected initial + completion onStep callbacks, got %v", stepCounts)
	}
}
