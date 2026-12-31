package runtime

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"frthink/internal/core/models"
	"frthink/internal/core/revision"
)

func TestRunBubbleRevisionRoleRouting(t *testing.T) {
	var lastModel string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model string `json:"model"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		lastModel = body.Model
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"ops\":[]}"}}]}`))
	}))
	defer srv.Close()

	settings := models.NewSettings()
	settings.StyleEditModel = "style-model-v1"
	settings.StructureEditModel = "structure-model-v1"
	provider := testProviderForServer(srv.URL)
	rt := NewProviderRuntime(nil)

	// Style mode routes to StyleEditModel.
	_, err := rt.RunBubbleRevision(t.Context(), settings, provider, "k", BubbleRevisionRequest{
		ProjectID: "p1",
		MessageID: "m1",
		Content:   "他推开铁门。",
		Mode:      revision.ModeStyle,
	}, nil)
	if err != nil {
		t.Fatalf("style RunBubbleRevision err = %v", err)
	}
	if lastModel != "style-model-v1" {
		t.Fatalf("style mode used model %q, want style-model-v1", lastModel)
	}

	// Structure mode routes to StructureEditModel.
	_, err = rt.RunBubbleRevision(t.Context(), settings, provider, "k", BubbleRevisionRequest{
		ProjectID: "p1",
		MessageID: "m1",
		Content:   "他推开铁门。",
		Mode:      revision.ModeStructure,
	}, nil)
	if err != nil {
		t.Fatalf("structure RunBubbleRevision err = %v", err)
	}
	if lastModel != "structure-model-v1" {
		t.Fatalf("structure mode used model %q, want structure-model-v1", lastModel)
	}
}

func TestRunBubbleRevisionCheckpointResume(t *testing.T) {
	// Build a multi-paragraph text that packs into at least 2 batches under a tight budget.
	var sb strings.Builder
	for range 12 {
		sb.WriteString("这是一段用来测试分批与断点续跑的较长叙事文字。\n")
	}
	content := sb.String()

	var callCount atomic.Int32
	var failSecond atomic.Bool
	failSecond.Store(true)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := callCount.Add(1)
		if failSecond.Load() && n == 2 {
			http.Error(w, "temporary failure", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"ops\":[]}"}}]}`))
	}))
	defer srv.Close()

	settings := models.NewSettings()
	provider := testProviderForServer(srv.URL)
	cpStore := NewCheckpointStore[revision.Manifest](t.TempDir())
	rt := NewProviderRuntime(nil)

	req := BubbleRevisionRequest{
		ProjectID:       "p1",
		MessageID:       "m1",
		VersionIndex:    0,
		VersionID:       "m1#0",
		Content:         content,
		Mode:            revision.ModeStyle,
		MaxInputTokens:  1500,
		MaxOutputTokens: 1024,
		Store:           cpStore,
	}

	// First run fails on batch 2, persisting batch 1 checkpoint.
	res1, err := rt.RunBubbleRevision(t.Context(), settings, provider, "k", req, nil)
	if err == nil {
		t.Fatal("expected first run to fail on batch 2")
	}
	if res1.TotalBatches < 2 {
		t.Fatalf("expected >=2 batches, got %d", res1.TotalBatches)
	}
	if res1.CompletedBatchCount != 1 {
		t.Fatalf("expected 1 completed batch before failure, got %d", res1.CompletedBatchCount)
	}

	cpKey := res1.Identity.Key()
	if _, ok, loadErr := cpStore.Load(cpKey); loadErr != nil || !ok {
		t.Fatalf("expected persisted checkpoint after failure, ok=%v err=%v", ok, loadErr)
	}

	// Second run resumes and skips batch 1.
	failSecond.Store(false)
	callCount.Store(0)
	res2, err := rt.RunBubbleRevision(t.Context(), settings, provider, "k", req, nil)
	if err != nil {
		t.Fatalf("second RunBubbleRevision err = %v", err)
	}
	if res2.ReusedBatchCount != 1 {
		t.Fatalf("expected 1 reused batch, got %d", res2.ReusedBatchCount)
	}
	if got := int(callCount.Load()); got != res2.TotalBatches-1 {
		t.Fatalf("expected %d LLM calls on resume, got %d", res2.TotalBatches-1, got)
	}
	if _, ok, loadErr := cpStore.Load(cpKey); loadErr != nil || ok {
		t.Fatalf("expected checkpoint cleared after completion, ok=%v err=%v", ok, loadErr)
	}
}

func TestRunBubbleRevisionCoreLocalDisconnectRecovery(t *testing.T) {
	const token = "core-token"
	var mu sync.Mutex
	var attempts, seenModels, seenAuth []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/local-llm/v1/chat/completions":
			var body struct {
				Model string `json:"model"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			attempt := r.Header.Get("Idempotency-Key")
			mu.Lock()
			attempts = append(attempts, attempt)
			seenModels = append(seenModels, body.Model)
			seenAuth = append(seenAuth, r.Header.Get("Authorization"))
			mu.Unlock()
			if hj, ok := w.(http.Hijacker); ok {
				if conn, _, err := hj.Hijack(); err == nil {
					_ = conn.Close()
					return
				}
			}
			http.Error(w, "disconnect failed", http.StatusInternalServerError)
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/local-llm/completions/"):
			id := strings.TrimPrefix(r.URL.Path, "/v1/local-llm/completions/")
			mu.Lock()
			known := slices.Contains(attempts, id)
			mu.Unlock()
			if !known {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"completed","response":{"choices":[{"message":{"content":"{\"ops\":[]}"}}]}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	var sb strings.Builder
	for range 12 {
		sb.WriteString("这是一段用来测试分批与断点续跑的较长叙事文字。\n")
	}
	settings := models.NewSettings()
	settings.StyleEditModel = "core-local/qwen2.5-14b"
	provider := testProviderForServer("https://cloud.example.invalid/v1")
	rt := NewProviderRuntime(nil)
	rt.SetRemoteCore(srv.URL, token, true)

	res, err := rt.RunBubbleRevision(t.Context(), settings, provider, "cloud-key", BubbleRevisionRequest{
		ProjectID:       "p1",
		MessageID:       "m1",
		VersionIndex:    0,
		VersionID:       "m1#0",
		Content:         sb.String(),
		Mode:            revision.ModeStyle,
		MaxInputTokens:  1500,
		MaxOutputTokens: 1024,
	}, nil)
	if err != nil {
		t.Fatalf("RunBubbleRevision err = %v", err)
	}
	if res.TotalBatches < 2 {
		t.Fatalf("TotalBatches = %d, want at least 2", res.TotalBatches)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(attempts) != res.TotalBatches {
		t.Fatalf("attempts = %v, want %d entries", attempts, res.TotalBatches)
	}
	for i, attempt := range attempts {
		want := fmt.Sprintf("%s-b%d", res.Identity.Key(), i)
		if attempt != want {
			t.Fatalf("attempt %d = %q, want %q", i, attempt, want)
		}
		if seenModels[i] != "qwen2.5-14b" {
			t.Fatalf("model %d = %q, want stripped local model", i, seenModels[i])
		}
		if seenAuth[i] != "Bearer "+token {
			t.Fatalf("auth %d = %q, want remote token", i, seenAuth[i])
		}
	}
}

func TestRunBubbleRevisionCoreLocal404Recovery(t *testing.T) {
	const token = "core-token"
	var mu sync.Mutex
	var attempts []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/local-llm/v1/chat/completions":
			attempt := r.Header.Get("Idempotency-Key")
			mu.Lock()
			attempts = append(attempts, attempt)
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"not_found"}`))
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/local-llm/completions/"):
			id := strings.TrimPrefix(r.URL.Path, "/v1/local-llm/completions/")
			mu.Lock()
			known := slices.Contains(attempts, id)
			mu.Unlock()
			if !known {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"completed","response":{"choices":[{"message":{"content":"{\"ops\":[]}"}}]}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	settings := models.NewSettings()
	settings.StyleEditModel = "core-local/qwen2.5-14b"
	provider := testProviderForServer("https://cloud.example.invalid/v1")
	rt := NewProviderRuntime(nil)
	rt.SetRemoteCore(srv.URL, token, true)

	res, err := rt.RunBubbleRevision(t.Context(), settings, provider, "cloud-key", BubbleRevisionRequest{
		ProjectID: "p1",
		MessageID: "m1",
		Content:   "他推开铁门。",
		Mode:      revision.ModeStyle,
	}, nil)
	if err != nil {
		t.Fatalf("RunBubbleRevision err = %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(attempts) != 1 || attempts[0] != res.Identity.Key()+"-b0" {
		t.Fatalf("attempts = %v, want [%s-b0]", attempts, res.Identity.Key())
	}
}
