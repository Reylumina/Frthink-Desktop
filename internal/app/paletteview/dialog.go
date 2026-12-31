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

// CommandID is the stable identifier of a command palette action.
type CommandID string

// Command IDs identify palette actions across renders and controller dispatch.
const (
	CommandNewProject       CommandID = "new-project"
	CommandOpenLibrary      CommandID = "open-library"
	CommandOpenSettings     CommandID = "open-settings"
	CommandOpenUniverse     CommandID = "open-universe"
	CommandOpenSkills       CommandID = "open-skills"
	CommandToggleFocusMode  CommandID = "toggle-focus-mode"
	CommandToggleSidebar    CommandID = "toggle-sidebar"
	CommandSaveCurrent      CommandID = "save-current"
	CommandOpenCurrentWrite CommandID = "open-current-write"
	CommandOpenCurrentRead  CommandID = "open-current-read"
	CommandOpenCurrentWorld CommandID = "open-current-world"
	CommandOpenPromptReview CommandID = "open-prompt-review"
	CommandExportCurrent    CommandID = "export-current"
)

// Command is one row in the command palette. Shortcut is shown only for
// commands that really have a window binding, so the palette teaches the keys
// instead of claiming them.
type Command struct {
	ID       CommandID
	Label    string
	Detail   string
	Shortcut string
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

// Actions handles the command palette's user actions.
type Actions interface {
	QueryChanged(query string)
	SelectionChanged(index int)
	RunCommand(id CommandID)
	Close()
}

// Props describes everything the command palette needs from its owner.
type Props struct {
	Commands []Command
	Query    *ui.Signal[string]
	Selected *ui.Signal[int]
	Actions  Actions
}

// Render draws the command palette.
func Render(p Props) {
	c := ui.Current()
	querySig := p.Query
	indexSig := p.Selected
	actions := p.Actions

	selectIndex := func(index int) {
		indexSig.Set(index)
		actions.SelectionChanged(index)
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
		actions.RunCommand(commands[index].ID)
	}

	palette := ui.Column().Style(style.Width(560), style.Gap(design.Space2)).Children(func() {
		paletteSearchBar(querySig, indexSig, selectIndex, move, run, actions)
		kit.HairlineRule()
		ui.Dynamic(func() {
			commands := FilterCommands(p.Commands, querySig.Get())
			if len(commands) == 0 {
				paletteEmptyState(c)
				return
			}
			paletteCommandList(c, commands, selection, selectIndex, actions)
		})
		kit.HairlineRule()
		ui.Text("↑↓ 选择   ↵ 执行   Esc 关闭   Cmd/Ctrl+K 再次打开").Style(
			style.FontSize(design.TypeCaptionSize),
			style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkTertiary })),
		)
	})
	palette.OnShortcut(0, ui.KeyEscape, actions.Close)
}

func paletteSearchBar(querySig *ui.Signal[string], indexSig *ui.Signal[int], selectIndex func(int), move func(int), run func(int), actions Actions) {
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
		field := kit.SearchField(querySig, "搜索命令，例如：设置、阅读、导出", func() {
			run(indexSig.Peek())
		}).AutoFocus().Style(style.Grow(1))
		field.OnChange(func() {
			actions.QueryChanged(querySig.Peek())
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

func paletteCommandList(c *ui.Context, commands []Command, selection *ui.Selector[int], selectIndex func(int), actions Actions) {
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
				paletteCommandRow(c, item.index, item.command, selection, selectIndex, actions)
			})
		})
	})
}

func paletteCommandRow(c *ui.Context, index int, command Command, selection *ui.Selector[int], selectIndex func(int), actions Actions) {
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
		actions.RunCommand(command.ID)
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
