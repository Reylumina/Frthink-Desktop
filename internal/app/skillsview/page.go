// Package skillsview renders the skills workspace: the skill index and the
// selected skill's editor.
package skillsview

import (
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
)

// PresetID selects the global preset document in the index.
const PresetID = "__global_preset"

// FlavorID selects the AI flavor rules document in the index.
const FlavorID = "__ai_flavor"

// Props describes everything the skills workspace needs from its owner.
type Props struct {
	Skills          []models.Skill
	GlobalPreset    *string
	AIFlavorRules   *string
	Selected        *ui.Signal[string]
	Narrow          bool
	OnSelect        func(id string)
	OnCreate        func()
	OnDelete        func(id string)
	OnConfirmDelete func(prompt string, accept func())
	OnToggle        func(id string, enabled bool)
	OnSave          func() bool
	OnToast         func(text string)
}

// Render draws the skills workspace: a master-detail pair at wide widths and a
// stacked pair at narrow widths.
func Render(p Props) {
	selSig := p.Selected
	if selSig == nil {
		selSig = ui.NewSignal(PresetID)
	}
	selectID := func(id string) {
		if p.OnSelect != nil {
			p.OnSelect(id)
			return
		}
		selSig.Set(id)
	}
	if p.Narrow {
		ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(style.Grow(1), style.MinHeight(0)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space4)).Children(func() {
				kit.CardMaterial().Style(style.Padding(design.Space4)).Children(func() {
					skillsList(p, selSig, selectID)
				})
				kit.CardMaterial().Style(style.Padding(design.Space4)).Children(func() {
					ui.Dynamic(func() {
						skillEditor(p, selSig.Get())
					})
				})
			})
		})
		return
	}
	ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(style.Grow(1), style.Width(style.Fill)).Children(func() {
		// The index and the editor share one height, so the page reads as one workspace
		// rather than two cards that stop at different places.
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Stretch), style.Gap(design.Space4)).Children(func() {
			index := kit.CardMaterial().Style(style.Width(286), style.Padding(design.Space5), style.Overflow(style.Clip))
			index.Children(func() {
				skillsList(p, selSig, selectID)
			})
			editor := kit.CardMaterial().Style(style.Grow(1), style.Padding(design.Space5), style.Gap(design.Space4), style.Overflow(style.Clip))
			editor.Children(func() {
				ui.Dynamic(func() {
					skillEditor(p, selSig.Get())
				})
			})
		})
	})
}

func skillsList(p Props, selSig *ui.Signal[string], selectID func(string)) {
	c := ui.Current()
	sel := ui.NewSelector(selSig)
	sectionLabel("技能")
	if len(p.Skills) == 0 {
		ui.Text("还没有技能").Style(
			style.FontSize(design.TypeCaptionSize),
			style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
			style.Padding(2, 0),
		)
	} else {
		ui.Column().Style(style.Gap(1)).Children(func() {
			for i := range p.Skills {
				skillRow(p, &p.Skills[i], sel, selectID)
			}
		})
	}
	sectionLabel("预设与规则")
	ui.Column().Style(style.Gap(1)).Children(func() {
		fixedSkillRow(PresetID, "全局预设", stringValue(p.GlobalPreset), sel, selectID)
		fixedSkillRow(FlavorID, "去 AI 味规则", stringValue(p.AIFlavorRules), sel, selectID)
	})
}

func skillRow(p Props, skill *models.Skill, sel *ui.Selector[string], selectID func(string)) {
	name := skill.Name
	if strings.TrimSpace(name) == "" {
		name = "未命名技能"
	}
	detail := preview(skill.Content, 60)
	if detail == "" {
		detail = "未填写"
	}
	row := libraryRow(libraryEntry{
		Label:  skill.Name,
		Title:  name,
		Detail: detail,
		SelectedFunc: func() bool {
			return sel.Is(skill.ID)
		},
		Trailing: func() {
			enabled := new(skill.Enabled)
			compactSwitch(enabled, "启用「"+skill.Name+"」", func() {
				if p.OnToggle != nil {
					p.OnToggle(skill.ID, *enabled)
				}
			})
		},
	})
	row.OnClick(func() {
		selectID(skill.ID)
	})
}

func fixedSkillRow(id, title, body string, sel *ui.Selector[string], selectID func(string)) {
	detail := preview(body, 60)
	if detail == "" {
		detail = "未填写"
	}
	row := libraryRow(libraryEntry{
		Label:  title,
		Title:  title,
		Detail: detail,
		SelectedFunc: func() bool {
			return sel.Is(id)
		},
	})
	row.OnClick(func() {
		selectID(id)
	})
}

func skillEditor(p Props, selected string) {
	c := ui.Current()
	switch selected {
	case PresetID:
		skillTextEditor(p, "全局预设", p.GlobalPreset, "预设内容")
		return
	case FlavorID:
		skillTextEditor(p, "去 AI 味规则", p.AIFlavorRules, "写作规则")
		return
	}
	skill := skillByID(p.Skills, selected)
	if skill == nil {
		ui.Column().Style(style.Padding(design.Space10), style.Gap(design.Space3)).Children(func() {
			ui.Text("还没有技能").Style(style.FontSize(design.TypeHeadingSize), style.FontWeight(600))
			kit.TextAction("新建技能").OnClick(func() {
				if p.OnCreate != nil {
					p.OnCreate()
				}
			})
		})
		return
	}
	ui.Column().Style(style.Gap(design.Space3)).Children(func() {
		ui.Text("技能名").Style(
			style.FontSize(design.TypeCaptionSize),
			style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
		)
		kit.TextInput(&skill.Name).Label("技能名")
		ui.Text("技能内容").Style(
			style.FontSize(design.TypeCaptionSize),
			style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
		)
		kit.TextArea(&skill.Content).Label("技能内容").Placeholder("技能内容").Style(style.Height(280))
		kit.Checkbox(&skill.Enabled, "启用技能")
		ui.Row().Style(style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
			// The page footer owns the one solid action; this saves the same document, so
			// it is a secondary control rather than a second primary button.
			kit.SecondaryButton("保存").OnClick(func() {
				if p.OnSave != nil && p.OnSave() && p.OnToast != nil {
					p.OnToast("已保存")
				}
			})
			kit.DangerAction("删除技能").OnClick(func() {
				accept := func() {
					if p.OnDelete != nil {
						p.OnDelete(skill.ID)
					}
				}
				if p.OnConfirmDelete != nil {
					p.OnConfirmDelete(skillDeletePrompt(skill.Name), accept)
				} else {
					accept()
				}
			})
		})
	})
}

func skillTextEditor(p Props, title string, text *string, placeholder string) {
	if text == nil {
		text = new(string)
	}
	ui.Column().Style(style.Gap(design.Space3)).Children(func() {
		ui.Text(title).Style(style.FontSize(design.TypeHeadingSize), style.FontWeight(600))
		kit.TextArea(text).Label(title).Placeholder(placeholder).Style(style.Height(300))
		kit.SecondaryButton("保存").OnClick(func() {
			if p.OnSave != nil && p.OnSave() && p.OnToast != nil {
				p.OnToast("已保存")
			}
		})
	})
}

func skillByID(skills []models.Skill, id string) *models.Skill {
	for i := range skills {
		if skills[i].ID == id {
			return &skills[i]
		}
	}
	return nil
}

func skillDeletePrompt(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "删除这个技能？"
	}
	return "删除「" + name + "」？"
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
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

func sectionLabel(text string) {
	c := ui.Current()
	ui.Text(text).Style(
		style.FontSize(design.TypeCaptionSize),
		style.FontWeight(400),
		style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
	)
}

func compactSwitch(on *bool, label string, onChange func()) ui.Element {
	el := kit.Switch(on, label)
	if onChange != nil {
		el.OnChange(onChange)
	}
	return el
}

// libraryEntry describes one row in a library index. Title and Detail are the
// two lines; Trailing adds a control at the end, usually the row's switch.
type libraryEntry struct {
	Label        string
	Title        string
	Detail       string
	Warning      bool
	Selected     bool
	SelectedFunc func() bool
	Trailing     func()
}

// libraryRow draws one selectable row of a library index. The row is a plain
// Row around a label button, not one button wrapping the trailing control: a
// switch nested inside a button disappears from the accessibility tree and
// cannot take focus.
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
