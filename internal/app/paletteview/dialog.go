// Package paletteview renders the command palette and filters its commands.
package paletteview

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
	"frthink/internal/kit"
)

// Command is one row in the command palette. Shortcut is shown only for
// commands that really have a window binding, so the palette teaches the keys
// instead of claiming them.
type Command struct {
	Label    string
	Detail   string
	Shortcut string
	Run      func()
}

// FilterCommands filters commands by the typed query, keeping their order so
// the arrow keys move through a stable list.
func FilterCommands(commands []Command, rawQuery string) []Command {
	query := strings.ToLower(strings.TrimSpace(rawQuery))
	if query == "" {
		return commands
	}
	return slices.DeleteFunc(slices.Clone(commands), func(command Command) bool {
		return !strings.Contains(strings.ToLower(command.Label), query) &&
			!strings.Contains(strings.ToLower(command.Detail), query)
	})
}

// Props describes everything the command palette needs from its owner.
type Props struct {
	Commands          []Command
	Query             *ui.Signal[string]
	Selected          *ui.Signal[int]
	OnQueryChange     func(string)
	OnSelectionChange func(int)
	OnRun             func(Command)
	OnClose           func()
}

// Render draws the command palette.
func Render(p Props) {
	c := ui.Current()
	querySig := p.Query
	if querySig == nil {
		querySig = ui.NewSignal("")
	}
	indexSig := p.Selected
	if indexSig == nil {
		indexSig = ui.NewSignal(0)
	}

	selectIndex := func(index int) {
		indexSig.Set(index)
		if p.OnSelectionChange != nil {
			p.OnSelectionChange(index)
		}
	}
	selectedIndex := ui.NewMemo(func() int {
		commands := FilterCommands(p.Commands, querySig.Get())
		return max(0, min(indexSig.Get(), len(commands)-1))
	})
	selection := ui.NewSelector(selectedIndex)
	move := func(delta int) {
		commands := FilterCommands(p.Commands, querySig.Peek())
		if len(commands) == 0 {
			selectIndex(0)
			return
		}
		next := max(0, min(indexSig.Peek(), len(commands)-1)) + delta
		next = (next + len(commands)) % len(commands)
		selectIndex(next)
	}
	run := func(index int) {
		commands := FilterCommands(p.Commands, querySig.Peek())
		if len(commands) == 0 {
			return
		}
		index = max(0, min(index, len(commands)-1))
		selectIndex(index)
		if p.OnRun != nil {
			p.OnRun(commands[index])
		}
	}

	palette := ui.Column().Style(style.Width(560), style.Gap(design.Space2)).Children(func() {
		paletteSearchBar(p, querySig, indexSig, selectIndex, move, run)
		kit.HairlineRule()
		ui.Dynamic(func() {
			commands := FilterCommands(p.Commands, querySig.Get())
			if len(commands) == 0 {
				paletteEmptyState(c)
				return
			}
			paletteCommandList(c, commands, selection, selectIndex, p.OnRun)
		})
		kit.HairlineRule()
		ui.Text("↑↓ 选择   ↵ 执行   Esc 关闭   Cmd/Ctrl+K 再次打开").Style(
			style.FontSize(design.TypeCaptionSize),
			style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkTertiary })),
		)
	})
	if p.OnClose != nil {
		palette.OnShortcut(0, ui.KeyEscape, p.OnClose)
	}
}

func paletteSearchBar(p Props, querySig *ui.Signal[string], indexSig *ui.Signal[int], selectIndex func(int), move func(int), run func(int)) {
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
		field := kit.SearchField(querySig, "搜索命令，例如：设置、阅读、导出", func() {
			run(indexSig.Peek())
		}).AutoFocus().Style(style.Grow(1))
		field.OnChange(func() {
			query := querySig.Peek()
			if p.OnQueryChange != nil {
				p.OnQueryChange(query)
			}
			selectIndex(0)
		})
		field.OnShortcut(0, ui.KeyDown, func() {
			move(1)
		})
		field.OnShortcut(0, ui.KeyUp, func() {
			move(-1)
		})
		kit.KbdChip("Esc")
	})
}

func paletteEmptyState(c *ui.Context) {
	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(design.Space6, design.Space2),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.Gap(design.Space1),
	).Children(func() {
		ui.Text("没有匹配的命令").Style(
			style.FontSize(design.TypeSmallSize),
			style.FontWeight(500),
			style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
		)
		ui.Text("试试输入「设置」「书架」「阅读」或「导出」").Style(
			style.FontSize(design.TypeCaptionSize),
			style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkTertiary })),
		)
	})
}

func paletteCommandList(c *ui.Context, commands []Command, selection *ui.Selector[int], selectIndex func(int), onRun func(Command)) {
	type commandItem struct {
		index   int
		command Command
	}
	items := make([]commandItem, len(commands))
	for i, command := range commands {
		items[i] = commandItem{index: i, command: command}
	}
	ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(style.Height(340)).Children(func() {
		ui.Column().Style(style.Gap(1)).Children(func() {
			ui.For(items, func(item commandItem) int { return item.index }, func(item commandItem) {
				paletteCommandRow(c, item.index, item.command, selection, selectIndex, onRun)
			})
		})
	})
}

func paletteCommandRow(c *ui.Context, index int, command Command, selection *ui.Selector[int], selectIndex func(int), onRun func(Command)) {
	selected := func() bool { return selection.Is(index) }
	rowStyle := []style.Attr{
		style.Width(style.Fill),
		style.Height(design.ControlHeightRow),
		style.Padding(0, design.Space3),
		style.Gap(design.Space3),
		style.Radius(design.RadiusControl),
		style.Justify(style.Start),
		style.Align(style.Center),
		kit.MotionPress,
		kit.DeskStyle(c, func(p design.Palette) style.Attr {
			attrs := style.Hover(style.Background(p.Hover))
			if selected() {
				return style.Of(attrs, style.Background(p.Selected))
			}
			return attrs
		}),
	}
	row := kit.Clickable().Key(command.Label).Label(command.Label).Style(rowStyle...).AccessSelected(selected)
	row.Children(func() {
		ui.Icon(paletteGlyph(command.Label)).Style(
			style.Width(16),
			style.Height(16),
			style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
		)
		ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			ui.Text(command.Label).Style(
				style.FontSize(design.TypeSmallSize),
				style.FontWeight(500),
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.Ink })),
				style.MaxLines(1),
			)
			if command.Detail != "" {
				ui.Text(command.Detail).Style(
					style.FontSize(design.TypeCaptionSize),
					style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
					style.MaxLines(1),
				)
			}
		})
		if command.Shortcut != "" {
			kit.KbdChip(command.Shortcut)
		}
	})
	row.OnClick(func() {
		selectIndex(index)
		if onRun != nil {
			onRun(command)
		}
	})
}

func paletteGlyph(label string) *ui.SVG {
	switch {
	case strings.Contains(label, "创作"):
		return kit.IconPen
	case strings.Contains(label, "阅读"):
		return kit.IconRead
	case strings.Contains(label, "世界"):
		return kit.IconGlobe
	case strings.Contains(label, "设置"):
		return kit.IconGear
	case strings.Contains(label, "导出"), strings.Contains(label, "保存"):
		return kit.IconArchive
	case strings.Contains(label, "书架"):
		return kit.IconBookShelf
	default:
		return kit.IconSpark
	}
}
