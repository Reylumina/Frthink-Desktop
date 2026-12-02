package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The palette is the keyboard surface for everything the window bar does not have a
// shortcut for, so it has to be usable without the mouse: arrows move the highlight,
// Enter runs it, and the list wraps instead of stopping at the ends.
func TestCommandPaletteKeyboardRunsTheHighlightedCommand(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("雨夜手记")
	a.router.Push("/write/" + a.session.Project.ID)
	a.paletteOpen = true
	tt := ui.NewTester(a.View, 1280, 820)
	tt.Frame()

	if !tt.HasText("切换侧栏") {
		t.Fatalf("the palette did not open: %q", tt.Texts())
	}
	start := a.paletteIndex
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if a.paletteIndex != start+1 {
		t.Fatalf("the arrow moved to %d, want %d", a.paletteIndex, start+1)
	}
	tt.Key(0, ui.KeyUp)
	tt.Frame()
	if a.paletteIndex != start {
		t.Fatalf("the arrow came back to %d, want %d", a.paletteIndex, start)
	}

	commands := a.paletteMatches()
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
	for a.paletteIndex != want {
		tt.Key(0, ui.KeyDown)
		tt.Frame()
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.paletteOpen {
		t.Fatalf("Enter left the palette open")
	}
	if path := a.router.Path(); path != "/library" {
		t.Fatalf("path = %q, want /library", path)
	}
}

// A query that matches nothing must not leave the highlight pointing past the list,
// and Enter then does nothing rather than running an unrelated command.
func TestCommandPaletteKeepsTheSelectionInsideTheResults(t *testing.T) {
	a := newTestApp(t)
	a.paletteOpen = true
	a.paletteQuery = "打开书架"
	a.paletteIndex = 5
	tt := ui.NewTester(a.View, 1280, 820)
	tt.Frame()
	if a.paletteIndex >= len(a.paletteMatches()) {
		t.Fatalf("selection %d points past %d results", a.paletteIndex, len(a.paletteMatches()))
	}

	a.paletteQuery = "没有这条命令"
	a.paletteIndex = 3
	tt.Frame()
	if a.paletteIndex != 0 {
		t.Fatalf("empty results kept the selection at %d", a.paletteIndex)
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
	for _, command := range a.paletteCommands() {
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
	for _, cmd := range a.paletteCommands() {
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
