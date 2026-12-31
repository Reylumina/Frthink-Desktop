// Package bookinfoview renders the book-info editor dialog from plain Props.
package bookinfoview

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
	"frthink/internal/kit"
)

// Actions handles the book-info dialog's user actions.
type Actions interface {
	Close()
	PickCover()
	RemoveCover()
	Save()
}

// Props describes everything the book-info dialog needs from its owner.
type Props struct {
	TitleDraft    *string
	SynopsisDraft *string
	Cover         ui.ImageSource
	HasCover      bool
	Actions       Actions
}

// Render draws the book-info editor dialog.
func Render(p Props) {
	c := ui.Current()
	title := p.TitleDraft
	synopsis := p.SynopsisDraft
	label := func(text string) {
		ui.Text(text).Style(
			style.FontSize(design.TypeCaptionSize),
			style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
		)
	}
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
		ui.Text("书项目信息").Style(style.FontSize(design.TypeHeadingSize), style.FontWeight(600), style.Grow(1))
		kit.TextAction("关闭").OnClick(p.Actions.Close)
	})
	label("书名与简介会显示在书架和工作台。")
	kit.TextInput(title).Label("书名").Placeholder("未命名书项目")
	label("简介")
	kit.TextArea(synopsis).Style(style.Height(92)).Placeholder("一句话介绍这本书")
	label("封面")
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
		if p.Cover != nil {
			ui.Image(func() ui.ImageSource { return p.Cover }).Fit(ui.Cover).Style(
				style.Width(48),
				style.Height(64),
				style.Radius(design.RadiusMark),
			)
		} else {
			ui.Box().Style(
				style.Width(48),
				style.Height(64),
				style.Radius(design.RadiusMark),
				kit.DeskStyle(c, func(p design.Palette) style.Attr {
					return style.Of(
						style.Background(p.Field),
						style.BorderWidth(1),
						style.BorderColor(p.Rule),
					)
				}),
			)
		}
		kit.TextAction("选择图片…").OnClick(p.Actions.PickCover)
		if p.HasCover {
			kit.TextAction("移除封面").OnClick(p.Actions.RemoveCover)
		}
	})
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
		ui.Spacer().Style(style.Grow(1))
		kit.QuietButton("取消").Style(style.Height(design.ControlHeightLarge)).OnClick(p.Actions.Close)
		kit.PrimaryButton("保存").OnClick(p.Actions.Save)
	})
}
