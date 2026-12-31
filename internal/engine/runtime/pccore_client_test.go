package runtime

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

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
	req := BuildRemoteTranslationRequest("proj-1", "zh-CN", "Hello world.", "core-local/qwen2.5-14b", []string{"Hello world."}, []models.TranslationGlossaryEntry{
		{Source: "Lin", Target: "林渊", Enabled: &enabled},
		{Source: "Lin", Target: "重复", Enabled: &enabled},
		{Source: "Off", Target: "禁用", Enabled: &disabled},
	})
	if len(req.ClientID) != 64 || len(req.TranslationTerms) != 1 || req.TranslationTerms["Lin"] != "林渊" {
		t.Fatalf("unexpected request: %+v", req)
	}

	created, err := rt.CreateRemoteTranslationTask(ctx, cfg, req)
	if err != nil {
		t.Fatalf("CreateRemoteTranslationTask: %v", err)
	}
	if created.Total != 1 || created.Status != "running" {
		t.Fatalf("unexpected created task: %+v", created)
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
