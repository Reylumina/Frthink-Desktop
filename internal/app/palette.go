package app

import (
	"github.com/egoist/mygo/ui"

	"frthink/internal/app/paletteview"
)

// paletteController holds the command palette's open state, query and highlight.
type paletteController struct {
	host       paletteHost
	shelf      paletteShelf
	archive    paletteArchive
	focusMode  *ui.Signal[bool]
	railHidden *ui.Signal[bool]
	open       *ui.Signal[bool]
	querySig   ui.Signal[string]
	indexSig   ui.Signal[int]
}

type paletteHost interface {
	signalPoster
	Session() *Session
	switchPage(string)
	pushPage(string)
	SaveSession()
	Toast(string)
}

type paletteShelf interface {
	NewProject(string)
}

type paletteArchive interface {
	exportCurrentProject()
}

func newPaletteController(host paletteHost, shelf paletteShelf, archive paletteArchive, focusMode, railHidden *ui.Signal[bool]) *paletteController {
	return &paletteController{
		host:       host,
		shelf:      shelf,
		archive:    archive,
		focusMode:  focusMode,
		railHidden: railHidden,
		open:       ui.NewSignal(false),
	}
}

// paletteCommand is one row of the command palette.
type paletteCommand = paletteview.Command

func (c *paletteController) commands() []paletteCommand {
	commands := []paletteCommand{
		{ID: paletteview.CommandNewProject, Label: "新建书项目", Detail: "从空白正文开始"},
		{ID: paletteview.CommandOpenLibrary, Label: "打开书架", Detail: "全部书项目"},
		{ID: paletteview.CommandOpenSettings, Label: "打开设置", Detail: "模型服务与技能", Shortcut: "Cmd/Ctrl + ,"},
		{ID: paletteview.CommandOpenUniverse, Label: "打开宇宙", Detail: "共享设定库"},
		{ID: paletteview.CommandOpenSkills, Label: "打开全局预设与技能", Detail: "共享技能库"},
		{ID: paletteview.CommandToggleFocusMode, Label: "切换专注模式", Detail: "隐藏侧栏与码字机", Shortcut: "Cmd/Ctrl + Shift + F"},
		{ID: paletteview.CommandToggleSidebar, Label: "切换侧栏", Detail: "显示或隐藏工作台", Shortcut: "Cmd/Ctrl + B"},
	}
	if s := c.host.Session(); s != nil {
		commands = append(commands,
			paletteCommand{ID: paletteview.CommandSaveCurrent, Label: "保存当前书", Detail: "写到磁盘", Shortcut: "Cmd/Ctrl + S"},
			paletteCommand{ID: paletteview.CommandOpenCurrentWrite, Label: "打开当前创作", Detail: s.Project.Title, Shortcut: "Cmd/Ctrl + 1"},
			paletteCommand{ID: paletteview.CommandOpenCurrentRead, Label: "打开当前阅读", Detail: s.Project.Title, Shortcut: "Cmd/Ctrl + 2"},
			paletteCommand{ID: paletteview.CommandOpenCurrentWorld, Label: "打开当前世界", Detail: "设定、人物与事件"},
			paletteCommand{ID: paletteview.CommandOpenPromptReview, Label: "打开提示词回看", Detail: "最近请求快照"},
			paletteCommand{ID: paletteview.CommandExportCurrent, Label: "导出当前书项目", Detail: "可读 JSON"},
		)
	}
	return commands
}

func (c *paletteController) QueryChanged(query string) {
	c.setQuery(query)
}

func (c *paletteController) SelectionChanged(index int) {
	c.setIndex(index)
}

func (c *paletteController) RunCommand(id paletteview.CommandID) {
	writeSignal(c.host, c.open, false)
	c.runCommand(id)
}

func (c *paletteController) Close() {
	writeSignal(c.host, c.open, false)
}

func (c *paletteController) runCommand(id paletteview.CommandID) {
	switch id {
	case paletteview.CommandNewProject:
		c.shelf.NewProject("")
	case paletteview.CommandOpenLibrary:
		c.host.switchPage("/library")
	case paletteview.CommandOpenSettings:
		c.host.switchPage("/settings")
	case paletteview.CommandOpenUniverse:
		c.host.switchPage("/universe")
	case paletteview.CommandOpenSkills:
		c.host.pushPage("/materials/skills")
	case paletteview.CommandToggleFocusMode:
		writeSignal(c.host, c.focusMode, !c.focusMode.Peek())
	case paletteview.CommandToggleSidebar:
		writeSignal(c.host, c.railHidden, !c.railHidden.Peek())
	case paletteview.CommandSaveCurrent:
		c.host.SaveSession()
		c.host.Toast("已保存")
	case paletteview.CommandOpenCurrentWrite:
		c.openCurrentSessionRoute(routeWrite, false)
	case paletteview.CommandOpenCurrentRead:
		c.openCurrentSessionRoute(routeRead, false)
	case paletteview.CommandOpenCurrentWorld:
		c.openCurrentSessionRoute(routeWorld, false)
	case paletteview.CommandOpenPromptReview:
		c.openCurrentSessionRoute(routePrompts, true)
	case paletteview.CommandExportCurrent:
		c.archive.exportCurrentProject()
	}
}

func (c *paletteController) openCurrentSessionRoute(route func(projectID string) string, push bool) {
	s := c.host.Session()
	if s == nil {
		return
	}
	if push {
		c.host.pushPage(route(s.Project.ID))
		return
	}
	c.host.switchPage(route(s.Project.ID))
}

// matches filters the commands by the typed query, keeping the order of
// commands so the arrow keys move through a stable list.
func (c *paletteController) matches() []paletteCommand {
	return c.matchesQuery(c.querySignal().Peek())
}

func (c *paletteController) matchesQuery(raw string) []paletteCommand {
	return paletteview.FilterCommands(c.commands(), raw)
}

func (c *paletteController) querySignal() *ui.Signal[string] {
	return &c.querySig
}

func (c *paletteController) indexSignal() *ui.Signal[int] {
	return &c.indexSig
}

func (c *paletteController) setQuery(query string) {
	if c.querySig.Peek() != query {
		writeSignal(c.host, &c.querySig, query)
	}
}

func (c *paletteController) setIndex(index int) {
	if maxIndex := len(c.matches()) - 1; maxIndex <= 0 {
		index = 0
	} else {
		index = max(0, min(index, maxIndex))
	}
	if c.indexSig.Peek() != index {
		writeSignal(c.host, &c.indexSig, index)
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
		Actions:  c,
	})
}
