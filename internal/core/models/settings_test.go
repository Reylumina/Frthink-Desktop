package models

import (
	"encoding/json"
	"slices"
	"testing"
)

// The reader's line spacing is a preference inside the body band: the design puts
// running text at 1.4 to 1.6, so a stored value outside it is pulled back to the
// nearer end rather than kept.
func TestReaderLineHeightStaysInTheBodyBand(t *testing.T) {
	cases := []struct {
		stored float64
		want   float64
	}{
		{0, DefaultReaderLineHeight},
		{1.2, MinReaderLineHeight},
		{1.52, 1.52},
		{2, MaxReaderLineHeight},
		{DefaultReaderLineHeight, DefaultReaderLineHeight},
	}
	for _, item := range cases {
		settings := NewSettings()
		settings.ReaderLineHeight = item.stored
		settings.Normalize()
		if settings.ReaderLineHeight != item.want {
			t.Errorf("stored %v normalized to %v, want %v", item.stored, settings.ReaderLineHeight, item.want)
		}
	}
}

// A paragraph gap of zero is a real choice: the gap between paragraphs
// contributes nothing. A settings file written before the field existed still
// starts at the default, and a negative value is pulled to zero rather than kept.
func TestParagraphGapKeepsAnExplicitZero(t *testing.T) {
	var settings AppSettings
	if err := json.Unmarshal([]byte(`{"paragraphGap":0}`), &settings); err != nil {
		t.Fatal(err)
	}
	if settings.ParagraphGap != 0 {
		t.Fatalf("an explicit zero decoded as %v", settings.ParagraphGap)
	}
	var legacy AppSettings
	if err := json.Unmarshal([]byte(`{"theme":"light"}`), &legacy); err != nil {
		t.Fatal(err)
	}
	if legacy.ParagraphGap != DefaultParagraphGap {
		t.Fatalf("a settings file without the field decoded as %v", legacy.ParagraphGap)
	}
	settings.Normalize()
	if settings.ParagraphGap != 0 {
		t.Fatalf("Normalize changed the zero to %v", settings.ParagraphGap)
	}
	settings.ParagraphGap = -4
	settings.Normalize()
	if settings.ParagraphGap != 0 {
		t.Fatalf("a negative gap normalized to %v", settings.ParagraphGap)
	}
}

func TestNewSettingsInitializesCompliancePreset(t *testing.T) {
	s := NewSettings()
	if len(s.GlobalPresetItems) != 1 {
		t.Fatalf("len(GlobalPresetItems) = %d, want 1", len(s.GlobalPresetItems))
	}
	item := s.GlobalPresetItems[0]
	if item.ID != "official-compliance-default" || !item.Enabled {
		t.Fatalf("unexpected default compliance preset: %+v", item)
	}

	// Normalize migrates legacy AIGlavorRules and seeds compliance preset.
	legacy := AppSettings{AIFlavorRules: "规则一\n\n规则二\n规则一"}
	legacy.Normalize()
	if len(legacy.GlobalPresetItems) != 1 || legacy.GlobalPresetItems[0].ID != "official-compliance-default" {
		t.Fatalf("Normalize compliance preset = %+v", legacy.GlobalPresetItems)
	}
	if len(legacy.AIFlavorRuleItems) != 2 || legacy.AIFlavorRuleItems[0].Text != "规则一" {
		t.Fatalf("Normalize AIFlavorRuleItems = %+v", legacy.AIFlavorRuleItems)
	}
}

func TestParseForbiddenWords(t *testing.T) {
	got := ParseForbiddenWords(" 宛如，仿佛, 突然间；\n宛如;\r\n  不禁  ")
	want := []string{"宛如", "仿佛", "突然间", "不禁"}
	if !slices.Equal(got, want) {
		t.Fatalf("ParseForbiddenWords = %v, want %v", got, want)
	}
	if empty := ParseForbiddenWords(" , ;\n "); len(empty) != 0 {
		t.Fatalf("ParseForbiddenWords(empty) = %v, want empty", empty)
	}
}

func TestSkillCategoryAndForbiddenWordsJSON(t *testing.T) {
	s := NewSettings()
	s.ForbiddenWords = []string{"宛如", "仿佛"}
	s.Skills = []Skill{{ID: "sk1", Name: "文风", Category: "style", Content: "内容", Enabled: true}}
	data, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var roundtrip AppSettings
	if err := json.Unmarshal(data, &roundtrip); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(roundtrip.ForbiddenWords, s.ForbiddenWords) {
		t.Fatalf("ForbiddenWords = %v, want %v", roundtrip.ForbiddenWords, s.ForbiddenWords)
	}
	if len(roundtrip.Skills) != 1 || roundtrip.Skills[0].Category != "style" {
		t.Fatalf("Skills = %+v", roundtrip.Skills)
	}
}
