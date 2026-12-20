package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// manuscriptPreviewVisible reports whether the manuscript fits beside the
// conversation. It opens automatically on wide windows (>= 1080 DIP) unless
// explicitly closed, and can be toggled manually down to 900 DIP.
func (a *App) manuscriptPreviewVisible(c *ui.Context) bool {
	if isNarrow(c) || a.focusMode || a.previewHidden {
		return false
	}
	w := a.pageWidth(c)
	if a.previewOpenForced {
		return w >= 900
	}
	return w >= 1080
}

// bodyWindowBanner notifies the author when only the tail of a long manuscript
// is loaded in the editor and offers lightweight expansion controls.
func (a *App) bodyWindowBanner(c *ui.Context, s *Session) {
	if s == nil || s.BodyWindow == nil || s.BodyWindow.StartPage <= 0 {
		return
	}
	p := deskPalette(c.Theme())
	ui.Row(c).FillWidth().Height(32).Padding(0, Space6).Gap(Space2).AlignItems(ui.Center).
		Background(p.Field.Alpha(0.42)).
		BorderWidth(0, 0, 1, 0).BorderColor(p.RuleFaint).Children(func() {
		label := fmt.Sprintf("仅显示末尾 · 共 %s 字", formatCount(s.BodyWindow.TotalCharacterCount))
		ui.Text(c, label).FontSize(TypeCaptionSize).TextColor(p.InkTertiary).
			FontFeatures("tnum").MaxLines(1).Grow(1)
		if textAction(c, "加载更早").FontSize(TypeCaptionSize).Height(24).
			Disabled(s.bodyExpandRunning).Clicked() {
			s.LoadEarlierPage(a)
		}
		if textAction(c, "显示全部").FontSize(TypeCaptionSize).Height(24).TextColor(p.Accent).
			Disabled(s.bodyExpandRunning).Clicked() {
			s.LoadAllEarlierPages(a)
		}
	})
}

// manuscriptPreview embeds the real manuscript editor beside the conversation
// so the author has full editing, selection, rewrite, chapter styling, and
// auto-save in split view. Its title and close button live in the unified
// writer header directly above.
func (a *App) manuscriptPreview(c *ui.Context, s *Session) {
	p := deskPalette(c.Theme())
	ui.Column(c).FillHeight().Background(p.Sheet).
		BorderWidth(0, 0, 0, 1).BorderColor(p.RuleSubtle).Children(func() {
		a.bodyWindowBanner(c, s)
		ui.Column(c).Grow(1).MinHeight(0).FillWidth().Padding(Space4, Space6).Children(func() {
			a.manuscriptEditor(c, s).Grow(1).FillWidth()
		})
	})
}
