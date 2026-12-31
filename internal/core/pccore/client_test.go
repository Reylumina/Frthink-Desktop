package pccore

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"frthink/internal/core/models"
)

func TestPCCoreDistillClientRunsJobAndReturnsPatch(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	token, err := GenerateDeviceToken()
	if err != nil {
		t.Fatal(err)
	}
	srv := NewServer(nil, nil, "test", func(
		ctx context.Context,
		text string,
		baseline *models.DistillationBaseline,
		onProgress func(done, total int, stage string),
	) (models.VerifiedPatch, error) {
		onProgress(1, 2, "extracting")
		onProgress(2, 2, "merging")
		return models.VerifiedPatch{
			SchemaVersion: models.DistillationPatchSchemaVersion,
			Characters:    []models.CharacterPatch{{ID: "c1", Name: "林渊", AppendOnly: true}},
		}, nil
	})
	if err := srv.Start(port, token, "loopback"); err != nil {
		t.Fatal(err)
	}
	defer srv.Stop()

	client := NewDistillClient(fmt.Sprintf("127.0.0.1:%d", port), token)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	var progress []string
	patch, err := client.Run(ctx, "正文", &models.DistillationBaseline{
		SourceID:     "book-1",
		SourceSHA256: "abc",
	}, func(done, total int, stage string) {
		progress = append(progress, fmt.Sprintf("%d/%d %s", done, total, stage))
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(patch.Characters) != 1 || patch.Characters[0].Name != "林渊" {
		t.Fatalf("patch = %+v", patch)
	}
	if len(progress) == 0 {
		t.Fatal("no progress reported")
	}
}

func TestPCCoreDistillClient405ParityAndBinding(t *testing.T) {
	const token = "0123456789abcdef0123456789abcdef"
	var gotCreate models.CreateJobRequest
	var gotResolution models.ResolveConflictRequest
	var deleted bool

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/distillation/capabilities":
			_ = json.NewEncoder(w).Encode(models.DistillationCapabilities{
				Model:             "qwen2.5-14b",
				WorkspaceProtocol: "distill-edit-v1",
			})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/distillation/sources":
			_ = json.NewEncoder(w).Encode(models.DistillationSource{ID: "src-1"})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/distillation/jobs":
			_ = json.NewDecoder(r.Body).Decode(&gotCreate)
			_ = json.NewEncoder(w).Encode(models.DistillationJob{ID: "job-1", State: "completed"})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/distillation/jobs/job-1/patch":
			_ = json.NewEncoder(w).Encode(models.VerifiedPatch{SchemaVersion: models.DistillationPatchSchemaVersion})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/distillation/jobs/job-1/pause":
			_ = json.NewEncoder(w).Encode(models.DistillationJob{ID: "job-1", State: "pause_requested"})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/distillation/jobs/job-1/resume":
			_ = json.NewEncoder(w).Encode(models.DistillationJob{ID: "job-1", State: "queued"})
		case r.Method == http.MethodDelete && r.URL.Path == "/v1/distillation/jobs/job-1":
			deleted = true
			_ = json.NewEncoder(w).Encode(map[string]any{"deleted": true})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/distillation/conflicts/cf-1/resolve":
			_ = json.NewDecoder(r.Body).Decode(&gotResolution)
			_ = json.NewEncoder(w).Encode(models.ConflictCase{ConflictID: "cf-1", Resolution: gotResolution.Resolution})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := NewDistillClientURL(srv.URL, token)
	ctx := t.Context()

	caps, err := client.Capabilities(ctx)
	if err != nil || caps.WorkspaceProtocol != "distill-edit-v1" {
		t.Fatalf("Capabilities = %+v, err=%v", caps, err)
	}

	binding := &models.DistillationJobBinding{
		ProjectKey:    "proj-1",
		VersionKey:    "v1",
		SelectionHash: "sel",
		BaselineHash:  "base",
	}
	if _, err := client.RunWithBinding(ctx, "正文", &models.DistillationBaseline{SourceID: "book-1"}, binding, nil); err != nil {
		t.Fatalf("RunWithBinding: %v", err)
	}
	if gotCreate.WorkspaceProtocol != "distill-edit-v1" {
		t.Fatalf("WorkspaceProtocol = %q", gotCreate.WorkspaceProtocol)
	}
	if gotCreate.ClientRequestID == "" {
		t.Fatal("expected non-empty ClientRequestID")
	}
	if gotCreate.Binding == nil || gotCreate.Binding.ProjectKey != "proj-1" {
		t.Fatalf("Binding = %+v", gotCreate.Binding)
	}

	paused, err := client.PauseJob(ctx, "job-1")
	if err != nil || paused.State != "pause_requested" {
		t.Fatalf("PauseJob = %+v, err=%v", paused, err)
	}
	resumed, err := client.ResumeJob(ctx, "job-1")
	if err != nil || resumed.State != "queued" {
		t.Fatalf("ResumeJob = %+v, err=%v", resumed, err)
	}
	if err := client.DeleteJob(ctx, "job-1"); err != nil || !deleted {
		t.Fatalf("DeleteJob err=%v deleted=%v", err, deleted)
	}
	resolved, err := client.ResolveConflict(ctx, "cf-1", "keep_new", "adopted")
	if err != nil || resolved.Resolution != "keep_new" || gotResolution.Note != "adopted" {
		t.Fatalf("ResolveConflict = %+v, req=%+v, err=%v", resolved, gotResolution, err)
	}
}
