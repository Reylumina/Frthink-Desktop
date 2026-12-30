package workflow

import (
	"strings"
	"testing"
	"unicode/utf8"

	"frthink/internal/core/models"
)

func TestBuildWritingPlanGenerateAndPatchMessages(t *testing.T) {
	longManuscript := strings.Repeat("甲", 6000)
	longPrevOutline := strings.Repeat("尾", 1000)
	enabled := true
	in := WritingPlanInput{
		SystemPrefix:     "系统前缀",
		Goal:             "林川在雨夜追踪黑衣人并揭露信件",
		TotalTargetWords: 8000,
		Manuscript:       longManuscript,
		Plans: []models.WritingPlan{
			{
				ID:               "prev",
				Title:            "序幕计划",
				Stages:           []models.WritingPlanStage{{Title: "起", Outline: "开场"}, {Title: "终", Outline: longPrevOutline}},
				ActiveStageIndex: 2,
				UpdatedAt:        models.Now(),
			},
		},
		Characters: []models.CharacterCard{
			{ID: "c1", Name: "林川", Aliases: []string{"阿川"}, Enabled: &enabled},
			{ID: "c2", Name: "路人甲", Enabled: &enabled},
		},
	}

	gen := BuildWritingPlanGenerateMessages(in)
	if len(gen) != 2 {
		t.Fatalf("len(gen) = %d, want 2", len(gen))
	}
	if !strings.Contains(gen[0].Content, "系统前缀") || !strings.Contains(gen[0].Content, "stages 为 2 至 20 个阶段") {
		t.Fatalf("unexpected generate system prompt: %s", gen[0].Content)
	}
	user := gen[1].Content
	if !strings.Contains(user, "目标字数：8000") || !strings.Contains(user, "前序计划收尾（以正文为准）：序幕计划 · ") {
		t.Fatalf("missing header or previous plan ending: %s", user)
	}
	if !strings.Contains(user, "出场人设（遵守动机、关系、边界和口吻）：") || !strings.Contains(user, `"林川"`) || strings.Contains(user, `"路人甲"`) {
		t.Fatalf("unexpected cast block: %s", user)
	}
	_, tailPart, ok := strings.Cut(user, "\n正文末尾：\n")
	if !ok {
		t.Fatal("missing 正文末尾 marker")
	}
	if got := utf8.RuneCountInString(strings.TrimSuffix(tailPart, "\n")); got != 5000 {
		t.Fatalf("manuscript tail runes = %d, want 5000", got)
	}

	existing := models.WritingPlan{
		ID:               "cur",
		Title:            "当前计划",
		Goal:             "目标",
		TotalTargetWords: 6000,
		Stages: []models.WritingPlanStage{
			{ID: "s1", Title: "起", Outline: "开场", WordSharePercent: 40},
			{ID: "s2", Title: "合", Outline: "收尾", WordSharePercent: 60},
		},
	}
	patch := BuildWritingPlanPatchMessages(in, existing, "把第二阶段改为反转收尾")
	if !strings.Contains(patch[1].Content, "原计划：") || !strings.Contains(patch[1].Content, "把第二阶段改为反转收尾") {
		t.Fatalf("unexpected patch user prompt: %s", patch[1].Content)
	}
	if !strings.HasPrefix(patch[1].Content, writingPlanPatchInstruction) {
		t.Fatal("patch user prompt must start with patch instruction")
	}
}

func TestParseWritingPlanResponseAndPatchValidation(t *testing.T) {
	raw := "<think>思考中</think>\n```json\n" + `{
		"title": "雨夜追踪",
		"goal": "揭露信件",
		"stages": [
			{"title": "起笔", "outline": "追逐", "wordSharePercent": "30%"},
			{"title": "", "outline": "反转", "wordSharePercent": 50},
			{"title": "收束", "outline": "停笔", "wordSharePercent": 40}
		]
	}` + "\n```"

	plan, err := ParseWritingPlanResponse(raw)
	if err != nil {
		t.Fatalf("ParseWritingPlanResponse: %v", err)
	}
	if plan.Title != "雨夜追踪" || len(plan.Stages) != 3 {
		t.Fatalf("unexpected plan: %+v", plan)
	}
	if plan.Stages[1].Title != models.WritingPlanUnnamedStageTitle {
		t.Fatalf("expected unnamed stage title fallback, got %q", plan.Stages[1].Title)
	}
	sum := 0
	for _, s := range plan.Stages {
		sum += s.WordSharePercent
	}
	if sum != 100 {
		t.Fatalf("normalized share sum = %d, want 100", sum)
	}

	existing := plan
	existing.ID = "fixed-id"
	existing.Enabled = true
	existing.TotalTargetWords = 9000

	badPatch := `{"title":"雨夜追踪","stages":[{"number":1,"title":"A","outline":"B","wordSharePercent":50},{"number":3,"title":"C","outline":"D","wordSharePercent":50}]}`
	if _, err := ParseWritingPlanPatchResponse(badPatch, existing); err == nil || !strings.Contains(err.Error(), "阶段编号不匹配") {
		t.Fatalf("expected numbering mismatch error, got %v", err)
	}

	goodPatch := `{"title":"雨夜追踪","stages":[{"number":1,"title":"A","outline":"B","wordSharePercent":40},{"number":2,"title":"C","outline":"D","wordSharePercent":60}]}`
	patched, err := ParseWritingPlanPatchResponse(goodPatch, existing)
	if err != nil {
		t.Fatalf("ParseWritingPlanPatchResponse: %v", err)
	}
	if patched.ID != "fixed-id" || !patched.Enabled || patched.TotalTargetWords != 9000 {
		t.Fatalf("existing metadata lost: %+v", patched)
	}
}
