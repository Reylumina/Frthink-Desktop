package app

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// paletteCommand is one row of the command palette. Shortcut is shown only for
// commands that really have a window binding, so the palette teaches the keys
// instead of claiming them.
type paletteCommand struct {
	Label    string
	Detail   string
	Shortcut string
	Run      func()
}

func (a *App) paletteCommands() []paletteCommand {
	commands := []paletteCommand{
		{Label: "新建书项目", Detail: "从空白正文开始", Run: func() { a.NewProject("") }},
		{Label: "打开书架", Detail: "全部书项目", Run: func() { a.router.Push("/library") }},
		{Label: "打开设置", Detail: "模型服务与技能", Shortcut: "Cmd/Ctrl + ,", Run: func() { a.router.Push("/settings") }},
		{Label: "打开宇宙", Detail: "共享设定库", Run: func() { a.router.Push("/universe") }},
		{Label: "打开全局预设与技能", Detail: "共享技能库", Run: func() { a.router.Push("/materials/skills") }},
		{Label: "切换专注模式", Detail: "隐藏侧栏与码字机", Shortcut: "Cmd/Ctrl + Shift + F", Run: func() {
			a.focusMode = !a.focusMode
		}},
		{Label: "切换侧栏", Detail: "显示或隐藏工作台", Shortcut: "Cmd/Ctrl + B", Run: func() {
			a.railHidden = !a.railHidden
		}},
	}
	if a.session != nil {
		id := a.session.Project.ID
		commands = append(commands,
			paletteCommand{Label: "保存当前书", Detail: "写到磁盘", Shortcut: "Cmd/Ctrl + S", Run: func() {
				a.SaveSession()
				a.Toast("已保存")
			}},
			paletteCommand{Label: "打开当前创作", Detail: a.session.Project.Title, Shortcut: "Cmd/Ctrl + 1", Run: func() { a.router.Push("/write/" + id) }},
			paletteCommand{Label: "打开当前阅读", Detail: a.session.Project.Title, Shortcut: "Cmd/Ctrl + 2", Run: func() { a.router.Push("/read/" + id) }},
			paletteCommand{Label: "打开当前世界", Detail: "设定、人物与事件", Run: func() { a.router.Push("/world/" + id) }},
			paletteCommand{Label: "打开剧情线", Detail: "人物、伏笔与分支", Run: func() { a.router.Push("/narrative/" + id) }},
			paletteCommand{Label: "打开提示词回看", Detail: "最近请求快照", Run: func() { a.router.Push("/prompts/" + id) }},
			paletteCommand{Label: "导出当前书项目", Detail: ".frthink 存档", Run: func() { a.ExportCurrentProject() }},
		)
	}
	return commands
}

// paletteMatches filters the commands by the typed query, keeping the order of
// paletteCommands so the arrow keys move through a stable list.
func (a *App) paletteMatches() []paletteCommand {
	query := strings.ToLower(strings.TrimSpace(a.paletteQuery))
	if query == "" {
		return a.paletteCommands()
	}
	matches := make([]paletteCommand, 0)
	for _, command := range a.paletteCommands() {
		if strings.Contains(strings.ToLower(command.Label), query) ||
			strings.Contains(strings.ToLower(command.Detail), query) {
			matches = append(matches, command)
		}
	}
	return matches
}

// movePaletteSelection clamps the highlighted row, so shrinking the result list
// never leaves the selection past its end.
func (a *App) movePaletteSelection(delta, count int) {
	if count == 0 {
		a.paletteIndex = 0
		return
	}
	next := a.paletteIndex + delta
	if next < 0 {
		next = count - 1
	}
	if next >= count {
		next = 0
	}
	a.paletteIndex = next
	a.Invalidate()
}

// runPaletteCommand closes the palette first, so a command that opens another
// surface is not immediately covered by the modal it came from.
func (a *App) runPaletteCommand(commands []paletteCommand) {
	if len(commands) == 0 {
		return
	}
	index := a.paletteIndex
	if index < 0 || index >= len(commands) {
		index = 0
	}
	command := commands[index]
	a.paletteOpen = false
	command.Run()
	a.Invalidate()
}

func (a *App) palette(c *ui.Context) {
	theme := c.Theme()
	p := deskPalette(theme)
	ui.Column(c).Width(540).Gap(Space2).Children(func() {
		ui.Text(c, "命令").FontSize(TypeBodySize).FontWeight(600)
		field := ui.SearchField(c, &a.paletteQuery).
			Placeholder("搜索命令，例如：设置、阅读、导出").FillWidth()
		// Submitted applies this frame's typing before the list is filtered, so Enter
		// runs the row the author sees rather than the one from the last query.
		submitted := field.Submitted()
		commands := a.paletteMatches()
		if a.paletteIndex >= len(commands) {
			a.paletteIndex = len(commands) - 1
		}
		if a.paletteIndex < 0 {
			a.paletteIndex = 0
		}
		// The arrows work while the field has focus, which is where they are typed.
		c.OnShortcut(0, ui.KeyDown, func() { a.movePaletteSelection(1, len(commands)) })
		c.OnShortcut(0, ui.KeyUp, func() { a.movePaletteSelection(-1, len(commands)) })
		if submitted {
			a.runPaletteCommand(commands)
			return
		}
		if len(commands) == 0 {
			ui.Text(c, "没有匹配的命令").FontSize(TypeSmallSize).TextColor(p.InkTertiary).Padding(Space2, Space1)
			return
		}
		ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).Height(340).Children(func() {
			ui.Column(c).Gap(1).Children(func() {
				for i, command := range commands {
					selected := i == a.paletteIndex
					row := clickableBase(c).Label(command.Label).FillWidth().Height(38).
						Padding(0, Space2).Radius(RadiusTight).Justify(ui.Start).Transition(motionPress)
					if selected {
						row.Background(p.Selected)
					} else if row.Hovered() {
						row.Background(p.Hover)
					}
					row.Children(func() {
						ui.Text(c, command.Label).FontSize(TypeSmallSize).TextColor(p.Ink).Grow(1)
						if command.Shortcut != "" {
							ui.Text(c, command.Shortcut).FontSize(TypeCaptionSize).TextColor(p.InkTertiary)
						}
						ui.Text(c, command.Detail).FontSize(TypeCaptionSize).TextColor(p.InkMuted)
					})
					if row.Clicked() {
						a.paletteIndex = i
						a.runPaletteCommand(commands)
					}
				}
			})
		})
		ui.Text(c, "↑↓ 选择 · Enter 执行 · Esc 关闭 · Cmd/Ctrl+K 再次打开").
			FontSize(TypeCaptionSize).TextColor(p.InkTertiary)
	})
}
