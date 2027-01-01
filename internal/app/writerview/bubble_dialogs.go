package writerview

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
	"frthink/internal/kit"
)

// BubbleEditActions handles bubble edit persistence and dismissal.
type BubbleEditActions interface {
	SaveBubbleEdit()
	CloseBubbleEdit()
}

// BubbleEditDialogProps configures the modal dialog for editing a user or
// assistant message bubble in place.
type BubbleEditDialogProps struct {
	Title   string
	TextSig *ui.Signal[string]
	Actions BubbleEditActions
}

// RenderBubbleEditDialog draws a clean modal dialog pre-filled with the active
// message text and Save / Cancel actions.
func RenderBubbleEditDialog(panel ui.Element, props BubbleEditDialogProps) {
	title := strings.TrimSpace(props.Title)
	if title == "" {
		title = "编辑消息"
	}
	panel.Style(
		style.Width(600),
		style.MaxHeight(640),
		style.Padding(design.Space5),
		style.Gap(design.Space3),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
			ui.Text(title).Style(
				style.FontSize(design.TypeTitleSize),
				style.FontWeight(600),
				kit.TextInk(),
			)
			ui.Spacer().Style(style.Grow(1))
			kit.TextAction("关闭").OnClick(props.Actions.CloseBubbleEdit)
		})

		ui.TextArea(props.TextSig).Placeholder("输入消息内容…").Style(
			style.Width(style.Fill),
			style.Height(220),
			style.MinHeight(140),
			style.FontSize(design.TypeSmallSize),
			style.LineHeight(1.6),
		)

		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
			ui.Spacer().Style(style.Grow(1))
			kit.TextAction("取消").OnClick(props.Actions.CloseBubbleEdit)
			kit.PrimaryButtonHeight("保存", design.ControlHeight).OnClick(props.Actions.SaveBubbleEdit)
		})
	})
}

// BubbleTranslateActions handles translation retry, copy and dismissal.
type BubbleTranslateActions interface {
	RetranslateBubble()
	CopyTranslation()
	CloseBubbleTranslate()
}

// BubbleTranslateDialogProps configures the modal dialog displaying the
// translated text of an assistant reply.
type BubbleTranslateDialogProps struct {
	Loading        bool
	ErrorText      string
	Text           string
	CanRetranslate bool
	Actions        BubbleTranslateActions
}

// RenderBubbleTranslateDialog draws a clean modal dialog showing translation
// progress, error state, or the translated text with a copy action.
func RenderBubbleTranslateDialog(panel ui.Element, props BubbleTranslateDialogProps) {
	c := ui.Current()
	panel.Style(
		style.Width(600),
		style.MaxHeight(640),
		style.Padding(design.Space5),
		style.Gap(design.Space3),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
			ui.Text("翻译结果").Style(
				style.FontSize(design.TypeTitleSize),
				style.FontWeight(600),
				kit.TextInk(),
			)
			ui.Spacer().Style(style.Grow(1))
			kit.TextAction("关闭").OnClick(props.Actions.CloseBubbleTranslate)
		})

		switch {
		case props.Loading:
			ui.Row().Style(style.Width(style.Fill), style.Padding(design.Space4, 0), style.Gap(design.Space2), style.Align(style.Center)).Role(ui.RoleStatus).Children(func() {
				kit.StatusDot(kit.StatusActive)
				ui.Text("正在翻译…").Style(style.FontSize(design.TypeSmallSize), kit.TextAccent())
			})
		case strings.TrimSpace(props.ErrorText) != "":
			ui.Text(strings.TrimSpace(props.ErrorText)).Style(
				style.FontSize(design.TypeSmallSize),
				style.LineHeight(1.5),
				kit.TextDanger(),
			)
		default:
			ui.Column().Style(
				style.Width(style.Fill),
				style.Grow(1),
				style.MinHeight(120),
				style.MaxHeight(380),
				style.Overflow(style.Scroll),
				style.Padding(design.Space3),
				style.Radius(design.RadiusTight),
				kit.DeskStyle(c, func(p design.Palette) style.Attr {
					return style.Of(
						style.Background(p.Sheet),
						style.BorderWidth(1),
						style.BorderColor(p.Rule),
					)
				}),
			).Children(func() {
				text := strings.TrimSpace(props.Text)
				if text == "" {
					ui.Text("（无译文）").Style(style.FontSize(design.TypeSmallSize), kit.TextMuted())
					return
				}
				ui.Text(text).Style(
					style.FontSize(design.TypeSmallSize),
					style.LineHeight(1.65),
					kit.TextInk(),
				)
			})
		}

		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
			ui.Spacer().Style(style.Grow(1))
			if !props.Loading && props.CanRetranslate {
				kit.TextAction("重新翻译").OnClick(props.Actions.RetranslateBubble)
			}
			if !props.Loading && strings.TrimSpace(props.Text) != "" {
				kit.PrimaryButtonHeight("复制译文", design.ControlHeight).OnClick(props.Actions.CopyTranslation)
			}
			kit.TextAction("关闭").OnClick(props.Actions.CloseBubbleTranslate)
		})
	})
}
