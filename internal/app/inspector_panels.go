package app

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

// The two rail pages that used to be popovers and routed pages: 资料 and 提示词.
// A column that is already on screen should not be replaced by a panel that has
// to be opened and closed, so both read as a scroll of rows at the column's
// width.

// materialsRail is the 资料 page: the same rows the quick popover shows, at the
// full height of the column, so the numbers stay visible while the author
// writes instead of being summoned one look at a time.
func (a *App) materialsRail(c *ui.Context, s *Session) {
	p := deskPalette(c.Theme())
	ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).Grow(1).Children(func() {
		ui.Column(c).FillWidth().Padding(Space3, Space4).Gap(Space2).Children(func() {
			materialSection(c, "这本书")
			materialRow(c, "正文", fmt.Sprintf("%s 字", formatCount(bodyCharacterCount(s))))
			materialRow(c, "章节", fmt.Sprintf("%d 章", len(s.Payload.Chapters)))
			materialRow(c, "设定档案", fmt.Sprintf("%d 项", len(s.NarrativeState.EntityPages)))
			materialRow(c, "剧情线", fmt.Sprintf("%d 幕", len(s.NarrativeGraph.Nodes)))
			materialRow(c, "待回收伏笔", fmt.Sprintf("%d 条", activeThreadCount(s)))
			source := strings.TrimSpace(s.SourceEditor.String())
			sourceValue := "未导入"
			if source != "" {
				sourceValue = fmt.Sprintf("%s 字", formatCount(utf8.RuneCountInString(source)))
			}
			materialRow(c, "原文", sourceValue)

			ui.Box(c).Height(1).FillWidth().Background(p.Rule).Padding(Space1, 0, Space1, 0)

			materialSection(c, "会写进提示词")
			materialRow(c, "仿写模板", styleTemplatePreview(s))
			rulesValue := "未填写"
			if rules := activeDirectiveCount(s); rules > 0 {
				rulesValue = fmt.Sprintf("%d 条", rules)
			}
			materialRow(c, "写作规则", rulesValue)

			ui.Box(c).Height(1).FillWidth().Background(p.Rule).Padding(Space1, 0, Space1, 0)

			materialSection(c, "续写")
			materialRow(c, "正文发送范围", bodyRangeLabel(s))
			materialRow(c, "续写锚点", continuationAnchorLabel(s))
			materialRow(c, "换场起点", sceneBoundaryLabel(s))

			materialLink(c, "提示词回看", fmt.Sprintf("%d 条记录", len(s.Payload.RequestSnapshots)), func() {
				a.inspectorTab = inspectorTabPrompt
				a.Invalidate()
			})
			materialLink(c, "打开写作资料", "正文与设定", func() {
				a.router.Push("/world/" + s.Project.ID)
			})
		})
	})
}

// promptRail is the 提示词 page: the request index with its budget, newest
// first. Opening one jumps to the full log, which is the only place the whole
// prompt can be read at a readable measure.
func (a *App) promptRail(c *ui.Context, s *Session) {
	p := deskPalette(c.Theme())
	snapshots := s.Payload.RequestSnapshots
	ui.Column(c).Grow(1).MinHeight(0).Padding(Space3, Space4).Gap(Space2).Children(func() {
		if len(snapshots) == 0 {
			ui.Column(c).Grow(1).Center().Padding(Space4).Gap(Space1).Children(func() {
				ui.Text(c, "还没有请求记录").FontSize(TypeSmallSize).FontWeight(600).TextColor(p.InkMuted)
				ui.Text(c, "发送一次对话后，这里会记下实际发出的提示词。").
					FontSize(TypeCaptionSize).TextColor(p.InkTertiary)
			})
			return
		}
		ui.Text(c, fmt.Sprintf("%d 次请求", len(snapshots))).
			FontSize(TypeCaptionSize).TextColor(p.InkMuted).FontFeatures("tnum")
		ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).Grow(1).Children(func() {
			ui.Column(c).Gap(Space1).Children(func() {
				for i := len(snapshots) - 1; i >= 0 && i >= len(snapshots)-20; i-- {
					a.promptRailRow(c, s, snapshots[i], i)
				}
			})
		})
		if textAction(c, "打开完整回看").Clicked() {
			a.selectedPrompt = 0
			a.router.Push("/prompts/" + s.Project.ID)
		}
	})
}

// promptRailRow is one request: when, which model, and how much of the input
// budget it used, which are the three facts that decide which one to open.
func (a *App) promptRailRow(c *ui.Context, s *Session, snapshot models.RequestSnapshot, index int) {
	p := deskPalette(c.Theme())
	row := clickableBase(c).Label(snapshot.CreatedAt.Format("01-02 15:04")).FillWidth().
		Padding(Space1, Space1).Radius(RadiusTight).Transition(motionHover)
	if row.Hovered() {
		row.Background(p.Hover)
	}
	row.Children(func() {
		ui.Column(c).FillWidth().MinWidth(0).Gap(1).Children(func() {
			ui.Text(c, snapshot.CreatedAt.Format("01-02 15:04")).FontSize(TypeCaptionSize).
				LineHeight(TypeCaptionLine).TextColor(p.Ink).FontFeatures("tnum")
			ui.Text(c, fmt.Sprintf("%s · %d / %d token", snapshot.ModelID, snapshot.EstimatedInputTokens, snapshot.InputBudgetTokens)).
				FontSize(TypeCaptionSize).TextColor(p.InkTertiary).MaxLines(1)
		})
	})
	if row.Clicked() {
		a.selectedPrompt = index
		a.router.Push("/prompts/" + s.Project.ID)
	}
}
