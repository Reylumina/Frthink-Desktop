// Package skillsview renders the skills workspace: the skill index and the
// selected skill's editor.
package skillsview

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
	"frthink/internal/textutil"
)

// PresetID selects the global preset document in the index.
const PresetID = "__global_preset"

// FlavorID selects the AI flavor rules document in the index.
const FlavorID = "__ai_flavor"

// StyleLibID selects the v0.8.405 Style Library workspace in the index.
const StyleLibID = "__style_library"

// Selection is a reactive string selection readable and writable by the view.
type Selection interface {
	ui.Reader[string]
	Set(string)
}

// Props describes everything the skills workspace needs from its owner.
type Props struct {
	Skills                []models.Skill
	GlobalPresets         *ui.Store[[]models.GlobalPresetItem]
	AIFlavorRules         *ui.Store[[]models.AIFlavorRule]
	ForbiddenWords        []string
	ForbiddenDraft        *ui.Signal[string]
	Selected              Selection
	Narrow                bool
	OnSelect              func(id string)
	OnCreate              func()
	OnImportSkill         func()
	OnDelete              func(id string)
	OnConfirmDelete       func(prompt string, accept func())
	OnAddPreset           func()
	OnDeletePreset        func(id string)
	OnAddFlavorRule       func()
	OnDeleteFlavorRule    func(id string)
	OnAddForbiddenWords   func(raw string)
	OnRemoveForbiddenWord func(word string)
	OnToggle              func(id string, enabled bool)
	OnSave                func() bool
	OnToast               func(text string)
	StyleLibContent       func()
	StyleLibCount         int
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
					skillsEditor(p, selSig)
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
				skillsEditor(p, selSig)
			})
		})
	})
}

func skillsEditor(p Props, selSig Selection) {
	ui.Dynamic(func() {
		skillEditor(p, selSig.Get())
	})
}

func skillsList(p Props, selSig Selection, selectID func(string)) {
	c := ui.Current()
	sel := ui.NewSelector(selSig)
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
		sectionLabel("技能")
		ui.Spacer().Style(style.Grow(1))
		if p.OnImportSkill != nil {
			kit.TextAction("导入转通用").OnClick(p.OnImportSkill)
		}
	})
	if len(p.Skills) == 0 {
		ui.Text("还没有技能").Style(
			style.FontSize(design.TypeCaptionSize),
			style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
			style.Padding(2, 0),
		)
	} else {
		ui.Column().Style(style.Gap(1)).Children(func() {
			ui.For(p.Skills, func(skill models.Skill) string { return skill.ID }, func(skill models.Skill) {
				skillRow(p, skill, sel, selectID)
			})
		})
	}
	sectionLabel("预设与规则")
	ui.Column().Style(style.Gap(1)).Children(func() {
		presetPreview := func() string {
			if p.GlobalPresets == nil {
				return ""
			}
			return presetSummary(p.GlobalPresets.Get())
		}
		flavorPreview := func() string {
			if p.AIFlavorRules == nil {
				return ""
			}
			return flavorSummary(p.AIFlavorRules.Get())
		}
		ui.DynamicOn(presetPreview, func(detail string) {
			fixedSkillRow(PresetID, "全局预设", detail, sel, selectID)
		})
		ui.DynamicOn(flavorPreview, func(detail string) {
			fixedSkillRow(FlavorID, "去 AI 味规则", detail, sel, selectID)
		})
		if p.StyleLibContent != nil {
			styleDetail := "管理与学习写作风格"
			if p.StyleLibCount > 0 {
				styleDetail = "已收录文风技能"
			}
			fixedSkillRow(StyleLibID, "文风库", styleDetail, sel, selectID)
		}
	})
}

func skillRow(p Props, skill models.Skill, sel *ui.Selector[string], selectID func(string)) {
	name := skill.Name
	if strings.TrimSpace(name) == "" {
		name = "未命名技能"
	}
	detail := textutil.Preview(skill.Content, 60)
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
	detail := textutil.Preview(body, 60)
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
		presetItemsEditor(p)
		return
	case FlavorID:
		flavorRulesEditor(p)
		return
	case StyleLibID:
		if p.StyleLibContent != nil {
			p.StyleLibContent()
			return
		}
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
		ui.Text("分类（可选）").Style(
			style.FontSize(design.TypeCaptionSize),
			style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
		)
		kit.TextInput(&skill.Category).Label("分类").Placeholder("例如：文风、审校、叙事")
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

func presetItemsEditor(p Props) {
	c := ui.Current()
	store := p.GlobalPresets
	if store == nil {
		store = ui.NewStore([]models.GlobalPresetItem{})
	}
	saveNow := func() {
		if p.OnSave != nil && p.OnSave() && p.OnToast != nil {
			p.OnToast("已保存")
		}
	}
	ui.Column().Style(style.Gap(design.Space3)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
			ui.Text("全局预设").Style(style.FontSize(design.TypeHeadingSize), style.FontWeight(600), style.Grow(1))
			kit.SecondaryButton("新增预设条目").OnClick(func() {
				if p.OnAddPreset != nil {
					p.OnAddPreset()
					return
				}
				store.Update(func(list *[]models.GlobalPresetItem) {
					*list = append(*list, models.GlobalPresetItem{
						ID:      models.NewID(),
						Title:   "新预设条目",
						Enabled: true,
					})
				})
			})
		})
		ui.Show(func() bool {
			return len(store.Get()) == 0
		}, func() {
			ui.Text("还没有全局预设条目，点击「新增预设条目」开始添加。").Style(
				style.FontSize(design.TypeCaptionSize),
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
			)
		})
		ui.ForStore(store, func(item models.GlobalPresetItem) string { return item.ID }, func(item *ui.Store[models.GlobalPresetItem]) {
			current := item.Peek()
			title := item.Field(func(it *models.GlobalPresetItem) *string { return &it.Title })
			content := item.Field(func(it *models.GlobalPresetItem) *string { return &it.Content })
			enabled := item.Field(func(it *models.GlobalPresetItem) *bool { return &it.Enabled })
			ui.Column().Style(
				style.Width(style.Fill),
				style.Padding(design.Space3),
				style.Gap(design.Space2),
				style.Radius(design.RadiusControl),
				kit.DeskStyle(c, func(pal design.Palette) style.Attr {
					return style.Of(
						style.Background(pal.Sheet),
						style.BorderWidth(1),
						style.BorderColor(pal.Rule),
					)
				}),
			).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
					kit.TextInput(title).Label("预设标题").Placeholder("预设标题").Style(style.Grow(1))
					compactSwitch(enabled, "启用预设「"+current.Title+"」", func() {
						if p.OnSave != nil {
							p.OnSave()
						}
					})
					kit.DangerAction("删除").OnClick(func() {
						if p.OnDeletePreset != nil {
							p.OnDeletePreset(current.ID)
							return
						}
						store.Update(func(list *[]models.GlobalPresetItem) {
							*list = slices.DeleteFunc(*list, func(it models.GlobalPresetItem) bool { return it.ID == current.ID })
						})
					})
				})
				kit.TextArea(content).Label("预设内容").Placeholder("预设内容").Style(style.Height(110))
			})
		})
		ui.Row().Style(style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
			kit.SecondaryButton("保存").OnClick(saveNow)
		})
	})
}

func flavorRulesEditor(p Props) {
	c := ui.Current()
	store := p.AIFlavorRules
	if store == nil {
		store = ui.NewStore([]models.AIFlavorRule{})
	}
	saveNow := func() {
		if p.OnSave != nil && p.OnSave() && p.OnToast != nil {
			p.OnToast("已保存")
		}
	}
	ui.Column().Style(style.Gap(design.Space3)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
			ui.Text("去 AI 味规则").Style(style.FontSize(design.TypeHeadingSize), style.FontWeight(600), style.Grow(1))
			kit.SecondaryButton("新增规则").OnClick(func() {
				if p.OnAddFlavorRule != nil {
					p.OnAddFlavorRule()
					return
				}
				store.Update(func(list *[]models.AIFlavorRule) {
					*list = append(*list, models.AIFlavorRule{
						ID:      models.NewID(),
						Enabled: true,
						Kind:    "rule",
					})
				})
			})
		})
		ui.Show(func() bool {
			return len(store.Get()) == 0
		}, func() {
			ui.Text("还没有去 AI 味规则，点击「新增规则」开始添加。").Style(
				style.FontSize(design.TypeCaptionSize),
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
			)
		})
		ui.ForStore(store, func(rule models.AIFlavorRule) string { return rule.ID }, func(rule *ui.Store[models.AIFlavorRule]) {
			current := rule.Peek()
			text := rule.Field(func(r *models.AIFlavorRule) *string { return &r.Text })
			enabled := rule.Field(func(r *models.AIFlavorRule) *bool { return &r.Enabled })
			ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
				kit.TextInput(text).Label("规则内容").Placeholder("例如：禁用排比与总结性结尾").Style(style.Grow(1))
				compactSwitch(enabled, "启用规则", func() {
					if p.OnSave != nil {
						p.OnSave()
					}
				})
				kit.DangerAction("删除").OnClick(func() {
					if p.OnDeleteFlavorRule != nil {
						p.OnDeleteFlavorRule(current.ID)
						return
					}
					store.Update(func(list *[]models.AIFlavorRule) {
						*list = slices.DeleteFunc(*list, func(r models.AIFlavorRule) bool { return r.ID == current.ID })
					})
				})
			})
		})
		ui.Row().Style(style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
			kit.SecondaryButton("保存").OnClick(saveNow)
		})
		forbiddenWordsSection(c, p)
	})
}

func forbiddenWordsSection(c *ui.Context, p Props) {
	draft := p.ForbiddenDraft
	if draft == nil {
		draft = ui.NewSignal("")
	}
	kit.HairlineRule()
	ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
		ui.Text("禁止词汇").Style(style.FontSize(design.TypeHeadingSize), style.FontWeight(600))
		ui.Text("支持逗号、分号或换行批量粘贴，增强写作评审会自动扫描并拦截命中词。").Style(
			style.FontSize(design.TypeCaptionSize),
			style.TextColor(kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.InkMuted })),
		)
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Start)).Children(func() {
			ui.TextArea(draft).Label("批量禁止词汇").Placeholder("例如：宛如，仿佛，突然间").Style(
				style.Grow(1),
				style.Height(64),
				style.MinHeight(64),
				style.FontSize(design.TypeSmallSize),
			)
			kit.SecondaryButton("批量添加").OnClick(func() {
				raw := strings.TrimSpace(draft.Peek())
				if raw == "" {
					return
				}
				if p.OnAddForbiddenWords != nil {
					p.OnAddForbiddenWords(raw)
				}
				draft.Set("")
			})
		})
		if len(p.ForbiddenWords) == 0 {
			ui.Text("还没有禁止词汇。").Style(
				style.FontSize(design.TypeCaptionSize),
				style.TextColor(kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.InkMuted })),
			)
			return
		}
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(design.Space1), style.Align(style.Center)).Children(func() {
			for _, w := range p.ForbiddenWords {
				word := w
				ui.Row().Style(
					style.Padding(2, design.Space2),
					style.Gap(4),
					style.Align(style.Center),
					style.Radius(design.RadiusPill),
					kit.DeskStyle(c, func(pal design.Palette) style.Attr {
						return style.Of(
							style.Background(pal.Sheet),
							style.BorderWidth(1),
							style.BorderColor(pal.Rule),
						)
					}),
				).Children(func() {
					ui.Text(word).Style(style.FontSize(design.TypeCaptionSize), kit.TextInk())
					kit.TextAction("×").Label("删除禁止词「" + word + "」").OnClick(func() {
						if p.OnRemoveForbiddenWord != nil {
							p.OnRemoveForbiddenWord(word)
						}
					})
				})
			}
		})
	})
}

func presetSummary(items []models.GlobalPresetItem) string {
	for _, item := range items {
		if !item.Enabled {
			continue
		}
		if preview := textutil.Preview(item.Content, 60); preview != "" {
			return preview
		}
	}
	return ""
}

func flavorSummary(rules []models.AIFlavorRule) string {
	for _, rule := range rules {
		if !rule.Enabled {
			continue
		}
		if preview := textutil.Preview(rule.Text, 60); preview != "" {
			return preview
		}
	}
	return ""
}

func skillByID(skills []models.Skill, id string) *models.Skill {
	index := slices.IndexFunc(skills, func(skill models.Skill) bool { return skill.ID == id })
	if index < 0 {
		return nil
	}
	return &skills[index]
}

func skillDeletePrompt(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "删除这个技能？"
	}
	return "删除「" + name + "」？"
}

func sectionLabel(text string) {
	c := ui.Current()
	ui.Text(text).Style(
		style.FontSize(design.TypeCaptionSize),
		style.FontWeight(400),
		style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
	)
}

func compactSwitch[T kit.BoolInput](on T, label string, onChange func()) ui.Element {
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
	SelectedFunc func() bool
	Trailing     func()
}

// libraryRow draws one selectable row of a library index. The row is a plain
// Row around a label button, not one button wrapping the trailing control: a
// switch nested inside a button disappears from the accessibility tree and
// cannot take focus.
func libraryRow(entry libraryEntry) ui.Element {
	c := ui.Current()
	selected := entry.SelectedFunc
	if selected == nil {
		selected = func() bool { return false }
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
							return style.TextColor(p.InkMuted)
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
