package universeview

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
)

func editorHead(p Props, selection *ui.Signal[string]) paneHead {
	return paneHead{TitleFunc: func() string {
		return editorTitle(p, selection.Get())
	}}
}

func editorTitle(p Props, selected string) string {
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

func editor(p Props, selected string) {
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
			ui.Text(kindLabel(entry.Kind)).Style(
				style.FontSize(design.TypeCaptionSize),
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
				style.Grow(1),
			)
			enabled := p.Enabled(*entry)
			toggle := new(enabled)
			switchControl(toggle, switchLabel(p, *entry), func() {
				if p.OnToggle != nil {
					p.OnToggle(*entry, *toggle)
				}
			})
		})
		field("类型", func() {
			kind := new(kindLabel(entry.Kind))
			kit.SelectField(kind, []string{"全局预设", "共享世界书", "Skill"},
				func(option string) string { return option }, 0, design.ControlHeight, func() {
					if next := kindFromLabel(*kind); next != entry.Kind {
						entry.Kind = next
						entry.UpdatedAt = models.Now()
						if p.OnChanged != nil {
							p.OnChanged()
						}
					}
				})
		})
		field("标题", func() {
			kit.TextInput(&entry.Title).Style(style.Width(style.Fill)).Label("标题").Placeholder("通用叙事视角约定")
		})
		ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.Gap(design.Space1)).Children(func() {
			fieldLabel("内容")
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
					p.OnConfirmDelete(deletePrompt(entry.Title), accept)
				} else {
					accept()
				}
			})
		})
	})
}

func switchLabel(p Props, entry models.UniverseEntry) string {
	if p.HasSession {
		return "本书启用「" + entry.Title + "」"
	}
	return "全局启用「" + entry.Title + "」"
}

func kindLabel(kind models.UniverseEntryKind) string {
	switch kind {
	case models.UniversePreset:
		return "全局预设"
	case models.UniverseSkill:
		return "Skill"
	default:
		return "共享世界书"
	}
}

func kindFromLabel(label string) models.UniverseEntryKind {
	switch label {
	case "全局预设":
		return models.UniversePreset
	case "Skill":
		return models.UniverseSkill
	default:
		return models.UniverseWorldbook
	}
}

func deletePrompt(title string) string {
	title = strings.TrimSpace(title)
	if title == "" {
		return "删除此资料？"
	}
	return "删除「" + title + "」？"
}

func field(label string, control func()) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space1)).Children(func() {
		fieldLabel(label)
		ui.Column().Style(style.Width(style.Fill), style.MinWidth(0)).Children(control)
	})
}

func fieldLabel(label string) {
	c := ui.Current()
	ui.Text(label).Style(
		style.FontSize(design.TypeSmallSize),
		style.FontWeight(500),
		style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
	)
}

func switchControl(on *bool, label string, onChange func()) ui.Element {
	el := kit.Switch(on, label)
	if onChange != nil {
		el.OnChange(onChange)
	}
	return el
}
