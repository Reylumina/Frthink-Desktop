package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
)

func TestBaselineStyleStringArrayFields(t *testing.T) {
	t.Run("analyze trims tags and returns nonnil missing exclusions", checkStyleAnalyzeTagsAndExclusions)
	t.Run("analyze requires tags array", checkStyleAnalyzeErrors)
	t.Run("skill missing avoid_patterns serializes as array", checkStyleSkillMissingAvoidPatterns)
	t.Run("skill trims explicit avoid_patterns", checkStyleSkillExplicitAvoidPatterns)
}

func checkStyleAnalyzeTagsAndExclusions(t *testing.T) {
	raw := `{"name":"清冷","summary":"短句","tags":[" 冷 ","", "硬"],"analysis":{"tone":"克制"}}`
	parts, exclusions, err := ParseStyleAnalyzePart(raw)
	if err != nil {
		t.Fatalf("ParseStyleAnalyzePart error = %v", err)
	}
	if string(parts["tags"]) != `["冷","硬"]` {
		t.Fatalf("tags = %s", parts["tags"])
	}
	if exclusions == nil || len(exclusions) != 0 {
		t.Fatalf("exclusions = %#v, want non-nil empty slice", exclusions)
	}
}

func checkStyleAnalyzeErrors(t *testing.T) {
	raw := `{"name":"清冷","summary":"短句","analysis":{"tone":"克制"}}`
	if _, _, err := ParseStyleAnalyzePart(raw); !errors.Is(err, ErrStyleJSONIncomplete) {
		t.Fatalf("missing tags error = %v", err)
	}
	if _, _, err := ParseStyleAnalyzePart(`{"name":"清冷","summary":"短句","tags":"冷","analysis":{"tone":"克制"}}`); !errors.Is(err, ErrStyleJSONArray) {
		t.Fatalf("bad tags error = %v", err)
	}
}

func checkStyleSkillMissingAvoidPatterns(t *testing.T) {
	parts, err := ParseStyleSkillPart(`{"skill_prompt":"多用短句，少用形容词，保持冷峻克制的节奏。"}`)
	if err != nil {
		t.Fatalf("ParseStyleSkillPart error = %v", err)
	}
	if string(parts["avoid_patterns"]) != `[]` {
		t.Fatalf("avoid_patterns = %s, want []", parts["avoid_patterns"])
	}
	var avoid []string
	if err := json.Unmarshal(parts["avoid_patterns"], &avoid); err != nil || avoid == nil {
		t.Fatalf("avoid_patterns decoded = %#v, err = %v", avoid, err)
	}
}

func checkStyleSkillExplicitAvoidPatterns(t *testing.T) {
	parts, err := ParseStyleSkillPart(`{"skill_prompt":"多用短句，少用形容词，保持冷峻克制的节奏。","avoid_patterns":["  但是 ",""]}`)
	if err != nil {
		t.Fatalf("ParseStyleSkillPart error = %v", err)
	}
	if string(parts["avoid_patterns"]) != `["但是"]` {
		t.Fatalf("avoid_patterns = %s", parts["avoid_patterns"])
	}
}

func TestBaselineSanitizeStyleCheckpoint(t *testing.T) {
	t.Run("nil checkpoint normalizes", checkStyleCheckpointNil)
	t.Run("rejects out of range completed", checkStyleCheckpointRange)
	t.Run("keeps valid guidance and copies checkpoint", checkStyleCheckpointValid)
	t.Run("rolls back missing or vague guidance", checkStyleCheckpointRollback)
}

func checkStyleCheckpointNil(t *testing.T) {
	got, rolledBack, err := SanitizeStyleCheckpoint(nil)
	if err != nil || rolledBack {
		t.Fatalf("SanitizeStyleCheckpoint(nil) = rolledBack %v, err %v", rolledBack, err)
	}
	if got.Parts == nil || got.Exclusions == nil || got.ResultID == "" {
		t.Fatalf("normalized nil checkpoint = %+v", got)
	}
}

func checkStyleCheckpointRange(t *testing.T) {
	for _, completed := range []int{-1, 4} {
		if _, _, err := SanitizeStyleCheckpoint(&models.StyleCheckpoint{Completed: completed}); err == nil {
			t.Fatalf("completed=%d returned nil error", completed)
		}
	}
}

func checkStyleCheckpointValid(t *testing.T) {
	cp := &models.StyleCheckpoint{
		Completed:  2,
		Parts:      map[string]json.RawMessage{"skill_prompt": json.RawMessage(`"多用短句，少用形容词，保持冷峻克制的节奏。"`), "other": json.RawMessage(`true`)},
		Exclusions: []string{"旧词"},
	}
	got, rolledBack, err := SanitizeStyleCheckpoint(cp)
	if err != nil || rolledBack {
		t.Fatalf("SanitizeStyleCheckpoint(valid) = rolledBack %v, err %v", rolledBack, err)
	}
	if got.Completed != 2 || string(got.Parts["other"]) != "true" || len(got.Exclusions) != 1 {
		t.Fatalf("sanitized checkpoint = %+v", got)
	}
	got.Exclusions[0] = "变体"
	if cp.Exclusions[0] != "旧词" {
		t.Fatalf("checkpoint exclusions alias input: %+v", cp.Exclusions)
	}
}

func checkStyleCheckpointRollback(t *testing.T) {
	for _, prompt := range []string{"", "语言优美"} {
		cp := &models.StyleCheckpoint{
			Completed: 2,
			Parts: map[string]json.RawMessage{
				"skill_prompt":   json.RawMessage(mustJSON(t, prompt)),
				"avoid_patterns": json.RawMessage(`["但是"]`),
				"examples":       json.RawMessage(`[]`),
				"analyze":        json.RawMessage(`{"name":"清冷"}`),
			},
		}
		got, rolledBack, err := SanitizeStyleCheckpoint(cp)
		if err != nil || !rolledBack || got.Completed != 1 {
			t.Fatalf("SanitizeStyleCheckpoint(%q) = completed %d, rolledBack %v, err %v", prompt, got.Completed, rolledBack, err)
		}
		for _, key := range []string{"skill_prompt", "avoid_patterns", "examples"} {
			if _, ok := got.Parts[key]; ok {
				t.Fatalf("rollback kept %q", key)
			}
		}
		if string(got.Parts["analyze"]) != `{"name":"清冷"}` {
			t.Fatalf("rollback changed analyze part: %s", got.Parts["analyze"])
		}
	}
}

func mustJSON(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("json.Marshal(%v) error = %v", value, err)
	}
	return string(data)
}

type baselineStyleLLM struct {
	responses []string
	calls     int
}

func (c *baselineStyleLLM) Complete(context.Context, llm.Request) (string, error) {
	if c.calls >= len(c.responses) {
		return "", errors.New("unexpected completion")
	}
	response := c.responses[c.calls]
	c.calls++
	return response, nil
}

func (c *baselineStyleLLM) Stream(context.Context, llm.Request) <-chan llm.Event {
	return nil
}

func (c *baselineStyleLLM) CompleteToolCall(context.Context, llm.Request) ([]models.LLMToolCall, error) {
	return nil, nil
}

func (c *baselineStyleLLM) ListModels(context.Context) ([]string, error) { return nil, nil }

func (c *baselineStyleLLM) TestConnection(context.Context) error { return nil }

func TestBaselineRunStyleLearningPipeline(t *testing.T) {
	client := &baselineStyleLLM{responses: []string{
		`{"name":"清冷","summary":"短句","tags":[" 冷 "],"analysis":{"tone":"克制"},"exclusions":["旧名"]}`,
		`{"skill_prompt":"多用短句，少用形容词，保持冷峻克制的节奏。","avoid_patterns":[" 避免 "]}`,
		`{"examples":[{"original":"一","styled":"甲"},{"original":"二","styled":"乙"},{"original":"三","styled":"丙"}]}`,
	}}
	var reports []string
	var saves []int
	skill, cp, err := RunStyleLearning(t.Context(), StyleLearningOptions{
		Client:     client,
		Model:      "model",
		SourceText: "原文内容",
		OnStage: func(stage string, done, total int, _ models.StyleCheckpoint) {
			reports = append(reports, fmt.Sprintf("%s:%d/%d", stage, done, total))
		},
		SaveCheckpoint: func(cp models.StyleCheckpoint) error {
			saves = append(saves, cp.Completed)
			return nil
		},
	})
	if err != nil {
		t.Fatalf("RunStyleLearning error = %v", err)
	}
	if cp.Completed != 3 || skill.Name != "清冷" || skill.SkillPrompt != "多用短句，少用形容词，保持冷峻克制的节奏。" ||
		!slices.Equal(skill.AvoidPatterns, []string{"避免"}) || len(skill.Examples) != 3 ||
		skill.SourceHash != models.SHA256Hex("原文内容") {
		t.Fatalf("skill = %+v, checkpoint = %+v", skill, cp)
	}
	wantReports := []string{"analyze:1/3", "skill:2/3", "examples:3/3"}
	if !slices.Equal(reports, wantReports) || !slices.Equal(saves, []int{1, 2, 3}) {
		t.Fatalf("reports = %v, saves = %v", reports, saves)
	}
}

func TestBaselineCollectRereadTargets(t *testing.T) {
	results := []models.WorldRefreshPayload{
		{
			Unresolved: models.WorldStringList{" 疑一 ", "", "疑一", "疑二"},
			Characters: []models.WorldRefreshCharacter{{Name: "甲"}, {Name: "乙", Identity: "有"}, {Name: " 丙 "}},
		},
		{
			Unresolved: models.WorldStringList{"疑三", "疑四"},
			Characters: []models.WorldRefreshCharacter{{Name: "丁", Personality: "有"}, {Name: "戊"}},
		},
	}
	questions, incomplete := collectRereadTargets(results)
	if !slices.Equal(questions, []string{"疑一", "疑二", "疑三"}) ||
		!slices.Equal(incomplete, []string{"甲", "丙", "戊"}) {
		t.Fatalf("collectRereadTargets() = (%v, %v)", questions, incomplete)
	}
}

func TestBaselineMergeMaterialPlotEvents(t *testing.T) {
	world := models.WorldBook{Events: []models.EventCard{
		{ID: "e1", Title: "事件一", Scene: "旧场景", Characters: []string{"旧人"}},
	}}
	raw := `[{"title":" 事件一 ","scene":"场景","characters":["甲"," 甲 ","乙"],"development":"发展"},{"title":"新事件","cause":"起因"}]`
	added, err := mergeMaterialPlotEvents(&world, raw)
	if err != nil || added != 1 || len(world.Events) != 2 {
		t.Fatalf("mergeMaterialPlotEvents() = added %d, err %v, events %+v", added, err, world.Events)
	}
	first := world.Events[0]
	if first.Scene != "旧场景\n场景" || first.Development != "发展" ||
		!slices.Equal(first.Characters, []string{"旧人", "甲", "乙"}) {
		t.Fatalf("merged event = %+v", first)
	}
	if world.Events[1].Title != "新事件" || world.Events[1].Cause != "起因" {
		t.Fatalf("new event = %+v", world.Events[1])
	}
	if added, err := mergeMaterialPlotEvents(&world, "[NO_ADDITIONS]"); err != nil || added != 0 {
		t.Fatalf("no-additions merge = (%d, %v)", added, err)
	}
}

func TestBaselineApplyCharacterDedupeGroups(t *testing.T) {
	world := models.WorldBook{Characters: []models.CharacterCard{
		{ID: "a", Name: "甲", Identity: "一", Aliases: []string{"x"}},
		{ID: "b", Name: "乙", Identity: "二"},
		{ID: "c", Name: "丙", Identity: "三"},
		{ID: "d", Name: "丁", Identity: "四"},
	}}
	applyCharacterDedupeGroups(&world, []dedupeGroup{
		{CandidateIndexes: []int{0, 1}, ExistingID: "b", Aliases: []string{"Z"}},
		{CandidateIndexes: []int{1, 2, 3}},
	})
	if len(world.Characters) != 1 || world.Characters[0].ID != "b" ||
		world.Characters[0].Identity != "二\n一\n三\n四" ||
		!slices.Equal(world.Characters[0].Aliases, []string{"Z", "甲", "x", "丙", "丁"}) {
		t.Fatalf("deduped characters = %+v", world.Characters)
	}
}

func TestBaselineParseWritingPlanJSON(t *testing.T) {
	plan, err := ParseWritingPlan(`{"title":" 标题 ","goal":" 目标 ","stages":[{"title":" 一 ","outline":"纲一","wordSharePercent":"20%"},{"outline":"纲二","wordSharePercent":80}]}`)
	if err != nil {
		t.Fatalf("ParseWritingPlan error = %v", err)
	}
	if plan.Title != "标题" {
		t.Fatalf("plan title = %q", plan.Title)
	}
	if plan.Goal != "目标" {
		t.Fatalf("plan goal = %q", plan.Goal)
	}
	if len(plan.Stages) != 2 {
		t.Fatalf("plan = %+v", plan)
	}
	if plan.Stages[0].Title != "一" {
		t.Fatalf("first title = %q", plan.Stages[0].Title)
	}
	if plan.Stages[1].Title != models.WritingPlanUnnamedStageTitle {
		t.Fatalf("second title = %q", plan.Stages[1].Title)
	}
	if plan.Stages[0].WordSharePercent != 20 {
		t.Fatalf("first share = %d", plan.Stages[0].WordSharePercent)
	}
	if plan.Stages[1].WordSharePercent != 80 {
		t.Fatalf("second share = %d", plan.Stages[1].WordSharePercent)
	}
	if _, err := ParseWritingPlan("   "); err == nil {
		t.Fatal("empty plan returned nil error")
	}
}

func TestBaselineParseWritingPlanFallback(t *testing.T) {
	fallback, err := ParseWritingPlan("第一行\n# 忽略\n第二行")
	if err != nil {
		t.Fatalf("fallback plan = %+v, err = %v", fallback, err)
	}
	if len(fallback.Stages) != 2 {
		t.Fatalf("fallback stages = %+v", fallback.Stages)
	}
	if fallback.Stages[0].Outline != "第一行" {
		t.Fatalf("first outline = %q", fallback.Stages[0].Outline)
	}
	if fallback.Stages[1].Outline != "第二行" {
		t.Fatalf("second outline = %q", fallback.Stages[1].Outline)
	}
	if fallback.Stages[0].Title != "阶段 1" {
		t.Fatalf("first title = %q", fallback.Stages[0].Title)
	}
	if _, err := ParseWritingPlan("   "); err == nil || !strings.Contains(err.Error(), "不完整") {
		t.Fatalf("invalid plan error = %v", err)
	}
}
