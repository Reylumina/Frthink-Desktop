package app

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// manuscriptPreviewVisible reports whether the manuscript fits beside the
// conversation. It opens automatically on wide windows (>= 1080 DIP) unless
// explicitly closed, and can be toggled manually down to 900 DIP.
func (a *App) manuscriptPreviewVisible() bool {
	if isNarrow() || a.focusMode || a.previewHidden {
		return false
	}
	w := a.pageWidth()
	if a.previewOpenForced {
		return w >= 900
	}
	return w >= 1080
}

// bodyWindowBanner notifies the author when only the tail of a long manuscript
// is loaded in the editor and offers lightweight expansion controls.
func (a *App) bodyWindowBanner(s *Session) {
	c := ui.Current()
	if s == nil || s.BodyWindow == nil || s.BodyWindow.StartPage <= 0 {
		return
	}
	ui.Row().Style(
		style.Width(style.Fill),
		style.Height(32),
		style.Padding(0, Space6),
		style.Gap(Space2),
		style.Align(style.Center),
		style.BorderWidth(0, 0, 1, 0),
		deskStyle(c, func(p palette) style.Attr {
			return style.Of(
				style.Background(p.Field.Alpha(0.42)),
				style.BorderColor(p.RuleFaint),
			)
		}),
	).Children(func() {
		label := fmt.Sprintf("仅显示末尾 · 共 %s 字", formatCount(s.BodyWindow.TotalCharacterCount))
		ui.Text(label).Style(
			style.FontSize(TypeCaptionSize),
			style.FontFeatures("tnum"),
			style.MaxLines(1),
			style.Grow(1),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
		)
		textAction("加载更早").Style(
			style.FontSize(TypeCaptionSize),
			style.Height(24),
		).Disabled(s.bodyExpandRunning).OnClick(func() {
			s.LoadEarlierPage(a)
		})
		textAction("显示全部").Style(
			style.FontSize(TypeCaptionSize),
			style.Height(24),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.Accent })),
		).Disabled(s.bodyExpandRunning).OnClick(func() {
			s.LoadAllEarlierPages(a)
		})
	})
}

// manuscriptPreview embeds the real manuscript editor beside the conversation
// so the author has full editing, selection, rewrite, chapter styling, and
// auto-save in split view. Its title and close button live in the unified
// writer header directly above.
func (a *App) manuscriptPreview(s *Session) {
	c := ui.Current()
	ui.Column().Style(
		style.Height(style.Fill),
		style.BorderWidth(0, 0, 0, 1),
		deskStyle(c, func(p palette) style.Attr {
			return style.Of(
				style.Background(p.Sheet),
				style.BorderColor(p.RuleSubtle),
			)
		}),
	).Children(func() {
		a.bodyWindowBanner(s)
		ui.Column().Style(
			style.Grow(1),
			style.MinHeight(0),
			style.Width(style.Fill),
			style.Padding(Space4, Space6),
		).Children(func() {
			a.manuscriptEditor(s).Style(style.Grow(1), style.Width(style.Fill))
		})
	})
}
