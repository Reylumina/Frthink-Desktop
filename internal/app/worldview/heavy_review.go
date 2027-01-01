package worldview

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
	"frthink/internal/textutil"
)

// HeavyReviewTab identifies one panel inside the heavy distillation review workspace.
type HeavyReviewTab string

// Heavy distillation review tabs in display order.
const (
	HeavyReviewCharacters HeavyReviewTab = "人物"
	HeavyReviewEvents     HeavyReviewTab = "事件"
	HeavyReviewStyle      HeavyReviewTab = "仿写与冲突"
)

var heavyReviewTabs = []kit.TabItem[HeavyReviewTab]{
	{Value: HeavyReviewCharacters, Label: string(HeavyReviewCharacters)},
	{Value: HeavyReviewEvents, Label: string(HeavyReviewEvents)},
	{Value: HeavyReviewStyle, Label: string(HeavyReviewStyle)},
}

// HeavyReviewProps configures the three-tab heavy distillation review workspace.
type HeavyReviewProps struct {
	Open  *ui.Signal[bool]
	Tab   *ui.Signal[HeavyReviewTab]
	Title string
	Patch *models.VerifiedPatch

	// CharacterSelected and EventSelected mirror patch order; a missing entry defaults to selected.
	CharacterSelected []bool
	EventSelected     []bool
	ImitationSelected *bool
	ConflictDecisions []bool

	Rev *ui.Signal[uint64]

	Actions HeavyReviewActions
}

// FilterPatchBySelection returns a copy of patch keeping only checked characters,
// events, and optional imitation notes. It preserves conflicts untouched so
// FilterPatchByConflicts can still decide conflicting character updates.
func FilterPatchBySelection(patch models.VerifiedPatch, characters, events []bool, includeImitation bool) models.VerifiedPatch {
	filtered := patch
	chars := make([]models.CharacterPatch, 0, len(patch.Characters))
	for i, cp := range patch.Characters {
		if i < len(characters) && !characters[i] {
			continue
		}
		chars = append(chars, cp)
	}
	filtered.Characters = chars
	plotEvents := make([]models.PlotEventPatch, 0, len(patch.PlotEvents))
	for i, ep := range patch.PlotEvents {
		if i < len(events) && !events[i] {
			continue
		}
		plotEvents = append(plotEvents, ep)
	}
	filtered.PlotEvents = plotEvents
	if includeImitation && patch.Imitation != nil {
		filtered.Imitation = composeImitationPatch(patch.Imitation)
	} else {
		filtered.Imitation = nil
	}
	return filtered
}

func composeImitationPatch(src *models.ImitationPatch) *models.ImitationPatch {
	if src == nil {
		return nil
	}
	out := *src
	out.Sections = slices.Clone(src.Sections)
	appendText := strings.TrimSpace(out.TemplateAppend)
	for _, section := range out.Sections {
		body := strings.TrimSpace(section.Content)
		if body == "" || strings.Contains(appendText, body) {
			continue
		}
		entry := body
		if title := strings.TrimSpace(section.Title); title != "" {
			entry = title + "：" + body
		}
		if appendText != "" {
			appendText += "\n"
		}
		appendText += entry
	}
	out.TemplateAppend = appendText
	return &out
}

// RenderHeavyReview draws the post-distillation review workspace. Users can edit
// or uncheck extracted characters, events and imitation notes, then resolve
// conflicts before applying or cancelling the whole batch.
func RenderHeavyReview(p HeavyReviewProps) {
	if p.Open == nil || p.Tab == nil || p.Patch == nil {
		return
	}
	ctx := ui.Current()
	width, scrollHeight := heavyReviewDimensions(ctx)
	title := heavyReviewTitle(p.Title)
	kit.ModalShell(p.Open, width, func() {
		muted := kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkMuted })
		accent := kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.Accent })
		danger := kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.Danger })

		ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space3)).Children(func() {
			heavyReviewHeader(p, title, muted, danger)
			ui.Text("查看并编辑提取结果，勾选需要合入的内容；冲突可在「仿写与冲突」中逐项裁决。").Style(
				style.FontSize(design.TypeSmallSize),
				style.TextColor(muted),
			)
			kit.SegmentedTabs(p.Tab, heavyReviewTabs, "重型蒸馏审核分区")
			kit.HairlineRule()
			heavyReviewBody(p, scrollHeight, accent, danger, muted)
			kit.HairlineRule()
			heavyReviewFooter(p, muted)
		})
	})
}

func heavyReviewTitle(title string) string {
	if trimmed := strings.TrimSpace(title); trimmed != "" {
		return trimmed
	}
	return "重型蒸馏审核工作区"
}

func heavyReviewDimensions(ctx *ui.Context) (float32, float32) {
	width := float32(920)
	scrollHeight := float32(520)
	if size := ctx.Size().Get(); size.Width > 0 && size.Height > 0 {
		width = min(width, max(360, size.Width-design.Space10))
		scrollHeight = min(scrollHeight, max(180, size.Height-240))
	}
	return width, scrollHeight
}

func heavyReviewHeader(p HeavyReviewProps, title string, muted, danger func() style.Color) {
	ui.Dynamic(func() {
		if p.Rev != nil {
			p.Rev.Get()
		}
		ui.Row().Style(
			style.Width(style.Fill),
			style.Gap(design.Space2),
			style.Align(style.Center),
			style.Wrap(true),
		).Children(func() {
			ui.Text(title).Style(
				style.FontSize(design.TypeHeadingSize),
				style.FontWeight(600),
				style.Grow(1),
			)
			if count := len(p.Patch.Conflicts); count > 0 {
				kit.StatusPill(fmt.Sprintf("冲突 %d 处", count), danger)
			}
			kit.StatusPill(heavyReviewSummary(p), muted)
		})
	})
}

func heavyReviewBody(p HeavyReviewProps, scrollHeight float32, accent, danger, muted func() style.Color) {
	ui.ScrollView().Scrollbars(true).KeepScrollbars(false).Style(
		style.Width(style.Fill),
		style.MaxHeight(scrollHeight),
	).Children(func() {
		ui.Column().Style(
			style.Width(style.Fill),
			style.Padding(0, design.Space1, design.Space2, 0),
		).Children(func() {
			ui.Dynamic(func() {
				if p.Rev != nil {
					p.Rev.Get()
				}
				switch p.Tab.Get() {
				case HeavyReviewEvents:
					heavyReviewEvents(p)
				case HeavyReviewStyle:
					heavyReviewStyleAndConflicts(p, accent, danger, muted)
				default:
					heavyReviewCharacters(p, danger)
				}
			})
		})
	})
}

func heavyReviewFooter(p HeavyReviewProps, muted func() style.Color) {
	ui.Row().Style(
		style.Width(style.Fill),
		style.Gap(design.Space2),
		style.Align(style.Center),
		style.Justify(style.End),
	).Children(func() {
		ui.Text("应用后将写入世界书，并自动保存回滚快照。").Style(
			style.Grow(1),
			style.FontSize(design.TypeCaptionSize),
			style.TextColor(muted),
		)
		kit.SecondaryButton("取消").OnClick(p.Actions.CancelReview)
		kit.PrimaryButton("应用所选").OnClick(p.Actions.ApplyReview)
	})
}

func heavyReviewSummary(p HeavyReviewProps) string {
	if p.Patch == nil {
		return ""
	}
	chars := heavyReviewSelectedCount(len(p.Patch.Characters), p.CharacterSelected)
	events := heavyReviewSelectedCount(len(p.Patch.PlotEvents), p.EventSelected)
	parts := []string{fmt.Sprintf("已选 %d/%d 人物、%d/%d 事件", chars, len(p.Patch.Characters), events, len(p.Patch.PlotEvents))}
	if p.Patch.Imitation != nil && p.ImitationSelected != nil && *p.ImitationSelected {
		parts = append(parts, "含仿写说明")
	}
	return strings.Join(parts, " · ")
}

func heavyReviewSelectedCount(total int, flags []bool) int {
	count := 0
	for i := range total {
		if i >= len(flags) || flags[i] {
			count++
		}
	}
	return count
}

func heavyReviewSelected(flags []bool, index int) bool {
	return index >= len(flags) || flags[index]
}

func heavyReviewEmpty(ctx *ui.Context, text string) {
	kit.CardMaterial().Style(style.Width(style.Fill)).Children(func() {
		ui.Text(text).Style(
			style.FontSize(design.TypeSmallSize),
			style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkMuted })),
		)
	})
}

func heavyReviewCharacters(p HeavyReviewProps, danger func() style.Color) {
	ctx := ui.Current()
	if len(p.Patch.Characters) == 0 {
		heavyReviewEmpty(ctx, "本次未提取到人物。")
		return
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space3)).Children(func() {
		for i := range p.Patch.Characters {
			cp := &p.Patch.Characters[i]
			index := i
			name := reviewDisplayName(cp.Name, "未命名人物")
			selected := heavyReviewSelected(p.CharacterSelected, index)
			kit.CardMaterial().Style(style.Width(style.Fill), style.Padding(design.Space4)).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
					ui.Row().Style(
						style.Width(style.Fill),
						style.Gap(design.Space2),
						style.Align(style.Center),
						style.Wrap(true),
					).Children(func() {
						kit.Checkbox(&selected, "采用 "+name).OnChange(func() {
							p.Actions.ToggleReviewCharacter(index, selected)
						})
						if conflictMatchesSubject(p.Patch.Conflicts, name) {
							kit.StatusPill("存在冲突", danger())
						}
					})
					ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space3), style.Align(style.Center)).Children(func() {
						ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
							kit.TextInput(&cp.Name).Label("姓名 · " + name).Placeholder("人物姓名")
						})
						ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
							aliasesDraft := strings.Join(cp.Aliases, "，")
							kit.TextInput(&aliasesDraft).Label("别名 · " + name).Placeholder("别名，逗号或顿号分隔").OnChange(func() {
								cp.Aliases = textutil.SplitList(aliasesDraft)
							})
						})
					})
					AreaField("身份 · "+name, &cp.Identity, 56, true, nil)
					AreaField("性格 · "+name, &cp.Personality, 60, true, nil)
					AreaField("说话方式 · "+name, &cp.Voice, 56, true, nil)
					AreaField("目标 · "+name, &cp.Goals, 56, true, nil)
					AreaField("边界 · "+name, &cp.Boundaries, 56, true, nil)
					AreaField("个人记忆 · "+name, &cp.PersonalMemory, 64, true, nil)
					AreaField("关系态度 · "+name, &cp.RelationshipAttitudes, 56, true, nil)
				})
			})
		}
	})
}

func heavyReviewEvents(p HeavyReviewProps) {
	ctx := ui.Current()
	if len(p.Patch.PlotEvents) == 0 {
		heavyReviewEmpty(ctx, "本次未提取到事件。")
		return
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space3)).Children(func() {
		for i := range p.Patch.PlotEvents {
			ep := &p.Patch.PlotEvents[i]
			index := i
			title := reviewDisplayName(ep.Title, "未命名事件")
			selected := heavyReviewSelected(p.EventSelected, index)
			kit.CardMaterial().Style(style.Width(style.Fill), style.Padding(design.Space4)).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
					kit.Checkbox(&selected, "采用事件 "+title).OnChange(func() {
						p.Actions.ToggleReviewEvent(index, selected)
					})
					ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space3), style.Align(style.Center)).Children(func() {
						ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
							kit.TextInput(&ep.Title).Label("事件标题 · " + title).Placeholder("事件标题")
						})
						ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
							kit.TextInput(&ep.Scene).Label("场景 · " + title).Placeholder("发生地点")
						})
					})
					ui.Column().Style(style.Width(style.Fill)).Children(func() {
						charsDraft := strings.Join(ep.Characters, "，")
						kit.TextInput(&charsDraft).Label("涉及人物 · " + title).Placeholder("人物名，逗号或顿号分隔").OnChange(func() {
							ep.Characters = textutil.SplitList(charsDraft)
						})
					})
					AreaField("起因 · "+title, &ep.Cause, 56, true, nil)
					AreaField("发展 · "+title, &ep.Development, 72, true, nil)
					AreaField("结果 · "+title, &ep.Consequence, 56, true, nil)
				})
			})
		}
	})
}

func heavyReviewStyleAndConflicts(p HeavyReviewProps, accent, danger, muted func() style.Color) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space3)).Children(func() {
		heavyReviewConflictsCard(p, accent, danger, muted)
		heavyReviewImitationCard(p, muted)
	})
}

func heavyReviewConflictsCard(p HeavyReviewProps, accent, danger, muted func() style.Color) {
	kit.CardMaterial().Style(style.Width(style.Fill), style.Padding(design.Space4)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
			heavyReviewConflictsHeader(p)
			if len(p.Patch.Conflicts) == 0 {
				ui.Text("没有检测到冲突，可直接应用本次提取结果。").Style(
					style.FontSize(design.TypeSmallSize),
					style.TextColor(muted()),
				)
				return
			}
			for i, conflict := range p.Patch.Conflicts {
				adopt := i >= len(p.ConflictDecisions) || p.ConflictDecisions[i]
				conflictRow(i, conflict, adopt, accent, danger, muted, p.Actions.ToggleReviewConflict)
			}
		})
	})
}

func heavyReviewConflictsHeader(p HeavyReviewProps) {
	ui.Row().Style(
		style.Width(style.Fill),
		style.Gap(design.Space2),
		style.Align(style.Center),
		style.Wrap(true),
	).Children(func() {
		ui.Text(fmt.Sprintf("冲突（%d）", len(p.Patch.Conflicts))).Style(
			style.FontSize(design.TypeUISize),
			style.FontWeight(600),
			style.Grow(1),
		)
		if len(p.Patch.Conflicts) == 0 {
			return
		}
		kit.SecondaryButton("全部采用新提炼").OnClick(p.Actions.AdoptAllReviewConflicts)
		kit.SecondaryButton("全部保留已有").OnClick(p.Actions.KeepAllReviewConflicts)
	})
}

func heavyReviewImitationCard(p HeavyReviewProps, muted func() style.Color) {
	if p.Patch.Imitation == nil {
		heavyReviewEmpty(ui.Current(), "本次提取未包含仿写或风格说明。")
		return
	}
	im := p.Patch.Imitation
	kit.CardMaterial().Style(style.Width(style.Fill), style.Padding(design.Space4)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
			heavyReviewImitationHeader(p, im, muted)
			AreaField("仿写与风格说明", &im.TemplateAppend, 140, true, nil)
			heavyReviewImitationSections(im)
		})
	})
}

func heavyReviewImitationHeader(p HeavyReviewProps, im *models.ImitationPatch, muted func() style.Color) {
	selected := p.ImitationSelected != nil && *p.ImitationSelected
	ui.Row().Style(
		style.Width(style.Fill),
		style.Gap(design.Space2),
		style.Align(style.Center),
		style.Wrap(true),
	).Children(func() {
		ui.Text("仿写与风格说明").Style(
			style.FontSize(design.TypeUISize),
			style.FontWeight(600),
			style.Grow(1),
		)
		if im.QuoteRatio > 0 {
			kit.StatusPill(fmt.Sprintf("对白占比 %.1f%%", im.QuoteRatio*100), muted)
		}
		kit.Checkbox(&selected, "应用仿写与风格说明").OnChange(func() {
			p.Actions.ToggleReviewImitation(selected)
		})
	})
}

func heavyReviewImitationSections(im *models.ImitationPatch) {
	for i := range im.Sections {
		section := &im.Sections[i]
		ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space1)).Children(func() {
			kit.TextInput(&section.Title).Label("风格章节标题").Placeholder("章节标题")
			AreaField("风格章节内容", &section.Content, 72, true, nil)
		})
	}
}

func reviewDisplayName(value, fallback string) string {
	if trimmed := strings.TrimSpace(value); trimmed != "" {
		return trimmed
	}
	return fallback
}

func conflictMatchesSubject(conflicts []models.ConflictCase, subject string) bool {
	subject = strings.TrimSpace(subject)
	if subject == "" {
		return false
	}
	for _, conflict := range conflicts {
		if strings.TrimSpace(conflict.Subject) == subject {
			return true
		}
	}
	return false
}
