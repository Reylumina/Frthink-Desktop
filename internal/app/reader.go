package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

// readerPage is a calm, distraction-free editorial reading surface.
// The reading canvas uses the selected paper tone edge-to-edge, with a
// quiet 48 DIP top bar, optional chapter drawer, Liquid Glass search &
// display popovers, and a minimal running footer.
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
	if !s.ReaderDarkPage {
		paper = p.Paper
	}
	narrow := isNarrow(c) || a.pageWidth(c) < 760
	showInlineChapters := isNarrow(c) && s.ReaderShowChapters
	top := s.readerTopOffset()

	ui.Column(c).Fill().Background(paper).Children(func() {
		a.readerToolbar(c, s, top, id)
		if showInlineChapters {
			ui.Column(c).FillWidth().Padding(Space2, Space4, 0, Space4).Children(func() {
				a.readerChapters(c, s, top, true)
			})
		}
		ui.Row(c).Grow(1).FillWidth().Padding(Space3, Space4, 0, Space4).Gap(Space5).
			AlignItems(ui.Stretch).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).FillHeight().Children(func() {
				a.readerText(c, s, narrow)
			})
		})
		a.readerFooter(c, s, top, narrow)
	})
}

func (a *App) readerToolbar(c *ui.Context, s *Session, top int, id string) {
	p := deskPalette(c.Theme())
	ui.Column(c).FillWidth().Background(p.Sheet).Children(func() {
		ui.Row(c).FillWidth().Height(ControlHeightRow).Padding(0, Space5).Gap(Space3).
			AlignItems(ui.Center).Children(func() {
			a.readerSourceToggle(c, s)
			ui.Spacer(c).Grow(1)
			if isNarrow(c) {
				tocBtn := headerIconButton(c, iconBookPages, "目录")
				if s.ReaderShowChapters {
					tocBtn.Background(p.Selected)
				}
				if tocBtn.Clicked() {
					s.ReaderShowChapters = !s.ReaderShowChapters
				}
			}
			if !s.ReaderTranslationMode {
				searchBtn := headerIconButton(c, iconSearch, "搜索正文")
				if s.ReaderShowSearch || s.ReaderQuery != "" {
					searchBtn.Background(p.Selected)
				}
				if searchBtn.Clicked() {
					s.ReaderShowSearch = !s.ReaderShowSearch
				}
				ui.PopoverBase(c, searchBtn, &s.ReaderShowSearch, func(panel ui.Element) {
					a.readerSearchPopover(c, s, panel)
				})
			}
			displayBtn := headerIconButton(c, iconSliders, "阅读显示")
			if s.ReaderShowDisplay {
				displayBtn.Background(p.Selected)
			}
			if displayBtn.Clicked() {
				s.ReaderShowDisplay = !s.ReaderShowDisplay
			}
			ui.PopoverBase(c, displayBtn, &s.ReaderShowDisplay, func(panel ui.Element) {
				a.readerDisplayPopover(c, s, panel)
			})
			moreBtn := headerIconButton(c, iconMore, "更多阅读操作")
			moreBtn.Menu(func(m *ui.Menu) {
				if m.Item("在此处加书签").Chosen() {
					s.SetReaderBookmark(a)
				}
				if s.Payload.ReaderBookmarkOffset > 0 {
					if m.Item("跳到书签").Chosen() {
						s.JumpReaderBookmark()
					}
					if m.Item("清除书签").Danger().Chosen() {
						s.ClearReaderBookmark(a)
					}
				}
				m.Separator()
				if m.Item("导出正文").Chosen() {
					a.exportProjectBody(s.Project)
				}
			})
			if quietButton(c, "翻译").Clicked() {
				s.Payload.ReaderOffset = top
				s.SaveNow(a)
				a.router.Push("/translate/" + id)
			}
			if quietButton(c, "返回创作").Clicked() {
				s.Payload.ReaderOffset = top
				s.SaveNow(a)
				a.router.Push("/write/" + id)
			}
		})
		divider(c)
	})
}

func (a *App) readerSearchPopover(c *ui.Context, s *Session, panel ui.Element) {
	p := deskPalette(c.Theme())
	stylePopover(c, panel, 300, Space4).Gap(Space3).Children(func() {
		ui.Text(c, "搜索正文").FontSize(TypeSmallSize).FontWeight(600).TextColor(p.Ink)
		field := ui.SearchField(c, &s.ReaderQuery).Placeholder("输入关键词…").FillWidth()
		if field.Changed() {
			s.SetReaderQuery(s.ReaderQuery)
		}
		if s.ReaderQuery != "" {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
				status := "无匹配"
				if len(s.ReaderMatches) > 0 {
					status = fmt.Sprintf("第 %d / %d 处", s.ReaderMatch+1, len(s.ReaderMatches))
				}
				ui.Text(c, status).TextColor(p.InkMuted).FontSize(TypeCaptionSize).FontFeatures("tnum").Grow(1)
				if len(s.ReaderMatches) > 0 {
					if quietButton(c, "上一处").Clicked() {
						s.NextReaderMatch(-1)
					}
					if quietButton(c, "下一处").Clicked() {
						s.NextReaderMatch(1)
					}
				}
			})
		}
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
				Radius(RadiusTight).FocusRing(false).Transition(motionHover).AccessSelected(active)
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
	stylePopover(c, panel, 300, Space4).Gap(Space3).Children(func() {
		ui.Text(c, "阅读显示").FontSize(TypeSmallSize).FontWeight(600).TextColor(p.Ink)
		ui.Column(c).FillWidth().Gap(Space2).Children(func() {
			ui.Text(c, "字体").FontSize(TypeSmallSize).TextColor(p.InkMuted)
			choices := models.AllReaderFontChoices()
			for i := 0; i < len(choices); i += 2 {
				ui.Row(c).FillWidth().Gap(Space2).Children(func() {
					for j := i; j < i+2 && j < len(choices); j++ {
						ch := choices[j]
						active := a.settings.ReaderFont == ch || (a.settings.ReaderFont == "" && ch == models.ReaderFontSystemDefault)
						btn := clickableBase(c).Label(ch.Title()).Grow(1).MinWidth(0).Height(30).
							Padding(0, Space2).Radius(RadiusControl).Center().
							Border(1, p.Rule).Background(p.Paper).FocusRing(false).Transition(motionHover).AccessSelected(active)
						if active {
							btn.Border(1, p.Accent).Background(p.Accent.Alpha(0.10))
						} else if btn.Hovered() {
							btn.Background(p.Hover)
						}
						btn.Children(func() {
							ink := p.Ink
							if active {
								ink = p.Accent
							}
							ui.Text(c, ch.Title()).Font(fontFamilyFor(ch)).FontSize(TypeCaptionSize).
								TextColor(ink).MaxLines(1)
						})
						if btn.Clicked() && !active {
							a.settings.ReaderFont = ch
							a.scheduleSettingsSave()
							a.Invalidate()
						}
					}
				})
			}
		})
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
			ui.Text(c, "护眼深色纸张").FontSize(TypeSmallSize).TextColor(p.Ink).Grow(1).MinWidth(0).MaxLines(1)
			compactSwitch(c, &s.ReaderDarkPage, "护眼深色纸张")
		})
	})
}

func (a *App) readerFooter(c *ui.Context, s *Session, top int, narrow bool) {
	p := deskPalette(c.Theme())
	chapter := s.ReaderChapterAt(top)
	chapterLabel := s.Project.Title
	if chapter != nil && chapter.Title != "" {
		chapterLabel = chapter.Title
	}
	pct := s.ReaderProgressPercent(top)
	bandW := a.readerBandWidth(c, narrow)
	ui.Column(c).FillWidth().Width(bandW).AlignSelf(ui.Center).Padding(Space2, 0, 0, 0).Children(func() {
		if !s.ReaderTranslationMode {
			trackW := bandW - Space5*2
			if trackW < 80 {
				trackW = 80
			}
			fillW := trackW * float32(pct) / 100
			if pct > 0 && fillW < 4 {
				fillW = 4
			}
			ui.Box(c).Width(trackW).Height(2).AlignSelf(ui.Center).Radius(RadiusPill).
				Background(p.Rule.Alpha(0.5)).Clip().Children(func() {
				if fillW > 0 {
					ui.Box(c).Width(fillW).Height(2).Radius(RadiusPill).
						Background(p.Accent.Alpha(0.85)).Transition(motionSurface)
				}
			})
		}
		ui.Row(c).FillWidth().
			Height(ControlHeight).Padding(0, Space5).Gap(Space3).AlignItems(ui.Center).Children(func() {
			ui.Text(c, chapterLabel).FontSize(TypeCaptionSize).TextColor(p.InkTertiary).MaxLines(1).Grow(1)
			if !s.ReaderTranslationMode {
				ui.Text(c, fmt.Sprintf("%d%%", pct)).
					FontSize(TypeCaptionSize).TextColor(p.InkTertiary).FontFeatures("tnum")
			}
			if len(s.Payload.Chapters) > 0 && !s.ReaderTranslationMode {
				if textAction(c, "上一章").Clicked() {
					s.StepReaderChapter(-1, top)
				}
				if textAction(c, "下一章").Clicked() {
					s.StepReaderChapter(1, top)
				}
			}
		})
	})
}

func (a *App) readerChapters(c *ui.Context, s *Session, top int, compact bool) {
	p := deskPalette(c.Theme())
	_, _, shadow := elevation(p, 1)
	currentChapter := s.ReaderChapterAt(top)
	column := ui.Column(c).Gap(Space2).Background(p.Sheet).Padding(Space3).
		Border(1, p.Rule.Alpha(0.7)).Radius(RadiusSheet).Shadow(0, 1, 4, 0, shadow.Alpha(0.55)).
		Transition(motionOverlay)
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
		if len(s.Payload.Chapters) == 0 {
			ui.Column(c).Grow(1).Center().Padding(Space4).Gap(Space1).Children(func() {
				ui.Text(c, "暂无章节").FontSize(TypeSmallSize).FontWeight(600).TextColor(p.InkMuted)
				ui.Text(c, "在正文中使用章节标题后会自动出现在这里。").
					FontSize(TypeCaptionSize).TextColor(p.InkTertiary)
			})
			return
		}
		scrollFade(ui.List(c, &s.ReaderChapterList, len(s.Payload.Chapters), func(i int) {
			chapter := s.Payload.Chapters[i]
			current := currentChapter != nil && currentChapter.ID == chapter.ID
			row := clickableBase(c).Label(chapter.Title).FillWidth().Padding(Space1, Space2).
				Radius(RadiusTight).FocusRing(false).Transition(motionSurface).AccessSelected(current)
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
	modeKey := "read"
	if s.ReaderTranslationMode {
		modeKey = "translate"
	}
	ui.Column(c).Key("reader-mode:" + modeKey).Grow(1).FillHeight().MinHeight(0).
		Transition(motionTabSwap).Children(func() {
		a.readerTextBody(c, s, narrow, p)
	})
}

func (a *App) readerTextBody(c *ui.Context, s *Session, narrow bool, p palette) {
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
				Padding(Space6, 0).Gap(float32(a.settings.ParagraphGap)).Children(func() {
				for _, paragraph := range translated {
					ui.Text(c, paragraph.Text).Font(a.readerFontFamily()).FontSize(float32(a.settings.BodyFontSize)).
						LineHeight(float32(a.settings.ReaderLineHeight)).TextColor(a.readerInk(c)).
						FillWidth()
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
				if i == 0 {
					ui.Column(c).FillWidth().Padding(Space6, 0, Space4, 0).Gap(Space1).Children(func() {
						ui.Text(c, s.Project.Title).FontSize(TypeTitleSize).FontWeight(600).
							LineHeight(TypeTitleLine).TextColor(a.readerInk(c))
						ui.Text(c, fmt.Sprintf("%d 章 · %s 字", len(s.Payload.Chapters), formatCount(s.WordCount))).
							FontSize(TypeCaptionSize).TextColor(p.InkTertiary).FontFeatures("tnum")
					})
				}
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
				ui.Text(c, paragraph.Text).Font(a.readerFontFamily()).FontSize(float32(a.settings.BodyFontSize)).
					LineHeight(float32(a.settings.ReaderLineHeight)).TextColor(color).FillWidth()
			})
		})
	}).Scrollbars(false).Padding(Space4, 0, Space8, 0).Grow(1)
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
