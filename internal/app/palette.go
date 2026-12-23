package app

import (
	"github.com/egoist/mygo/ui"

	"frthink/internal/app/paletteview"
)

// paletteState holds the command palette's open state, query and highlight.
type paletteState struct {
	paletteOpen     *ui.Signal[bool]
	paletteQuery    string
	paletteQuerySig *ui.Signal[string]
	paletteIndex    int
	paletteIndexSig *ui.Signal[int]
}

// paletteCommand is one row of the command palette.
type paletteCommand = paletteview.Command

func (a *App) paletteCommands() []paletteCommand {
	commands := []paletteCommand{
		{Label: "新建书项目", Detail: "从空白正文开始", Run: func() { a.NewProject("") }},
		{Label: "打开书架", Detail: "全部书项目", Run: func() { a.switchPage("/library") }},
		{Label: "打开设置", Detail: "模型服务与技能", Shortcut: "Cmd/Ctrl + ,", Run: func() { a.switchPage("/settings") }},
		{Label: "打开宇宙", Detail: "共享设定库", Run: func() { a.switchPage("/universe") }},
		{Label: "打开全局预设与技能", Detail: "共享技能库", Run: func() { a.pushPage("/materials/skills") }},
		{Label: "切换专注模式", Detail: "隐藏侧栏与码字机", Shortcut: "Cmd/Ctrl + Shift + F", Run: func() {
			a.focusMode = !a.focusMode
		}},
		{Label: "切换侧栏", Detail: "显示或隐藏工作台", Shortcut: "Cmd/Ctrl + B", Run: func() {
			writeSignal(a, a.railHidden, !a.railHidden.Peek())
		}},
	}
	if a.session != nil {
		id := a.session.Project.ID
		commands = append(commands,
			paletteCommand{Label: "保存当前书", Detail: "写到磁盘", Shortcut: "Cmd/Ctrl + S", Run: func() {
				a.SaveSession()
				a.Toast("已保存")
			}},
			paletteCommand{Label: "打开当前创作", Detail: a.session.Project.Title, Shortcut: "Cmd/Ctrl + 1", Run: func() {
				a.switchPage("/write/" + id)
			}},
			paletteCommand{Label: "打开当前阅读", Detail: a.session.Project.Title, Shortcut: "Cmd/Ctrl + 2", Run: func() {
				a.switchPage("/read/" + id)
			}},
			paletteCommand{Label: "打开当前世界", Detail: "设定、人物与事件", Run: func() { a.switchPage("/world/" + id) }},
			paletteCommand{Label: "打开提示词回看", Detail: "最近请求快照", Run: func() { a.pushPage("/prompts/" + id) }},
			paletteCommand{Label: "导出当前书项目", Detail: "可读 JSON", Run: func() { a.ExportCurrentProject() }},
		)
	}
	return commands
}

// paletteMatches filters the commands by the typed query, keeping the order of
// paletteCommands so the arrow keys move through a stable list.
func (a *App) paletteMatches() []paletteCommand {
	return a.paletteMatchesQuery(a.paletteQuery)
}

func (a *App) paletteMatchesQuery(raw string) []paletteCommand {
	return paletteview.FilterCommands(a.paletteCommands(), raw)
}

func (a *App) paletteQuerySignal() *ui.Signal[string] {
	if a.paletteQuerySig == nil {
		a.paletteQuerySig = ui.NewSignal(a.paletteQuery)
	}
	return a.paletteQuerySig
}

func (a *App) paletteIndexSignal() *ui.Signal[int] {
	if a.paletteIndexSig == nil {
		a.paletteIndexSig = ui.NewSignal(a.paletteIndex)
	}
	return a.paletteIndexSig
}

func (a *App) setPaletteQuery(query string) {
	a.paletteQuery = query
	a.paletteQuerySignal().Set(query)
}

func (a *App) setPaletteIndex(index int) {
	a.paletteIndex = index
	a.paletteIndexSignal().Set(index)
}

func (a *App) palette() {
	a.paletteView()
}

func (a *App) paletteView() {
	querySig := a.paletteQuerySignal()
	indexSig := a.paletteIndexSignal()
	commands := a.paletteMatches()
	switch {
	case len(commands) == 0:
		a.paletteIndex = 0
	case a.paletteIndex >= len(commands):
		a.paletteIndex = len(commands) - 1
	case a.paletteIndex < 0:
		a.paletteIndex = 0
	}
	paletteview.Render(paletteview.Props{
		Commands: commands,
		Query:    querySig,
		Selected: indexSig,
		OnQueryChange: func(query string) {
			a.paletteQuery = query
		},
		OnSelectionChange: func(index int) {
			a.paletteIndex = index
		},
		OnRun: func(command paletteview.Command) {
			writeSignal(a, a.paletteOpen, false)
			if command.Run != nil {
				command.Run()
			}
			a.Invalidate()
		},
		OnClose: func() {
			writeSignal(a, a.paletteOpen, false)
		},
	})
}
