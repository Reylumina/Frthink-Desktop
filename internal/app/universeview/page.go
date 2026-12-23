// Package universeview renders the shared universe master-detail workspace:
// typed universe entries, the selected entry editor and the shared reference
// library.
package universeview

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
)

// SharedSource is one row in the app-wide reference library.
type SharedSource struct {
	ID         string
	Name       string
	Detail     string
	Linked     bool
	Selected   bool
	ShowSwitch bool
}

// Props describes everything the shared universe workspace needs from its
// owner.
type Props struct {
	UIFont       string
	Narrow       bool
	ContentWidth float32

	Rev        *ui.Signal[uint64]
	Selected   *ui.Signal[string]
	CreateOpen *ui.Signal[bool]

	Entries    func() []models.UniverseEntry
	Entry      func(id string) *models.UniverseEntry
	Enabled    func(entry models.UniverseEntry) bool
	HasSession bool

	SharedSourcesRev *ui.Signal[uint64]
	SharedSources    func() []SharedSource

	OnBack          func()
	OnSelect        func(id string)
	OnNewEntry      func()
	OnNewShared     func()
	OnImportShared  func()
	OnToggle        func(entry models.UniverseEntry, on bool)
	OnSave          func(entry *models.UniverseEntry)
	OnDelete        func(id string)
	OnConfirmDelete func(prompt string, accept func())
	OnChanged       func()
	OnToggleShared  func(id string, on bool)
	OnOpenShared    func(id string)
}

type moduleHead struct {
	Title      string
	TitleValue func() string
	Hint       string
	State      string
	Actions    func()
}

var universeKinds = []models.UniverseEntryKind{
	models.UniversePreset,
	models.UniverseWorldbook,
	models.UniverseSkill,
}

// Render draws the shared universe workspace: an index beside the selected
// entry's editor at wide widths, stacked at narrow widths.
func Render(p Props) {
	if p.UIFont == "" {
		p.UIFont = design.FontFamily
	}
	if p.Rev == nil {
		p.Rev = ui.NewSignal[uint64](0)
	}
	if p.Selected == nil {
		p.Selected = ui.NewSignal("")
	}
	if p.CreateOpen == nil {
		p.CreateOpen = ui.NewSignal(false)
	}
	if p.SharedSourcesRev == nil {
		p.SharedSourcesRev = ui.NewSignal[uint64](0)
	}
	if p.Entries == nil {
		p.Entries = func() []models.UniverseEntry { return nil }
	}
	if p.Entry == nil {
		p.Entry = func(string) *models.UniverseEntry { return nil }
	}
	if p.Enabled == nil {
		p.Enabled = func(models.UniverseEntry) bool { return true }
	}
	selSig := p.Selected
	ui.Column().Style(kit.FillAreaStyle).Children(func() {
		universeHeader(p)
		ui.Dynamic(func() {
			p.Rev.Get()
			entries := p.Entries()
			if len(entries) == 0 {
				ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(style.Grow(1), style.Width(style.Fill)).Children(func() {
					ui.Column().Style(
						style.Width(p.ContentWidth),
						style.AlignSelf(style.Center),
						style.Padding(design.Space5, 0, design.Space6, 0),
					).Children(func() {
						modulePane(moduleHead{Title: "宇宙资料", Hint: "全局写作用，每本书可以单独启用。"},
							func() { universeList(p, entries, selSig) }).Style(style.Width(style.Fill))
					})
				})
				return
			}
			if p.Narrow {
				ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(style.Grow(1)).Children(func() {
					ui.Column().Style(
						style.Width(p.ContentWidth),
						style.AlignSelf(style.Center),
						style.Padding(design.Space4, 0, design.Space6, 0),
						style.Gap(design.Space3),
					).Children(func() {
						moduleCard(universeIndexHead(p), func() { universeList(p, entries, selSig) })
						moduleCard(universeEditorHead(p, selSig), func() {
							ui.Dynamic(func() { universeEditor(p, selSig.Get()) })
						})
					})
				})
				return
			}
			ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(style.Grow(1), style.Width(style.Fill)).Children(func() {
				ui.Row().Style(
					style.Width(p.ContentWidth),
					style.AlignSelf(style.Center),
					style.Padding(design.Space5, 0, design.Space6, 0),
					style.Gap(design.Space4),
					style.Align(style.Stretch),
				).Children(func() {
					modulePane(universeIndexHead(p), func() { universeList(p, entries, selSig) }).
						Style(style.Width(286), style.Height(style.Fill))
					modulePane(universeEditorHead(p, selSig), func() {
						ui.Dynamic(func() { universeEditor(p, selSig.Get()) })
					}).Style(style.Grow(1), style.Height(style.Fill))
				})
			})
		})
	})
}

func universeHeader(p Props) {
	meta := ""
	if !p.Narrow {
		meta = "全局预设、共享世界书与 Skill，跨书共用"
	}
	kit.WorkbenchTopBar(func() {
		kit.WorkbenchHeading(p.UIFont, "宇宙", meta)
		kit.WorkbenchActions(func() {
			kit.QuietButton("返回").OnClick(func() {
				if p.OnBack != nil {
					p.OnBack()
				}
			})
		})
	})
}

func universeIndexHead(p Props) moduleHead {
	hint := "全局写作用，每本书可以单独启用。"
	if p.HasSession {
		hint = "在本书里按需启用，改动对这本书生效。"
	}
	state := ""
	if n := len(p.Entries()); n > 0 {
		state = fmt.Sprintf("%d 条", n)
	}
	return moduleHead{Title: "宇宙资料", Hint: hint, State: state, Actions: func() {
		anchor := kit.QuietButton("新建资料")
		anchor.OnClick(func() {
			p.CreateOpen.Set(!p.CreateOpen.Peek())
		})
		kit.PopoverBase(anchor, p.CreateOpen, func(panel ui.Element) {
			panel = kit.StylePopover(panel, 148, design.Space2)
			panel.Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Gap(1)).Children(func() {
					item := func(label string, fn func()) {
						kit.TextAction(label).Style(
							style.Width(style.Fill),
							style.Height(design.ControlHeight),
							style.FontSize(design.TypeSmallSize),
						).OnClick(func() {
							p.CreateOpen.Set(false)
							fn()
						})
					}
					item("新建宇宙资料", func() {
						if p.OnNewEntry != nil {
							p.OnNewEntry()
						}
					})
					item("新建共享资料", func() {
						if p.OnNewShared != nil {
							p.OnNewShared()
						}
					})
					item("导入共享资料", func() {
						if p.OnImportShared != nil {
							p.OnImportShared()
						}
					})
				})
			})
		})
	}}
}

func universeEditorHead(p Props, selSig *ui.Signal[string]) moduleHead {
	return moduleHead{TitleValue: func() string {
		return universeEditorTitle(p, selSig.Get())
	}}
}

func universeEditorTitle(p Props, selected string) string {
	entry := p.Entry(selected)
	if entry == nil {
		return "内容"
	}
	title := entry.Title
	if strings.TrimSpace(title) == "" {
		title = "未命名资料"
	}
	return title
}

func universeList(p Props, entries []models.UniverseEntry, selSig *ui.Signal[string]) {
	c := ui.Current()
	sel := ui.NewSelector(selSig)
	if len(entries) == 0 {
		kit.EmptyState(kit.IconPlanet, "还没有宇宙资料",
			"全局预设、共享世界书和 Skill 都放在这里，跨书共用。",
			"新建宇宙资料", func() {
				if p.OnNewEntry != nil {
					p.OnNewEntry()
				}
			})
		sharedSourceListRegion(p)
		return
	}
	for _, kind := range universeKinds {
		count := 0
		for _, entry := range entries {
			if entry.Kind == kind {
				count++
			}
		}
		if count == 0 {
			continue
		}
		ui.Column().Style(
			style.Width(style.Fill),
			style.Padding(design.Space2, 0, design.Space1, 0),
			style.Gap(design.Space1),
		).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
				ui.Text(universeKindLabel(kind)).Style(
					style.FontSize(design.TypeCaptionSize),
					style.FontWeight(600),
					style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
				)
				ui.Spacer().Style(style.Grow(1))
				ui.Textf("%d", count).Style(
					style.FontSize(design.TypeCaptionSize),
					style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkTertiary })),
					style.FontFeatures("tnum"),
				)
			})
			kit.HairlineRule()
		})
		ui.Column().Style(style.Gap(1)).Children(func() {
			for i := range entries {
				if entries[i].Kind == kind {
					universeRow(p, entries[i], sel)
				}
			}
		})
	}
	sharedSourceListRegion(p)
}

func sharedSourceListRegion(p Props) {
	ui.Dynamic(func() {
		p.SharedSourcesRev.Get()
		sharedSourceList(p)
	})
}

func sharedSourceList(p Props) {
	if p.SharedSources == nil {
		return
	}
	sources := p.SharedSources()
	if len(sources) == 0 {
		return
	}
	c := ui.Current()
	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(design.Space3, 0, 0, 0),
		style.Gap(design.Space1),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
			ui.Text("共享资料").Style(
				style.FontSize(design.TypeCaptionSize),
				style.FontWeight(600),
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
			)
			ui.Spacer().Style(style.Grow(1))
			ui.Textf("%d", len(sources)).Style(
				style.FontSize(design.TypeCaptionSize),
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkTertiary })),
				style.FontFeatures("tnum"),
			)
		})
		kit.HairlineRule()
	})
	ui.Column().Style(style.Gap(1)).Children(func() {
		for _, source := range sources {
			sharedSourceRow(p, source)
		}
	})
}

func sharedSourceRow(p Props, source SharedSource) {
	row := libraryRow(libraryEntry{
		Label:    source.Name,
		Title:    source.Name,
		Detail:   source.Detail,
		Selected: source.Selected,
		Trailing: func() {
			if !source.ShowSwitch {
				return
			}
			on := new(source.Linked)
			compactSwitch(on, "本书引用「"+source.Name+"」", func() {
				if p.OnToggleShared != nil {
					p.OnToggleShared(source.ID, *on)
				}
			})
		},
	})
	row.OnClick(func() {
		if p.OnOpenShared != nil {
			p.OnOpenShared(source.ID)
		}
	})
}

func universeRow(p Props, entry models.UniverseEntry, sel *ui.Selector[string]) {
	title := entry.Title
	if strings.TrimSpace(title) == "" {
		title = "新建宇宙资料"
	}
	on := p.Enabled(entry)
	label := universeSwitchLabel(p, entry)
	detail, warning := "", false
	if !on {
		detail, warning = "已停用", true
	} else {
		detail = preview(entry.Body, 70)
	}
	row := libraryRow(libraryEntry{
		Label:   title,
		Title:   title,
		Detail:  detail,
		Warning: warning,
		SelectedFunc: func() bool {
			return sel.Is(entry.ID)
		},
		Trailing: func() {
			toggle := new(on)
			compactSwitch(toggle, label, func() {
				if p.OnToggle != nil {
					p.OnToggle(entry, *toggle)
				}
			})
		},
	})
	row.OnClick(func() {
		if p.OnSelect != nil {
			p.OnSelect(entry.ID)
		} else {
			p.Selected.Set(entry.ID)
		}
	})
}

func universeEditor(p Props, selected string) {
	c := ui.Current()
	entry := p.Entry(selected)
	if entry == nil {
		ui.Column().Style(style.Grow(1), style.Justify(style.Center)).Children(func() {
			kit.EmptyState(kit.IconUniverse, "还没有选中资料", "在左侧新建一条，或选中已有的一条。", "", nil)
		})
		return
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space4)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space3)).Children(func() {
			ui.Text(universeKindLabel(entry.Kind)).Style(
				style.FontSize(design.TypeCaptionSize),
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
				style.Grow(1),
			)
			on := p.Enabled(*entry)
			toggle := new(on)
			compactSwitch(toggle, universeSwitchLabel(p, *entry), func() {
				if p.OnToggle != nil {
					p.OnToggle(*entry, *toggle)
				}
			})
		})
		universeField("类型", func() {
			kind := new(universeKindLabel(entry.Kind))
			kit.SelectField(kind, []string{"全局预设", "共享世界书", "Skill"},
				func(option string) string { return option }, 0, design.ControlHeight, func() {
					if next := universeKindFromLabel(*kind); next != entry.Kind {
						entry.Kind = next
						entry.UpdatedAt = models.Now()
						if p.OnChanged != nil {
							p.OnChanged()
						}
					}
				})
		})
		universeField("标题", func() {
			kit.TextInput(&entry.Title).Style(style.Width(style.Fill)).Label("标题").Placeholder("通用叙事视角约定")
		})
		ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.Gap(design.Space1)).Children(func() {
			settingLabel("内容")
			kit.TextArea(&entry.Body).Label("内容").Placeholder("这部分会作为共享资料注入，写清适用范围。").Style(
				style.Height(240),
				style.Width(style.Fill),
				style.Grow(1),
			)
		})
		kit.HairlineRule()
		footer := ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2))
		footer.Children(func() {
			kit.PrimaryButton("保存").Disabled(strings.TrimSpace(entry.Title) == "").OnClick(func() {
				if p.OnSave != nil {
					p.OnSave(entry)
				}
			})
			remove := kit.QuietUntilHover(kit.DangerAction("删除"))
			remove.OnClick(func() {
				if p.OnDelete == nil {
					return
				}
				accept := func() { p.OnDelete(entry.ID) }
				if p.OnConfirmDelete != nil {
					p.OnConfirmDelete(universeDeletePrompt(entry.Title), accept)
				} else {
					accept()
				}
			})
		})
	})
}

func universeSwitchLabel(p Props, entry models.UniverseEntry) string {
	if p.HasSession {
		return "本书启用「" + entry.Title + "」"
	}
	return "全局启用「" + entry.Title + "」"
}

func universeKindLabel(kind models.UniverseEntryKind) string {
	switch kind {
	case models.UniversePreset:
		return "全局预设"
	case models.UniverseSkill:
		return "Skill"
	default:
		return "共享世界书"
	}
}

func universeKindFromLabel(label string) models.UniverseEntryKind {
	switch label {
	case "全局预设":
		return models.UniversePreset
	case "Skill":
		return models.UniverseSkill
	default:
		return models.UniverseWorldbook
	}
}

func universeDeletePrompt(title string) string {
	title = strings.TrimSpace(title)
	if title == "" {
		return "删除此资料？"
	}
	return "删除「" + title + "」？"
}

func universeField(label string, control func()) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space1)).Children(func() {
		settingLabel(label)
		ui.Column().Style(style.Width(style.Fill), style.MinWidth(0)).Children(control)
	})
}

func settingLabel(label string) {
	c := ui.Current()
	ui.Text(label).Style(
		style.FontSize(design.TypeSmallSize),
		style.FontWeight(500),
		style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
	)
}

func moduleCard(head moduleHead, body func()) {
	modulePane(head, body).Style(style.Width(style.Fill))
}

func modulePane(head moduleHead, body func()) ui.Element {
	return kit.CardMaterial().Style(style.MinHeight(0), style.Padding(design.Space5)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Gap(design.Space4)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.NoShrink(true), style.Gap(design.Space1)).Children(func() { cardHead(head) })
			body()
		})
	})
}

func cardHead(head moduleHead) {
	c := ui.Current()
	if head.Title != "" || head.TitleValue != nil {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space3)).Children(func() {
			var title ui.Element
			if head.TitleValue != nil {
				title = ui.Text(head.TitleValue)
			} else {
				title = ui.Text(head.Title)
			}
			title.Style(
				style.FontSize(design.TypeHeadingSize),
				style.FontWeight(600),
				style.LetterSpacing(-0.2),
				style.MaxLines(1),
				style.NoShrink(true),
			)
			if head.State != "" {
				kit.StatusPill(head.State, kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted }))
			}
			ui.Spacer().Style(style.Grow(1))
			if head.Actions != nil {
				head.Actions()
			}
		})
	}
	if head.Hint != "" {
		ui.Text(head.Hint).Style(
			style.FontSize(design.TypeSmallSize),
			style.MaxLines(1),
			style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
		)
	}
}

func compactSwitch(on *bool, label string, onChange func()) ui.Element {
	el := kit.Switch(on, label)
	if onChange != nil {
		el.OnChange(onChange)
	}
	return el
}

type libraryEntry struct {
	Label        string
	Title        string
	Detail       string
	Warning      bool
	Selected     bool
	SelectedFunc func() bool
	Trailing     func()
}

func libraryRow(entry libraryEntry) ui.Element {
	c := ui.Current()
	selected := func() bool { return entry.Selected }
	if entry.SelectedFunc != nil {
		selected = entry.SelectedFunc
	}
	rowStyle := []style.Attr{
		style.Width(style.Fill),
		style.Padding(design.Space2, design.Space2),
		style.Gap(design.Space2),
		style.Align(style.Center),
		style.Radius(design.RadiusControl),
		kit.MotionHover,
	}
	rowStyle = append(rowStyle, style.Dynamic(func() style.Attr {
		p := design.For(c.Theme())
		if selected() {
			return style.Background(p.Selected)
		}
		return style.Hover(style.Background(p.Hover))
	}))
	outer := ui.Row().Style(rowStyle...)
	var button ui.Element
	outer.Children(func() {
		button = kit.Clickable().Label(entry.Label).Style(
			style.Grow(1),
			style.MinWidth(0),
			style.Padding(0),
			style.Align(style.Center),
			style.Radius(design.RadiusTight),
			style.Pressed(style.Scale(0.99)),
			kit.MotionSurface,
		).AccessSelected(selected)
		button.Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(design.Space1)).Children(func() {
				ui.Text(entry.Title).Style(style.FontSize(design.TypeUISize), style.FontWeight(600), style.MaxLines(1))
				if entry.Detail != "" {
					ui.Text(entry.Detail).Style(
						style.FontSize(design.TypeCaptionSize),
						style.MaxLines(1),
						style.FontFeatures("tnum"),
						kit.DeskStyle(c, func(p design.Palette) style.Attr {
							color := p.InkMuted
							if entry.Warning {
								color = p.Warning
							}
							return style.TextColor(color)
						}),
					)
				}
			})
		})
		if entry.Trailing != nil {
			entry.Trailing()
		}
	})
	return button
}

func preview(text string, limit int) string {
	if limit < 0 {
		limit = 0
	}
	if !strings.ContainsAny(text, "\r\n") {
		count := 0
		for offset := 0; offset < len(text); {
			if count == limit {
				return text[:offset] + "…"
			}
			_, size := utf8.DecodeRuneInString(text[offset:])
			if size == 0 {
				break
			}
			offset += size
			count++
		}
		return text
	}
	var b strings.Builder
	b.Grow(min(len(text), limit*3+3))
	runes := 0
	truncated := false
	writePart := func(part string) bool {
		for offset := 0; offset < len(part); {
			if runes >= limit {
				truncated = true
				return false
			}
			r, size := utf8.DecodeRuneInString(part[offset:])
			if size == 0 {
				break
			}
			b.WriteRune(r)
			offset += size
			runes++
		}
		return true
	}
	first := true
	start := 0
	for i := 0; i <= len(text); i++ {
		if i < len(text) && text[i] != '\r' && text[i] != '\n' {
			continue
		}
		part := strings.TrimSpace(text[start:i])
		start = i + 1
		if part == "" {
			continue
		}
		if !first && !writePart("；") {
			break
		}
		first = false
		if !writePart(part) {
			break
		}
	}
	if truncated {
		b.WriteString("…")
	}
	return b.String()
}
