package runtime

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"frthink/internal/core/models"
)

func TestAssembleChatPromptMountsStyleSkillBlock(t *testing.T) {
	settings := models.NewSettings()
	settings.StyleLibrary = models.StyleLibrary{
		Skills: []models.StyleSkill{
			{
				ID:            "cold-prose",
				Name:          "冷峻白描",
				Enabled:       true,
				SkillPrompt:   "多用短句推进动作，克制形容词。",
				AvoidPatterns: []string{"强行升华"},
				Examples: []models.StyleExample{
					{Title: "动作示例", Original: "他很紧张。", Styled: "指节抵住桌沿，白了一片。", Features: []string{"外化情绪"}},
				},
			},
			{
				ID:          "disabled-style",
				Name:        "禁用文风",
				Enabled:     false,
				SkillPrompt: "不应进入提示词",
			},
		},
	}

	// Selected per-book enabled style skill mounts as skill:style:<id>.
	assembled := AssembleChatPrompt(PromptInputs{
		ProjectID:            "book-1",
		SelectedStyleSkillID: "cold-prose",
		Settings:             settings,
		BodyText:             "雨夜石阶。",
		History:              []models.ChatMessage{models.NewChatMessage(models.RoleUser, "继续")},
	})
	if !slices.Contains(assembled.SourceIDs, "skill:style:cold-prose") {
		t.Fatalf("expected skill:style:cold-prose in SourceIDs, got %v", assembled.SourceIDs)
	}
	if len(assembled.Messages) == 0 || !strings.Contains(assembled.Messages[0].Content, "多用短句推进动作") {
		t.Fatalf("expected style skill prompt in assembled system message, got %#v", assembled.Messages)
	}

	// Disabled style skill must not mount.
	disabled := AssembleChatPrompt(PromptInputs{
		ProjectID:            "book-1",
		SelectedStyleSkillID: "disabled-style",
		Settings:             settings,
		BodyText:             "雨夜石阶。",
		History:              []models.ChatMessage{models.NewChatMessage(models.RoleUser, "继续")},
	})
	if slices.Contains(disabled.SourceIDs, "skill:style:disabled-style") {
		t.Fatalf("disabled style skill should not appear in SourceIDs: %v", disabled.SourceIDs)
	}
}

func TestRunStyleLearningUsesCheckpointStoreAndRoleModel(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch calls.Add(1) {
		case 1:
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"name\":\"极简短句\",\"summary\":\"克制\",\"tags\":[\"短句\"],\"analysis\":{\"vocabulary\":\"动词\",\"syntax\":\"短\",\"rhythm\":\"紧\",\"rhetoric\":\"白描\",\"description\":\"实写\",\"language_quality\":\"冷\",\"tone\":\"平\",\"punctuation\":\"短\"},\"exclusions\":[]}"}}]}`))
		case 2:
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"skill_prompt\":\"用动作替代情绪直述。\",\"avoid_patterns\":[\"空洞形容\"]}"}}]}`))
		default:
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"examples\":[{\"original\":\"a\",\"styled\":\"b\",\"features\":[\"f\"]},{\"original\":\"c\",\"styled\":\"d\",\"features\":[\"f\"]},{\"original\":\"e\",\"styled\":\"g\",\"features\":[\"f\"]}]}"}}]}`))
		}
	}))
	defer srv.Close()

	settings := models.NewSettings()
	settings.StyleEditModel = "custom-style-model"
	provider := testProviderForServer(srv.URL)
	cpStore := NewCheckpointStore[models.StyleCheckpoint](t.TempDir())
	rt := NewProviderRuntime(nil)

	skill, cp, err := rt.RunStyleLearning(t.Context(), settings, provider, "k", "task-1", "样本正文", cpStore, nil)
	if err != nil {
		t.Fatalf("RunStyleLearning err = %v", err)
	}
	if skill.Name != "极简短句" || cp.Completed != 3 {
		t.Fatalf("unexpected skill/cp: %#v / %#v", skill, cp)
	}
	if _, ok, err := cpStore.Load("task-1"); err != nil || ok {
		t.Fatalf("expected checkpoint deleted after success, ok=%v err=%v", ok, err)
	}
}
