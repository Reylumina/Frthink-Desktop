package pccore

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"frthink/internal/core/diagnostics"
	"frthink/internal/core/models"
	"frthink/internal/core/store"
)

func TestPCCoreAuthAndDistillationLifecycle(t *testing.T) {
	cipher, err := store.NewCipher(bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.New(t.TempDir(), cipher)
	if err != nil {
		t.Fatal(err)
	}
	diag := diagnostics.NewRecorder("")
	srv := NewServer(st, diag, "0.5.46", func(ctx context.Context, text string, _ *models.DistillationBaseline, onProg func(int, int, string)) (models.VerifiedPatch, error) {
		onProg(1, 1, "extracting")
		return models.VerifiedPatch{
			SchemaVersion: models.DistillationPatchSchemaVersion,
			Characters:    []models.CharacterPatch{{ID: "c1", Name: "林渊", AppendOnly: true}},
			Conflicts:     []models.ConflictCase{{ConflictID: "cf1", Kind: "character", Priority: "high", Subject: "林渊", Detail: "年龄冲突"}},
		}, nil
	})
	tok, err := GenerateDeviceToken()
	if err != nil || len(tok) < MinDeviceTokenLen {
		t.Fatalf("GenerateDeviceToken failed: len=%d err=%v", len(tok), err)
	}
	srv.token = tok
	h := srv.Handler()

	// Unauthorized without bearer token.
	req := httptest.NewRequest(http.MethodGet, "/v1/health", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}

	authedReq := func(method, path string, body any) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		r := httptest.NewRequest(method, path, &buf)
		r.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}

	if w := authedReq(http.MethodGet, "/v1/launcher/health", nil); w.Code != http.StatusOK {
		t.Fatalf("launcher health status=%d", w.Code)
	}

	// Upload source.
	w := authedReq(http.MethodPost, "/v1/distillation/sources", models.CreateSourceRequest{
		Title: "第一章",
		Text:  "林渊推开石门。",
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("create source status=%d body=%s", w.Code, w.Body.String())
	}
	var src models.DistillationSource
	_ = json.Unmarshal(w.Body.Bytes(), &src)

	// Start distillation job.
	w = authedReq(http.MethodPost, "/v1/distillation/jobs", models.CreateJobRequest{SourceID: src.ID})
	if w.Code != http.StatusCreated {
		t.Fatalf("create job status=%d", w.Code)
	}
	var job models.DistillationJob
	_ = json.Unmarshal(w.Body.Bytes(), &job)

	// Poll until completed.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		jw := authedReq(http.MethodGet, "/v1/distillation/jobs/"+job.ID, nil)
		_ = json.Unmarshal(jw.Body.Bytes(), &job)
		if job.State == "completed" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if job.State != "completed" || job.HighConflicts != 1 {
		t.Fatalf("unexpected completed job: %+v", job)
	}

	// Fetch patch and resolve conflict.
	pw := authedReq(http.MethodGet, "/v1/distillation/jobs/"+job.ID+"/patch", nil)
	if pw.Code != http.StatusOK {
		t.Fatalf("patch status=%d", pw.Code)
	}
	cw := authedReq(http.MethodPost, "/v1/distillation/conflicts/cf1/resolve", models.ResolveConflictRequest{Resolution: "keep_new"})
	if cw.Code != http.StatusOK {
		t.Fatalf("resolve conflict status=%d", cw.Code)
	}

	// Replay events.
	ew := authedReq(http.MethodGet, "/v1/events/replay?after_seq=0", nil)
	if ew.Code != http.StatusOK || !bytes.Contains(ew.Body.Bytes(), []byte("distillation.job.completed")) {
		t.Fatalf("events replay unexpected: %s", ew.Body.String())
	}
}
