package writerview

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/revision"
	"frthink/internal/design"
	"frthink/internal/kit"
)

// RevisionActions handles Bubble Self-Revision dialog controls.
type RevisionActions interface {
	SelectRevisionMode(mode revision.Mode)
	StartRevision()
	CancelRevision()
	ToggleRevisionOp(sentenceID string)
	ApplyRevision()
	CloseRevision()
}

// RevisionHintActions opens the running revision dialog.
type RevisionHintActions interface {
	ShowRevision()
}

// RevisionDialogProps configures the Bubble Self-Revision modal dialog.
type RevisionDialogProps struct {
	Mode           revision.Mode
	InstructionSig *ui.Signal[string]
	Running        bool
	CanResume      bool
	ProgressDone   int
	ProgressTotal  int
	ProgressLabel  string
	Result         *revision.Result
	SelectedOps    map[string]bool
	ErrorText      string
	Actions        RevisionActions
}

// RenderRevisionDialog draws the pure Props-driven Bubble Self-Revision dialog:
// mode selector, optional instruction, Start/Resume/Cancel controls, batch
// progress, per-op diff preview with checkboxes, rejected issue warnings, and
// Apply (new variant) / Close buttons.
func RenderRevisionDialog(panel ui.Element, props RevisionDialogProps) {
	c := ui.Current()
	mode := revision.NormalizeMode(props.Mode)

	panel.Style(
		style.Width(680),
		style.MaxHeight(720),
		style.Padding(design.Space5),
		style.Gap(design.Space3),
	).Children(func() {
		renderRevisionHeader(props)
		renderRevisionModeRow(c, props, mode)

		ui.Text(mode.Description()).Style(
			style.FontSize(design.TypeCaptionSize),
			kit.TextMuted(),
		)

		// Optional instruction input
		ui.TextArea(props.InstructionSig).Placeholder("可选：补充本轮自修改要求（如减少心理独白、保留冷峻节奏）…").Style(
			style.Width(style.Fill),
			style.Height(56),
			style.MinHeight(56),
			style.FontSize(design.TypeSmallSize),
		)

		// Live progress
		if props.Running {
			renderRevisionProgress(props)
		}

		// Error banner
		if errText := strings.TrimSpace(props.ErrorText); errText != "" {
			ui.Text(errText).Style(style.FontSize(design.TypeCaptionSize), kit.TextDanger())
		}

		// Result diff preview
		if props.Result != nil {
			renderRevisionResult(props, props.Result)
		}
	})
}

func renderRevisionHeader(props RevisionDialogProps) {
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
		ui.Text("气泡自修改").Style(
			style.FontSize(design.TypeTitleSize),
			style.FontWeight(600),
			kit.TextInk(),
		)
		ui.Spacer().Style(style.Grow(1))
		kit.TextAction("关闭").OnClick(props.Actions.CloseRevision)
	})
}

func renderRevisionModeRow(c *ui.Context, props RevisionDialogProps, mode revision.Mode) {
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
		for _, m := range []revision.Mode{revision.ModeStyle, revision.ModeStructure} {
			renderRevisionModeChip(c, props, m, mode == m)
		}
		ui.Spacer().Style(style.Grow(1))
		renderRevisionRunAction(props)
	})
}

func renderRevisionModeChip(c *ui.Context, props RevisionDialogProps, m revision.Mode, active bool) {
	chip := kit.Clickable().Label(m.Label()).Style(
		style.Padding(design.Space1, design.Space3),
		style.Radius(design.RadiusPill),
		kit.DeskStyle(c, func(p design.Palette) style.Attr {
			if active {
				return style.Of(
					style.Background(p.Accent.Alpha(0.14)),
					style.BorderWidth(1),
					style.BorderColor(p.Accent.Alpha(0.45)),
				)
			}
			return style.Of(
				style.Background(p.Sheet),
				style.BorderWidth(1),
				style.BorderColor(p.Rule),
			)
		}),
	)
	chip.Children(func() {
		ui.Text(m.Label()).Style(style.FontSize(design.TypeSmallSize), kit.TextInk())
	})
	chip.OnClick(func() {
		if !props.Running {
			props.Actions.SelectRevisionMode(m)
		}
	})
}

func renderRevisionRunAction(props RevisionDialogProps) {
	if props.Running {
		kit.TextAction("取消").OnClick(props.Actions.CancelRevision)
		return
	}
	label := "开始自修改"
	if props.CanResume {
		label = "继续自修改"
	}
	kit.PrimaryButtonHeight(label, design.ControlHeight).OnClick(props.Actions.StartRevision)
}

func renderRevisionProgress(props RevisionDialogProps) {
	progressText := strings.TrimSpace(props.ProgressLabel)
	if props.ProgressTotal > 0 {
		progressText = fmt.Sprintf("正在处理第 %d/%d 批", min(props.ProgressDone+1, props.ProgressTotal), props.ProgressTotal)
	}
	if progressText == "" {
		progressText = "正在分句并准备只读参考…"
	}
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Role(ui.RoleStatus).Children(func() {
		kit.StatusDot(kit.StatusActive)
		ui.Text(progressText).Style(style.FontSize(design.TypeCaptionSize), kit.TextAccent())
	})
}

func renderRevisionResult(props RevisionDialogProps, res *revision.Result) {
	c := ui.Current()
	selectedCount := countSelectedRevisionOps(props.SelectedOps, res)

	ui.Column().Style(
		style.Width(style.Fill),
		style.Grow(1),
		style.MinHeight(0),
		style.Gap(design.Space2),
	).Children(func() {
		ui.Text(revisionResultSummary(res, selectedCount)).Style(style.FontSize(design.TypeCaptionSize), kit.TextMuted())

		if len(res.Diff) > 0 {
			renderRevisionDiffList(c, props, res)
		}

		if len(res.Issues) > 0 {
			renderRevisionIssues(res)
		}

		renderRevisionResultActions(props, selectedCount)
	})
}

func countSelectedRevisionOps(selected map[string]bool, res *revision.Result) int {
	selectedCount := 0
	for _, entry := range res.Diff {
		if isOpSelected(selected, entry.SentenceID, entry.Selected) {
			selectedCount++
		}
	}
	return selectedCount
}

func revisionResultSummary(res *revision.Result, selectedCount int) string {
	summary := fmt.Sprintf("共 %d 句 · 已选 %d 处建议 · 其余句子逐字保留", len(res.Sentences), selectedCount)
	if res.ValidEmpty || len(res.Diff) == 0 {
		summary = "未发现需要修改的句子"
	}
	if res.CheckpointNotice != "" {
		summary += " " + res.CheckpointNotice
	}
	return summary
}

func renderRevisionDiffList(c *ui.Context, props RevisionDialogProps, res *revision.Result) {
	ui.Column().Style(
		style.Width(style.Fill),
		style.Grow(1),
		style.MinHeight(120),
		style.MaxHeight(320),
		style.Overflow(style.Scroll),
		style.Gap(design.Space2),
	).Children(func() {
		for _, entry := range res.Diff {
			checked := isOpSelected(props.SelectedOps, entry.SentenceID, entry.Selected)
			renderRevisionDiffCard(c, props, entry, checked)
		}
	})
}

func renderRevisionDiffCard(c *ui.Context, props RevisionDialogProps, entry revision.DiffEntry, checked bool) {
	sid := entry.SentenceID
	card := kit.Clickable().Label(sid).Style(
		style.Width(style.Fill),
		style.Padding(design.Space2, design.Space3),
		style.Radius(design.RadiusTight),
		kit.DeskStyle(c, func(p design.Palette) style.Attr {
			border := p.Rule
			bg := p.Sheet
			if checked {
				border = p.Accent.Alpha(0.45)
				bg = p.Accent.Alpha(0.05)
			}
			return style.Of(
				style.Background(bg),
				style.BorderWidth(1),
				style.BorderColor(border),
			)
		}),
	)
	card.Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space1)).Children(func() {
			renderRevisionDiffHeader(entry, sid, checked)
			renderRevisionDiffLines(entry)
		})
	})
	card.OnClick(func() {
		props.Actions.ToggleRevisionOp(sid)
	})
}

func renderRevisionDiffHeader(entry revision.DiffEntry, sid string, checked bool) {
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
		actionLabel := "替换"
		if entry.Action == revision.ActionDelete {
			actionLabel = "删除"
		}
		stateLabel := "保留原文"
		tone := kit.StatusNeutral
		if checked {
			stateLabel = "已选"
			tone = kit.StatusActive
		}
		kit.StatusBadge(stateLabel, tone)
		ui.Text(fmt.Sprintf("%s · %s", sid, actionLabel)).Style(
			style.FontSize(design.TypeCaptionSize),
			style.FontWeight(600),
			kit.TextInk(),
		)
		if entry.Reason != "" {
			ui.Text(entry.Reason).Style(style.FontSize(design.TypeCaptionSize), kit.TextMuted())
		}
	})
}

func renderRevisionDiffLines(entry revision.DiffEntry) {
	ui.Text("原："+entry.Original).Style(style.FontSize(design.TypeCaptionSize), kit.TextMuted())
	if entry.Action == revision.ActionDelete {
		ui.Text("改：（删除本句）").Style(style.FontSize(design.TypeCaptionSize), kit.TextDanger())
		return
	}
	ui.Text("改："+entry.Revised).Style(style.FontSize(design.TypeCaptionSize), kit.TextInk())
}

func renderRevisionIssues(res *revision.Result) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(2)).Children(func() {
		limit := min(len(res.Issues), 5)
		for i := range limit {
			issue := res.Issues[i]
			ui.Text(fmt.Sprintf("提示：%s", issue.Message)).Style(
				style.FontSize(design.TypeCaptionSize),
				kit.TextTertiary(),
			)
		}
		if len(res.Issues) > limit {
			ui.Text(fmt.Sprintf("…另有 %d 条记录", len(res.Issues)-limit)).Style(
				style.FontSize(design.TypeCaptionSize),
				kit.TextTertiary(),
			)
		}
	})
}

func renderRevisionResultActions(props RevisionDialogProps, selectedCount int) {
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
		ui.Spacer().Style(style.Grow(1))
		kit.TextAction("关闭").OnClick(props.Actions.CloseRevision)
		if selectedCount > 0 {
			kit.PrimaryButtonHeight(fmt.Sprintf("应用 %d 处修改（生成新版本）", selectedCount), design.ControlHeight).OnClick(props.Actions.ApplyRevision)
		}
	})
}

func isOpSelected(selected map[string]bool, id string, fallback bool) bool {
	if selected == nil {
		return fallback
	}
	v, ok := selected[id]
	if !ok {
		return fallback
	}
	return v
}

// RevisionHintProps configures the background revision status pill.
type RevisionHintProps struct {
	Done    int
	Total   int
	Label   string
	Actions RevisionHintActions
}

// RenderRevisionBackgroundHint draws a clickable status pill shown in the
// writer chrome when a self-revision task continues running after its dialog
// has been closed.
func RenderRevisionBackgroundHint(props RevisionHintProps) {
	c := ui.Current()
	text := "自修改已在后台运行 · 查看"
	if props.Total > 0 {
		text = fmt.Sprintf("自修改已在后台运行 (%d/%d) · 查看", min(props.Done+1, props.Total), props.Total)
	} else if t := strings.TrimSpace(props.Label); t != "" {
		text = fmt.Sprintf("自修改已在后台运行 · %s · 查看", t)
	}
	pill := kit.Clickable().Key("revision-background-hint").Label(text).Role(ui.RoleButton).Style(
		style.Width(style.Fill),
		style.Padding(design.Space1, design.Space2),
		style.Gap(design.Space2),
		style.Align(style.Center),
		style.Radius(design.RadiusSheet),
		kit.DeskStyle(c, func(p design.Palette) style.Attr {
			return style.Of(
				style.Background(p.Accent.Alpha(0.08)),
				style.BorderWidth(1),
				style.BorderColor(p.Accent.Alpha(0.32)),
				style.Hover(style.Background(p.Accent.Alpha(0.14))),
			)
		}),
	)
	pill.Children(func() {
		kit.StatusDot(kit.StatusActive)
		ui.Text(text).Style(
			style.FontSize(design.TypeCaptionSize),
			style.FontWeight(500),
			kit.TextAccent(),
		)
	})
	pill.OnClick(func() {
		props.Actions.ShowRevision()
	})
}
