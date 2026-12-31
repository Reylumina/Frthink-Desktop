package worldview

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
)

// HeavyPreset defines one analysis focus preset for heavy distillation.
type HeavyPreset struct {
	Key     string
	Label   string
	Persona string
}

// HeavyPresets lists the 4 built-in heavy distillation analysis presets.
var HeavyPresets = []HeavyPreset{
	{Key: "neutral", Label: "客观中立", Persona: ""},
	{Key: "relationships", Label: "人物关系", Persona: "分析重点：优先梳理人物之间的立场、信任、债务、敌友关系与态度演变，尽量在人物关系与态度字段中完整记录。"},
	{Key: "pacing", Label: "剧情节奏", Persona: "分析重点：优先提炼章节推进节奏、关键转折、冲突升级与因果链条，尽量在事件卡的起因/发展/后果中体现节奏变化。"},
	{Key: "factions", Label: "多线势力", Persona: "分析重点：优先识别多方势力、阵营目标、明暗线索与跨线交汇，清晰标注角色归属与势力冲突。"},
}

// MaxCharacterChoice is one option for limiting characters extracted during heavy distillation.
type MaxCharacterChoice struct {
	Label string
	Limit int
}

// MaxCharacterChoices lists the character limit options offered for heavy distillation.
var MaxCharacterChoices = []MaxCharacterChoice{
	{Label: "20", Limit: 20},
	{Label: "40", Limit: 40},
	{Label: "60", Limit: 60},
	{Label: "不限", Limit: 0},
}

// HeavyPresetByKey resolves key to a built-in HeavyPreset, defaulting to 客观中立.
func HeavyPresetByKey(key string) HeavyPreset {
	for _, p := range HeavyPresets {
		if p.Key == key {
			return p
		}
	}
	return HeavyPresets[0]
}

// ConflictProps configures the per-conflict resolution modal shown after heavy distillation.
type ConflictProps struct {
	Open      *ui.Signal[bool]
	Title     string
	Conflicts []models.ConflictCase
	// Decisions stores true when adopting the newly extracted fact, false when keeping existing.
	Decisions  []bool
	Rev        *ui.Signal[uint64]
	OnToggle   func(index int, adopt bool)
	OnAdoptAll func()
	OnKeepAll  func()
	OnApply    func()
	OnCancel   func()
}

// FilterPatchByConflicts returns a copy of patch with character updates omitted
// for every conflict whose corresponding decision is false (keep existing).
func FilterPatchByConflicts(patch models.VerifiedPatch, decisions []bool) models.VerifiedPatch {
	rejected := make(map[string]bool)
	for i, c := range patch.Conflicts {
		adopt := true
		if i < len(decisions) {
			adopt = decisions[i]
		}
		if !adopt {
			if subj := strings.TrimSpace(c.Subject); subj != "" {
				rejected[subj] = true
			}
		}
	}
	if len(rejected) == 0 {
		return patch
	}
	filtered := patch
	chars := make([]models.CharacterPatch, 0, len(patch.Characters))
	for _, cp := range patch.Characters {
		if characterMatchesSubjects(cp, rejected) {
			continue
		}
		chars = append(chars, cp)
	}
	filtered.Characters = chars
	return filtered
}

func characterMatchesSubjects(cp models.CharacterPatch, subjects map[string]bool) bool {
	if subjects[strings.TrimSpace(cp.Name)] {
		return true
	}
	for _, alias := range cp.Aliases {
		if subjects[strings.TrimSpace(alias)] {
			return true
		}
	}
	return false
}

// RenderConflictDialog draws the per-conflict resolution modal via kit.ModalShell.
func RenderConflictDialog(p ConflictProps) {
	if p.Open == nil {
		return
	}
	title := p.Title
	if title == "" {
		title = "重型蒸馏冲突裁决"
	}
	kit.ModalShell(p.Open, 560, func() {
		ctx := ui.Current()
		muted := kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkMuted })
		accent := kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.Accent })
		danger := kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.Danger })

		ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space1)).Children(func() {
			ui.Text(title).Style(
				style.FontSize(design.TypeHeadingSize),
				style.FontWeight(600),
			)
			ui.Text(fmt.Sprintf("检测到 %d 处设定差异，请逐项选择保留已有设定或采用新提炼结果。", len(p.Conflicts))).Style(
				style.FontSize(design.TypeSmallSize),
				style.TextColor(muted),
			)
		})

		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
			kit.SecondaryButton("全部采用新提炼").OnClick(func() {
				if p.OnAdoptAll != nil {
					p.OnAdoptAll()
				}
			})
			kit.SecondaryButton("全部保留已有").OnClick(func() {
				if p.OnKeepAll != nil {
					p.OnKeepAll()
				}
			})
		})

		kit.HairlineRule()

		ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(
			style.Width(style.Fill),
			style.MaxHeight(340),
		).Children(func() {
			ui.Dynamic(func() {
				if p.Rev != nil {
					p.Rev.Get()
				}
				ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
					for i, conflict := range p.Conflicts {
						adopt := true
						if i < len(p.Decisions) {
							adopt = p.Decisions[i]
						}
						conflictRow(i, conflict, adopt, accent, danger, muted, p.OnToggle)
					}
				})
			})
		})

		kit.HairlineRule()

		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Justify(style.End)).Children(func() {
			kit.SecondaryButton("取消").OnClick(func() {
				if p.OnCancel != nil {
					p.OnCancel()
				}
			})
			kit.PrimaryButton("应用裁决").OnClick(func() {
				if p.OnApply != nil {
					p.OnApply()
				}
			})
		})
	})
}

func conflictRow(
	index int,
	conflict models.ConflictCase,
	adopt bool,
	accent, danger, muted func() style.Color,
	onToggle func(index int, adopt bool),
) {
	ctx := ui.Current()
	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(design.Space3),
		style.Gap(design.Space2),
		style.Radius(design.RadiusTight),
		style.Background(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.Hover })),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center), style.Wrap(true)).Children(func() {
			ui.Text(conflict.Subject).Style(
				style.FontSize(design.TypeSmallSize),
				style.FontWeight(600),
				style.Grow(1),
				style.MinWidth(0),
			)
			if conflict.Priority != "" {
				pillColor := muted
				if strings.EqualFold(conflict.Priority, "high") {
					pillColor = danger
				}
				kit.StatusPill(conflict.Priority, pillColor)
			}
			if conflict.Kind != "" {
				kit.StatusPill(conflict.Kind, muted)
			}
		})
		if conflict.Detail != "" {
			ui.Text(conflict.Detail).Style(
				style.FontSize(design.TypeCaptionSize),
				style.TextColor(muted),
			)
		}
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
			adoptBtn := optionChip("采用新提炼", adopt, accent)
			adoptBtn.OnClick(func() {
				if onToggle != nil {
					onToggle(index, true)
				}
			})
			keepBtn := optionChip("保留已有", !adopt, accent)
			keepBtn.OnClick(func() {
				if onToggle != nil {
					onToggle(index, false)
				}
			})
		})
	})
}

func optionChip(label string, active bool, accent func() style.Color) ui.Element {
	ctx := ui.Current()
	attrs := []style.Attr{
		style.Height(26),
		style.Padding(0, design.Space3),
		style.Radius(design.RadiusControl),
		style.Align(style.Center),
		style.Justify(style.Center),
		kit.MotionHover,
		kit.DeskStyle(ctx, func(pal design.Palette) style.Attr {
			base := style.Of(
				style.BorderWidth(1),
				style.BorderColor(pal.Rule),
				style.Background(pal.Paper),
			)
			if active {
				return style.Of(
					base,
					style.BorderColor(pal.Accent),
					style.Background(pal.Accent.Alpha(0.12)),
				)
			}
			return style.Of(base, style.Hover(style.Background(pal.Hover)))
		}),
	}
	btn := kit.Clickable().Label(label).FocusRing(false).AccessSelected(active).Style(attrs...)
	btn.Children(func() {
		ui.Text(label).Style(
			style.FontSize(design.TypeCaptionSize),
			style.MaxLines(1),
			kit.DeskStyle(ctx, func(pal design.Palette) style.Attr {
				if active {
					return style.Of(style.FontWeight(600), style.TextColor(accent()))
				}
				return style.TextColor(pal.InkMuted)
			}),
		)
	})
	return btn
}
