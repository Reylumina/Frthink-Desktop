package workflow

import (
	"encoding/json"
	"errors"
	"testing"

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
