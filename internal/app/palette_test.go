package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The palette is the keyboard surface for everything the window bar does not have a
// shortcut for, so it has to be usable without the mouse: arrows move the highlight,
// Enter runs it, and the list wraps instead of stopping at the ends.
func TestPaletteKeyboardRun(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("雨夜手记")
	a.router.Push("/write/" + a.session.Project.ID)
	a.palette.open.Set(true)
	tt := ui.NewTester(a.View, 1280, 820)
	tt.Frame()

	if !tt.HasText("切换侧栏") {
		t.Fatalf("the palette did not open: %q", tt.Texts())
	}
	indexSig := a.palette.indexSignal()
	start := indexSig.Peek()
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if got := indexSig.Peek(); got != start+1 {
		t.Fatalf("the arrow moved to %d, want %d", got, start+1)
	}
	tt.Key(0, ui.KeyUp)
	tt.Frame()
	if got := indexSig.Peek(); got != start {
		t.Fatalf("the arrow came back to %d, want %d", got, start)
	}

	commands := a.palette.matches()
	// Walk to 打开书架 and run it with Enter.
	want := -1
	for i, command := range commands {
		if command.Label == "打开书架" {
			want = i
		}
	}
	if want < 0 {
		t.Fatalf("no shelf command in %d commands", len(commands))
	}
	for a.palette.indexSignal().Peek() != want {
		tt.Key(0, ui.KeyDown)
		tt.Frame()
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.palette.open.Peek() {
		t.Fatalf("Enter left the palette open")
	}
	if path := a.router.Path(); path != "/library" {
		t.Fatalf("path = %q, want /library", path)
	}
}

// A query that matches nothing must not leave the highlight pointing past the list,
// and Enter then does nothing rather than running an unrelated command.
func TestPaletteSelectionBounds(t *testing.T) {
	a := newTestApp(t)
	a.palette.open.Set(true)
	a.palette.setQuery("打开书架")
	a.palette.setIndex(5)
	tt := ui.NewTester(a.View, 1280, 820)
	tt.Frame()
	if index := a.palette.indexSignal().Peek(); index >= len(a.palette.matches()) {
		t.Fatalf("selection %d points past %d results", index, len(a.palette.matches()))
	}

	a.palette.setQuery("没有这条命令")
	a.palette.setIndex(3)
	a.invalidateDialogs()
	tt.Frame()
	if index := a.palette.indexSignal().Peek(); index != 0 {
		t.Fatalf("empty results kept the selection at %d", index)
	}
	path := a.router.Path()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.router.Path() != path {
		t.Fatalf("Enter navigated away with no results")
	}
}

// Only commands that really have a window binding may advertise a shortcut. The list of
// bindings below mirrors View; a new key needs a row here and a command that shows it.
func TestPaletteShortcutsMatchTheWindowBindings(t *testing.T) {
	windowBindings := map[string]bool{
		"Cmd/Ctrl + B":         true,
		"Cmd/Ctrl + Shift + F": true,
		"Cmd/Ctrl + K":         true,
		"Cmd/Ctrl + S":         true,
		"Cmd/Ctrl + ,":         true,
		"Cmd/Ctrl + 1":         true,
		"Cmd/Ctrl + 2":         true,
	}
	a := newTestApp(t)
	shortcuts := map[string]string{}
	for _, command := range a.palette.commands() {
		if command.Shortcut == "" {
			continue
		}
		if !windowBindings[command.Shortcut] {
			t.Fatalf("%q advertises %q, which no window shortcut binds", command.Label, command.Shortcut)
		}
		shortcuts[command.Label] = command.Shortcut
	}
	want := map[string]string{
		"切换侧栏":   "Cmd/Ctrl + B",
		"切换专注模式": "Cmd/Ctrl + Shift + F",
		"打开设置":   "Cmd/Ctrl + ,",
	}
	for label, key := range want {
		if shortcuts[label] != key {
			t.Fatalf("%s advertises %q, want %q", label, shortcuts[label], key)
		}
	}
	if len(shortcuts) != len(want) {
		t.Fatalf("the shelf palette advertises %d shortcuts, want %d: %v", len(shortcuts), len(want), shortcuts)
	}
}

func TestPaletteCommandsResolveToRegisteredRoutes(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("雨夜手记")
	tt := ui.NewTester(a.View, 1280, 820)
	for _, cmd := range a.palette.commands() {
		if cmd.Label == "导出当前书项目" || cmd.Label == "保存当前书" {
			continue
		}
		cmd.Run()
		settlePage(tt)
		if tt.HasText("未找到页面") {
			t.Fatalf("command %q navigated to missing route %q", cmd.Label, a.router.Path())
		}
	}
}

func TestPaletteSubmit(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()

	// Focus the manuscript editor first so Cmd+K tests autofocusing SearchField from another widget.
	if info, ok := tt.AccessNamed("正文"); ok {
		tt.ClickAt(ui.Point{X: info.Bounds.X + info.Bounds.W/2, Y: info.Bounds.Y + info.Bounds.H/2})
		tt.Frame()
	}

	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if !a.palette.open.Peek() {
		t.Fatal("Cmd+K did not open command palette")
	}

	tt.Type("设置")
	tt.Frame()
	if query := a.palette.querySignal().Peek(); query != "设置" {
		t.Fatalf("paletteQuery = %q, want %q", query, "设置")
	}

	tt.Key(0, ui.KeyEnter)
	settlePage(tt)
	if a.palette.open.Peek() {
		t.Fatal("Enter left command palette open")
	}
	if got := a.router.Path(); got != "/settings" {
		t.Fatalf("path = %q, want /settings", got)
	}
}
