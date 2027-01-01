package writerview

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/enhance"
	"frthink/internal/design"
	"frthink/internal/kit"
)

type enhancedModeOption struct {
	value string
	label string
}

var enhancedModeOptions = []enhancedModeOption{
	{value: "", label: "普通"},
	{value: string(enhance.ModeFaithful), label: "增强·遵循"},
	{value: string(enhance.ModeCreative), label: "增强·发散"},
}

// EnhancedModeActions selects the enhanced writing mode.
type EnhancedModeActions interface {
	SelectEnhancedMode(mode string)
}

// RenderEnhancedToggle draws the composer mode selector strip for switching
// between normal generation, faithful enhanced writing, and creative enhanced
// writing.
func RenderEnhancedToggle(mode string, actions EnhancedModeActions) {
	ctx := ui.Current()
	ui.Row().Key("enhanced-mode-toggle").Style(
		style.Height(design.ControlHeightSmall),
		style.Padding(2),
		style.Gap(2),
		style.Align(style.Center),
		style.Radius(design.RadiusPill),
		kit.DeskStyle(ctx, func(p design.Palette) style.Attr {
			return style.Of(
				style.Background(p.Sheet),
				style.BorderWidth(1),
				style.BorderColor(p.Rule),
			)
		}),
	).Children(func() {
		for _, opt := range enhancedModeOptions {
			active := mode == opt.value
			target := opt.value
			chip := kit.Clickable().Key("enhanced-mode-"+target).Label(opt.label).Style(
				style.Height(design.ControlHeightSmall-4),
				style.Padding(0, design.Space2),
				style.Align(style.Center),
				style.Radius(design.RadiusPill),
				kit.DeskStyle(ctx, func(p design.Palette) style.Attr {
					if active {
						return style.Of(
							style.Background(p.Accent.Alpha(0.16)),
						)
					}
					return style.Of(
						style.Hover(style.Background(p.Hover)),
					)
				}),
			)
			chip.Children(func() {
				ui.Text(opt.label).Style(
					style.FontSize(design.TypeCaptionSize),
					style.MaxLines(1),
					kit.DeskStyle(ctx, func(p design.Palette) style.Attr {
						if active {
							return style.Of(style.TextColor(p.Accent), style.FontWeight(600))
						}
						return style.TextColor(p.InkMuted)
					}),
				)
			})
			chip.OnClick(func() {
				actions.SelectEnhancedMode(target)
			})
		}
	})
}

// RenderEnhancedProgress renders the live stage strip for an active or recent
// Enhanced Writing run, showing each step's status dot and label.
func RenderEnhancedProgress(steps []enhance.Step) {
	if len(steps) == 0 {
		return
	}
	ctx := ui.Current()
	ui.Row().Key("enhanced-progress-strip").Style(
		style.Width(style.Fill),
		style.Wrap(true),
		style.Gap(design.Space1),
		style.Align(style.Center),
		style.Padding(design.Space1, design.Space2),
		style.Radius(design.RadiusSheet),
		kit.DeskStyle(ctx, func(p design.Palette) style.Attr {
			return style.Of(
				style.Background(p.Sheet),
				style.BorderWidth(1),
				style.BorderColor(p.Rule),
			)
		}),
	).Children(func() {
		for _, step := range steps {
			renderEnhancedStep(ctx, step)
		}
	})
}

func renderEnhancedStep(ctx *ui.Context, step enhance.Step) {
	status := step.Status
	ui.Row().Key("enhanced-step-"+step.ID).Style(
		style.Gap(4),
		style.Align(style.Center),
		style.Padding(2, design.Space2),
		style.Radius(design.RadiusPill),
		kit.DeskStyle(ctx, func(p design.Palette) style.Attr {
			if status == enhance.StepRunning {
				return style.Background(p.Accent.Alpha(0.14))
			}
			return style.Of()
		}),
	).Children(func() {
		ui.Box().Style(
			style.Width(6),
			style.Height(6),
			style.Radius(design.RadiusPill),
			enhancedStepDotStyle(ctx, status),
		)
		ui.Text(step.Label).Style(
			style.FontSize(design.TypeCaptionSize),
			style.MaxLines(1),
			enhancedStepLabelStyle(ctx, status),
		)
	})
}

func enhancedStepDotStyle(ctx *ui.Context, status enhance.StepStatus) style.Attr {
	return kit.DeskStyle(ctx, func(p design.Palette) style.Attr {
		switch status {
		case enhance.StepDone:
			return style.Background(p.Success)
		case enhance.StepRunning:
			return style.Background(p.Accent)
		case enhance.StepSkipped:
			return style.Background(p.InkTertiary)
		default:
			return style.Background(p.Rule)
		}
	})
}

func enhancedStepLabelStyle(ctx *ui.Context, status enhance.StepStatus) style.Attr {
	return kit.DeskStyle(ctx, func(p design.Palette) style.Attr {
		switch status {
		case enhance.StepRunning:
			return style.Of(style.TextColor(p.Accent), style.FontWeight(600))
		case enhance.StepDone:
			return style.TextColor(p.InkMuted)
		default:
			return style.TextColor(p.InkTertiary)
		}
	})
}

// EnhancedResultActions handles enhanced result diff disclosure.
type EnhancedResultActions interface {
	ToggleEnhancedDiff()
}

// EnhancedResultProps configures the result banner and optional draft vs
// revision diff preview for the most recent Enhanced Writing run.
type EnhancedResultProps struct {
	Note          string
	Adopted       bool
	Draft         string
	Revised       string
	ForbiddenHits []enhance.ForbiddenHit
	DiffOpen      *ui.Signal[bool]
	Actions       EnhancedResultActions
}

// RenderEnhancedResult renders the enhanced writing status pill, optional
// forbidden-word hit pill, and a collapsible draft vs revision diff preview.
func RenderEnhancedResult(props EnhancedResultProps) {
	note := strings.TrimSpace(props.Note)
	draft := strings.TrimSpace(props.Draft)
	revised := strings.TrimSpace(props.Revised)
	if note == "" && draft == "" && revised == "" && len(props.ForbiddenHits) == 0 {
		return
	}
	ctx := ui.Current()
	hasDiff := draft != "" || revised != ""
	ui.Column().Key("enhanced-result-banner").Style(
		style.Width(style.Fill),
		style.Gap(design.Space2),
		style.Padding(design.Space1, design.Space2),
		style.Radius(design.RadiusSheet),
		kit.DeskStyle(ctx, func(p design.Palette) style.Attr {
			return style.Of(
				style.Background(p.Sheet),
				style.BorderWidth(1),
				style.BorderColor(p.Rule),
			)
		}),
	).Role(ui.RoleStatus).Children(func() {
		renderEnhancedResultSummary(props, note, hasDiff)
		if hasDiff {
			ui.Show(props.DiffOpen, func() {
				renderEnhancedDiffPreview(ctx, props, draft, revised)
			})
		}
	})
}

func renderEnhancedResultSummary(props EnhancedResultProps, note string, hasDiff bool) {
	badgeLabel := "保留初稿"
	badgeTone := kit.StatusNeutral
	if props.Adopted {
		badgeLabel = "已采用修订稿"
		badgeTone = kit.StatusActive
	}
	ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
		kit.StatusBadge(badgeLabel, badgeTone)
		if len(props.ForbiddenHits) > 0 {
			kit.StatusBadge(fmt.Sprintf("违禁词命中 %d", len(props.ForbiddenHits)), kit.StatusWarning)
		}
		if note != "" {
			ui.Text(note).Style(
				style.FontSize(design.TypeCaptionSize),
				style.LineHeight(1.4),
				kit.TextMuted(),
			)
		}
		if hasDiff {
			ui.Spacer().Style(style.Grow(1))
			renderEnhancedDiffToggle(props)
		}
	})
}

func renderEnhancedDiffToggle(props EnhancedResultProps) {
	ui.DynamicOn(props.DiffOpen.Get, func(open bool) {
		label := "查看初稿 / 修订对照"
		if open {
			label = "收起初稿 / 修订对照"
		}
		kit.TextAction(label).OnClick(func() {
			props.Actions.ToggleEnhancedDiff()
		})
	})
}

func renderEnhancedDiffPreview(ctx *ui.Context, props EnhancedResultProps, draft, revised string) {
	ui.Column().Key("enhanced-diff-preview").Style(
		style.Width(style.Fill),
		style.Gap(design.Space2),
		style.Padding(design.Space1, 0, 0, 0),
	).Children(func() {
		if words := enhancedForbiddenWords(props.ForbiddenHits); len(words) > 0 {
			ui.Text("命中词汇："+strings.Join(words, "、")).Style(
				style.FontSize(design.TypeCaptionSize),
				kit.TextMuted(),
			)
		}
		enhancedDiffPane(ctx, "初稿", draft)
		enhancedDiffPane(ctx, "修订稿", revised)
	})
}

func enhancedForbiddenWords(hits []enhance.ForbiddenHit) []string {
	words := make([]string, 0, len(hits))
	for _, h := range hits {
		if w := strings.TrimSpace(h.Word); w != "" {
			words = append(words, w)
		}
	}
	return words
}

func enhancedDiffPane(ctx *ui.Context, label, text string) {
	if text == "" {
		text = "（无）"
	}
	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(design.Space2, design.Space3),
		style.Gap(design.Space1),
		style.Radius(design.RadiusTight),
		kit.DeskStyle(ctx, func(p design.Palette) style.Attr {
			return style.Of(
				style.Background(p.Paper),
				style.BorderWidth(1),
				style.BorderColor(p.Rule),
			)
		}),
	).Children(func() {
		ui.Text(label).Style(
			style.FontSize(design.TypeCaptionSize),
			style.FontWeight(600),
			kit.TextMuted(),
		)
		ui.Text(text).Style(
			style.FontSize(design.TypeCaptionSize),
			style.LineHeight(1.5),
			kit.TextInk(),
		)
	})
}

// NPCNotesActions toggles NPC reasoning briefings for an enhanced message.
type NPCNotesActions interface {
	ToggleNPCNotes(messageID string, open *ui.Signal[bool])
}

// NPCNotesProps configures the NPC reasoning briefing drawer.
type NPCNotesProps struct {
	MessageID string
	Notes     []string
	Open      *ui.Signal[bool]
	Actions   NPCNotesActions
}

// RenderNPCNotesCard renders a collapsible drawer showing the independent NPC
// reasoning briefings attached to an enhanced assistant message.
func RenderNPCNotesCard(props NPCNotesProps) {
	if len(props.Notes) == 0 {
		return
	}
	ctx := ui.Current()
	title := fmt.Sprintf("角色推演简报 (%d)", len(props.Notes))
	ui.Column().Key("npc-notes-card").Style(
		style.Width(style.Fill),
		style.Radius(design.RadiusSheet),
		style.Padding(design.Space2, design.Space3),
		style.Gap(design.Space1),
		kit.DeskStyle(ctx, func(p design.Palette) style.Attr {
			return style.Of(
				style.Background(p.Sheet),
				style.BorderWidth(1),
				style.BorderColor(p.Rule),
			)
		}),
	).Children(func() {
		header := kit.Clickable().Key("npc-notes-toggle").Label(title).Style(
			style.Width(style.Fill),
			style.Align(style.Center),
			style.Gap(design.Space1),
		)
		header.Children(func() {
			ui.Text(func() string {
				if props.Open.Get() {
					return "▾ " + title
				}
				return "▸ " + title
			}).Style(
				style.FontSize(design.TypeCaptionSize),
				style.FontWeight(600),
				kit.TextMuted(),
			)
			ui.Spacer().Style(style.Grow(1))
		})
		header.OnClick(func() {
			props.Actions.ToggleNPCNotes(props.MessageID, props.Open)
		})
		ui.Show(props.Open, func() {
			ui.Column().Key("npc-notes-body").Style(
				style.Width(style.Fill),
				style.Gap(design.Space1),
				style.Padding(design.Space1, 0, 0, 0),
			).Children(func() {
				for i, note := range props.Notes {
					trimmed := strings.TrimSpace(note)
					if trimmed == "" {
						continue
					}
					ui.Text(trimmed).Key(fmt.Sprintf("npc-note-%d", i)).Style(
						style.FontSize(design.TypeCaptionSize),
						style.LineHeight(1.5),
						kit.TextMuted(),
					)
				}
			})
		})
	})
}
