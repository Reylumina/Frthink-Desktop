package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

// readerPage is the read-only view of the manuscript or its translation.
// It pairs a compact toolbar, optional chapter drawer, paper sheet, and
// a status footer matching the iOS ReaderPane structure.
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
	paper := a.readerPaper(c, s)
	dy, blur, shadow := elevation(p, 1)
	narrow := isNarrow(c) || a.pageWidth(c) < 760
	top := s.readerTopOffset()

	ui.Column(c).Fill().Background(p.Paper).Children(func() {
		a.readerToolbar(c, s, narrow, top, id)
		if narrow && s.ReaderShowChapters {
			ui.Column(c).FillWidth().Padding(Space2, Space4, 0, Space4).Children(func() {
				a.readerChapters(c, s, top, true)
			})
		}
		ui.Row(c).Grow(1).FillWidth().Padding(Space4, Space4, Space4, Space4).Gap(Space4).
			Justify(ui.Center).AlignItems(ui.Stretch).Children(func() {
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
		a.readerFooter(c, s, top, narrow)
	})
}

func (a *App) readerToolbar(c *ui.Context, s *Session, narrow bool, top int, id string) {
	p := deskPalette(c.Theme())
	ui.Column(c).FillWidth().Background(p.Sheet).Padding(Space3, Space4, 0, Space4).Gap(Space2).Children(func() {
		ui.Row(c).FillWidth().Width(a.readerBandWidth(c, narrow)).AlignSelf(ui.Center).
			Gap(Space2).AlignItems(ui.Center).Wrap().Children(func() {
			a.readerModeTabs(c, s, 0)
			a.readerSourceToggle(c, s)
			ui.Spacer(c).Grow(1)
			tocBtn := quietButton(c, "目录")
			if s.ReaderShowChapters {
				tocBtn.Background(p.Selected).BorderColor(p.Edge)
			}
			if tocBtn.Clicked() {
				s.ReaderShowChapters = !s.ReaderShowChapters
			}
			if !s.ReaderTranslationMode {
				field := ui.SearchField(c, &s.ReaderQuery).Placeholder("搜索正文")
				if narrow {
					field.Grow(1)
				} else {
					field.Width(200)
				}
				if field.Changed() {
					s.SetReaderQuery(s.ReaderQuery)
				}
				if len(s.ReaderMatches) > 0 {
					ui.Text(c, fmt.Sprintf("%d/%d", s.ReaderMatch+1, len(s.ReaderMatches))).
						TextColor(p.InkTertiary).FontSize(TypeCaptionSize).FontFeatures("tnum")
					if textAction(c, "上一处").Clicked() {
						s.NextReaderMatch(-1)
					}
					if textAction(c, "下一处").Clicked() {
						s.NextReaderMatch(1)
					}
				}
			}
			displayBtn := quietButton(c, "显示")
			if s.ReaderShowDisplay {
				displayBtn.Background(p.Selected).BorderColor(p.Edge)
			}
			if displayBtn.Clicked() {
				s.ReaderShowDisplay = !s.ReaderShowDisplay
			}
			ui.PopoverBase(c, displayBtn, &s.ReaderShowDisplay, func(panel ui.Element) {
				a.readerDisplayPopover(c, s, panel)
			})
			if textAction(c, "在此处加书签").Clicked() {
				s.SetReaderBookmark(a)
			}
			if s.Payload.ReaderBookmarkOffset > 0 {
				if textAction(c, "跳到书签").Clicked() {
					s.JumpReaderBookmark()
				}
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

func (a *App) readerSourceToggle(c *ui.Context, s *Session) {
	p := deskPalette(c.Theme())
	ui.Row(c).Padding(2).Radius(RadiusControl).Background(p.Field).Border(1, p.Rule).Gap(2).Children(func() {
		for _, item := range []struct {
			label string
			trans bool
		}{
			{label: "原文", trans: false},
			{label: "译文", trans: true},
		} {
			active := s.ReaderTranslationMode == item.trans
			btn := clickableBase(c).Label(item.label).Height(ControlHeightSmall).Padding(0, Space3).
				Radius(RadiusTight).Transition(motionHover).AccessSelected(active)
			if active {
				btn.Background(p.Sheet).Border(1, p.Rule)
			} else if btn.Hovered() {
				btn.Background(p.Hover)
			}
			btn.Children(func() {
				color, weight := p.InkMuted, 400
				if active {
					color, weight = p.Ink, 600
				}
				ui.Text(c, item.label).FontSize(TypeCaptionSize).FontWeight(weight).TextColor(color)
			})
			if btn.Clicked() && !active {
				s.ReaderTranslationMode = item.trans
				a.Invalidate()
			}
		}
	})
}

func (a *App) readerDisplayPopover(c *ui.Context, s *Session, panel ui.Element) {
	p := deskPalette(c.Theme())
	stylePopover(c, panel, 280, Space4).Gap(Space3).Children(func() {
		ui.Text(c, "阅读显示").FontSize(TypeSmallSize).FontWeight(600).TextColor(p.Ink)
		settingSlider(c, "字号", fmt.Sprintf("%.0f pt", a.settings.BodyFontSize), func() {
			size := a.settings.BodyFontSize
			notchSlider(c, &size, models.MinBodyFontSize, models.MaxBodyFontSize, 1)
			if size != a.settings.BodyFontSize {
				a.settings.BodyFontSize = size
				a.scheduleSettingsSave()
			}
		}).FillWidth()
		settingSlider(c, "行间距", fmt.Sprintf("%.1f", a.settings.ReaderLineHeight), func() {
			lh := a.settings.ReaderLineHeight
			notchSlider(c, &lh, models.MinReaderLineHeight, models.MaxReaderLineHeight, 0.1)
			if lh != a.settings.ReaderLineHeight {
				a.settings.ReaderLineHeight = lh
				a.scheduleSettingsSave()
			}
		}).FillWidth()
		divider(c)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
			ui.Text(c, "护眼深色纸张").FontSize(TypeSmallSize).TextColor(p.Ink).Grow(1)
			settingSwitch(c, &s.ReaderDarkPage, "")
		})
	})
}

func (a *App) readerFooter(c *ui.Context, s *Session, top int, narrow bool) {
	p := deskPalette(c.Theme())
	chapter := s.ReaderChapterAt(top)
	chapterLabel := "正文开头"
	if chapter != nil && chapter.Title != "" {
		chapterLabel = chapter.Title
	}
	pct := s.ReaderProgressPercent(top)
	ui.Column(c).FillWidth().Background(p.Sheet).Children(func() {
		divider(c)
		ui.Row(c).FillWidth().Width(a.readerBandWidth(c, narrow)).AlignSelf(ui.Center).
			Height(ControlHeightComfort).Gap(Space3).AlignItems(ui.Center).Children(func() {
			ui.Text(c, chapterLabel).FontSize(TypeCaptionSize).TextColor(p.InkMuted).MaxLines(1).Grow(1)
			if !s.ReaderTranslationMode {
				ui.Text(c, fmt.Sprintf("%d%% · %d 章", pct, len(s.Payload.Chapters))).
					FontSize(TypeCaptionSize).TextColor(p.InkTertiary).FontFeatures("tnum")
			}
			if s.Payload.ReaderBookmarkOffset > 0 {
				if textAction(c, "清除书签").Clicked() {
					s.ClearReaderBookmark(a)
				}
			}
			if len(s.Payload.Chapters) > 0 && !s.ReaderTranslationMode {
				if quietButton(c, "上一章").Clicked() {
					s.StepReaderChapter(-1, top)
				}
				if quietButton(c, "下一章").Clicked() {
					s.StepReaderChapter(1, top)
				}
			}
			if textAction(c, "导出正文").Clicked() {
				a.exportProjectBody(s.Project)
			}
		})
	})
}

func (a *App) readerModeTabs(c *ui.Context, s *Session, current int) {
	t := c.Theme()
	ui.Row(c).Gap(Space4).AlignItems(ui.Center).Children(func() {
		for index, label := range []string{"阅读", "翻译"} {
			active := index == current
			tab := clickableBase(c).Label(label).Role(ui.RoleTab).AccessSelected(active).
				Height(ControlHeight).Padding(0, Space1).Radius(0).Background(ui.Transparent).Transition(motionPress)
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
		column.Width(240).FillHeight()
	}
	column.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "目录").TextColor(p.Ink).FontSize(TypeSmallSize).FontWeight(600).Grow(1)
			ui.Text(c, fmt.Sprintf("%d 章", len(s.Payload.Chapters))).
				TextColor(p.InkTertiary).FontSize(TypeCaptionSize).FontFeatures("tnum")
		})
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
	if s.ReaderTranslationMode {
		translated := s.TranslatedParagraphs()
		if len(translated) == 0 {
			ui.Column(c).Grow(1).Center().Gap(Space3).Children(func() {
				ui.Text(c, "暂无译文").FontSize(TypeBodySize).FontWeight(600).TextColor(a.readerInk(c))
				ui.Text(c, "先在翻译工作台分段并翻译，即可在此沉浸阅读译文。").
					FontSize(TypeSmallSize).TextColor(p.InkMuted)
				if primaryButton(c, "前往翻译工作台").Clicked() {
					a.router.Push("/translate/" + s.Project.ID)
				}
			})
			return
		}
		scrollFade(ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).Grow(1)).Children(func() {
			ui.Column(c).Width(a.readerTextWidth(c, narrow)).AlignSelf(ui.Center).
				Padding(Space4, 0).Gap(float32(a.settings.ParagraphGap)).Children(func() {
				for _, paragraph := range translated {
					ui.Text(c, paragraph.Text).FontSize(float32(a.settings.BodyFontSize)).
						LineHeight(float32(a.settings.ReaderLineHeight)).TextColor(a.readerInk(c)).
						FillWidth().JustifyText()
				}
			})
		})
		return
	}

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
				ui.Text(c, paragraph.Text).FontSize(float32(a.settings.BodyFontSize)).
					LineHeight(float32(a.settings.ReaderLineHeight)).TextColor(color).FillWidth().JustifyText()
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

func (a *App) readerBandWidth(c *ui.Context, narrow bool) float32 {
	return a.readerTextWidth(c, narrow) + Space6*2
}
