package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/core/narrative"
)

// The two checks used to share a card in settings, away from the book they
// inspect. They are separate pages now, opened from where the iOS app opens
// them: 行文观感 from the writer menu and the world rules section, 世界核查
// from the world header.

var styleMetricLabels = []struct {
	key   string
	label string
}{
	{"hollow_pronouns", "空泛修饰"},
	{"demonstrative_clutter", "重复指代"},
	{"contrastive_negation", "套路转折"},
	{"narration_em_dash", "旁白破折号"},
}

// styleLintCard runs and reports the narration check. Spoken lines are
// excluded by the linter, so the copy says so instead of leaving the number
// unexplained.
func (a *App) styleLintCard(c *ui.Context, s *Session) {
	theme := c.Theme()
	ui.Row(c).FillWidth().Gap(Space3).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "只检视旁白节奏，人物对白不计入。").
			FontSize(TypeSmallSize).TextColor(theme.TextMuted).Grow(1)
		label := "检查末尾行文"
		if s.StyleReport != nil {
			label = "重新通读末尾"
		}
		if secondaryButton(c, label).Clicked() {
			a.runStyleLint(s)
		}
	})
	if s.StyleReport == nil {
		ui.Column(c).FillWidth().Padding(Space4, 0).Gap(Space1).Children(func() {
			ui.Text(c, "还没有检查结果。").FontSize(TypeUISize).FontWeight(600)
			ui.Text(c, "检查后会列出每一千字里超过阈值的旁白写法。").FontSize(TypeCaptionSize).
				TextColor(theme.TextMuted)
		})
		return
	}
	divider(c)
	ui.Text(c, "每千字出现次数").FontSize(TypeUISize).FontWeight(600)
	for _, metric := range styleMetricLabels {
		value := s.StyleReport.MetricsPer1KChars[metric.key]
		ui.Row(c).FillWidth().Children(func() {
			ui.Text(c, metric.label).FontSize(TypeSmallSize).TextColor(theme.TextMuted).Grow(1)
			ui.Text(c, fmt.Sprintf("%.1f", value)).FontSize(TypeSmallSize).
				TextColor(theme.Text).FontFeatures("tnum")
		})
	}
	divider(c)
	if len(s.StyleReport.FlaggedSpans) == 0 {
		ui.Text(c, "没有超过阈值的旁白片段。").FontSize(TypeSmallSize).TextColor(theme.TextMuted)
		return
	}
	ui.Text(c, fmt.Sprintf("标出 %d 处，按正文顺序显示前 50 处。", len(s.StyleReport.FlaggedSpans))).
		FontSize(TypeSmallSize).TextColor(theme.TextMuted)
	for _, span := range s.StyleReport.FlaggedSpans {
		ui.Text(c, "· "+span.Quote).MaxLines(2).FontSize(TypeSmallSize).TextColor(theme.Text)
	}
}

func (a *App) runStyleLint(s *Session) {
	manuscript, err := s.FullManuscript(a)
	if err != nil {
		a.Error("读取正文失败：" + err.Error())
		return
	}
	report := narrative.LintStyle(manuscript, 0, 0, narrative.LiteraryP90(), models.Now())
	s.StyleReport = &report
	if s.NarrativeError == "" {
		s.NarrativeState.LatestStyleLint = &report
		s.NarrativeDirty = true
		s.SaveNarrativeNow(a)
	} else {
		a.Toast("剧情线读取失败，文风结果未写入")
	}
	a.Invalidate()
}

// memoryAuditCard reviews the narrative graph for facts without grounding,
// overlong pages and threads that never close.
func (a *App) memoryAuditCard(c *ui.Context, s *Session) {
	theme := c.Theme()
	ui.Row(c).FillWidth().Gap(Space3).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "检查角色认知冲突、档案冗长与久未回收的伏笔。").
			FontSize(TypeSmallSize).TextColor(theme.TextMuted).Grow(1)
		label := "开始核查"
		if s.DreamingReport != nil {
			label = "重新核查"
		}
		if secondaryButton(c, label).Clicked() {
			a.runDreamingAudit(s)
		}
	})
	if s.DreamingReport == nil {
		ui.Column(c).FillWidth().Padding(Space4, 0).Gap(Space1).Children(func() {
			ui.Text(c, "还没有核查结果。").FontSize(TypeUISize).FontWeight(600)
			ui.Text(c, "核查只读取剧情线，不会改动任何设定。").FontSize(TypeCaptionSize).
				TextColor(theme.TextMuted)
		})
		return
	}
	divider(c)
	ui.Text(c, s.DreamingReport.Summary).TextColor(theme.TextMuted).FontSize(TypeSmallSize)
	if len(s.DreamingReport.Findings) == 0 {
		return
	}
	if secondaryButton(c, fmt.Sprintf("一键安全整理（%d 项）", len(s.DreamingReport.Findings))).Clicked() {
		a.applyDreamingCleanup(s, s.DreamingReport.Findings)
	}
	ui.Text(c, "仅自动整理可安全处理的项，不会修改角色认知。").
		FontSize(TypeCaptionSize).TextColor(theme.TextMuted)
	for _, finding := range s.DreamingReport.Findings {
		row := ui.Row(c).FillWidth().Gap(Space2).AlignItems(ui.Start)
		row.Children(func() {
			color := theme.TextMuted
			switch finding.Severity {
			case narrative.DreamingSeverityHigh:
				color = theme.Danger
			case narrative.DreamingSeverityMedium:
				color = theme.Warning
			}
			ui.Text(c, dreamingSeverityLabel(finding.Severity)).TextColor(color).FontSize(TypeCaptionSize)
			column := ui.Column(c).Gap(2).Grow(1).MinWidth(0)
			column.Children(func() {
				ui.Text(c, finding.Title).FontSize(TypeUISize)
				ui.Text(c, finding.Detail).TextColor(theme.TextMuted).FontSize(TypeCaptionSize)
				ui.Text(c, "建议："+finding.SuggestedAction).TextColor(theme.TextMuted).FontSize(TypeCaptionSize)
			})
			if finding.Kind != narrative.DreamingUngroundedFact {
				if textAction(c, "清理").Clicked() {
					a.applyDreamingCleanup(s, []narrative.DreamingFinding{finding})
				}
			}
		})
	}
}

func (a *App) runDreamingAudit(s *Session) {
	if s.NarrativeError != "" || s.NarrativeGraphError != "" {
		a.Toast("剧情线读取失败，先修好再整理")
		return
	}
	manuscript, err := s.FullManuscript(a)
	if err != nil {
		a.Error("读取正文失败：" + err.Error())
		return
	}
	report, err := narrative.AuditDreaming(&s.NarrativeGraph, s.NarrativeState, []string{manuscript}, models.Now())
	if err != nil {
		a.Error("整理长期记忆失败：" + err.Error())
		return
	}
	s.DreamingReport = &report
	a.Invalidate()
}

func (a *App) applyDreamingCleanup(s *Session, findings []narrative.DreamingFinding) {
	nodeID := models.NewID()
	delta, cleaned := narrative.CleanupDelta(findings, s.NarrativeState, &s.NarrativeGraph, nodeID, models.Now())
	if cleaned == 0 || (len(delta.EntityPageReplacements) == 0 && len(delta.EpistemicBeliefs) == 0 && len(delta.ThreadEvents) == 0) {
		a.Toast("这些发现需要人工处理，没有可自动清理的项")
		return
	}
	parent := s.NarrativeGraph.HeadNodeID
	s.ApplyNarrativeNode(a, narrative.PlotNode{
		ID: nodeID, ParentID: &parent, BranchLabel: "整理",
		Summary:                  fmt.Sprintf("记忆整理：%d 项", cleaned),
		SecondaryCausalParentIDs: []string{}, Delta: delta, CreatedAt: models.Now(),
	})
	a.Toast(fmt.Sprintf("已整理 %d 项", cleaned))
	a.runDreamingAudit(s)
}

func dreamingSeverityLabel(severity narrative.DreamingIssueSeverity) string {
	switch severity {
	case narrative.DreamingSeverityHigh:
		return "高"
	case narrative.DreamingSeverityMedium:
		return "中"
	default:
		return "低"
	}
}
