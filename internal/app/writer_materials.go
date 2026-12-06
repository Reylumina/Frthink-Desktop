package app

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

func styleTemplatePreview(s *Session) string {
	style := strings.TrimSpace(s.Payload.World.StyleTemplate)
	if style == "" {
		return "未填写"
	}
	return preview(style, 28)
}

func (a *App) writerMaterialsPanel(c *ui.Context, s *Session, panel ui.Element) {
	theme := c.Theme()
	panel = stylePopover(c, panel, 300, Space3)
	panel.Children(func() {
		ui.Column(c).FillWidth().Gap(Space2).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, "写作资料").FontSize(TypeSmallSize).FontWeight(600).Grow(1)
				if textAction(c, "收起").Clicked() {
					a.writerMaterialsOpen = false
				}
			})

			materialSection(c, "当前书稿")
			materialRow(c, "正文", fmt.Sprintf("%s 字", formatCount(bodyCharacterCount(s))))
			materialRow(c, "章节", fmt.Sprintf("%d 章", len(s.Payload.Chapters)))
			materialRow(c, "人物卡", fmt.Sprintf("%d 张", len(s.Payload.World.Characters)))
			materialRow(c, "事件卡", fmt.Sprintf("%d 张", len(s.Payload.World.Events)))
			materialRow(c, "世界书", fmt.Sprintf("%d 条", len(s.Payload.World.WorldbookEntries)))
			materialRow(c, "本地资料", fmt.Sprintf("%d 份", len(s.Payload.LocalSourceDocuments)))
			source := s.SourceEditor.String()
			sourceValue := "未导入"
			if strings.TrimSpace(source) != "" {
				sourceValue = fmt.Sprintf("%s 字", formatCount(utf8.RuneCountInString(source)))
			}
			materialRow(c, "原文", sourceValue)

			ui.Box(c).Height(1).FillWidth().Background(theme.Border)

			materialSection(c, "注入上下文")
			materialRow(c, "仿写模板", styleTemplatePreview(s))
			rulesValue := "未填写"
			if strings.TrimSpace(s.Payload.World.LongTermRules) != "" {
				rulesValue = "已配置"
			}
			materialRow(c, "长期规则", rulesValue)

			ui.Box(c).Height(1).FillWidth().Background(theme.Border)

			materialSection(c, "续写控制")
			materialRow(c, "正文发送范围", bodyRangeLabel(s))
			materialRow(c, "续写锚点", continuationAnchorLabel(s))
			snapLabel := "暂无记录"
			if n := len(s.Payload.RequestSnapshots); n > 0 {
				snapLabel = fmt.Sprintf("%d 条记录", n)
			}
			materialLink(c, "提示词回看", snapLabel, func() {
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
	ui.Row(c).FillWidth().MinHeight(24).Padding(2, 0).Gap(Space3).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(TypeMicroSize).TextColor(c.Theme().TextMuted).MaxLines(1).Shrink(0)
		ui.Text(c, value).FontSize(TypeCaptionSize).TextColor(c.Theme().Text).MaxLines(1).Grow(1).MinWidth(0).TextAlign(ui.End)
	})
}

// materialLink opens a secondary writing materials page from the writer popover.
func materialLink(c *ui.Context, label, value string, action func()) {
	theme := c.Theme()
	row := clickableBase(c).Label(label).FillWidth().Padding(Space1, 0).Gap(Space2).
		AlignItems(ui.Center).Radius(RadiusTight).Transition(motionHover)
	if row.Hovered() {
		row.Background(theme.SurfaceHover)
	}
	row.Children(func() {
		ui.Text(c, label).FontSize(TypeMicroSize).TextColor(theme.TextMuted).MaxLines(1).Shrink(0)
		ui.Text(c, value).FontSize(TypeCaptionSize).TextColor(theme.Text).MaxLines(1).Grow(1).MinWidth(0).TextAlign(ui.End)
		ui.Icon(c, iconChevronRight).Size(12, 12).TextColor(theme.TextMuted)
	})
	if row.Clicked() {
		action()
	}
}
