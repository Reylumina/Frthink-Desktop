package paletteview

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func assertReactiveClean(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if reads := tt.Untracked(); len(reads) > 0 {
		t.Fatalf("untracked signal reads: %v", reads)
	}
	if effects := tt.StaticEffects(); len(effects) > 0 {
		t.Fatalf("static effects: %v", effects)
	}
}

func TestFilterCommands(t *testing.T) {
	commands := []Command{
		{Label: "Open Settings", Detail: "模型服务与技能"},
		{Label: "打开书架", Detail: "全部书项目"},
		{Label: "导出当前书项目", Detail: "可读 JSON"},
	}

	if got := FilterCommands(commands, "   "); len(got) != len(commands) {
		t.Fatalf("blank query returned %d commands, want %d", len(got), len(commands))
	}
	if got := FilterCommands(commands, " settings "); len(got) != 1 || got[0].Label != "Open Settings" {
		t.Fatalf("case-insensitive label filter = %+v", got)
	}
	if got := FilterCommands(commands, "json"); len(got) != 1 || got[0].Label != "导出当前书项目" {
		t.Fatalf("detail filter = %+v", got)
	}
	if got := FilterCommands(commands, "打开"); len(got) != 1 || got[0].Label != "打开书架" {
		t.Fatalf("trimmed query filter = %+v", got)
	}
	if got := FilterCommands(commands, "没有这条命令"); len(got) != 0 {
		t.Fatalf("missing query returned %+v", got)
	}
}

func TestRenderFiltersAndShowsEmptyState(t *testing.T) {
	query := ui.NewSignal("")
	selected := ui.NewSignal(0)
	runs := 0
	closes := 0
	var queries []string
	var selections []int
	commands := []Command{
		{Label: "打开设置", Detail: "模型服务与技能", Shortcut: "Cmd/Ctrl + ,", Run: func() { runs++ }},
		{Label: "打开书架", Detail: "全部书项目", Run: func() { runs++ }},
		{Label: "导出当前书项目", Detail: "可读 JSON", Run: func() { runs++ }},
	}

	tt := ui.NewTester(func() {
		Render(Props{
			Commands: commands,
			Query:    query,
			Selected: selected,
			OnQueryChange: func(value string) {
				queries = append(queries, value)
			},
			OnSelectionChange: func(index int) {
				selections = append(selections, index)
			},
			OnRun: func(command Command) {
				if command.Run != nil {
					command.Run()
				}
			},
			OnClose: func() { closes++ },
		})
	}, 720, 560)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, label := range []string{"打开设置", "打开书架", "导出当前书项目", "Cmd/Ctrl + ,", "Esc"} {
		if !tt.HasText(label) {
			t.Fatalf("initial palette is missing %q: %q", label, tt.Texts())
		}
	}

	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if selected.Peek() != 1 {
		t.Fatalf("selection before filtering = %d, want 1", selected.Peek())
	}

	tt.Type("书架")
	tt.Frame()
	if query.Peek() != "书架" || len(queries) == 0 || queries[len(queries)-1] != "书架" {
		t.Fatalf("query = %q, changes = %q", query.Peek(), queries)
	}
	if selected.Peek() != 0 || len(selections) == 0 || selections[len(selections)-1] != 0 {
		t.Fatalf("selection after query = %d, changes = %v", selected.Peek(), selections)
	}
	if !tt.HasText("打开书架") || tt.HasText("打开设置") || tt.HasText("导出当前书项目") {
		t.Fatalf("filtered commands = %q", tt.Texts())
	}

	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if query.Peek() != "" || closes != 0 {
		t.Fatalf("first Escape left query %q and closed %d times", query.Peek(), closes)
	}
	if !tt.HasText("打开设置") || !tt.HasText("打开书架") || !tt.HasText("导出当前书项目") {
		t.Fatalf("cleared query did not restore commands: %q", tt.Texts())
	}

	tt.Type("不存在")
	tt.Frame()
	for _, want := range []string{"没有匹配的命令", "试试输入「设置」「书架」「阅读」或「导出」"} {
		if !tt.HasText(want) {
			t.Fatalf("empty state is missing %q: %q", want, tt.Texts())
		}
	}
	if tt.HasText("打开设置") || tt.HasText("打开书架") || tt.HasText("导出当前书项目") {
		t.Fatalf("empty state still shows commands: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if runs != 0 {
		t.Fatalf("Enter ran %d commands with no matches", runs)
	}
	if closes != 0 {
		t.Fatalf("Enter closed the palette %d times with no matches", closes)
	}

	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if query.Peek() != "" || closes != 0 {
		t.Fatalf("Escape with query left query %q and closed %d times", query.Peek(), closes)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if closes != 1 {
		t.Fatalf("Escape in the empty field closed %d times, want 1", closes)
	}

	assertReactiveClean(t, tt)
}

func TestRenderKeyboardNavigationAndExecution(t *testing.T) {
	query := ui.NewSignal("")
	selected := ui.NewSignal(0)
	var ran []string
	commands := []Command{
		{Label: "新建书项目", Run: func() { ran = append(ran, "新建书项目") }},
		{Label: "打开书架", Run: func() { ran = append(ran, "打开书架") }},
		{Label: "打开设置", Run: func() { ran = append(ran, "打开设置") }},
	}

	var selections []int
	tt := ui.NewTester(func() {
		Render(Props{
			Commands: commands,
			Query:    query,
			Selected: selected,
			OnSelectionChange: func(index int) {
				selections = append(selections, index)
			},
			OnRun: func(command Command) {
				if command.Run != nil {
					command.Run()
				}
			},
		})
	}, 720, 560)
	t.Cleanup(tt.Close)
	tt.Frame()

	selectedRow := func(label string) bool {
		t.Helper()
		info, ok := tt.AccessByRole(ui.RoleButton, label)
		if !ok {
			t.Fatalf("command row %q is missing: %q", label, tt.Texts())
		}
		return info.Selected
	}
	if !selectedRow("新建书项目") || selectedRow("打开书架") {
		t.Fatal("initial highlighted row is wrong")
	}

	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if selected.Peek() != 1 || selections[len(selections)-1] != 1 || !selectedRow("打开书架") || selectedRow("新建书项目") {
		t.Fatalf("Down selected %d (%v)", selected.Peek(), selections)
	}

	tt.Key(0, ui.KeyUp)
	tt.Frame()
	if selected.Peek() != 0 || !selectedRow("新建书项目") {
		t.Fatalf("Up selected %d", selected.Peek())
	}

	tt.Key(0, ui.KeyUp)
	tt.Frame()
	if selected.Peek() != len(commands)-1 || !selectedRow("打开设置") {
		t.Fatalf("Up from the first row selected %d", selected.Peek())
	}

	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if selected.Peek() != 0 || !selectedRow("新建书项目") {
		t.Fatalf("Down from the last row selected %d", selected.Peek())
	}

	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(ran) != 1 || ran[0] != "打开书架" {
		t.Fatalf("Enter ran %q, want 打开书架", ran)
	}

	if err := tt.Click("打开设置"); err != nil {
		t.Fatalf("click command: %v", err)
	}
	tt.Frame()
	if selected.Peek() != 2 || selections[len(selections)-1] != 2 || !selectedRow("打开设置") {
		t.Fatalf("click selected %d (%v)", selected.Peek(), selections)
	}
	if len(ran) != 2 || ran[1] != "打开设置" {
		t.Fatalf("click ran %q, want 打开设置", ran)
	}

	assertReactiveClean(t, tt)
}
