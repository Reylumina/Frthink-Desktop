package runtime

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/engine/workspace"
)

func TestRemoteCoreClientMethods(t *testing.T) {
	const token = "0123456789abcdef0123456789abcdef"
	var mu sync.Mutex
	tasks := map[string]TranslationTask{}
	var lastAuth string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		lastAuth = r.Header.Get("Authorization")
		mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer "+token {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/health":
			_ = json.NewEncoder(w).Encode(map[string]string{
				"status":   "ok",
				"service":  "frthink-pc-core",
				"version":  "0.5.46",
				"protocol": "frthink-agent-connection-v1",
			})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/distillation/capabilities":
			_ = json.NewEncoder(w).Encode(models.DistillationCapabilities{
				Model:   "qwen2.5-14b",
				Backend: "frthink-desktop-core",
			})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/local-llm/v1/models":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []map[string]string{
					{"id": "qwen2.5-14b"},
					{"id": "core-local/qwen2.5-14b"},
					{"id": "core-local/deepseek-r1"},
				},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/translations/tasks":
			var req TranslationTaskRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			task := TranslationTask{
				ID:        strings.Repeat("a", 64),
				ClientID:  req.ClientID,
				ProjectID: req.ProjectID,
				Target:    req.Target,
				Model:     req.Model,
				Status:    "running",
				Completed: 0,
				Total:     req.StartIndex + len(req.Chunks),
				Segments:  []TranslationSegment{},
			}
			mu.Lock()
			tasks[task.ID] = task
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(task)
		case r.Method == http.MethodGet && r.URL.Path == "/v1/translations/tasks":
			mu.Lock()
			out := make([]TranslationTask, 0, len(tasks))
			for _, tk := range tasks {
				out = append(out, tk)
			}
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"tasks": out})
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/translations/tasks/"):
			id := strings.TrimPrefix(r.URL.Path, "/v1/translations/tasks/")
			mu.Lock()
			tk := tasks[id]
			tk.Completed = 1
			tk.Status = "completed"
			tk.Segments = []TranslationSegment{{Index: 0, Text: "你好世界。"}}
			tasks[id] = tk
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(tk)
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/pause"):
			id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/v1/translations/tasks/"), "/pause")
			mu.Lock()
			tk := tasks[id]
			tk.Status = "paused"
			tasks[id] = tk
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(tk)
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/resume"):
			id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/v1/translations/tasks/"), "/resume")
			mu.Lock()
			tk := tasks[id]
			tk.Status = "running"
			tasks[id] = tk
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(tk)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cfg := workspace.RemoteCoreConfig{BaseURL: srv.URL, Token: token, Enabled: true}
	var rt *ProviderRuntime
	ctx := t.Context()

	status, err := rt.TestRemoteCore(ctx, cfg)
	if err != nil {
		t.Fatalf("TestRemoteCore: %v", err)
	}
	if status.Status != "ok" || status.Capabilities.Model != "qwen2.5-14b" {
		t.Fatalf("unexpected status: %+v", status)
	}
	if lastAuth != "Bearer "+token {
		t.Fatalf("unexpected auth header: %q", lastAuth)
	}

	modelsList, err := rt.ListRemoteLocalModels(ctx, cfg)
	if err != nil {
		t.Fatalf("ListRemoteLocalModels: %v", err)
	}
	wantModels := []string{"core-local/qwen2.5-14b", "core-local/deepseek-r1"}
	if !slices.Equal(modelsList, wantModels) {
		t.Fatalf("models = %v, want %v", modelsList, wantModels)
	}

	enabled := true
	disabled := false
	req := BuildRemoteTranslationRequest("owner-1", "proj-1", "zh-CN", "Hello world.", "core-local/qwen2.5-14b", 0, []string{"Hello world."}, []models.TranslationGlossaryEntry{
		{Source: "Lin", Target: "林渊", Enabled: &enabled},
		{Source: "Lin", Target: "重复", Enabled: &enabled},
		{Source: "Off", Target: "禁用", Enabled: &disabled},
		{Source: strings.Repeat("x", 65), Target: "太长", Enabled: &enabled},
		{Source: "Bad\x00Key", Target: "控制字符", Enabled: &enabled},
	})
	wantSourceHash := models.ContentHash("Hello world.")
	wantProjectID := models.ManagedTranslationProjectID("owner-1", "proj-1")
	wantClientID := models.ManagedTranslationClientID("owner-1", "proj-1", "zh-CN", wantSourceHash, "core-local/qwen2.5-14b", 0)
	if req.ProjectID != wantProjectID || req.ClientID != wantClientID {
		t.Fatalf("hash mismatch: got project=%s client=%s, want project=%s client=%s", req.ProjectID, req.ClientID, wantProjectID, wantClientID)
	}
	if len(req.TranslationTerms) != 1 || req.TranslationTerms["Lin"] != "林渊" {
		t.Fatalf("unexpected glossary terms: %+v", req.TranslationTerms)
	}

	// Empty owner defaults to "local".
	defaultOwnerReq := BuildRemoteTranslationRequest("", "proj-1", "zh-CN", "Hello world.", "core-local/qwen2.5-14b", 2, []string{"Hello world."}, nil)
	if defaultOwnerReq.ProjectID != models.ManagedTranslationProjectID("local", "proj-1") ||
		defaultOwnerReq.ClientID != models.ManagedTranslationClientID("local", "proj-1", "zh-CN", wantSourceHash, "core-local/qwen2.5-14b", 2) {
		t.Fatalf("default owner hash mismatch: %+v", defaultOwnerReq)
	}

	created, err := rt.CreateRemoteTranslationTask(ctx, cfg, req)
	if err != nil {
		t.Fatalf("CreateRemoteTranslationTask: %v", err)
	}
	if created.Total != 1 || created.Status != "running" {
		t.Fatalf("unexpected created task: %+v", created)
	}

	fetched, err := rt.GetRemoteTranslationTask(ctx, cfg, created.ID, 0, 16)
	if err != nil || fetched.Status != "completed" || len(fetched.Segments) != 1 || fetched.Segments[0].Text != "你好世界。" {
		t.Fatalf("GetRemoteTranslationTask: %+v err=%v", fetched, err)
	}

	listed, err := rt.ListRemoteTranslationTasks(ctx, cfg)
	if err != nil || len(listed) != 1 {
		t.Fatalf("ListRemoteTranslationTasks: len=%d err=%v", len(listed), err)
	}

	paused, err := rt.PauseRemoteTranslationTask(ctx, cfg, created.ID)
	if err != nil || paused.Status != "paused" {
		t.Fatalf("PauseRemoteTranslationTask: %+v err=%v", paused, err)
	}

	resumed, err := rt.ResumeRemoteTranslationTask(ctx, cfg, created.ID)
	if err != nil || resumed.Status != "running" {
		t.Fatalf("ResumeRemoteTranslationTask: %+v err=%v", resumed, err)
	}
}

func TestRemoteCoreValidation(t *testing.T) {
	var rt *ProviderRuntime
	if _, err := rt.TestRemoteCore(t.Context(), workspace.RemoteCoreConfig{}); err == nil {
		t.Fatalf("expected error for empty url")
	}
	if _, err := rt.ListRemoteLocalModels(t.Context(), workspace.RemoteCoreConfig{BaseURL: "ftp://example.com"}); err == nil {
		t.Fatalf("expected error for invalid scheme")
	}
}

func TestCoreLocalModelRouting(t *testing.T) {
	const token = "0123456789abcdef0123456789abcdef"
	var gotAuth, gotPath, gotModel string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		var body struct {
			Model string `json:"model"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		gotModel = body.Model
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "chatcmpl-1",
			"choices": []map[string]any{{
				"message":       map[string]any{"role": "assistant", "content": "local reply"},
				"finish_reason": "stop",
			}},
		})
	}))
	defer srv.Close()

	rt := NewProviderRuntime(nil)
	prov := models.ProviderSetting{Kind: models.ProviderOpenAICompatible, BaseURL: "https://example.invalid/v1"}
	client := rt.NewClient(prov, "cloud-key")

	// Disabled / unconfigured core-local model fails cleanly.
	llmReq := llm.NewRequest("core-local/qwen2.5-14b", []models.LLMMessage{{Role: "user", Content: "hi"}})
	llmReq.Stream = false
	if _, err := client.Complete(t.Context(), llmReq); err == nil {
		t.Fatal("expected error when remote core is disabled")
	}

	rt.SetRemoteCore(srv.URL, token, true)
	reply, err := client.Complete(t.Context(), llmReq)
	if err != nil {
		t.Fatalf("core-local Complete: %v", err)
	}
	if reply != "local reply" || gotAuth != "Bearer "+token || gotPath != "/v1/local-llm/v1/chat/completions" || gotModel != "qwen2.5-14b" {
		t.Fatalf("unexpected routing: reply=%q auth=%q path=%q model=%q", reply, gotAuth, gotPath, gotModel)
	}
}
