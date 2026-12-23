// Package bookinfoview renders the book-info editor dialog from plain Props.
package bookinfoview

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
	"frthink/internal/kit"
)

// Props describes everything the book-info dialog needs from its owner.
type Props struct {
	TitleDraft    *string
	SynopsisDraft *string
	Cover         ui.ImageSource
	HasCover      bool
	OnClose       func()
	OnPickCover   func()
	OnRemoveCover func()
	OnSave        func()
}

// Render draws the book-info editor dialog.
func Render(p Props) {
	c := ui.Current()
	title := p.TitleDraft
	if title == nil {
		title = new(string)
	}
	synopsis := p.SynopsisDraft
	if synopsis == nil {
		synopsis = new(string)
	}
	closeDialog := func() {
		if p.OnClose != nil {
			p.OnClose()
		}
	}
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
		ui.Text("书项目信息").Style(style.FontSize(design.TypeHeadingSize), style.FontWeight(600), style.Grow(1))
		kit.TextAction("关闭").OnClick(closeDialog)
	})
	ui.Text("书名与简介会显示在书架和工作台。").Style(
		style.FontSize(design.TypeCaptionSize),
		style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
	)
	kit.TextInput(title).Label("书名").Placeholder("未命名书项目")
	ui.Text("简介").Style(
		style.FontSize(design.TypeCaptionSize),
		style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
	)
	kit.TextArea(synopsis).Style(style.Height(92)).Placeholder("一句话介绍这本书")
	ui.Text("封面").Style(
		style.FontSize(design.TypeCaptionSize),
		style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
	)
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
		kit.TextAction("选择图片…").OnClick(func() {
			if p.OnPickCover != nil {
				p.OnPickCover()
			}
		})
		if p.HasCover {
			kit.TextAction("移除封面").OnClick(func() {
				if p.OnRemoveCover != nil {
					p.OnRemoveCover()
				}
			})
		}
	})
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
		ui.Spacer().Style(style.Grow(1))
		kit.QuietButton("取消").Style(style.Height(design.ControlHeightLarge)).OnClick(closeDialog)
		kit.PrimaryButton("保存").OnClick(func() {
			if p.OnSave != nil {
				p.OnSave()
			}
		})
	})
}
