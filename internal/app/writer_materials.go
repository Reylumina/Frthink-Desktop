package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/textutil"
)

func styleTemplatePreview(session *Session) string {
	style := strings.TrimSpace(session.Payload.World.StyleTemplate)
	if style == "" {
		return "未填写"
	}
	return textutil.Preview(style, 28)
}

func (a *App) writerMaterialsPanel(session *Session, panel ui.Element) {
	panel = stylePopover(panel, 300, Space3)
	panel.Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
				ui.Text("写作资料").Style(style.FontSize(TypeSmallSize), style.FontWeight(600), style.Grow(1))
				textAction("收起").OnClick(func() {
					writeSignal(a, a.writerMaterialsOpen, false)
				})
			})

			materialSection("当前书稿")
			materialRow("正文", fmt.Sprintf("%s 字", textutil.FormatCount(bodyCharacterCount(session))))
			materialRow("章节", fmt.Sprintf("%d 章", len(session.Payload.Chapters)))
			materialRow("人物卡", fmt.Sprintf("%d 张", len(session.Payload.World.Characters)))
			materialRow("事件卡", fmt.Sprintf("%d 张", len(session.Payload.World.Events)))
			materialRow("世界书", fmt.Sprintf("%d 条", len(session.Payload.World.WorldbookEntries)))
			materialRow("本地资料", fmt.Sprintf("%d 份", len(session.Payload.LocalSourceDocuments)))
			sourceValue := "未导入"
			if session.translator.Source.NonEmpty() {
				sourceValue = fmt.Sprintf("%s 字", textutil.FormatCount(session.translator.Source.Len()))
			}
			materialRow("原文", sourceValue)

			divider()

			materialSection("注入上下文")
			materialRow("仿写模板", styleTemplatePreview(session))
			rulesValue := "未填写"
			if strings.TrimSpace(session.Payload.World.LongTermRules) != "" {
				rulesValue = "已配置"
			}
			materialRow("长期规则", rulesValue)

			divider()

			materialSection("续写控制")
			ui.Dynamic(func() {
				a.writerControlsRev.Get()
				materialRow("正文发送范围", bodyRangeLabel(session))
				materialRow("续写锚点", continuationAnchorLabel(session))
			})
			snapLabel := "暂无记录"
			if n := len(session.Payload.RequestSnapshots); n > 0 {
				snapLabel = fmt.Sprintf("%d 条记录", n)
			}
			materialLink("提示词回看", snapLabel, func() {
				writeSignal(a, a.writerMaterialsOpen, false)
				a.pushPage(routePrompts(session.Project.ID))
			})
		})
	})
}

func materialSection(label string) {
	c := ui.Current()
	ui.Text(label).Style(
		style.FontSize(TypeMicroSize),
		style.Padding(Space1, 0, 0, 0),
		style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
	)
}

func materialRow(label, value string) {
	c := ui.Current()
	ui.Row().Style(
		style.Width(style.Fill),
		style.MinHeight(24),
		style.Padding(2, 0),
		style.Gap(Space3),
		style.Align(style.Center),
	).Children(func() {
		ui.Text(label).Style(
			style.FontSize(TypeMicroSize),
			style.MaxLines(1),
			style.NoShrink(true),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
		)
		ui.Text(value).Style(
			style.FontSize(TypeCaptionSize),
			style.MaxLines(1),
			style.Grow(1),
			style.MinWidth(0),
			style.TextAlign(style.End),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
		)
	})
}

// materialLink opens a secondary writing materials page from the writer popover.
func materialLink(label, value string, action func()) {
	c := ui.Current()
	row := clickableBase().Label(label).Style(
		style.Width(style.Fill),
		style.Padding(Space1, 0),
		style.Gap(Space2),
		style.Align(style.Center),
		style.Radius(RadiusTight),
		motionHover,
		deskStyle(c, func(p palette) style.Attr {
			return style.Hover(style.Background(p.Hover))
		}),
	)
	row.Children(func() {
		ui.Text(label).Style(
			style.FontSize(TypeMicroSize),
			style.MaxLines(1),
			style.NoShrink(true),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
		)
		ui.Text(value).Style(
			style.FontSize(TypeCaptionSize),
			style.MaxLines(1),
			style.Grow(1),
			style.MinWidth(0),
			style.TextAlign(style.End),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
		)
		ui.Icon(iconChevronRight).Style(
			style.Width(12),
			style.Height(12),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
		)
	})
	row.OnClick(func() {
		action()
	})
}
