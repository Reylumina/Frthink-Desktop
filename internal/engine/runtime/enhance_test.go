package runtime

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"frthink/internal/core/enhance"
	"frthink/internal/core/models"
)

func TestRunEnhancedWritingRoleRoutingAndSceneDraftHeader(t *testing.T) {
	type capturedReq struct {
		Model      string
		SceneDraft string
		Content    string
	}
	var mu sync.Mutex
	var captured []capturedReq

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model    string              `json:"model"`
			Messages []models.LLMMessage `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		content := ""
		if len(body.Messages) > 0 {
			content = body.Messages[0].Content
		}
		mu.Lock()
		captured = append(captured, capturedReq{
			Model:      body.Model,
			SceneDraft: r.Header.Get("X-Scene-Draft"),
			Content:    content,
		})
		mu.Unlock()

		reply := "[]"
		switch {
		case strings.Contains(content, "完全代入"):
			reply = "沈青心想：先不动声色。"
		case strings.Contains(content, "筛选与本场最相关"):
			reply = "客栈夜雨线索"
		case strings.Contains(content, "只写简短场景提纲"):
			reply = "1. 推门 2. 落座"
		case r.Header.Get("X-Scene-Draft") == "1":
			reply = "沈青推开木门，檐下雨水顺着斗笠滴落。"
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{
					"message":       map[string]any{"role": "assistant", "content": reply},
					"finish_reason": "stop",
				},
			},
		})
	}))
	defer srv.Close()

	provider := models.ProviderSetting{
		ID:      "p1",
		Kind:    models.ProviderOpenAICompatible,
		BaseURL: srv.URL,
		Model:   "model-default",
	}
	settings := models.AppSettings{
		PrimaryModel:       "model-primary",
		StructureEditModel: "model-structure",
		StyleEditModel:     "model-style",
		RoleplayModel:      "model-roleplay",
	}
	rt := NewProviderRuntime(nil)
	res, err := rt.RunEnhancedWriting(t.Context(), settings, provider, "test-key", enhance.Input{
		Mode:            enhance.ModeCreative,
		UserPrompt:      "写沈青进客栈",
		WorldSummary:    "风雪客栈",
		MentionText:     "沈青",
		Characters:      []models.CharacterCard{{ID: "c1", Name: "沈青"}},
		AIReviewEnabled: true,
	}, nil)
	if err != nil {
		t.Fatalf("RunEnhancedWriting error: %v", err)
	}
	if res.WritingModel != "model-primary" {
		t.Errorf("WritingModel = %q, want model-primary", res.WritingModel)
	}
	if len(res.NPCNotes) != 1 {
		t.Errorf("len(NPCNotes) = %d, want 1", len(res.NPCNotes))
	}

	var sawStructure, sawRoleplay, sawDraftWithHeader, sawStyle bool
	for _, req := range captured {
		switch {
		case req.Model == "model-structure":
			sawStructure = true
		case req.Model == "model-roleplay":
			sawRoleplay = true
		case req.Model == "model-primary" && req.SceneDraft == "1":
			sawDraftWithHeader = true
		case req.Model == "model-style":
			sawStyle = true
		}
	}
	if !sawStructure {
		t.Error("expected StructureEdit role model to be called")
	}
	if !sawRoleplay {
		t.Error("expected Roleplay role model to be called")
	}
	if !sawDraftWithHeader {
		t.Error("expected Primary role model with X-Scene-Draft: 1 header on draft")
	}
	if !sawStyle {
		t.Error("expected StyleEdit role model to be called")
	}
}
