package app

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/kit"
)

// paletteState holds the command palette's open state, query and highlight.
type paletteState struct {
	paletteOpen     *ui.Signal[bool]
	paletteQuery    string
	paletteQuerySig *ui.Signal[string]
	paletteIndex    int
	paletteIndexSig *ui.Signal[int]
}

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
	query := strings.ToLower(strings.TrimSpace(raw))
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

// movePaletteSelection clamps the highlighted row, so shrinking the result list
// never leaves the selection past its end.
func (a *App) movePaletteSelection(delta, count int) {
	if count == 0 {
		a.setPaletteIndex(0)
		return
	}
	next := a.paletteIndex + delta
	if next < 0 {
		next = count - 1
	}
	if next >= count {
		next = 0
	}
	a.setPaletteIndex(next)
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
	writeSignal(a, a.paletteOpen, false)
	command.Run()
	a.Invalidate()
}

func (a *App) palette() {
	c := ui.Current()
	querySig := a.paletteQuerySignal()
	indexSig := a.paletteIndexSignal()
	commands := a.paletteMatches()
	if a.paletteIndex >= len(commands) {
		a.paletteIndex = len(commands) - 1
	}
	if a.paletteIndex < 0 {
		a.paletteIndex = 0
	}
	ui.Column().Style(style.Width(560), style.Gap(Space2)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Center)).Children(func() {
			field := kit.SearchField(querySig, "搜索命令，例如：设置、阅读、导出", func() {
				a.runPaletteCommand(a.paletteMatches())
			}).AutoFocus().Style(style.Grow(1))
			field.OnChange(func() {
				a.setPaletteQuery(querySig.Peek())
				a.setPaletteIndex(0)
			})
			field.OnShortcut(0, ui.KeyDown, func() {
				a.movePaletteSelection(1, len(a.paletteMatches()))
			})
			field.OnShortcut(0, ui.KeyUp, func() {
				a.movePaletteSelection(-1, len(a.paletteMatches()))
			})
			kbdChip("Esc")
		})
		divider()
		ui.Dynamic(func() {
			query := querySig.Get()
			index := indexSig.Get()
			commands := a.paletteMatchesQuery(query)
			if len(commands) == 0 {
				a.paletteIndex = 0
				ui.Column().Style(
					style.Width(style.Fill),
					style.Padding(Space6, Space2),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.Gap(Space1),
				).Children(func() {
					ui.Text("没有匹配的命令").Style(
						style.FontSize(TypeSmallSize),
						style.FontWeight(500),
						style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
					)
					ui.Text("试试输入「设置」「书架」「阅读」或「导出」").Style(
						style.FontSize(TypeCaptionSize),
						style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
					)
				})
				return
			}
			selected := index
			if selected >= len(commands) {
				selected = len(commands) - 1
			}
			if selected < 0 {
				selected = 0
			}
			a.paletteIndex = selected
			ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(style.Height(340)).Children(func() {
				ui.Column().Style(style.Gap(1)).Children(func() {
					for i, command := range commands {
						selectedRow := i == selected
						rowStyle := []style.Attr{
							style.Width(style.Fill),
							style.Height(ControlHeightRow),
							style.Padding(0, Space3),
							style.Gap(Space3),
							style.Radius(RadiusControl),
							style.Justify(style.Start),
							style.Align(style.Center),
							motionPress,
							deskStyle(c, func(p palette) style.Attr {
								attrs := style.Hover(style.Background(p.Hover))
								if selectedRow {
									return style.Of(attrs, style.Background(p.Selected))
								}
								return attrs
							}),
						}
						row := clickableBase().Key(command.Label).Label(command.Label).Style(rowStyle...)
						row.Children(func() {
							ui.Icon(paletteGlyph(command.Label)).Style(
								style.Width(16),
								style.Height(16),
								style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
							)
							ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
								ui.Text(command.Label).Style(
									style.FontSize(TypeSmallSize),
									style.FontWeight(500),
									style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
									style.MaxLines(1),
								)
								if command.Detail != "" {
									ui.Text(command.Detail).Style(
										style.FontSize(TypeCaptionSize),
										style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
										style.MaxLines(1),
									)
								}
							})
							if command.Shortcut != "" {
								kbdChip(command.Shortcut)
							}
						})
						row.OnClick(func() {
							a.setPaletteIndex(i)
							a.runPaletteCommand(commands)
						})
					}
				})
			})
		})
		divider()
		ui.Text("↑↓ 选择 · ↵ 执行 · Esc 关闭 · Cmd/Ctrl+K 再次打开").Style(
			style.FontSize(TypeCaptionSize),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
		)
	})
}

func paletteGlyph(label string) *ui.SVG {
	switch {
	case strings.Contains(label, "创作"):
		return iconPen
	case strings.Contains(label, "阅读"):
		return iconRead
	case strings.Contains(label, "世界"):
		return iconGlobe
	case strings.Contains(label, "设置"):
		return iconGear
	case strings.Contains(label, "导出"), strings.Contains(label, "保存"):
		return iconArchive
	case strings.Contains(label, "书架"):
		return iconBookShelf
	default:
		return iconSpark
	}
}
