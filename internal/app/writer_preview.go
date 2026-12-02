package app

import (
	"github.com/egoist/mygo/ui"
)

// manuscriptPreviewVisible reports whether the manuscript fits beside the
// conversation. It yields to the inspector: three columns at once is a wall of
// text, so the plot column wins when the author opened it.
func (a *App) manuscriptPreviewVisible(c *ui.Context) bool {
	if isNarrow(c) || a.focusMode || a.writerInspectorVisible(c) {
		return false
	}
	return a.pageWidth(c) >= 1080
}

// manuscriptPreview is the manuscript beside the conversation: the paragraphs
// the author is continuing, read-only, ending where the next reply will begin.
// It is text, not an editor view: two editors on one buffer would fight over the
// cursor, and the author does not type here.
func (a *App) manuscriptPreview(c *ui.Context, s *Session) {
	p := deskPalette(c.Theme())
	ui.Column(c).FillHeight().Background(p.Sheet).
		BorderWidth(0, 0, 0, 1).BorderColor(p.Rule).Children(func() {
		ui.Row(c).FillWidth().Height(ControlHeightTall).Padding(0, Space4).Gap(Space2).
			AlignItems(ui.Center).Children(func() {
			title := "正文"
			if chapter, ok := chapterAtCursor(s); ok {
				title = chapter.Title
			}
			ui.Text(c, title).FontSize(TypeSmallSize).FontWeight(600).TextColor(p.Ink).
				MaxLines(1).Grow(1)
			if textAction(c, "打开").Clicked() {
				a.router.Push("/manuscript/" + s.Project.ID)
			}
		})
		divider(c)
		paragraphs := manuscriptPreviewParagraphs(s.Editor.String())
		if len(paragraphs) == 0 {
			ui.Column(c).Grow(1).Center().Padding(Space4).Children(func() {
				ui.Text(c, "正文还是空的").FontSize(TypeSmallSize).TextColor(p.InkMuted)
			})
			return
		}
		ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).Grow(1).Children(func() {
			ui.Column(c).FillWidth().Padding(Space4, Space5).Gap(Space2).Children(func() {
				for _, paragraph := range paragraphs {
					ui.Text(c, paragraph).FontSize(float32(a.settings.BodyFontSize)).
						LineHeight(float32(a.settings.ReaderLineHeight)).TextColor(p.Ink).
						JustifyText().FillWidth()
				}
			})
		})
	})
}

// manuscriptPreviewParagraphs keeps the tail of the manuscript. The whole book
// in a 460 DIP column is a scroll nobody reads; the last screenful is what the
// next reply continues from.
func manuscriptPreviewParagraphs(text string) []string {
	paragraphs := splitProseParagraphs(text)
	const keep = 24
	if len(paragraphs) > keep {
		paragraphs = paragraphs[len(paragraphs)-keep:]
	}
	return paragraphs
}
