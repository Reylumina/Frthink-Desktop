package translationview

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

type baselineGlossaryOps struct{}

func (baselineGlossaryOps) AddGlossary(string, string) bool { return false }
func (baselineGlossaryOps) ToggleGlossary(string, bool)     {}
func (baselineGlossaryOps) RemoveGlossary(string)           {}

type baselineGlossaryCase struct {
	name        string
	glossary    []models.TranslationGlossaryEntry
	errorText   string
	wantTexts   []string
	absentTexts []string
	checked     map[string]bool
}

func TestBaselineGlossaryStates(t *testing.T) {
	disabled := false
	entries := []models.TranslationGlossaryEntry{
		{ID: "g1", Source: "Alice", Target: "爱丽丝", Enabled: new(true)},
		{ID: "g2", Source: "Bob", Target: "鲍勃", Enabled: &disabled},
		{ID: "g3", Source: "Carol", Target: "卡罗尔"},
	}
	const specNote = "每侧最多 64 字，重复原文以第一条为准，每段最多命中 16 条"

	cases := []baselineGlossaryCase{
		{
			name:      "nil",
			wantTexts: []string{"词表 0", specNote, "暂无词表词条。"},
		},
		{
			name:      "empty",
			glossary:  []models.TranslationGlossaryEntry{},
			wantTexts: []string{"词表 0", specNote, "暂无词表词条。"},
		},
		{
			name:        "entries",
			glossary:    entries,
			wantTexts:   []string{"词表 3", specNote, "Alice → 爱丽丝", "Bob → 鲍勃", "Carol → 卡罗尔"},
			absentTexts: []string{"暂无词表词条。"},
			checked: map[string]bool{
				"Alice 译为 爱丽丝": true,
				"Bob 译为 鲍勃":    false,
				"Carol 译为 卡罗尔": true,
			},
		},
		{
			name:      "error",
			errorText: "该原文已存在",
			wantTexts: []string{"词表 0", "暂无词表词条。", "该原文已存在"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			testBaselineGlossaryCase(t, tc)
		})
	}
}

func testBaselineGlossaryCase(t *testing.T, tc baselineGlossaryCase) {
	t.Helper()
	open := ui.NewSignal(true)
	source := ui.NewSignal("")
	target := ui.NewSignal("")
	tt := ui.NewTester(func() {
		glossaryCard(Props{
			Glossary:       tc.glossary,
			GlossaryOpen:   open,
			GlossarySource: source,
			GlossaryTarget: target,
			GlossaryError:  tc.errorText,
			GlossaryOps:    baselineGlossaryOps{},
		})
	}, 800, 480)
	t.Cleanup(tt.Close)
	t.Cleanup(func() { assertBaselineNoUntrackedReads(t, tt) })
	tt.Frame()
	assertBaselineGlossaryTexts(t, tt, tc.wantTexts)
	assertBaselineGlossaryAbsent(t, tt, tc.absentTexts)
	assertBaselineGlossaryChecked(t, tt, tc.checked)
}

func assertBaselineGlossaryTexts(t *testing.T, tt *ui.Tester, wantTexts []string) {
	t.Helper()
	for _, text := range wantTexts {
		if !tt.HasText(text) {
			t.Fatalf("glossary UI missing %q: %q", text, tt.Texts())
		}
	}
}

func assertBaselineGlossaryAbsent(t *testing.T, tt *ui.Tester, absentTexts []string) {
	t.Helper()
	for _, text := range absentTexts {
		if tt.HasText(text) {
			t.Fatalf("glossary UI unexpectedly contains %q: %q", text, tt.Texts())
		}
	}
}

func assertBaselineGlossaryChecked(t *testing.T, tt *ui.Tester, checked map[string]bool) {
	t.Helper()
	for name, want := range checked {
		info, ok := tt.AccessByRole(ui.RoleCheckBox, name)
		if !ok {
			t.Fatalf("glossary checkbox %q missing: %+v", name, tt.AccessAll())
		}
		if info.Checked != want {
			t.Fatalf("glossary checkbox %q checked = %v, want %v", name, info.Checked, want)
		}
	}
}

func assertBaselineNoUntrackedReads(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if reads := tt.Untracked(); len(reads) > 0 {
		t.Errorf("view body read signals outside bindings: %v", reads)
	}
}
