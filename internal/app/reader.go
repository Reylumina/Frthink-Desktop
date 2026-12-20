package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
)

// readerPage is a calm, distraction-free editorial reading surface: a 44 DIP
// workbench top bar, optional chapter drawer, search and display popovers, and
// a minimal running footer over the selected paper tone.
func (a *App) readerPage(c *ui.Context, id string) {
	s := a.session
	if s == nil || s.Project.ID != id {
		ui.Column(c).Fill().Center().Children(func() {
			ui.Text(c, "正在打开正文…").TextColor(deskPalette(c.Theme()).InkMuted)
		})
		return
	}
	s.SyncReader(a)
	if s.ReaderDarkPage {
		sheet := ui.Themed(c, a.readerDarkTheme(c.Theme())).Fill().Background(design.ReaderDarkPaper)
		if !a.railHidden && !isNarrow(c) {
			sheet.Radius(RadiusSheet).Clip()
		}
		sheet.Children(func() { a.readerDesk(c, s, id) })
		return
	}
	a.readerDesk(c, s, id)
}

func (a *App) readerDesk(c *ui.Context, s *Session, id string) {
	narrow := isNarrow(c) || a.pageWidth(c) < 760
	showInlineChapters := isNarrow(c) && s.ReaderShowChapters
	top := s.readerTopOffset()

	root := ui.Column(c).Fill()
	root.Children(func() {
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

// readerDarkTheme swaps the frame to the active family's dark palette while the
// reader's night paper is open, so the toolbar, footer, search and display
// popovers all use readable dark-mode tokens rather than the light family.
func readerDarkTheme(t *ui.Theme) *ui.Theme {
	dark := *t
	dark.Dark = true
	design.ApplyTheme(&dark, design.For(&dark))
	dark.Background = design.ReaderDarkPaper
	dark.Text = design.ReaderDarkInk
	return &dark
}

func (a *App) readerDarkTheme(t *ui.Theme) *ui.Theme {
	key := readerDarkThemeKey{dark: t.Dark, themeName: a.settings.ThemeName, uiFont: a.settings.UIFont}
	if a.cachedReaderDarkTheme != nil && a.cachedReaderDarkKey == key {
		return a.cachedReaderDarkTheme
	}
	a.cachedReaderDarkKey = key
	a.cachedReaderDarkTheme = readerDarkTheme(t)
	return a.cachedReaderDarkTheme
}

func (a *App) readerToolbar(c *ui.Context, s *Session, top int, id string) {
	p := deskPalette(c.Theme())
	narrow := isNarrow(c)
	workbenchTopBar(c, func() {
		title := s.Project.Title
		if title == "" {
			title = "阅读"
		}
		meta := ""
		if !narrow {
			meta = a.readerMetaLine(s, top)
		}
		a.workbenchHeading(c, title, meta)
		workbenchActions(c, func() {
			a.readerSourceToggle(c, s)
			if narrow {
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
			if s.ReaderShowMore {
				moreBtn.Background(p.Selected)
			}
			if moreBtn.Clicked() {
				s.ReaderShowMore = !s.ReaderShowMore
			}
			ui.PopoverBase(c, moreBtn, &s.ReaderShowMore, func(panel ui.Element) {
				a.readerMorePanel(c, s, panel)
			})
			if quietButton(c, "翻译").Clicked() {
				s.Payload.ReaderOffset = top
				s.SaveNow(a)
				a.pushPage("/translate/" + id)
			}
			if quietButton(c, "返回创作").Clicked() {
				s.Payload.ReaderOffset = top
				s.SaveNow(a)
				a.goBack("/write/" + id)
			}
		})
	})
}

func (a *App) readerMetaLine(s *Session, top int) string {
	meta := make([]string, 0, 2)
	if chapter := s.ReaderChapterAt(top); chapter != nil {
		meta = append(meta, chapter.Title)
	}
	meta = append(meta, fmt.Sprintf("%s 字", formatCount(s.WordCount)))
	return strings.Join(meta, " · ")
}

func (a *App) readerMorePanel(c *ui.Context, s *Session, panel ui.Element) {
	panel = stylePopover(c, panel, 124, Space2)
	panel.Children(func() {
		ui.Column(c).FillWidth().Gap(1).Children(func() {
			item := func(label string) bool {
				return textAction(c, label).FillWidth().Height(28).FontSize(TypeSmallSize).Clicked()
			}
			if item("在此处加书签") {
				s.ReaderShowMore = false
				s.SetReaderBookmark(a)
			}
			if s.Payload.ReaderBookmarkOffset > 0 {
				if item("跳到书签") {
					s.ReaderShowMore = false
					s.JumpReaderBookmark()
				}
				if dangerAction(c, "清除书签").FillWidth().Height(28).FontSize(TypeSmallSize).Justify(ui.Start).Clicked() {
					s.ReaderShowMore = false
					s.ClearReaderBookmark(a)
				}
			}
			divider(c)
			if item("导出正文") {
				s.ReaderShowMore = false
				a.exportProjectBody(s.Project)
			}
		})
	})
}

func (a *App) readerSearchPopover(c *ui.Context, s *Session, panel ui.Element) {
	p := deskPalette(c.Theme())
	stylePopover(c, panel, 300, Space4).Gap(Space3).Children(func() {
		ui.Text(c, "搜索正文").FontSize(TypeSmallSize).FontWeight(600).TextColor(p.Ink)
		field := kit.SearchField(c, &s.ReaderQuery, "输入关键词…").FillWidth()
		if field.Changed() {
			s.SearchReader(a)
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
	ui.Row(c).Gap(Space3).AlignItems(ui.Center).Children(func() {
		for _, item := range []struct {
			label string
			trans bool
		}{
			{label: "原文", trans: false},
			{label: "译文", trans: true},
		} {
			active := s.ReaderTranslationMode == item.trans
			btn := underlineTab(c, item.label, active, TypeSmallSize, ControlHeightSmall, Space1)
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
		size := a.settings.EffectiveReaderFontSize()
		lh := a.settings.EffectiveReaderLineHeight()
		gap := a.settings.EffectiveReaderParagraphGap()
		typographySliders(c, "阅读字号", "阅读行距", "阅读段距", &size, &lh, &gap, func() {
			a.settings.ReaderDisplayFontSize = size
			a.settings.ReaderDisplayLineHeight = lh
			a.settings.ReaderDisplayParagraphGap = gap
			a.scheduleSettingsSave()
		})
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
			// Dawn Chapter-inspired page ruler: 1 pt ticks in read/unread tones
			// with a crisp accent caret at the current reading position.
			progress := float32(pct) / 100
			ui.Box(c).Width(trackW).Height(10).AlignSelf(ui.Center).Draw(func(painter *ui.Painter, r ui.Rect) {
				const ticks = 48
				step := (r.W - 2) / float32(ticks-1)
				caretX := r.X + (r.W-2)*progress
				for i := range ticks {
					x := r.X + float32(i)*step
					h := float32(4)
					if i%8 == 0 || i == ticks-1 {
						h = 7
					}
					color := p.RuleStrong
					if x <= caretX && pct > 0 {
						color = p.Accent.Alpha(0.7)
					}
					painter.Fill(ui.Rect{X: x, Y: r.Y + (r.H-h)/2, W: 1, H: h}, color, 0.5)
				}
				if pct > 0 {
					painter.Fill(ui.Rect{X: caretX, Y: r.Y, W: 2, H: r.H}, p.Accent, 1)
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
	currentChapter := s.ReaderChapterAt(top)
	column := kit.ApplySurfaceBevel(ui.Column(c).Gap(Space2).Background(p.Sheet).Padding(Space3).
		Radius(RadiusSheet), p).
		Transition(motionOverlay)
	column = kit.ElevateCard(column, p, c.Theme().Dark)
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
				ui.Text(c, "添加章节标题后自动生成目录。").
					FontSize(TypeCaptionSize).TextColor(p.InkTertiary)
			})
			return
		}
		ui.List(c, &s.ReaderChapterList, len(s.Payload.Chapters), func(i int) {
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
		}).Scrollbars(false).Grow(1)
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
			ui.Column(c).Grow(1).Center().Padding(Space6).Children(func() {
				emptyState(c, iconTranslate, "暂无译文", "先在翻译工作台完成翻译。", "前往翻译工作台", func() {
					a.pushPage("/translate/" + s.Project.ID)
				})
			})
			return
		}
		s.ReaderTranslatedList.Key = func(i int) any {
			return translated[i].UTF16
		}
		s.ReaderTranslatedList.Label = func(i int) string {
			return preview(translated[i].Text, 40)
		}
		ui.List(c, &s.ReaderTranslatedList, len(translated), func(i int) {
			paragraph := translated[i]
			ui.Row(c).Justify(ui.Center).Padding(0, 0, float32(a.settings.EffectiveReaderParagraphGap()), 0).Children(func() {
				ui.Column(c).Width(a.readerTextWidth(c, narrow)).Children(func() {
					ui.Text(c, readerIndent(paragraph.Text)).Font(a.readerFontFamily()).FontSize(float32(a.settings.EffectiveReaderFontSize())).
						LineHeight(float32(a.settings.EffectiveReaderLineHeight())).TextColor(a.readerInk(c)).
						FillWidth()
				})
			})
		}).Scrollbars(false).Padding(Space6, 0, Space6, 0).Grow(1)
		return
	}

	if s.readerParagraphCount() == 0 {
		ui.Column(c).Grow(1).Center().Padding(Space6).Children(func() {
			emptyState(c, iconRead, "暂无正文", "写作内容会自动在此排版显示。", "", nil)
		})
		return
	}
	s.ReaderList.Key = func(i int) any { return s.readerParagraphUTF16(i) }
	s.ReaderList.Label = func(i int) string {
		paragraph, _ := s.readerParagraphAt(i)
		return preview(paragraph.Text, 40)
	}
	ui.List(c, &s.ReaderList, s.readerParagraphCount(), func(i int) {
		paragraph, _ := s.readerParagraphAt(i)
		currentMatch := len(s.ReaderMatches) > 0 && s.ReaderMatch < len(s.ReaderMatches) && s.ReaderMatches[s.ReaderMatch] == i
		ui.Row(c).Justify(ui.Center).Padding(0, 0, float32(a.settings.EffectiveReaderParagraphGap()), 0).Children(func() {
			ui.Column(c).Width(a.readerTextWidth(c, narrow)).Children(func() {
				if i == 0 {
					ui.Column(c).FillWidth().Padding(Space6, 0, Space4, 0).Gap(Space2).Children(func() {
						ui.Text(c, s.Project.Title).Font(a.readerFontFamily()).FontSize(TypeTitleSize).FontWeight(600).
							LineHeight(TypeTitleLine).TextColor(a.readerInk(c))
						ui.Text(c, fmt.Sprintf("%d 章 · %s 字", len(s.Payload.Chapters), formatCount(s.WordCount))).
							FontSize(TypeCaptionSize).TextColor(p.InkTertiary).FontFeatures("tnum")
						ui.Box(c).Width(28).Height(2).Radius(RadiusPill).Background(p.Accent.Alpha(0.55))
					})
				}
				chapter := s.ReaderChapterAt(paragraph.UTF16)
				if chapter != nil && chapter.Location == paragraph.UTF16 {
					ui.Text(c, chapter.Title).Font(a.readerFontFamily()).FontSize(ChapterTitleSize).FontWeight(600).
						LineHeight(ChapterTitleLine).Padding(Space8, 0, Space4, 0).TextColor(a.readerInk(c))
					return
				}
				color := a.readerInk(c)
				if currentMatch {
					color = p.Accent
				}
				ui.Text(c, readerIndent(paragraph.Text)).Font(a.readerFontFamily()).FontSize(float32(a.settings.EffectiveReaderFontSize())).
					LineHeight(float32(a.settings.EffectiveReaderLineHeight())).TextColor(color).FillWidth()
			})
		})
	}).Scrollbars(false).Padding(Space4, 0, Space8, 0).Grow(1)
}

func (a *App) readerTextWidth(c *ui.Context, narrow bool) float32 {
	width := a.pageWidth(c) - 56
	if !narrow {
		width = a.pageWidth(c) - 120
	}
	if limit := bodyMeasure(float64(a.settings.EffectiveReaderFontSize())) * 46 / 36; width > limit {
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

func (a *App) readerInk(c *ui.Context) ui.Color {
	if t := c.Theme(); t != nil {
		return t.Text
	}
	return deskPalette(nil).Ink
}

// readerIndent adds classic Chinese two-em first-line indentation ("\u3000\u3000")
// to every body paragraph line, normalizing existing leading spaces/tabs and
// skipping empty lines and Markdown structural lines.
func readerIndent(text string) string {
	if text == "" {
		return text
	}
	unchanged := true
	for start := 0; ; {
		end := strings.IndexByte(text[start:], '\n')
		line := text[start:]
		if end >= 0 {
			line = text[start : start+end]
		}
		trimmed := strings.TrimSpace(line)
		if trimmed != "" && !isMarkdownBlockLine(trimmed) {
			if len(line) != len(trimmed)+6 || !strings.HasPrefix(line, "\u3000\u3000") || line[6:] != trimmed {
				unchanged = false
				break
			}
		} else if line != trimmed {
			unchanged = false
			break
		}
		if end < 0 {
			break
		}
		start += end + 1
	}
	if unchanged {
		return text
	}
	var builder strings.Builder
	builder.Grow(len(text) + 6)
	start := 0
	first := true
	for {
		if !first {
			builder.WriteByte('\n')
		}
		first = false
		end := strings.IndexByte(text[start:], '\n')
		line := text[start:]
		if end >= 0 {
			line = text[start : start+end]
		}
		trimmed := strings.TrimSpace(line)
		if trimmed != "" && !isMarkdownBlockLine(trimmed) {
			builder.WriteString("\u3000\u3000")
		}
		builder.WriteString(trimmed)
		if end < 0 {
			break
		}
		start += end + 1
	}
	return builder.String()
}

func isMarkdownBlockLine(trimmed string) bool {
	if strings.HasPrefix(trimmed, "#") ||
		strings.HasPrefix(trimmed, ">") ||
		strings.HasPrefix(trimmed, "```") ||
		strings.HasPrefix(trimmed, "- ") ||
		strings.HasPrefix(trimmed, "* ") ||
		strings.HasPrefix(trimmed, "+ ") ||
		strings.HasPrefix(trimmed, "---") ||
		strings.HasPrefix(trimmed, "***") ||
		strings.HasPrefix(trimmed, "___") {
		return true
	}
	// Ordered list item, e.g. "1. foo" or "12) bar"
	i := 0
	for i < len(trimmed) && trimmed[i] >= '0' && trimmed[i] <= '9' {
		i++
	}
	if i > 0 && i+1 < len(trimmed) && (trimmed[i] == '.' || trimmed[i] == ')') && trimmed[i+1] == ' ' {
		return true
	}
	return false
}
