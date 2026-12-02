package app

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/narrative"
)

func activeDirectiveCount(s *Session) int {
	count := 0
	for _, directive := range s.NarrativeState.DirectiveLedger.Directives {
		if directive.Status == narrative.DirectiveActive && strings.TrimSpace(directive.VerbatimRule) != "" {
			count++
		}
	}
	return count
}

func activeThreadCount(s *Session) int {
	count := 0
	for _, thread := range s.NarrativeState.Threads {
		if !thread.State.IsTerminal() {
			count++
		}
	}
	return count
}

func styleTemplatePreview(s *Session) string {
	style := strings.TrimSpace(s.NarrativeState.PreservedStyle.StyleTemplate)
	if style == "" {
		style = strings.TrimSpace(s.Payload.World.StyleTemplate)
	}
	if style == "" {
		return "未填写"
	}
	return preview(style, 28)
}

func (a *App) writerMaterialsPanel(c *ui.Context, s *Session, panel ui.Element) {
	theme := c.Theme()
	panel = stylePopover(c, panel, 252, Space3)
	panel.Children(func() {
		ui.Column(c).FillWidth().Gap(Space2).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, "写作资料").FontSize(TypeSmallSize).FontWeight(600).Grow(1)
				if textAction(c, "收起").Clicked() {
					a.writerMaterialsOpen = false
				}
			})

			materialSection(c, "这本书")
			materialRow(c, "正文", fmt.Sprintf("%s 字", formatCount(bodyCharacterCount(s))))
			materialRow(c, "章节", fmt.Sprintf("%d 章", len(s.Payload.Chapters)))
			materialRow(c, "设定档案", fmt.Sprintf("%d 项", len(s.NarrativeState.EntityPages)))
			materialRow(c, "剧情线", fmt.Sprintf("%d 幕", len(s.NarrativeGraph.Nodes)))
			materialRow(c, "待回收伏笔", fmt.Sprintf("%d 条", activeThreadCount(s)))
			source := s.SourceEditor.String()
			sourceValue := "未导入"
			if strings.TrimSpace(source) != "" {
				sourceValue = fmt.Sprintf("%s 字", formatCount(utf8.RuneCountInString(source)))
			}
			materialRow(c, "原文", sourceValue)

			ui.Box(c).Height(1).FillWidth().Background(theme.Border)

			materialSection(c, "会写进提示词")
			materialRow(c, "仿写模板", styleTemplatePreview(s))
			rules := activeDirectiveCount(s)
			rulesValue := "未填写"
			if rules > 0 {
				rulesValue = fmt.Sprintf("%d 条", rules)
			}
			materialRow(c, "写作规则", rulesValue)

			ui.Box(c).Height(1).FillWidth().Background(theme.Border)

			materialSection(c, "续写")
			materialRow(c, "正文发送范围", bodyRangeLabel(s))
			materialRow(c, "续写锚点", continuationAnchorLabel(s))
			materialRow(c, "换场起点", sceneBoundaryLabel(s))
			materialLink(c, "提示词回看", fmt.Sprintf("%d 条记录", len(s.Payload.RequestSnapshots)), func() {
				a.writerMaterialsOpen = false
				a.router.Push("/prompts/" + s.Project.ID)
			})
		})
	})
}

func materialSection(c *ui.Context, label string) {
	ui.Text(c, label).FontSize(TypeMicroSize).TextColor(c.Theme().TextMuted).Padding(Space1, 0, 0, 0)
}

func materialRow(c *ui.Context, label, value string) {
	ui.Row(c).FillWidth().Height(24).Gap(Space2).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(TypeMicroSize).TextColor(c.Theme().TextMuted).Grow(1)
		ui.Text(c, value).FontSize(TypeCaptionSize).TextColor(c.Theme().Text).MaxLines(1)
	})
}

// materialLink is a material row that opens a page, the way the iOS materials
// sheet makes 提示词回看 a tappable row.
func materialLink(c *ui.Context, label, value string, action func()) {
	theme := c.Theme()
	row := clickableBase(c).Label(label).FillWidth().Padding(Space1).Gap(Space2).
		AlignItems(ui.Center).Radius(RadiusTight).Transition(motionHover)
	if row.Hovered() {
		row.Background(theme.SurfaceHover.Alpha(0.7))
	}
	row.Children(func() {
		ui.Text(c, label).FontSize(TypeMicroSize).TextColor(theme.TextMuted).Grow(1)
		ui.Text(c, value).FontSize(TypeCaptionSize).TextColor(theme.Text).MaxLines(1)
		ui.Icon(c, iconChevronRight).Size(12, 12).TextColor(theme.TextMuted)
	})
	if row.Clicked() {
		action()
	}
}
