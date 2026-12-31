package pccore

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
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
	if rec.Code != http.StatusUnauthorized || !bytes.Contains(rec.Body.Bytes(), []byte(`"detail"`)) {
		t.Fatalf("expected 401 with detail field, got %d body=%s", rec.Code, rec.Body.String())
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
	if w := authedReq(http.MethodGet, "/v1/distillation/capabilities", nil); w.Code != http.StatusOK ||
		!bytes.Contains(w.Body.Bytes(), []byte(`"context_tokens"`)) ||
		!bytes.Contains(w.Body.Bytes(), []byte(`"fts":"trigram"`)) ||
		!bytes.Contains(w.Body.Bytes(), []byte(`"taskIsolationVersion":1`)) ||
		!bytes.Contains(w.Body.Bytes(), []byte(`"workspaceProtocol":"distill-edit-v1"`)) {
		t.Fatalf("capabilities wire mismatch: status=%d body=%s", w.Code, w.Body.String())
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

	// Fetch metrics, patch, and resolve conflict.
	mw := authedReq(http.MethodGet, "/v1/distillation/jobs/"+job.ID+"/metrics", nil)
	if mw.Code != http.StatusOK || !bytes.Contains(mw.Body.Bytes(), []byte(`"metrics"`)) {
		t.Fatalf("metrics status=%d body=%s", mw.Code, mw.Body.String())
	}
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

	// Tombstones merge by the newest markedAt and are visible to paired clients.
	tw := authedReq(http.MethodPost, "/v1/tombstones", map[string]any{
		"tombstones": []models.ProjectDeletionTombstone{
			{ProjectID: "book-old", MarkedAt: 100},
			{ProjectID: "book-new", MarkedAt: 200},
		},
	})
	if tw.Code != http.StatusOK {
		t.Fatalf("tombstones post status=%d body=%s", tw.Code, tw.Body.String())
	}
	tw = authedReq(http.MethodPost, "/v1/tombstones", map[string]any{
		"tombstones": []models.ProjectDeletionTombstone{{ProjectID: "book-old", MarkedAt: 50}},
	})
	if tw.Code != http.StatusOK || !bytes.Contains(tw.Body.Bytes(), []byte(`"markedAt":100`)) {
		t.Fatalf("older tombstone must not win: status=%d body=%s", tw.Code, tw.Body.String())
	}
	gw := authedReq(http.MethodGet, "/v1/tombstones", nil)
	if gw.Code != http.StatusOK ||
		!bytes.Contains(gw.Body.Bytes(), []byte("book-new")) ||
		!bytes.Contains(gw.Body.Bytes(), []byte("book-old")) {
		t.Fatalf("tombstones get unexpected: status=%d body=%s", gw.Code, gw.Body.String())
	}
}

func TestServerStartRejectsUnknownBindModeAndStopWaitsForJobs(t *testing.T) {
	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var jobExited atomic.Bool
	jobStarted := make(chan struct{})
	srv := NewServer(st, nil, "test", func(ctx context.Context, _ string, _ *models.DistillationBaseline, _ func(int, int, string)) (models.VerifiedPatch, error) {
		close(jobStarted)
		<-ctx.Done()
		time.Sleep(30 * time.Millisecond)
		jobExited.Store(true)
		return models.VerifiedPatch{}, ctx.Err()
	})
	tok, err := GenerateDeviceToken()
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Start(18080, tok, "unknown-mode"); err == nil {
		srv.Stop()
		t.Fatal("expected Start to reject unknown bindMode")
	}

	h := srv.Handler()
	srcBody, _ := json.Marshal(models.CreateSourceRequest{Title: "t", Text: "hello"})
	srcRec := httptest.NewRecorder()
	h.ServeHTTP(srcRec, httptest.NewRequest(http.MethodPost, "/v1/distillation/sources", bytes.NewReader(srcBody)))
	var src models.DistillationSource
	_ = json.Unmarshal(srcRec.Body.Bytes(), &src)

	jobBody, _ := json.Marshal(models.CreateJobRequest{SourceID: src.ID})
	jobRec := httptest.NewRecorder()
	h.ServeHTTP(jobRec, httptest.NewRequest(http.MethodPost, "/v1/distillation/jobs", bytes.NewReader(jobBody)))
	if jobRec.Code != http.StatusCreated {
		t.Fatalf("create job status=%d", jobRec.Code)
	}
	<-jobStarted
	srv.Stop()
	if !jobExited.Load() {
		t.Fatal("Stop() returned before active distillation job goroutine exited")
	}
}

func TestConcurrentJobIdempotencyAndConflictIsolation(t *testing.T) {
	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	srv := NewServer(st, nil, "test", func(ctx context.Context, text string, _ *models.DistillationBaseline, _ func(int, int, string)) (models.VerifiedPatch, error) {
		return models.VerifiedPatch{
			SchemaVersion: models.DistillationPatchSchemaVersion,
			Conflicts:     []models.ConflictCase{{ConflictID: "cf1", Kind: "character", Priority: "high", Subject: text}},
		}, nil
	})
	h := srv.Handler()

	srcBody, _ := json.Marshal(models.CreateSourceRequest{Title: "s1", Text: "src-1"})
	srcRec := httptest.NewRecorder()
	h.ServeHTTP(srcRec, httptest.NewRequest(http.MethodPost, "/v1/distillation/sources", bytes.NewReader(srcBody)))
	var src models.DistillationSource
	_ = json.Unmarshal(srcRec.Body.Bytes(), &src)

	var wg sync.WaitGroup
	codes := make([]int, 8)
	ids := make([]string, 8)
	for i := range 8 {
		wg.Go(func() {
			b, _ := json.Marshal(models.CreateJobRequest{SourceID: src.ID, IdempotencyKey: "idem-1"})
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/distillation/jobs", bytes.NewReader(b)))
			codes[i] = rec.Code
			var j models.DistillationJob
			_ = json.Unmarshal(rec.Body.Bytes(), &j)
			ids[i] = j.ID
		})
	}
	wg.Wait()
	for i := 1; i < len(ids); i++ {
		if ids[i] == "" || ids[i] != ids[0] {
			t.Fatalf("idempotency race: ids=%v codes=%v", ids, codes)
		}
	}

	// Wait for job completion and test conflict /resolve suffix validation.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		jw := httptest.NewRecorder()
		h.ServeHTTP(jw, httptest.NewRequest(http.MethodGet, "/v1/distillation/jobs/"+ids[0], nil))
		var j models.DistillationJob
		_ = json.Unmarshal(jw.Body.Bytes(), &j)
		if j.State == "completed" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Missing /resolve suffix should return 404.
	badRes := httptest.NewRecorder()
	h.ServeHTTP(badRes, httptest.NewRequest(http.MethodPost, "/v1/distillation/conflicts/cf1", bytes.NewReader([]byte(`{"resolution":"keep_new"}`))))
	if badRes.Code != http.StatusNotFound {
		t.Fatalf("expected 404 without /resolve suffix, got %d", badRes.Code)
	}
}

func TestPCCoreSourceByteBudgetAndStopClearsMemory(t *testing.T) {
	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	srv := NewServer(st, nil, "test", nil)
	srv.sourceByteBudget = 12
	h := srv.Handler()
	post := func(text string) models.DistillationSource {
		body, _ := json.Marshal(models.CreateSourceRequest{Title: "s", Text: text})
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/distillation/sources", bytes.NewReader(body)))
		if rec.Code != http.StatusCreated {
			t.Fatalf("create source status=%d body=%s", rec.Code, rec.Body.String())
		}
		var src models.DistillationSource
		if err := json.Unmarshal(rec.Body.Bytes(), &src); err != nil {
			t.Fatal(err)
		}
		return src
	}

	first := post("12345")
	second := post("67890")
	third := post("abcde")
	if srv.sources.bytes != 10 {
		t.Fatalf("retained source bytes = %d, want 10", srv.sources.bytes)
	}
	if _, ok := srv.sources.items[first.ID]; ok {
		t.Fatal("oldest source survived the byte budget")
	}
	if _, ok := srv.sources.items[second.ID]; !ok {
		t.Fatal("second source was evicted before the oldest")
	}
	if _, ok := srv.sources.items[third.ID]; !ok {
		t.Fatal("newest source was not retained")
	}

	srv.mu.Lock()
	srv.patches.items[third.ID] = models.VerifiedPatch{SourceID: third.ID}
	srv.conflicts[third.ID] = map[string]models.ConflictCase{"c": {ConflictID: "c"}}
	srv.mu.Unlock()
	srv.Stop()
	srv.mu.RLock()
	defer srv.mu.RUnlock()
	if len(srv.sources.items) != 0 || srv.sources.bytes != 0 || len(srv.patches.items) != 0 || len(srv.conflicts) != 0 {
		t.Fatalf("Stop retained sources=%d bytes=%d patches=%d conflicts=%d",
			len(srv.sources.items), srv.sources.bytes, len(srv.patches.items), len(srv.conflicts))
	}
}

func TestServerStartConfiguresTimeoutAndClearsStopping(t *testing.T) {
	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	srv := NewServer(st, nil, "test", nil)
	srv.mu.Lock()
	srv.stopping = true
	srv.mu.Unlock()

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
	if err := srv.Start(port, token, models.CoreBindLoopback); err != nil {
		t.Fatal(err)
	}
	defer srv.Stop()

	srv.mu.RLock()
	httpServer := srv.server
	stopping := srv.stopping
	running := srv.running
	srv.mu.RUnlock()
	if httpServer == nil || !running || stopping {
		t.Fatalf("server state nil=%v running=%v stopping=%v", httpServer == nil, running, stopping)
	}
	if httpServer.IdleTimeout != 60*time.Second {
		t.Fatalf("IdleTimeout = %v, want 60s", httpServer.IdleTimeout)
	}
}

func TestStoppingServerRejectsNewJobs(t *testing.T) {
	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	srv := NewServer(st, nil, "test", nil)
	h := srv.Handler()

	sourceBody, _ := json.Marshal(models.CreateSourceRequest{Title: "t", Text: "文本"})
	srcRec := httptest.NewRecorder()
	h.ServeHTTP(srcRec, httptest.NewRequest(http.MethodPost, "/v1/distillation/sources", bytes.NewReader(sourceBody)))
	if srcRec.Code != http.StatusCreated {
		t.Fatalf("create source status = %d", srcRec.Code)
	}
	var src models.DistillationSource
	_ = json.Unmarshal(srcRec.Body.Bytes(), &src)
	wantHash := sha256.Sum256([]byte("文本"))
	srv.mu.RLock()
	gotSHA := srv.sources.items[src.ID].sha
	srv.mu.RUnlock()
	if gotSHA != hex.EncodeToString(wantHash[:]) {
		t.Fatalf("source sha = %q, want %q", gotSHA, hex.EncodeToString(wantHash[:]))
	}

	srv.mu.Lock()
	srv.stopping = true
	srv.mu.Unlock()
	jobBody, _ := json.Marshal(models.CreateJobRequest{SourceID: src.ID})
	jobRec := httptest.NewRecorder()
	h.ServeHTTP(jobRec, httptest.NewRequest(http.MethodPost, "/v1/distillation/jobs", bytes.NewReader(jobBody)))
	if jobRec.Code != http.StatusServiceUnavailable {
		t.Fatalf("job while stopping status = %d, want 503: %s", jobRec.Code, jobRec.Body.String())
	}
}

func TestStoredPatchesRespectByteBudget(t *testing.T) {
	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	srv := NewServer(st, nil, "test", nil)
	srv.patchByteBudget = 1200

	srv.mu.Lock()
	srv.storePatchLocked("big", models.VerifiedPatch{
		Characters: []models.CharacterPatch{{ID: "c", Name: strings.Repeat("长", 2000)}},
	})
	if _, ok := srv.patches.items["big"]; ok {
		srv.mu.Unlock()
		t.Fatal("oversized single patch was retained")
	}
	for i := range 4 {
		id := "job-" + string(rune('a'+i))
		srv.storePatchLocked(id, models.VerifiedPatch{
			Characters: []models.CharacterPatch{{ID: id, Name: strings.Repeat("角", 100)}},
		})
	}
	retained, bytesUsed := len(srv.patches.items), srv.patches.bytes
	srv.mu.Unlock()
	if bytesUsed > srv.patchByteBudget || retained == 0 || retained >= 4 {
		t.Fatalf("retained patches=%d bytes=%d budget=%d", retained, bytesUsed, srv.patchByteBudget)
	}
}

func TestDistillationPauseResumeDeleteAndBindingConflict(t *testing.T) {
	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{}, 4)
	release := make(chan struct{})
	srv := NewServer(st, nil, "0.8.405", func(ctx context.Context, _ string, _ *models.DistillationBaseline, _ func(int, int, string)) (models.VerifiedPatch, error) {
		started <- struct{}{}
		select {
		case <-ctx.Done():
			return models.VerifiedPatch{}, ctx.Err()
		case <-release:
			return models.VerifiedPatch{SchemaVersion: models.DistillationPatchSchemaVersion}, nil
		}
	})
	h := srv.Handler()
	do := func(method, path string, body any) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		r := httptest.NewRequest(method, path, &buf)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}

	w := do(http.MethodPost, "/v1/distillation/sources", models.CreateSourceRequest{Title: "书", Text: "正文内容"})
	if w.Code != http.StatusCreated {
		t.Fatalf("create source: %d %s", w.Code, w.Body.String())
	}
	var src models.DistillationSource
	_ = json.Unmarshal(w.Body.Bytes(), &src)

	binding := &models.DistillationJobBinding{
		ProjectKey:    "p1",
		VersionKey:    "v1",
		SelectionHash: "sh1",
		BaselineHash:  "bh1",
	}
	// Invalid partial binding rejected with 400.
	badBind := do(http.MethodPost, "/v1/distillation/jobs", models.CreateJobRequest{
		SourceID: src.ID,
		Binding:  &models.DistillationJobBinding{ProjectKey: "p1"},
	})
	if badBind.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for partial binding, got %d", badBind.Code)
	}

	req := models.CreateJobRequest{
		SourceID:          src.ID,
		IdempotencyKey:    "idem-bind-1",
		ClientRequestID:   "cr-bind-1",
		Binding:           binding,
		WorkspaceProtocol: "distill-edit-v1",
	}
	jw := do(http.MethodPost, "/v1/distillation/jobs", req)
	if jw.Code != http.StatusCreated {
		t.Fatalf("create job: %d %s", jw.Code, jw.Body.String())
	}
	var job models.DistillationJob
	_ = json.Unmarshal(jw.Body.Bytes(), &job)
	if job.ClientRequestID != "cr-bind-1" || job.Binding == nil || *job.Binding != *binding || job.WorkspaceProtocol != "distill-edit-v1" {
		t.Fatalf("job did not echo binding/workspaceProtocol: %+v", job)
	}

	// Conflicting idempotency_key returns 409.
	conflictReq := req
	conflictReq.ClientRequestID = "cr-different"
	cw := do(http.MethodPost, "/v1/distillation/jobs", conflictReq)
	if cw.Code != http.StatusConflict {
		t.Fatalf("expected 409 for conflicting idempotency_key, got %d %s", cw.Code, cw.Body.String())
	}

	<-started
	pw := do(http.MethodPost, "/v1/distillation/jobs/"+job.ID+"/pause", map[string]any{})
	if pw.Code != http.StatusOK || !bytes.Contains(pw.Body.Bytes(), []byte(`"pause_requested"`)) {
		t.Fatalf("pause unexpected: %d %s", pw.Code, pw.Body.String())
	}

	// Wait until paused state is recorded.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		gw := do(http.MethodGet, "/v1/distillation/jobs/"+job.ID, nil)
		_ = json.Unmarshal(gw.Body.Bytes(), &job)
		if job.State == "paused" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if job.State != "paused" {
		t.Fatalf("expected paused state, got %q", job.State)
	}

	close(release)
	rw := do(http.MethodPost, "/v1/distillation/jobs/"+job.ID+"/resume", map[string]any{})
	if rw.Code != http.StatusOK {
		t.Fatalf("resume unexpected: %d %s", rw.Code, rw.Body.String())
	}
	<-started

	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		gw := do(http.MethodGet, "/v1/distillation/jobs/"+job.ID, nil)
		_ = json.Unmarshal(gw.Body.Bytes(), &job)
		if job.State == "completed" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if job.State != "completed" {
		t.Fatalf("expected completed after resume, got %q", job.State)
	}

	// Legacy/mismatched workspaceProtocol must be rejected with 409 on resume.
	legacyReq := models.CreateJobRequest{
		SourceID:          src.ID,
		IdempotencyKey:    "idem-legacy-1",
		WorkspaceProtocol: "legacy-ws-v0",
	}
	ljw := do(http.MethodPost, "/v1/distillation/jobs", legacyReq)
	if ljw.Code != http.StatusCreated {
		t.Fatalf("create legacy job: %d %s", ljw.Code, ljw.Body.String())
	}
	var legacyJob models.DistillationJob
	_ = json.Unmarshal(ljw.Body.Bytes(), &legacyJob)
	lrw := do(http.MethodPost, "/v1/distillation/jobs/"+legacyJob.ID+"/resume", map[string]any{})
	if lrw.Code != http.StatusConflict {
		t.Fatalf("expected 409 resuming mismatched workspaceProtocol, got %d %s", lrw.Code, lrw.Body.String())
	}

	// Delete job and source.
	dw := do(http.MethodDelete, "/v1/distillation/jobs/"+job.ID, nil)
	if dw.Code != http.StatusOK {
		t.Fatalf("delete job: %d %s", dw.Code, dw.Body.String())
	}
	if do(http.MethodGet, "/v1/distillation/jobs/"+job.ID, nil).Code != http.StatusNotFound {
		t.Fatal("deleted job still accessible")
	}
	dsw := do(http.MethodDelete, "/v1/distillation/sources/"+src.ID, nil)
	if dsw.Code != http.StatusOK {
		t.Fatalf("delete source: %d %s", dsw.Code, dsw.Body.String())
	}
	if do(http.MethodGet, "/v1/distillation/sources/"+src.ID, nil).Code != http.StatusNotFound {
		t.Fatal("deleted source still accessible")
	}
}
