package worldview

import (
	"fmt"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
)

// DistillV2Props configures the v0.8.405 Evidence-First Distillation v2 review
// panel rendered inside the world overview tab.
type DistillV2Props struct {
	DistillInstruction *string
	Facts              []models.WorldEvidenceFact
	RequestCount       int
	MaxRequests        int
	StageLabel         string
	HasCheckpoint      bool
	TaskActive         *ui.Signal[bool]

	OnChange        func()
	OnRunQuick      func()
	OnVerifyFacts   func()
	OnApplyVerified func()
}

// RenderDistillV2Panel draws the evidence-first distillation controls: the
// 4000-rune distillInstruction editor, quick distillation quota/resume actions,
// and the verified evidence facts list with dual character/UTF-16 offsets.
func RenderDistillV2Panel(p DistillV2Props) {
	maxReq := p.MaxRequests
	if maxReq <= 0 {
		maxReq = 3
	}
	verified, unverified, gaps, conflicts := countEvidenceStats(p.Facts)
	runeCount := 0
	if p.DistillInstruction != nil {
		runeCount = utf8.RuneCountInString(*p.DistillInstruction)
	}
	ModuleCard(ModuleHead{
		Title: "证据优先蒸馏 v2",
		Hint:  "逐字唯一引文核验（≤80 字，UTF-16 与码点双坐标）。",
		State: fmt.Sprintf("名额 %d/%d", p.RequestCount, maxReq),
		Actions: func() {
			ui.Show(func() bool {
				return p.TaskActive == nil || !p.TaskActive.Get()
			}, func() {
				label := "快速蒸馏"
				if p.HasCheckpoint {
					label = "继续快速蒸馏"
				}
				kit.PrimaryButton(label).OnClick(func() {
					if p.OnRunQuick != nil {
						p.OnRunQuick()
					}
				})
				if len(p.Facts) > 0 {
					kit.SecondaryButton("核验证据").OnClick(func() {
						if p.OnVerifyFacts != nil {
							p.OnVerifyFacts()
						}
					})
					if verified > 0 {
						kit.SecondaryButton("应用已核验事实").OnClick(func() {
							if p.OnApplyVerified != nil {
								p.OnApplyVerified()
							}
						})
					}
				}
			})
		},
	}, func() {
		distillStatsRow(p.StageLabel, runeCount, verified, unverified, gaps, conflicts)
		if p.DistillInstruction != nil {
			distillInstructionEditor(p.DistillInstruction, p.OnChange)
		}
		if len(p.Facts) == 0 {
			ctx := ui.Current()
			ui.Text("尚无证据事实。点击「快速蒸馏」从正文提取并逐字核验。").Style(
				style.FontSize(design.TypeSmallSize),
				style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkMuted })),
			)
			return
		}
		kit.HairlineRule()
		ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
			for i := range p.Facts {
				evidenceFactRow(p.Facts[i])
			}
		})
	})
}

func distillStatsRow(stageLabel string, runeCount, verified, unverified, gaps, conflicts int) {
	ctx := ui.Current()
	muted := kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkMuted })
	accent := kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.Accent })
	danger := kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.Danger })
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Wrap(true), style.Align(style.Center)).Children(func() {
		if stageLabel != "" {
			kit.StatusPill(stageLabel, accent)
		}
		kit.StatusPill(fmt.Sprintf("指令 %d/4000 字", runeCount), muted)
		kit.StatusPill(fmt.Sprintf("已核验 %d", verified), accent)
		if unverified > 0 {
			kit.StatusPill(fmt.Sprintf("证据未通过 %d", unverified), danger)
		}
		if gaps > 0 {
			kit.StatusPill(fmt.Sprintf("缺口 %d", gaps), danger)
		}
		if conflicts > 0 {
			kit.StatusPill(fmt.Sprintf("冲突 %d", conflicts), danger)
		}
	})
}

func distillInstructionEditor(value *string, onChange func()) {
	ctx := ui.Current()
	ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space1)).Children(func() {
		ui.Text("本书蒸馏指令").Style(
			style.FontSize(design.TypeSmallSize),
			style.FontWeight(600),
			style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.Ink })),
		)
		kit.TextArea(value).Label("本书蒸馏指令").Placeholder("最多 4000 字，仅对本书快速与重型蒸馏生效。").Style(style.Height(88), style.Overflow(style.Clip)).OnChange(func() {
			if onChange != nil {
				onChange()
			}
		})
	})
}

func evidenceFactRow(fact models.WorldEvidenceFact) {
	ctx := ui.Current()
	muted := kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkMuted })
	accent := kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.Accent })
	danger := kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.Danger })
	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(design.Space2, design.Space3),
		style.Gap(design.Space1),
		style.Radius(design.RadiusTight),
		style.Background(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.Hover })),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center), style.Wrap(true)).Children(func() {
			ui.Text(fact.Summary).Style(
				style.FontSize(design.TypeSmallSize),
				style.FontWeight(600),
				style.Grow(1),
				style.MinWidth(0),
			)
			if fact.Verified {
				kit.StatusPill("已核验", accent)
			} else {
				kit.StatusPill("证据未通过", danger)
			}
			if fact.Gap {
				kit.StatusPill("缺口", danger)
			}
			if fact.Conflict {
				kit.StatusPill("冲突", danger)
			}
		})
		if fact.Quote != "" {
			ui.Text("「"+fact.Quote+"」").Style(
				style.FontSize(design.TypeCaptionSize),
				style.TextColor(muted),
			)
		}
		if fact.Verified {
			ui.Text(fmt.Sprintf("字符 [%d, %d) · UTF-16 [%d, %d)",
				fact.StartCodePoint, fact.EndCodePointExclusive,
				fact.StartUTF16, fact.EndUTF16Exclusive,
			)).Style(
				style.FontSize(design.TypeCaptionSize),
				style.TextColor(muted),
				style.FontFeatures("tnum"),
			)
		}
	})
}

func countEvidenceStats(facts []models.WorldEvidenceFact) (verified, unverified, gaps, conflicts int) {
	for _, f := range facts {
		if f.Verified {
			verified++
		} else {
			unverified++
		}
		if f.Gap {
			gaps++
		}
		if f.Conflict {
			conflicts++
		}
	}
	return verified, unverified, gaps, conflicts
}
