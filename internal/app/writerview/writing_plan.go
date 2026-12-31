package writerview

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
)

// WritingPlanStripProps configures the compact writing-plan status strip shown
// above the writer composer.
type WritingPlanStripProps struct {
	Plan            *models.WritingPlan
	SavedPlans      []models.WritingPlan
	BodyChars       int
	Generating      bool
	GeneratingLabel string
	OnAdvance       func()
	OnToggleEnabled func()
	OnOpenDialog    func()
	OnSelectPlan    func(planID string)
}

// RenderWritingPlanStrip draws a quiet single-line strip above the composer
// showing the active plan stage, continuation position, and quick actions.
func RenderWritingPlanStrip(props WritingPlanStripProps) {
	c := ui.Current()
	if props.Generating {
		label := strings.TrimSpace(props.GeneratingLabel)
		if label == "" {
			label = "生成写作计划中…"
		}
		ui.Row().Style(
			style.Width(style.Fill),
			style.Padding(design.Space1, design.Space2),
			style.Gap(design.Space2),
			style.Align(style.Center),
		).Role(ui.RoleStatus).Children(func() {
			kit.StatusDot(kit.StatusActive)
			ui.Text(label).Style(
				style.FontSize(design.TypeCaptionSize),
				kit.TextAccent(),
			)
		})
		return
	}

	if props.Plan == nil {
		if props.OnOpenDialog == nil {
			return
		}
		ui.Row().Style(
			style.Width(style.Fill),
			style.Align(style.Center),
			style.Gap(design.Space2),
		).Children(func() {
			kit.TextAction("写作计划").OnClick(props.OnOpenDialog)
		})
		return
	}

	plan := props.Plan
	completed := plan.IsCompleted()
	stageLabel := "写作计划 · 已完成"
	if cur := plan.CurrentStage(); cur != nil {
		stageLabel = fmt.Sprintf("第 %d/%d 阶段 · %s", plan.ActiveStageIndex+1, len(plan.Stages), cur.Title)
	}
	nextPlan := findNextUncompletedPlan(props.SavedPlans, plan.ID)

	ui.Row().Style(
		style.Width(style.Fill),
		style.Padding(design.Space1, design.Space3),
		style.Radius(design.RadiusTight),
		style.Gap(design.Space2),
		style.Align(style.Center),
		style.Wrap(true),
		kit.DeskStyle(c, func(p design.Palette) style.Attr {
			return style.Of(
				style.Background(p.Accent.Alpha(0.06)),
				style.BorderWidth(1),
				style.BorderColor(p.Accent.Alpha(0.18)),
			)
		}),
	).Role(ui.RoleStatus).Children(func() {
		ui.Text(plan.DisplayTitle()).Style(
			style.FontSize(design.TypeCaptionSize),
			style.FontWeight(600),
			kit.TextInk(),
		)
		ui.Text(stageLabel).Style(
			style.FontSize(design.TypeCaptionSize),
			kit.TextAccent(),
		)
		ui.Text(fmt.Sprintf("续写位置 · 正文第 %d 字后", props.BodyChars)).Style(
			style.FontSize(design.TypeCaptionSize),
			style.FontFeatures("tnum"),
			kit.TextMuted(),
		)
		ui.Spacer().Style(style.Grow(1))
		if !completed && props.OnAdvance != nil {
			kit.TextAction("推进下一段").OnClick(props.OnAdvance)
		}
		if completed && nextPlan != nil && props.OnSelectPlan != nil {
			nextID := nextPlan.ID
			kit.TextAction("衔接下一计划 · " + nextPlan.DisplayTitle()).OnClick(func() {
				props.OnSelectPlan(nextID)
			})
		}
		if props.OnToggleEnabled != nil {
			toggleLabel := "启用"
			if plan.Enabled {
				toggleLabel = "停用"
			}
			kit.TextAction(toggleLabel).OnClick(props.OnToggleEnabled)
		}
		if props.OnOpenDialog != nil {
			kit.TextAction("编辑细纲").OnClick(props.OnOpenDialog)
		}
	})
}

func findNextUncompletedPlan(plans []models.WritingPlan, excludeID string) *models.WritingPlan {
	for i := range plans {
		p := &plans[i]
		if p.ID == excludeID || p.IsCompleted() {
			continue
		}
		return p
	}
	return nil
}

// WritingPlanDialogProps configures the plan generator, switcher, and stage
// outline editor dialog.
type WritingPlanDialogProps struct {
	Active               *models.WritingPlan
	SavedPlans           []models.WritingPlan
	GoalSig              *ui.Signal[string]
	TargetWordsSig       *ui.Signal[string]
	RevisionNoteSig      *ui.Signal[string]
	Generating           bool
	GeneratingLabel      string
	ErrorText            string
	OnClose              func()
	OnGenerate           func(goal string, totalTargetWords int)
	OnPatch              func(planID, revisionNote string)
	OnToggleEnabled      func(planID string)
	OnSelectPlan         func(planID string)
	OnSetStage           func(planID string, idx int)
	OnAddStage           func(planID string)
	OnDeleteStage        func(planID string, idx int)
	OnUpdateStageTitle   func(planID string, idx int, title string)
	OnUpdateStageShare   func(planID string, idx int, percent int)
	OnUpdateStageOutline func(planID string, idx int, outline string)
	OnDeletePlan         func(planID string)
}

var targetWordPresets = []struct {
	label string
	value string
}{
	{"5千", "5000"},
	{"1.2万", "12000"},
	{"2.5万", "25000"},
	{"5万", "50000"},
}

// RenderWritingPlanDialog renders the modal editor/generator for writing plans.
func RenderWritingPlanDialog(panel ui.Element, props WritingPlanDialogProps) {
	c := ui.Current()
	panel.Style(
		style.Width(640),
		style.MaxHeight(680),
		style.Padding(design.Space5),
		style.Gap(design.Space3),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
			ui.Text("写作计划").Style(
				style.FontSize(design.TypeTitleSize),
				style.FontWeight(600),
				kit.TextInk(),
			)
			ui.Spacer().Style(style.Grow(1))
			if props.OnClose != nil {
				kit.TextAction("关闭").OnClick(props.OnClose)
			}
		})

		if len(props.SavedPlans) > 0 {
			ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space1), style.Wrap(true), style.Align(style.Center)).Children(func() {
				ui.For(props.SavedPlans, func(p models.WritingPlan) string { return p.ID }, func(p models.WritingPlan) {
					selected := props.Active != nil && props.Active.ID == p.ID
					label := p.DisplayTitle()
					if p.Enabled {
						label += " · 启用"
					}
					pid := p.ID
					chip := kit.Clickable().Label(label).Style(
						style.Padding(design.Space1, design.Space2),
						style.Radius(design.RadiusPill),
						kit.DeskStyle(c, func(pal design.Palette) style.Attr {
							if selected {
								return style.Of(
									style.Background(pal.Accent.Alpha(0.14)),
									style.BorderWidth(1),
									style.BorderColor(pal.Accent.Alpha(0.45)),
								)
							}
							return style.Of(
								style.Background(pal.Sheet),
								style.BorderWidth(1),
								style.BorderColor(pal.Rule),
							)
						}),
					)
					chip.Children(func() {
						ui.Text(label).Style(style.FontSize(design.TypeCaptionSize), kit.TextInk())
					})
					chip.OnClick(func() {
						if props.OnSelectPlan != nil {
							props.OnSelectPlan(pid)
						}
					})
				})
			})
		}

		// Generation section.
		ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
			if props.GoalSig != nil {
				ui.TextArea(props.GoalSig).Placeholder("输入本章创作目标、核心冲突或推进方向…").Style(
					style.Width(style.Fill),
					style.Height(60),
					style.MinHeight(60),
					style.FontSize(design.TypeSmallSize),
				)
			}
			ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
				ui.Text("目标字数").Style(style.FontSize(design.TypeCaptionSize), kit.TextMuted())
				if props.TargetWordsSig != nil {
					ui.TextInput(props.TargetWordsSig).Placeholder("6000").Style(
						style.Width(88),
						style.FontSize(design.TypeSmallSize),
					)
					for _, preset := range targetWordPresets {
						val := preset.value
						kit.TextAction(preset.label).OnClick(func() {
							props.TargetWordsSig.Set(val)
						})
					}
				}
				ui.Spacer().Style(style.Grow(1))
				genLabel := "生成写作计划"
				if props.Generating {
					genLabel = strings.TrimSpace(props.GeneratingLabel)
					if genLabel == "" {
						genLabel = "生成写作计划中…"
					}
				}
				btn := SendButton(genLabel, design.ControlHeight)
				btn.OnClick(func() {
					if props.Generating || props.OnGenerate == nil {
						return
					}
					goal := ""
					if props.GoalSig != nil {
						goal = strings.TrimSpace(props.GoalSig.Peek())
					}
					words := models.WritingPlanDefaultTargetWords
					if props.TargetWordsSig != nil {
						if n, err := strconv.Atoi(strings.TrimSpace(props.TargetWordsSig.Peek())); err == nil && n > 0 {
							words = n
						}
					}
					props.OnGenerate(goal, words)
				})
			})
		})

		if errText := strings.TrimSpace(props.ErrorText); errText != "" {
			ui.Text(errText).Style(style.FontSize(design.TypeCaptionSize), kit.TextDanger())
		}

		if props.Active != nil {
			renderActivePlanEditor(props, props.Active)
		}
	})
}

func renderActivePlanEditor(props WritingPlanDialogProps, plan *models.WritingPlan) {
	c := ui.Current()
	ui.Column().Style(
		style.Width(style.Fill),
		style.Grow(1),
		style.MinHeight(0),
		style.Gap(design.Space2),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
			ui.Text(fmt.Sprintf("%s · 约 %d 字", plan.DisplayTitle(), plan.TotalTargetWords)).Style(
				style.FontSize(design.TypeSmallSize),
				style.FontWeight(600),
				kit.TextInk(),
			)
			ui.Spacer().Style(style.Grow(1))
			if props.OnAddStage != nil {
				kit.TextAction("添加阶段").OnClick(func() { props.OnAddStage(plan.ID) })
			}
			if props.OnToggleEnabled != nil {
				label := "启用"
				if plan.Enabled {
					label = "停用"
				}
				kit.TextAction(label).OnClick(func() { props.OnToggleEnabled(plan.ID) })
			}
			if props.OnDeletePlan != nil {
				kit.TextAction("删除计划").OnClick(func() { props.OnDeletePlan(plan.ID) })
			}
		})

		ui.Column().Style(
			style.Width(style.Fill),
			style.Grow(1),
			style.MinHeight(120),
			style.MaxHeight(300),
			style.Overflow(style.Scroll),
			style.Gap(design.Space2),
		).Children(func() {
			for i, stage := range plan.Stages {
				idx := i
				statusLabel, tone := stageStatusBadge(i, plan.ActiveStageIndex, stage.Status)
				outlineSig := ui.NewSignal(stage.Outline)
				ui.Column().Style(
					style.Width(style.Fill),
					style.Padding(design.Space2, design.Space3),
					style.Radius(design.RadiusTight),
					style.Gap(design.Space1),
					kit.DeskStyle(c, func(p design.Palette) style.Attr {
						border := p.Rule
						if i == plan.ActiveStageIndex {
							border = p.Accent.Alpha(0.45)
						}
						return style.Of(
							style.Background(p.Sheet),
							style.BorderWidth(1),
							style.BorderColor(border),
						)
					}),
				).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
						kit.StatusBadge(statusLabel, tone)
						if props.OnUpdateStageTitle != nil {
							titleSig := ui.NewSignal(stage.Title)
							ui.TextInput(titleSig).Label("阶段标题").Style(
								style.Width(140),
								style.FontSize(design.TypeSmallSize),
							).OnChange(func() {
								props.OnUpdateStageTitle(plan.ID, idx, titleSig.Peek())
							})
						} else {
							ui.Text(fmt.Sprintf("%d. %s", i+1, stage.Title)).Style(
								style.FontSize(design.TypeSmallSize),
								style.FontWeight(500),
								kit.TextInk(),
							)
						}
						if props.OnUpdateStageShare != nil {
							shareSig := ui.NewSignal(strconv.Itoa(stage.WordSharePercent))
							ui.TextInput(shareSig).Label("字数占比").Style(
								style.Width(52),
								style.FontSize(design.TypeCaptionSize),
								style.FontFeatures("tnum"),
							).OnChange(func() {
								if n, err := strconv.Atoi(strings.TrimSpace(shareSig.Peek())); err == nil && n > 0 && n <= 100 {
									props.OnUpdateStageShare(plan.ID, idx, n)
								}
							})
							ui.Text(fmt.Sprintf("%% · 约 %d 字", stage.TargetWords(plan.TotalTargetWords))).Style(
								style.FontSize(design.TypeCaptionSize),
								style.FontFeatures("tnum"),
								kit.TextMuted(),
							)
						} else {
							ui.Text(fmt.Sprintf("%d%% · 约 %d 字", stage.WordSharePercent, stage.TargetWords(plan.TotalTargetWords))).Style(
								style.FontSize(design.TypeCaptionSize),
								style.FontFeatures("tnum"),
								kit.TextMuted(),
							)
						}
						ui.Spacer().Style(style.Grow(1))
						if props.OnSetStage != nil && i != plan.ActiveStageIndex {
							kit.TextAction("设当前").OnClick(func() { props.OnSetStage(plan.ID, idx) })
						}
						if props.OnDeleteStage != nil && len(plan.Stages) > 2 {
							kit.TextAction("删除").OnClick(func() { props.OnDeleteStage(plan.ID, idx) })
						}
					})
					ui.TextArea(outlineSig).Style(
						style.Width(style.Fill),
						style.Height(48),
						style.MinHeight(48),
						style.FontSize(design.TypeCaptionSize),
					).OnChange(func() {
						if props.OnUpdateStageOutline != nil {
							props.OnUpdateStageOutline(plan.ID, idx, outlineSig.Peek())
						}
					})
				})
			}
		})

		if props.RevisionNoteSig != nil && props.OnPatch != nil {
			ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
				ui.TextInput(props.RevisionNoteSig).Placeholder("输入修改意见，局部修补当前计划…").Style(
					style.Grow(1),
					style.FontSize(design.TypeSmallSize),
				)
				patchLabel := "修补细纲"
				if props.Generating {
					patchLabel = "修补细纲中…"
				}
				kit.TextAction(patchLabel).OnClick(func() {
					if props.Generating {
						return
					}
					note := strings.TrimSpace(props.RevisionNoteSig.Peek())
					if note == "" {
						return
					}
					props.OnPatch(plan.ID, note)
				})
			})
		}
	})
}

func stageStatusBadge(idx, activeIdx int, status models.WritingPlanStageStatus) (string, kit.StatusTone) {
	if status == models.WritingPlanStageSkipped {
		return "已跳过", kit.StatusNeutral
	}
	switch {
	case idx < activeIdx:
		return "已完成", kit.StatusNeutral
	case idx == activeIdx:
		return "当前", kit.StatusActive
	default:
		return "待写", kit.StatusNeutral
	}
}
