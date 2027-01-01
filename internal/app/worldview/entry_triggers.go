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
		roleplayMountModeRow(ctx, entry, onChange)
		roleplayTriggerInputs(entry, onChange)
		roleplayTriggerTargets(ctx, entry, characters, locations, onChange)
		roleplayTriggerNumberRows(ctx, entry, onChange)
	})
}

func roleplayMountModeRow(ctx *ui.Context, entry *models.WorldbookEntry, onChange func()) {
	currentMount := roleplayMountMode(entry.RoleplayMountMode)
	selectedMount := new(currentMount)
	ui.Row().Style(style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
		ui.Text("挂载模式").Style(
			style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkMuted })),
			style.Width(72),
		)
		kit.SelectField(selectedMount, []string{"ALWAYS", "TRIGGERED", "PROGRESSIVE"}, roleplayMountLabel, 140, design.ControlHeight, func() {
			prev := existingRoleplayMount(entry.RoleplayMountMode)
			if *selectedMount == prev {
				return
			}
			entry.RoleplayMountMode = *selectedMount
			notifyRoleplayChange(onChange)
		})
	})
}

func roleplayMountMode(raw string) string {
	current := strings.ToUpper(strings.TrimSpace(raw))
	if current != "TRIGGERED" && current != "PROGRESSIVE" {
		return "ALWAYS"
	}
	return current
}

func existingRoleplayMount(raw string) string {
	prev := strings.ToUpper(strings.TrimSpace(raw))
	if prev == "" {
		return "ALWAYS"
	}
	return prev
}

func roleplayMountLabel(option string) string {
	switch option {
	case "TRIGGERED":
		return "场景触发"
	case "PROGRESSIVE":
		return "渐进披露"
	default:
		return "常驻"
	}
}

func roleplayTriggerInputs(entry *models.WorldbookEntry, onChange func()) {
	kit.TextInput(&entry.RoleplaySummary).Label("演绎摘要").Placeholder("导演提示词优先使用的简短摘要（可选）").OnChange(func() {
		notifyRoleplayChange(onChange)
	})
	roleplayKeysDraft := strings.Join(entry.RoleplayKeywords, "，")
	kit.TextInput(&roleplayKeysDraft).Label("触发关键词（逗号分隔）").Placeholder("输入触发词，用逗号或顿号分隔…").OnChange(func() {
		entry.RoleplayKeywords = textutil.SplitList(roleplayKeysDraft)
		notifyRoleplayChange(onChange)
	})
}

func roleplayTriggerTargets(
	ctx *ui.Context,
	entry *models.WorldbookEntry,
	characters []models.CharacterCard,
	locations []RoleplayTriggerOption,
	onChange func(),
) {
	entryRoleplayTargetPicker(
		ctx,
		"触发人物",
		"暂无可选人物。",
		func() []string { return entry.RoleplayCharacterIDs },
		roleplayTriggerCharacterOptions(characters, entry.RoleplayCharacterIDs),
		func(next []string) {
			entry.RoleplayCharacterIDs = next
			notifyRoleplayChange(onChange)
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
			notifyRoleplayChange(onChange)
		},
	)
}

func roleplayTriggerNumberRows(ctx *ui.Context, entry *models.WorldbookEntry, onChange func()) {
	stickyDraft := formatRoleplayNumber(entry.RoleplayStickyTurns)
	probDraft := formatRoleplayNumber(entry.RoleplayTriggerProbability)
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space4), style.Wrap(true), style.Align(style.Center)).Children(func() {
		roleplayStickyInput(ctx, entry, &stickyDraft, onChange)
		roleplayProbabilityInput(ctx, entry, &probDraft, onChange)
	})
}

func roleplayStickyInput(ctx *ui.Context, entry *models.WorldbookEntry, draft *string, onChange func()) {
	ui.Row().Style(style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
		ui.Text("粘滞回合").Style(
			style.FontSize(design.TypeSmallSize),
			style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkMuted })),
		)
		kit.CompactTextInput(draft).Label("粘滞回合").Placeholder("0").Style(style.Width(72)).OnChange(func() {
			next, ok := parseRoleplaySticky(*draft)
			if !ok {
				return
			}
			if entry.RoleplayStickyTurns == next {
				return
			}
			entry.RoleplayStickyTurns = next
			notifyRoleplayChange(onChange)
		})
	})
}

func roleplayProbabilityInput(ctx *ui.Context, entry *models.WorldbookEntry, draft *string, onChange func()) {
	ui.Row().Style(style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
		ui.Text("触发概率 %").Style(
			style.FontSize(design.TypeSmallSize),
			style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkMuted })),
		)
		kit.CompactTextInput(draft).Label("触发概率 %").Placeholder("0–100").Style(style.Width(72)).OnChange(func() {
			next, ok := parseRoleplayProbability(*draft)
			if !ok {
				return
			}
			if entry.RoleplayTriggerProbability == next {
				return
			}
			entry.RoleplayTriggerProbability = next
			notifyRoleplayChange(onChange)
		})
	})
}

func formatRoleplayNumber(value int) string {
	if value <= 0 {
		return ""
	}
	return strconv.Itoa(value)
}

func parseRoleplaySticky(raw string) (int, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, true
	}
	value, err := strconv.Atoi(trimmed)
	if err != nil || value < 0 {
		return 0, false
	}
	return value, true
}

func parseRoleplayProbability(raw string) (int, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, true
	}
	value, err := strconv.Atoi(trimmed)
	if err != nil {
		return 0, false
	}
	return max(0, min(100, value)), true
}

func notifyRoleplayChange(onChange func()) {
	if onChange != nil {
		onChange()
	}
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
				roleplayTargetCheckbox(option, selected, onUpdate)
			}
		})
	})
}

func roleplayTargetCheckbox(option RoleplayTriggerOption, selected func() []string, onUpdate func([]string)) {
	checked := slices.Contains(selected(), option.ID)
	kit.Checkbox(&checked, option.Name).OnChange(func() {
		next := updateRoleplayTargetSelection(selected(), option.ID, checked)
		if onUpdate != nil {
			onUpdate(next)
		}
	})
}

func updateRoleplayTargetSelection(current []string, id string, checked bool) []string {
	current = slices.Clone(current)
	if checked {
		if slices.Contains(current, id) {
			return current
		}
		return append(current, id)
	}
	return slices.DeleteFunc(current, func(value string) bool { return value == id })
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
