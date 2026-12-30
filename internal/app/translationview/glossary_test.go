package translationview

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

func TestGlossaryUIAndCallbacks(t *testing.T) {
	props := baseProps()
	open := ui.NewSignal(true)
	srcSig := ui.NewSignal("")
	dstSig := ui.NewSignal("")
	props.GlossaryOpen = open
	props.GlossarySource = srcSig
	props.GlossaryTarget = dstSig
	props.GlossaryError = "原文最多 64 个字符"
	props.Glossary = []models.TranslationGlossaryEntry{
		{ID: "g1", Source: "Alice", Target: "爱丽丝", Enabled: new(true)},
		{ID: "g2", Source: "Bob", Target: "鲍勃", Enabled: new(false)},
	}

	var added [][2]string
	var toggledID string
	var toggledVal bool
	var removedID string
	props.OnAddGlossary = func(source, target string) bool {
		added = append(added, [2]string{source, target})
		return true
	}
	props.OnToggleGlossary = func(id string, enabled bool) {
		toggledID = id
		toggledVal = enabled
	}
	props.OnRemoveGlossary = func(id string) {
		removedID = id
	}

	tt := ui.NewTester(func() { Render(props) }, 1280, 900)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{
		"词表 2",
		glossarySpecNote,
		"Alice → 爱丽丝",
		"Bob → 鲍勃",
		"原文最多 64 个字符",
	} {
		if !tt.HasText(want) {
			t.Fatalf("glossary view is missing %q: %q", want, tt.Texts())
		}
	}

	srcSig.Set("Carol")
	dstSig.Set("卡罗尔")
	tt.Frame()
	if err := tt.Click("添加"); err != nil {
		t.Fatalf("click 添加: %v", err)
	}
	tt.Frame()
	if len(added) != 1 || added[0] != [2]string{"Carol", "卡罗尔"} {
		t.Fatalf("OnAddGlossary calls = %v, want [[Carol 卡罗尔]]", added)
	}
	if srcSig.Peek() != "" || dstSig.Peek() != "" {
		t.Fatalf("inputs not cleared after add: %q / %q", srcSig.Peek(), dstSig.Peek())
	}

	if err := tt.Click("Alice 译为 爱丽丝"); err != nil {
		t.Fatalf("toggle glossary checkbox: %v", err)
	}
	tt.Frame()
	if toggledID != "g1" || toggledVal {
		t.Fatalf("OnToggleGlossary = (%q, %v), want (g1, false)", toggledID, toggledVal)
	}

	if err := tt.Click("移除"); err != nil {
		t.Fatalf("click 移除: %v", err)
	}
	tt.Frame()
	if removedID != "g1" {
		t.Fatalf("OnRemoveGlossary = %q, want g1", removedID)
	}
	assertReactiveClean(t, tt)
}

func TestValidateGlossaryInput(t *testing.T) {
	existing := []models.TranslationGlossaryEntry{{ID: "1", Source: "Alice", Target: "爱丽丝"}}
	if _, _, msg := ValidateGlossaryInput(existing, "  ", "译"); msg != "请填写原文" {
		t.Fatalf("empty source = %q", msg)
	}
	if _, _, msg := ValidateGlossaryInput(existing, strings.Repeat("a", 65), "译"); msg != "原文最多 64 个字符" {
		t.Fatalf("long source = %q", msg)
	}
	if _, _, msg := ValidateGlossaryInput(existing, "Bob", ""); msg != "请填写译名" {
		t.Fatalf("empty target = %q", msg)
	}
	if _, _, msg := ValidateGlossaryInput(existing, "Bob", strings.Repeat("字", 65)); msg != "译名最多 64 个字符" {
		t.Fatalf("long target = %q", msg)
	}
	if _, _, msg := ValidateGlossaryInput(existing, "Alice", "艾丽丝"); msg != "该原文已存在" {
		t.Fatalf("dup source = %q", msg)
	}
	src, dst, msg := ValidateGlossaryInput(existing, " Carol ", " 卡罗尔 ")
	if msg != "" || src != "Carol" || dst != "卡罗尔" {
		t.Fatalf("valid input = (%q, %q, %q)", src, dst, msg)
	}
}
