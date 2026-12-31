package worldview

import (
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
	"frthink/internal/textutil"
)

func entryRoleplayTriggerCollapsible(entry *models.WorldbookEntry, characters []models.CharacterCard, locations []RoleplayTriggerOption, onChange func()) {
	ctx := ui.Current()
	open := ui.NewSignal(false)
	kit.Collapsible("演绎触发设置", open, func() {
		currentMount := strings.ToUpper(strings.TrimSpace(entry.RoleplayMountMode))
		if currentMount != "TRIGGERED" && currentMount != "PROGRESSIVE" {
			currentMount = "ALWAYS"
		}
		selectedMount := new(currentMount)
		mountLabel := func(option string) string {
			switch option {
			case "TRIGGERED":
				return "场景触发"
			case "PROGRESSIVE":
				return "渐进披露"
			default:
				return "常驻"
			}
		}
		ui.Row().Style(style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
			ui.Text("挂载模式").Style(
				style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkMuted })),
				style.Width(72),
			)
			kit.SelectField(selectedMount, []string{"ALWAYS", "TRIGGERED", "PROGRESSIVE"}, mountLabel, 140, design.ControlHeight, func() {
				prev := strings.ToUpper(strings.TrimSpace(entry.RoleplayMountMode))
				if prev == "" {
					prev = "ALWAYS"
				}
				if *selectedMount == prev {
					return
				}
				entry.RoleplayMountMode = *selectedMount
				if onChange != nil {
					onChange()
				}
			})
		})
		kit.TextInput(&entry.RoleplaySummary).Label("演绎摘要").Placeholder("导演提示词优先使用的简短摘要（可选）").OnChange(func() {
			if onChange != nil {
				onChange()
			}
		})
		roleplayKeysDraft := strings.Join(entry.RoleplayKeywords, "，")
		kit.TextInput(&roleplayKeysDraft).Label("触发关键词（逗号分隔）").Placeholder("输入触发词，用逗号或顿号分隔…").OnChange(func() {
			entry.RoleplayKeywords = textutil.SplitList(roleplayKeysDraft)
			if onChange != nil {
				onChange()
			}
		})
		entryRoleplayTargetPicker(
			ctx,
			"触发人物",
			"暂无可选人物。",
			func() []string { return entry.RoleplayCharacterIDs },
			roleplayTriggerCharacterOptions(characters, entry.RoleplayCharacterIDs),
			func(next []string) {
				entry.RoleplayCharacterIDs = next
				if onChange != nil {
					onChange()
				}
			},
		)
		entryRoleplayTargetPicker(
			ctx,
			"触发地点",
			"暂无可选地点，请先在演绎配置中建立地点。",
			func() []string { return entry.RoleplayLocationIDs },
			roleplayTriggerLocationOptions(locations, entry.RoleplayLocationIDs),
			func(next []string) {
				entry.RoleplayLocationIDs = next
				if onChange != nil {
					onChange()
				}
			},
		)
		stickyDraft := ""
		if entry.RoleplayStickyTurns > 0 {
			stickyDraft = strconv.Itoa(entry.RoleplayStickyTurns)
		}
		probDraft := ""
		if entry.RoleplayTriggerProbability > 0 {
			probDraft = strconv.Itoa(entry.RoleplayTriggerProbability)
		}
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space4), style.Wrap(true), style.Align(style.Center)).Children(func() {
			ui.Row().Style(style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
				ui.Text("粘滞回合").Style(
					style.FontSize(design.TypeSmallSize),
					style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkMuted })),
				)
				kit.CompactTextInput(&stickyDraft).Label("粘滞回合").Placeholder("0").Style(style.Width(72)).OnChange(func() {
					trimmed := strings.TrimSpace(stickyDraft)
					next := 0
					if trimmed != "" {
						v, err := strconv.Atoi(trimmed)
						if err != nil || v < 0 {
							return
						}
						next = v
					}
					if entry.RoleplayStickyTurns == next {
						return
					}
					entry.RoleplayStickyTurns = next
					if onChange != nil {
						onChange()
					}
				})
			})
			ui.Row().Style(style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
				ui.Text("触发概率 %").Style(
					style.FontSize(design.TypeSmallSize),
					style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkMuted })),
				)
				kit.CompactTextInput(&probDraft).Label("触发概率 %").Placeholder("0–100").Style(style.Width(72)).OnChange(func() {
					trimmed := strings.TrimSpace(probDraft)
					next := 0
					if trimmed != "" {
						v, err := strconv.Atoi(trimmed)
						if err != nil {
							return
						}
						next = max(0, min(100, v))
					}
					if entry.RoleplayTriggerProbability == next {
						return
					}
					entry.RoleplayTriggerProbability = next
					if onChange != nil {
						onChange()
					}
				})
			})
		})
	})
}

func entryRoleplayTargetPicker(
	ctx *ui.Context,
	title string,
	emptyText string,
	selected func() []string,
	options []RoleplayTriggerOption,
	onUpdate func([]string),
) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space1)).Children(func() {
		ui.Text(title).Style(
			style.FontSize(design.TypeSmallSize),
			style.LineHeight(design.TypeSmallLine),
			style.FontWeight(500),
			style.TextColor(kit.DeskColor(ctx, func(p design.Palette) style.Color { return p.InkMuted })),
		)
		if len(options) == 0 {
			ui.Text(emptyText).Style(
				style.FontSize(design.TypeCaptionSize),
				style.TextColor(kit.DeskColor(ctx, func(p design.Palette) style.Color { return p.InkTertiary })),
			)
			return
		}
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space3), style.Wrap(true), style.Align(style.Center)).Children(func() {
			for _, option := range options {
				id := option.ID
				checked := slices.Contains(selected(), id)
				kit.Checkbox(&checked, option.Name).OnChange(func() {
					current := slices.Clone(selected())
					if checked {
						if !slices.Contains(current, id) {
							current = append(current, id)
						}
					} else {
						current = slices.DeleteFunc(current, func(value string) bool { return value == id })
					}
					if onUpdate != nil {
						onUpdate(current)
					}
				})
			}
		})
	})
}

func roleplayTriggerCharacterOptions(cards []models.CharacterCard, saved []string) []RoleplayTriggerOption {
	options := make([]RoleplayTriggerOption, 0, len(cards)+len(saved))
	seen := make(map[string]bool, len(cards)+len(saved))
	for _, card := range cards {
		id := strings.TrimSpace(card.ID)
		if id == "" || seen[id] {
			continue
		}
		name := strings.TrimSpace(card.Name)
		if name == "" {
			name = id
		}
		options = append(options, RoleplayTriggerOption{ID: id, Name: name})
		seen[id] = true
	}
	return appendSavedTriggerOptions(options, saved, seen)
}

func roleplayTriggerLocationOptions(locations []RoleplayTriggerOption, saved []string) []RoleplayTriggerOption {
	options := make([]RoleplayTriggerOption, 0, len(locations)+len(saved))
	seen := make(map[string]bool, len(locations)+len(saved))
	for _, option := range locations {
		id := strings.TrimSpace(option.ID)
		if id == "" || seen[id] {
			continue
		}
		name := strings.TrimSpace(option.Name)
		if name == "" {
			name = id
		}
		options = append(options, RoleplayTriggerOption{ID: id, Name: name})
		seen[id] = true
	}
	return appendSavedTriggerOptions(options, saved, seen)
}

func appendSavedTriggerOptions(options []RoleplayTriggerOption, saved []string, seen map[string]bool) []RoleplayTriggerOption {
	for _, raw := range saved {
		id := strings.TrimSpace(raw)
		if id == "" || seen[id] {
			continue
		}
		options = append(options, RoleplayTriggerOption{ID: id, Name: id})
		seen[id] = true
	}
	return options
}
