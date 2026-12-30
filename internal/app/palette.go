package app

import (
	"github.com/egoist/mygo/ui"

	"frthink/internal/app/paletteview"
)

// paletteController holds the command palette's open state, query and highlight.
type paletteController struct {
	app      *App
	open     *ui.Signal[bool]
	querySig ui.Signal[string]
	indexSig ui.Signal[int]
}

func newPaletteController(a *App) *paletteController {
	return &paletteController{
		app:  a,
		open: ui.NewSignal(false),
	}
}

// paletteCommand is one row of the command palette.
type paletteCommand = paletteview.Command

func (c *paletteController) commands() []paletteCommand {
	commands := []paletteCommand{
		{Label: "新建书项目", Detail: "从空白正文开始", Run: func() { c.app.NewProject("") }},
		{Label: "打开书架", Detail: "全部书项目", Run: func() { c.app.switchPage("/library") }},
		{Label: "打开设置", Detail: "模型服务与技能", Shortcut: "Cmd/Ctrl + ,", Run: func() { c.app.switchPage("/settings") }},
		{Label: "打开宇宙", Detail: "共享设定库", Run: func() { c.app.switchPage("/universe") }},
		{Label: "打开全局预设与技能", Detail: "共享技能库", Run: func() { c.app.pushPage("/materials/skills") }},
		{Label: "切换专注模式", Detail: "隐藏侧栏与码字机", Shortcut: "Cmd/Ctrl + Shift + F", Run: func() {
			writeSignal(c.app, &c.app.writer.focusMode, !c.app.writer.focusMode.Peek())
		}},
		{Label: "切换侧栏", Detail: "显示或隐藏工作台", Shortcut: "Cmd/Ctrl + B", Run: func() {
			writeSignal(c.app, c.app.railHidden, !c.app.railHidden.Peek())
		}},
	}
	if s := c.app.session; s != nil {
		id := s.Project.ID
		commands = append(commands,
			paletteCommand{Label: "保存当前书", Detail: "写到磁盘", Shortcut: "Cmd/Ctrl + S", Run: func() {
				c.app.SaveSession()
				c.app.Toast("已保存")
			}},
			paletteCommand{Label: "打开当前创作", Detail: s.Project.Title, Shortcut: "Cmd/Ctrl + 1", Run: func() {
				c.app.switchPage(routeWrite(id))
			}},
			paletteCommand{Label: "打开当前阅读", Detail: s.Project.Title, Shortcut: "Cmd/Ctrl + 2", Run: func() {
				c.app.switchPage(routeRead(id))
			}},
			paletteCommand{Label: "打开当前世界", Detail: "设定、人物与事件", Run: func() { c.app.switchPage(routeWorld(id)) }},
			paletteCommand{Label: "打开提示词回看", Detail: "最近请求快照", Run: func() { c.app.pushPage(routePrompts(id)) }},
			paletteCommand{Label: "导出当前书项目", Detail: "可读 JSON", Run: func() { c.app.archive.ExportCurrentProject() }},
		)
	}
	return commands
}

// matches filters the commands by the typed query, keeping the order of
// commands so the arrow keys move through a stable list.
func (c *paletteController) matches() []paletteCommand {
	return c.matchesQuery(c.querySignal().Peek())
}

func (c *paletteController) matchesQuery(raw string) []paletteCommand {
	return paletteview.FilterCommands(c.commands(), raw)
}

func (c *paletteController) querySignal() *ui.Signal[string] { return &c.querySig }

func (c *paletteController) indexSignal() *ui.Signal[int] { return &c.indexSig }

func (c *paletteController) setQuery(query string) {
	if c.querySig.Peek() != query {
		writeSignal(c.app, &c.querySig, query)
	}
}

func (c *paletteController) setIndex(index int) {
	if maxIndex := len(c.matches()) - 1; maxIndex <= 0 {
		index = 0
	} else {
		index = max(0, min(index, maxIndex))
	}
	if c.indexSig.Peek() != index {
		writeSignal(c.app, &c.indexSig, index)
	}
}

func (c *paletteController) view() {
	querySig := c.querySignal()
	indexSig := c.indexSignal()
	commands := c.matches()
	index := indexSig.Peek()
	switch {
	case len(commands) == 0 || index < 0:
		c.setIndex(0)
	case index >= len(commands):
		c.setIndex(len(commands) - 1)
	}
	paletteview.Render(paletteview.Props{
		Commands: c.commands(),
		Query:    querySig,
		Selected: indexSig,
		OnRun: func(command paletteview.Command) {
			writeSignal(c.app, c.open, false)
			if command.Run != nil {
				command.Run()
			}
		},
		OnClose: func() {
			writeSignal(c.app, c.open, false)
		},
	})
}
