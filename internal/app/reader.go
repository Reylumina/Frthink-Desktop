package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// readerPage is the read-only view of the manuscript. It uses the same
// paragraph list for chapter jumps, search and bookmarks.
func (a *App) readerPage(c *ui.Context, id string) {
	s := a.session
	if s == nil || s.Project.ID != id {
		ui.Column(c).Fill().Center().Children(func() {
			ui.Text(c, "正在打开正文…").TextColor(c.Theme().TextMuted)
		})
		return
	}
	s.SyncReader(a)
	p := deskPalette(c.Theme())
	// The reading page is a raised white sheet over the desk paper, matching
	// the manuscript desk while giving the prose clear visual framing.
	paper := p.Sheet
	dy, blur, shadow := elevation(p, 1)
	narrow := isNarrow(c) || a.pageWidth(c) < 700
	top := s.readerTopOffset()

	ui.Column(c).Fill().Background(p.Paper).Children(func() {
		a.readerToolbar(c, s, narrow, top, id)
		if narrow && s.ReaderShowChapters {
			ui.Column(c).FillWidth().Padding(Space2, Space4, 0, Space4).Children(func() {
				a.readerChapters(c, s, top, true)
			})
		}
		ui.Row(c).Grow(1).FillWidth().Padding(Space4, Space4, Space5, Space4).Gap(Space4).Justify(ui.Center).
			AlignItems(ui.Stretch).Children(func() {
			if !narrow && s.ReaderShowChapters {
				a.readerChapters(c, s, top, false)
			}
			card := ui.Column(c).Width(a.readerSurfaceWidth(c)).FillHeight().Background(paper).
				Border(1, p.Rule).Radius(RadiusSheet).Shadow(0, dy, blur, 0, shadow).
				Padding(Space5, Space4).Clip()
			card.Children(func() {
				a.readerText(c, s, narrow)
			})
		})
	})
}

// readerToolbar holds the mode tabs, the search field with its match count,
// the bookmark actions and the exit. One layout serves both widths and wraps
// when the window cannot hold it in one line; two hand-built variants drifted
// apart and repeated every action.
func (a *App) readerToolbar(c *ui.Context, s *Session, narrow bool, top int, id string) {
	p := deskPalette(c.Theme())
	// The toolbar is drawn inside the reading measure, so the tabs start where the
	// prose starts and the search field and actions end where it ends. A bar across
	// the whole window put them a screen away from the text they act on.
	ui.Column(c).FillWidth().Background(p.Sheet).Padding(Space3, Space4, 0, Space4).Gap(Space2).Children(func() {
		ui.Row(c).FillWidth().Width(a.readerBandWidth(c, narrow)).AlignSelf(ui.Center).
			Gap(Space2).AlignItems(ui.Center).Wrap().Children(func() {
			a.readerModeTabs(c, s, 0)
			ui.Spacer(c).Grow(1)
			tocBtn := quietButton(c, "目录")
			if s.ReaderShowChapters {
				tocBtn.Background(p.Selected).BorderColor(p.Edge)
			}
			if tocBtn.Clicked() {
				s.ReaderShowChapters = !s.ReaderShowChapters
			}
			field := ui.SearchField(c, &s.ReaderQuery).Placeholder("搜索正文")
			if narrow {
				field.Grow(1)
			} else {
				field.Width(240)
			}
			if field.Changed() {
				s.SetReaderQuery(s.ReaderQuery)
			}
			if len(s.ReaderMatches) > 0 {
				ui.Text(c, fmt.Sprintf("%d/%d", s.ReaderMatch+1, len(s.ReaderMatches))).
					TextColor(p.InkTertiary).FontSize(TypeCaptionSize)
				if textAction(c, "上一处").Clicked() {
					s.NextReaderMatch(-1)
				}
				if textAction(c, "下一处").Clicked() {
					s.NextReaderMatch(1)
				}
			}
			if textAction(c, "在此处加书签").Clicked() {
				s.SetReaderBookmark(a)
			}
			if s.Payload.ReaderBookmarkOffset > 0 && textAction(c, "跳到书签").Clicked() {
				s.JumpReaderBookmark()
			}
			if textAction(c, "返回创作").Clicked() {
				s.Payload.ReaderOffset = top
				s.SaveNow(a)
				a.router.Push("/write/" + id)
			}
		})
		divider(c)
	})
}

func (a *App) readerModeTabs(c *ui.Context, s *Session, current int) {
	t := c.Theme()
	ui.Row(c).Gap(Space4).AlignItems(ui.Center).Children(func() {
		for index, label := range []string{"阅读", "翻译"} {
			active := index == current
			tab := clickableBase(c).Label(label).Role(ui.RoleTab).AccessSelected(active).
				Height(32).Padding(0, 1).Radius(0).Background(ui.Transparent).Transition(motionPress)
			if active {
				tab.BorderWidth(0, 0, 2, 0).BorderColor(t.Accent)
			}
			tab.Children(func() {
				color := t.TextMuted
				weight := 400
				if active {
					color = t.Text
					weight = 600
				}
				ui.Text(c, label).FontSize(TypeCaptionSize).FontWeight(weight).TextColor(color)
			})
			if tab.Clicked() && !active {
				path := "/read/"
				if index == 1 {
					path = "/translate/"
				}
				a.router.Push(path + s.Project.ID)
			}
		}
	})
}

func (a *App) readerChapters(c *ui.Context, s *Session, top int, compact bool) {
	p := deskPalette(c.Theme())
	dy, blur, shadow := elevation(p, 1)
	currentChapter := s.ReaderChapterAt(top)
	column := ui.Column(c).Gap(Space2).Background(p.Sheet).Padding(Space3).
		Border(1, p.Rule).Radius(RadiusSheet).Shadow(0, dy, blur, 0, shadow)
	if compact {
		column.FillWidth().Height(170)
	} else {
		column.Width(220).FillHeight()
	}
	column.Children(func() {
		ui.Text(c, "目录").TextColor(p.InkTertiary).FontSize(TypeCaptionSize).LineHeight(TypeCaptionLine)
		s.ReaderChapterList.Key = func(i int) any { return s.Payload.Chapters[i].ID }
		s.ReaderChapterList.Label = func(i int) string { return s.Payload.Chapters[i].Title }
		scrollFade(ui.List(c, &s.ReaderChapterList, len(s.Payload.Chapters), func(i int) {
			chapter := s.Payload.Chapters[i]
			current := currentChapter != nil && currentChapter.ID == chapter.ID
			row := clickableBase(c).Label(chapter.Title).FillWidth().Padding(Space1, Space2).
				Radius(RadiusTight).Transition(motionSurface).AccessSelected(current)
			if current {
				row.Background(p.Selected)
			} else if row.Hovered() {
				row.Background(p.Hover)
			}
			row.Children(func() {
				color := p.InkMuted
				weight := 400
				if current {
					color, weight = p.Ink, 600
				}
				ui.Text(c, chapter.Title).FontSize(TypeSmallSize).LineHeight(TypeSmallLine).
					FontWeight(weight).TextColor(color).MaxLines(1)
			})
			if row.Clicked() {
				s.JumpReaderChapter(chapter)
			}
		}).Scrollbars(false).Grow(1))
	})
}

func (a *App) readerText(c *ui.Context, s *Session, narrow bool) {
	p := deskPalette(c.Theme())
	if len(s.ReaderParagraphs) == 0 {
		ui.Column(c).Grow(1).Center().Gap(Space2).Children(func() {
			ui.Text(c, "暂无正文").FontSize(TypeBodySize).FontWeight(600).TextColor(a.readerInk(c))
		})
		return
	}
	s.ReaderList.Key = func(i int) any { return s.ReaderParagraphs[i].UTF16 }
	s.ReaderList.Label = func(i int) string { return preview(s.ReaderParagraphs[i].Text, 40) }
	list := ui.List(c, &s.ReaderList, len(s.ReaderParagraphs), func(i int) {
		paragraph := s.ReaderParagraphs[i]
		currentMatch := len(s.ReaderMatches) > 0 && s.ReaderMatch < len(s.ReaderMatches) && s.ReaderMatches[s.ReaderMatch] == i
		ui.Row(c).Justify(ui.Center).Padding(0, 0, float32(a.settings.ParagraphGap), 0).Children(func() {
			ui.Column(c).Width(a.readerTextWidth(c, narrow)).Children(func() {
				chapter := s.ReaderChapterAt(paragraph.UTF16)
				if chapter != nil && chapter.Location == paragraph.UTF16 {
					ui.Text(c, chapter.Title).FontSize(readerTitleSize(c)).FontWeight(600).
						LineHeight(TypeSubtitleLine).Padding(Space8, 0, Space4, 0).TextColor(a.readerInk(c))
					return
				}
				color := a.readerInk(c)
				if currentMatch {
					color = p.Accent
				}
				ui.Text(c, paragraph.Text).FontSize(float32(a.settings.BodyFontSize)).LineHeight(float32(a.settings.ReaderLineHeight)).TextColor(color).FillWidth().JustifyText()
			})
		})
	}).Scrollbars(false).Grow(1)
	scrollFade(list)
}

func (a *App) readerSurfaceWidth(c *ui.Context) float32 {
	width := a.pageWidth(c) - 64
	if width > 780 {
		width = 780
	}
	if width < 280 {
		width = 280
	}
	return width
}

func (a *App) readerTextWidth(c *ui.Context, narrow bool) float32 {
	width := a.pageWidth(c) - 56
	if !narrow {
		width = a.pageWidth(c) - 120
	}
	if limit := bodyMeasure(float64(a.settings.BodyFontSize)); width > limit {
		width = limit
	}
	if width < 260 {
		width = 260
	}
	return width
}

// readerBandWidth is the reading measure plus the paper's own inset, which is what
// the toolbar spans so it lines up with the text above and below it.
func (a *App) readerBandWidth(c *ui.Context, narrow bool) float32 {
	return a.readerTextWidth(c, narrow) + Space6*2
}
