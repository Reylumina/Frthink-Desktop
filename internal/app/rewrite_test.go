package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestRewritePopoverStreamsWithoutRebuildingWriterPage(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	t.Cleanup(tt.Close)
	newBook(t, tt)
	tt.Frame()

	s := a.session
	s.Body.Set("hello world")
	s.Body.SetSelection(0, 5)
	a.Invalidate()
	tt.Frame()

	mainContent := mainContentRemakeSites(t, tt, a.Invalidate)
	assertReactiveClean(t, tt)

	revBefore := a.rev.Peek()
	from := len(tt.Remakes())
	if err := tt.Click("改写"); err != nil {
		t.Fatalf("open rewrite popover: %v; texts = %q", err, tt.Texts())
	}
	tt.Frame()
	if !tt.HasText("改写选中正文") {
		t.Fatalf("rewrite popover did not mount: %q", tt.Texts())
	}
	checkIsolated := func(stage string) {
		t.Helper()
		if got := a.rev.Peek(); got != revBefore {
			t.Fatalf("%s bumped page rev %d -> %d", stage, revBefore, got)
		}
		assertNoMainContentRemakes(t, tt, from, mainContent, stage)
	}
	checkIsolated("opening the rewrite popover")

	run := a.rewrite.task.Begin(func() {})
	a.rewrite.invalidate()
	tt.Frame()
	checkIsolated("starting a rewrite")
	if !tt.HasText("正在改写…") {
		t.Fatalf("streaming status missing: %q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "停止"); !ok {
		t.Fatalf("stop control missing: %q", tt.Texts())
	}

	const instructionName = "例如：更克制、更具体"
	if err := tt.Focus(instructionName); err != nil {
		t.Fatalf("focus rewrite instruction: %v; texts = %q", err, tt.Texts())
	}
	tt.Type("保持")
	if !tt.Focused(instructionName) {
		t.Fatal("rewrite instruction lost focus while typing")
	}
	if a.rewrite.instruction != "保持" {
		t.Fatalf("rewriteInstruction = %q, want %q", a.rewrite.instruction, "保持")
	}

	findPreview := func(value string) bool {
		for _, info := range tt.AccessAll() {
			if info.Role == ui.RoleTextField && info.Bounds.W > 0 && info.Bounds.H > 0 && info.Value == value {
				return true
			}
		}
		return false
	}

	a.rewrite.appendDelta(run, "第一段。")
	tt.Frame()
	checkIsolated("streaming a rewrite delta")
	if !tt.HasText("改写结果") || !findPreview("第一段。") {
		t.Fatalf("streamed preview missing: %q", tt.Texts())
	}
	if !tt.Focused(instructionName) {
		t.Fatal("streaming rebuilt the focused instruction input")
	}
	field, ok := tt.AccessByRole(ui.RoleTextField, instructionName)
	if !ok || field.Value != "保持" {
		t.Fatalf("instruction after streaming = %+v, %v", field, ok)
	}

	a.rewrite.appendDelta(run, "第二段。")
	tt.Frame()
	checkIsolated("streaming a second rewrite delta")
	if !findPreview("第一段。第二段。") {
		t.Fatalf("streamed preview did not accumulate: %q", tt.Texts())
	}
	if !tt.Focused(instructionName) {
		t.Fatal("second streamed delta rebuilt the focused instruction input")
	}

	if err := tt.Click("停止"); err != nil {
		t.Fatalf("stop rewrite: %v; texts = %q", err, tt.Texts())
	}
	tt.Frame()
	checkIsolated("stopping a rewrite")
	if tt.HasText("正在改写…") {
		t.Fatalf("stop left streaming status mounted: %q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "替换选区"); !ok {
		t.Fatalf("replace action missing after stop: %q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "重新生成"); !ok {
		t.Fatalf("regenerate action missing after stop: %q", tt.Texts())
	}

	if err := tt.Click("更有画面感"); err != nil {
		t.Fatalf("click rewrite prompt chip: %v; texts = %q", err, tt.Texts())
	}
	tt.Frame()
	checkIsolated("appending a rewrite prompt")
	const prompt = "把抽象概括改成可感知的动作、声音和细节，不要堆形容词。"
	field, ok = tt.AccessByRole(ui.RoleTextField, instructionName)
	if !ok || field.Value != "保持\n"+prompt {
		t.Fatalf("instruction after prompt chip = %+v, %v; want %q", field, ok, "保持\n"+prompt)
	}

	a.rewrite.result = ""
	a.rewrite.apply(s)
	tt.Frame()
	checkIsolated("showing a rewrite error")
	if !tt.HasText("改写结果为空") {
		t.Fatalf("rewrite error missing: %q", tt.Texts())
	}

	if got := tt.Untracked(); len(got) > 0 {
		t.Fatalf("rewrite popover updates left untracked reads: %v", got)
	}
	if got := tt.StaticEffects(); len(got) > 0 {
		t.Fatalf("rewrite popover updates left static effects: %v", got)
	}
}

func TestRewriteStaleVersion(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("改写版本")
	s := a.session
	s.Body.Set("hello world")
	s.Body.SetSelection(0, 5)

	a.rewrite.begin(s)
	s.Body.ReplaceRange("", 0, 0, "hello ", false)
	a.rewrite.result = "hi"
	a.rewrite.apply(s)

	if got := s.Body.String(); got != "hello hello world" {
		t.Fatalf("manuscript changed after stale version: %q", got)
	}
	if !strings.Contains(a.rewrite.errText, "选区已失效") {
		t.Fatalf("rewriteError = %q, want stale-selection error", a.rewrite.errText)
	}
}
