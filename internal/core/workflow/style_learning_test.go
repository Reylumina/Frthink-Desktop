package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
)

type fakeStyleLLM struct {
	replies []string
	idx     int
	reqs    []llm.Request
}

func (f *fakeStyleLLM) Complete(_ context.Context, req llm.Request) (string, error) {
	f.reqs = append(f.reqs, req)
	if f.idx >= len(f.replies) {
		return "", errors.New("unexpected llm call")
	}
	r := f.replies[f.idx]
	f.idx++
	return r, nil
}

func (f *fakeStyleLLM) CompleteToolCall(context.Context, llm.Request) ([]models.LLMToolCall, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeStyleLLM) Stream(context.Context, llm.Request) <-chan llm.Event {
	return nil
}

func (f *fakeStyleLLM) ListModels(context.Context) ([]string, error) {
	return nil, nil
}

func (f *fakeStyleLLM) TestConnection(context.Context) error {
	return nil
}

func TestSampleStyleSourceText(t *testing.T) {
	short := strings.Repeat("风", 3000)
	got, sampled := SampleStyleSourceText(short)
	if sampled || got != short {
		t.Fatalf("expected 3000 runes not to be sampled, sampled=%v len=%d", sampled, len([]rune(got)))
	}

	head := strings.Repeat("甲", 2000)
	mid := strings.Repeat("乙", 500)
	tail := strings.Repeat("丙", 1000)
	got, sampled = SampleStyleSourceText(head + mid + tail)
	if !sampled {
		t.Fatal("expected >3000 runes to be sampled")
	}
	want := head + StyleSamplingEllipsis + tail
	if got != want {
		t.Fatalf("sampled text mismatch: got len=%d want len=%d", len([]rune(got)), len([]rune(want)))
	}
	if !strings.Contains(got, "[...省略中段...]") {
		t.Fatal("missing ellipsis marker")
	}
}

func TestValidateStyleGuidance(t *testing.T) {
	for _, bad := range []string{"", "   ", "语言优美", "描写细腻。", "语言优美、描写细腻！"} {
		if err := ValidateStyleGuidance(bad); !errors.Is(err, ErrStyleGuidanceVague) {
			t.Fatalf("ValidateStyleGuidance(%q) = %v, want ErrStyleGuidanceVague", bad, err)
		}
	}
	if err := ValidateStyleGuidance("多用短句推进动作，减少抽象心理总结。"); err != nil {
		t.Fatalf("unexpected error for concrete guidance: %v", err)
	}
}

func TestParseStyleJSONObjectErrorsAndArrayWrap(t *testing.T) {
	if _, err := ParseStyleJSONObject("   ", ""); !errors.Is(err, ErrStyleJSONIncomplete) {
		t.Fatalf("empty input err = %v, want ErrStyleJSONIncomplete", err)
	}
	if _, err := ParseStyleJSONObject("```json\n{not json}\n```", ""); !errors.Is(err, ErrStyleJSONFormat) {
		t.Fatalf("bad json err = %v, want ErrStyleJSONFormat", err)
	}
	if _, err := ParseStyleJSONObject(`"just a string"`, ""); !errors.Is(err, ErrStyleJSONType) {
		t.Fatalf("string json err = %v, want ErrStyleJSONType", err)
	}
	if _, err := ParseStyleJSONObject(`[1,2,3]`, ""); !errors.Is(err, ErrStyleJSONType) {
		t.Fatalf("array without wrap err = %v, want ErrStyleJSONType", err)
	}
	obj, err := ParseStyleJSONObject("```JSON\n[{\"original\":\"a\",\"styled\":\"b\",\"features\":[\"c\"]}]\n```", "examples")
	if err != nil {
		t.Fatalf("array wrap err = %v", err)
	}
	if _, ok := obj["examples"]; !ok {
		t.Fatalf("expected examples key, got %v", obj)
	}
}

func TestSanitizeStyleCheckpointRollbackOnVagueGuidance(t *testing.T) {
	rawName, _ := json.Marshal("冷峻白描")
	rawPrompt, _ := json.Marshal("语言优美、描写细腻")
	rawAvoid, _ := json.Marshal([]string{"副词堆砌"})
	rawEx, _ := json.Marshal([]models.StyleExample{{Original: "a", Styled: "b"}})
	cp := &models.StyleCheckpoint{
		Completed: 2,
		ResultID:  "res-123",
		Parts: map[string]json.RawMessage{
			"name":           rawName,
			"skill_prompt":   rawPrompt,
			"avoid_patterns": rawAvoid,
			"examples":       rawEx,
		},
		Exclusions: []string{"林深"},
	}
	next, rolledBack, err := SanitizeStyleCheckpoint(cp)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !rolledBack || next.Completed != 1 {
		t.Fatalf("expected rollback to completed=1, got rolledBack=%v completed=%d", rolledBack, next.Completed)
	}
	if _, ok := next.Parts["skill_prompt"]; ok {
		t.Fatal("expected skill_prompt to be removed on rollback")
	}
	if _, ok := next.Parts["avoid_patterns"]; ok {
		t.Fatal("expected avoid_patterns to be removed on rollback")
	}
	if _, ok := next.Parts["examples"]; ok {
		t.Fatal("expected examples to be removed on rollback")
	}
	if next.ResultID != "res-123" || len(next.Exclusions) != 1 || next.Exclusions[0] != "林深" {
		t.Fatalf("expected resultId and exclusions preserved, got %#v", next)
	}
	if _, _, err := SanitizeStyleCheckpoint(&models.StyleCheckpoint{Completed: 4}); err == nil {
		t.Fatal("expected error for completed > 3")
	}
}

func TestRunStyleLearningFullAndResumed(t *testing.T) {
	client := &fakeStyleLLM{
		replies: []string{
			"```json\n{\"name\":\"冷峻短句\",\"summary\":\"克制白描\",\"tags\":[\"短句\",\"冷峻\"],\"analysis\":{\"vocabulary\":\"动词为主\",\"syntax\":\"短句\",\"rhythm\":\"急促\",\"rhetoric\":\"白描\",\"description\":\"聚焦动作\",\"language_quality\":\"冷硬\",\"tone\":\"克制\",\"punctuation\":\"多句号\"},\"exclusions\":[\"陈砚\"]}\n```",
			`{"skill_prompt":"使用短句推进场景，用具体动作替代情绪词。","avoid_patterns":["内心独白过多","感叹号连用"]}`,
			`{"examples":[{"original":"他很害怕。","styled":"指节攥得发白。","features":["动作外化"]},{"original":"天色暗了。","styled":"窗纸灰下去。","features":["细节白描"]},{"original":"她生气了。","styled":"瓷杯磕在桌面，响了一声。","features":["留白"]}]}`,
		},
	}
	var saved []models.StyleCheckpoint
	var stages []string
	skill, cp, err := RunStyleLearning(t.Context(), StyleLearningOptions{
		Client:     client,
		Model:      "style-model",
		SourceText: "短样本正文",
		OnStage: func(stage string, done, total int, _ models.StyleCheckpoint) {
			stages = append(stages, stage)
		},
		SaveCheckpoint: func(c models.StyleCheckpoint) error {
			saved = append(saved, c)
			return nil
		},
	})
	if err != nil {
		t.Fatalf("RunStyleLearning err = %v", err)
	}
	if skill.Name != "冷峻短句" || len(skill.Examples) != 3 || cp.Completed != 3 {
		t.Fatalf("unexpected skill/cp: skill=%#v cp=%#v", skill, cp)
	}
	if len(saved) != 3 || len(stages) != 3 {
		t.Fatalf("saved=%d stages=%d, want 3", len(saved), len(stages))
	}

	// Resume from completed=2 with vague guidance should rollback to stage 1 and re-run skill + examples.
	vaguePrompt, _ := json.Marshal("语言优美")
	cp.Completed = 2
	cp.Parts["skill_prompt"] = vaguePrompt
	clientResume := &fakeStyleLLM{
		replies: []string{
			`{"skill_prompt":"用名词和动词构造画面，少用形容词。","avoid_patterns":["空洞修辞"]}`,
			`[{"original":"很冷。","styled":"呵气成霜。","features":["白描"]},{"original":"很快。","styled":"影子一晃。","features":["短促"]},{"original":"很静。","styled":"灯花轻爆。","features":["反衬"]}]`,
		},
	}
	resumed, finalCP, err := RunStyleLearning(t.Context(), StyleLearningOptions{
		Client:     clientResume,
		Model:      "style-model",
		SourceText: "短样本正文",
		Checkpoint: &cp,
	})
	if err != nil {
		t.Fatalf("resumed RunStyleLearning err = %v", err)
	}
	if len(clientResume.reqs) != 2 {
		t.Fatalf("expected 2 LLM calls after rollback, got %d", len(clientResume.reqs))
	}
	if resumed.SkillPrompt != "用名词和动词构造画面，少用形容词。" || finalCP.Completed != 3 {
		t.Fatalf("unexpected resumed skill: %#v cp=%#v", resumed, finalCP)
	}
}

func TestConvertImportedAsset(t *testing.T) {
	// With stripNames=true JSON response
	client := &fakeStyleLLM{
		replies: []string{
			"```json\n{\"name\":\"去人名文风\",\"category\":\"叙事\",\"instruction\":\"男角色说话简短。\",\"replacements\":[{\"from\":\"林深\",\"to\":\"男角色\"}]}\n```",
		},
	}
	asset, err := ConvertImportedAsset(t.Context(), client, "style-model", ImportModeStyle, "林深说话简短。", true)
	if err != nil {
		t.Fatalf("ConvertImportedAsset err = %v", err)
	}
	if asset.Name != "去人名文风" || asset.Instruction != "男角色说话简短。" || len(asset.Replacements) != 1 {
		t.Fatalf("unexpected asset: %#v", asset)
	}
	if !strings.Contains(client.reqs[0].Messages[0].Content, "replacements 数组逐一列出") {
		t.Fatal("expected stripNames=true prompt instruction")
	}

	// Fallback to raw stripped text on invalid JSON
	fallback, err := ParseImportedAsset(ImportModeSkill, "```text\n保留全部原始规则\n```", "")
	if err != nil {
		t.Fatalf("fallback err = %v", err)
	}
	if fallback.SkillPrompt != "保留全部原始规则" {
		t.Fatalf("fallback SkillPrompt = %q", fallback.SkillPrompt)
	}

	// Empty output error
	if _, err := ParseImportedAsset(ImportModeStyle, "   ", "   "); !errors.Is(err, ErrImportEmptyOutput) {
		t.Fatalf("empty output err = %v, want ErrImportEmptyOutput", err)
	}
}
