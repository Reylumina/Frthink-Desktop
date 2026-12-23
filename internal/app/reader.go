package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
)

// readerPage is a calm, distraction-free editorial reading surface: a 44 DIP
// workbench top bar, optional chapter drawer, search and display popovers, and
// a minimal running footer over the selected paper tone.
func (a *App) readerPage(id string) {
	c := ui.Current()
	s := a.session
	if s == nil || s.Project.ID != id {
		ui.Column().Style(centerFillStyle).Children(func() {
			ui.Text("正在打开正文…").Style(
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			)
		})
		return
	}
	s.SyncReader(a)
	if s.ReaderDarkPage {
		sheet := ui.Themed(func() *ui.Theme {
			return a.readerDarkTheme(c.Theme())
		}).Style(fillAreaStyle, style.Background(design.ReaderDarkPaper))
		if !a.railHidden.Peek() && !isNarrow() {
			sheet.Style(style.Radius(RadiusSheet), style.Overflow(style.Clip))
		}
		sheet.Children(func() { a.readerDesk(s, id) })
		return
	}
	a.readerDesk(s, id)
}

func (a *App) readerDesk(s *Session, id string) {
	narrow := isNarrow() || a.pageWidth() < 760
	showInlineChapters := isNarrow() && s.ReaderShowChapters
	top := s.readerTopOffset()

	root := ui.Column().Style(fillAreaStyle)
	root.Children(func() {
		a.readerToolbar(s, top, id)
		if showInlineChapters {
			ui.Column().Style(
				style.Width(style.Fill),
				style.Padding(Space2, Space4, 0, Space4),
			).Children(func() {
				a.readerChapters(s, top, true)
			})
		}
		ui.Row().Style(
			style.Grow(1),
			style.Width(style.Fill),
			style.Padding(Space3, Space4, 0, Space4),
			style.Gap(Space5),
			style.Align(style.Stretch),
		).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Height(style.Fill)).Children(func() {
				a.readerText(s, narrow)
			})
		})
		a.readerFooter(s, top, narrow)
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

func (a *App) readerToolbar(s *Session, top int, id string) {
	c := ui.Current()
	narrow := isNarrow()
	workbenchTopBar(func() {
		title := s.Project.Title
		if title == "" {
			title = "阅读"
		}
		meta := ""
		if !narrow {
			meta = a.readerMetaLine(s, top)
		}
		a.workbenchHeading(title, meta)
		workbenchActions(func() {
			a.readerSourceToggle(s)
			if narrow {
				tocBtn := headerIconButton(iconBookPages, "目录")
				if s.ReaderShowChapters {
					tocBtn.Style(style.Background(deskColor(c, func(p palette) style.Color { return p.Selected })))
				}
				tocBtn.OnClick(func() {
					s.ReaderShowChapters = !s.ReaderShowChapters
					a.Invalidate()
				})
			}
			if !s.ReaderTranslationMode {
				searchOpen := s.readerShowSearchSignal()
				searchBtn := headerIconButton(iconSearch, "搜索正文")
				searchBtn.Style(deskStyle(c, func(p palette) style.Attr {
					if searchOpen.Get() || s.ReaderQuery != "" {
						return style.Background(p.Selected)
					}
					return style.Attr{}
				}))
				searchBtn.OnClick(func() {
					writeSignal(a, searchOpen, !searchOpen.Peek())
				})
				kit.PopoverBase(searchBtn, searchOpen, func(panel ui.Element) {
					a.readerSearchPopover(s, panel)
				})
			}
			displayOpen := s.readerShowDisplaySignal()
			displayBtn := headerIconButton(iconSliders, "阅读显示")
			displayBtn.Style(deskStyle(c, func(p palette) style.Attr {
				if displayOpen.Get() {
					return style.Background(p.Selected)
				}
				return style.Attr{}
			}))
			displayBtn.OnClick(func() {
				writeSignal(a, displayOpen, !displayOpen.Peek())
			})
			kit.PopoverBase(displayBtn, displayOpen, func(panel ui.Element) {
				a.readerDisplayPopover(s, panel)
			})
			moreOpen := s.readerShowMoreSignal()
			moreBtn := headerIconButton(iconMore, "更多阅读操作")
			moreBtn.Style(deskStyle(c, func(p palette) style.Attr {
				if moreOpen.Get() {
					return style.Background(p.Selected)
				}
				return style.Attr{}
			}))
			moreBtn.OnClick(func() {
				writeSignal(a, moreOpen, !moreOpen.Peek())
			})
			kit.PopoverBase(moreBtn, moreOpen, func(panel ui.Element) {
				a.readerMorePanel(s, panel)
			})
			quietButton("翻译").OnClick(func() {
				s.Payload.ReaderOffset = top
				s.SaveNow(a)
				a.pushPage("/translate/" + id)
			})
			quietButton("返回创作").OnClick(func() {
				s.Payload.ReaderOffset = top
				s.SaveNow(a)
				a.goBack("/write/" + id)
			})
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

func (a *App) readerMorePanel(s *Session, panel ui.Element) {
	panel = stylePopover(panel, 124, Space2)
	panel.Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(1)).Children(func() {
			item := func(label string, fn func()) {
				textAction(label).Style(
					style.Width(style.Fill),
					style.Height(28),
					style.FontSize(TypeSmallSize),
				).OnClick(func() {
					writeSignal(a, s.readerShowMoreSignal(), false)
					fn()
				})
			}
			item("在此处加书签", func() { s.SetReaderBookmark(a) })
			if s.Payload.ReaderBookmarkOffset > 0 {
				item("跳到书签", func() { s.JumpReaderBookmark() })
				dangerAction("清除书签").Style(
					style.Width(style.Fill),
					style.Height(28),
					style.FontSize(TypeSmallSize),
					style.Justify(style.Start),
				).OnClick(func() {
					writeSignal(a, s.readerShowMoreSignal(), false)
					s.ClearReaderBookmark(a)
				})
			}
			divider()
			item("导出正文", func() {
				a.exportProjectBody(s.Project)
			})
		})
	})
}

func (a *App) readerSearchPopover(s *Session, panel ui.Element) {
	c := ui.Current()
	querySig := s.readerQuerySignal()
	stylePopover(panel, 300, Space4).Style(style.Gap(Space3)).Children(func() {
		ui.Text("搜索正文").Style(
			style.FontSize(TypeSmallSize),
			style.FontWeight(600),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
		)
		kit.SearchField(querySig, "输入关键词…").Style(style.Width(style.Fill)).OnChange(func() {
			s.ReaderQuery = querySig.Peek()
			s.SearchReader(a)
			s.bumpReaderBody()
		})
		ui.Dynamic(func() {
			if querySig.Get() == "" {
				return
			}
			_ = s.readerBodySignal().Get()
			ui.Row().Style(
				style.Width(style.Fill),
				style.Align(style.Center),
				style.Gap(Space2),
			).Children(func() {
				status := "无匹配"
				if len(s.ReaderMatches) > 0 {
					status = fmt.Sprintf("第 %d / %d 处", s.ReaderMatch+1, len(s.ReaderMatches))
				}
				ui.Text(status).Style(
					style.FontSize(TypeCaptionSize),
					style.FontFeatures("tnum"),
					style.Grow(1),
					style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
				)
				if len(s.ReaderMatches) > 0 {
					quietButton("上一处").OnClick(func() {
						s.NextReaderMatch(-1)
					})
					quietButton("下一处").OnClick(func() {
						s.NextReaderMatch(1)
					})
				}
			})
		})
	})
}

func (a *App) readerSourceToggle(s *Session) {
	ui.Row().Style(style.Gap(Space3), style.Align(style.Center)).Children(func() {
		for _, item := range []struct {
			label string
			trans bool
		}{
			{label: "原文", trans: false},
			{label: "译文", trans: true},
		} {
			active := s.ReaderTranslationMode == item.trans
			btn := underlineTab(item.label, active, TypeSmallSize, ControlHeightSmall, Space1)
			btn.OnClick(func() {
				if active {
					return
				}
				s.ReaderTranslationMode = item.trans
				a.Invalidate()
			})
		}
	})
}

func (a *App) readerDisplayPopover(s *Session, panel ui.Element) {
	c := ui.Current()
	stylePopover(panel, 300, Space4).Style(style.Gap(Space3)).Children(func() {
		ui.Text("阅读显示").Style(
			style.FontSize(TypeSmallSize),
			style.FontWeight(600),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
		)
		ui.Column().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
			ui.Text("字体").Style(
				style.FontSize(TypeSmallSize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			)
			ui.Dynamic(func() {
				s.readerFontSignal().Get()
				choices := models.AllReaderFontChoices()
				for i := 0; i < len(choices); i += 2 {
					ui.Row().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
						for j := i; j < i+2 && j < len(choices); j++ {
							ch := choices[j]
							active := a.settings.ReaderFont == ch || (a.settings.ReaderFont == "" && ch == models.ReaderFontSystemDefault)
							btnStyle := []style.Attr{
								style.Grow(1),
								style.MinWidth(0),
								style.Height(30),
								style.Padding(0, Space2),
								style.Radius(RadiusControl),
								style.Align(style.Center),
								style.Justify(style.Center),
								motionHover,
							}
							btnStyle = append(btnStyle, deskStyle(c, func(p palette) style.Attr {
								attrs := style.Of(
									style.BorderWidth(1),
									style.BorderColor(p.Rule),
									style.Background(p.Paper),
								)
								if active {
									return style.Of(
										attrs,
										style.BorderColor(p.Accent),
										style.Background(p.Accent.Alpha(0.10)),
									)
								}
								return style.Of(attrs, style.Hover(style.Background(p.Hover)))
							}))
							btn := clickableBase().Label(ch.Title()).Style(btnStyle...).FocusRing(false).AccessSelected(active)
							btn.Children(func() {
								ui.Text(ch.Title()).Style(
									style.Font(fontFamilyFor(ch)),
									style.FontSize(TypeCaptionSize),
									style.MaxLines(1),
									deskStyle(c, func(p palette) style.Attr {
										ink := p.Ink
										if active {
											ink = p.Accent
										}
										return style.TextColor(ink)
									}),
								)
							})
							btn.OnClick(func() {
								if active {
									return
								}
								a.settings.ReaderFont = ch
								a.scheduleSettingsSave()
								s.bumpReaderBody()
								s.bumpReaderFont()
							})
						}
					})
				}
			})
		})
		size := a.settings.EffectiveReaderFontSize()
		lh := a.settings.EffectiveReaderLineHeight()
		gap := a.settings.EffectiveReaderParagraphGap()
		typographySliders("阅读字号", "阅读行距", "阅读段距", &size, &lh, &gap, func() {
			a.settings.ReaderDisplayFontSize = size
			a.settings.ReaderDisplayLineHeight = lh
			a.settings.ReaderDisplayParagraphGap = gap
			a.scheduleSettingsSave()
			s.bumpReaderBody()
		})
		divider()
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(Space2)).Children(func() {
			ui.Text("护眼深色纸张").Style(
				style.FontSize(TypeSmallSize),
				style.Grow(1),
				style.MinWidth(0),
				style.MaxLines(1),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
			)
			compactSwitch(&s.ReaderDarkPage, "护眼深色纸张", func() {
				a.Invalidate()
			})
		})
	})
}

func (a *App) readerFooter(s *Session, top int, narrow bool) {
	c := ui.Current()
	chapter := s.ReaderChapterAt(top)
	chapterLabel := s.Project.Title
	if chapter != nil && chapter.Title != "" {
		chapterLabel = chapter.Title
	}
	pct := s.ReaderProgressPercent(top)
	bandW := a.readerBandWidth(narrow)
	ui.Column().Style(
		style.Width(bandW),
		style.AlignSelf(style.Center),
		style.Padding(Space2, 0, 0, 0),
	).Children(func() {
		if !s.ReaderTranslationMode {
			trackW := bandW - Space5*2
			if trackW < 80 {
				trackW = 80
			}
			// Dawn Chapter-inspired page ruler: 1 pt ticks in read/unread tones
			// with a crisp accent caret at the current reading position.
			progress := float32(pct) / 100
			ui.Box().Style(
				style.Width(trackW),
				style.Height(10),
				style.AlignSelf(style.Center),
			).Draw(func(painter *ui.Painter, r ui.Rect) {
				p := deskPalette(painter.Theme())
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
		ui.Row().Style(
			style.Width(style.Fill),
			style.Height(ControlHeight),
			style.Padding(0, Space5),
			style.Gap(Space3),
			style.Align(style.Center),
		).Children(func() {
			ui.Text(chapterLabel).Style(
				style.FontSize(TypeCaptionSize),
				style.MaxLines(1),
				style.Grow(1),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
			)
			if !s.ReaderTranslationMode {
				ui.Textf("%d%%", pct).Style(
					style.FontSize(TypeCaptionSize),
					style.FontFeatures("tnum"),
					style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
				)
			}
			if len(s.Payload.Chapters) > 0 && !s.ReaderTranslationMode {
				textAction("上一章").OnClick(func() {
					s.StepReaderChapter(-1, top)
					a.Invalidate()
				})
				textAction("下一章").OnClick(func() {
					s.StepReaderChapter(1, top)
					a.Invalidate()
				})
			}
		})
	})
}

func (a *App) readerChapters(s *Session, top int, compact bool) {
	c := ui.Current()
	currentChapter := s.ReaderChapterAt(top)
	column := ui.Column().Style(
		style.Gap(Space2),
		style.Padding(Space3),
		style.Radius(RadiusSheet),
		motionOverlay,
		deskCardStyle(c),
	)
	if compact {
		column.Style(style.Width(style.Fill), style.Height(170))
	} else {
		column.Style(style.Width(240), style.Height(style.Fill))
	}
	column.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			ui.Text("目录").Style(
				style.FontSize(TypeSmallSize),
				style.FontWeight(600),
				style.Grow(1),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
			)
			ui.Textf("%d 章", len(s.Payload.Chapters)).Style(
				style.FontSize(TypeCaptionSize),
				style.FontFeatures("tnum"),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
			)
		})
		if len(s.Payload.Chapters) == 0 {
			ui.Column().Style(
				style.Grow(1),
				style.Align(style.Center),
				style.Justify(style.Center),
				style.Padding(Space4),
				style.Gap(Space1),
			).Children(func() {
				ui.Text("暂无章节").Style(
					style.FontSize(TypeSmallSize),
					style.FontWeight(600),
					style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
				)
				ui.Text("添加章节标题后自动生成目录。").Style(
					style.FontSize(TypeCaptionSize),
					style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
				)
			})
			return
		}
		ui.List(s.Payload.Chapters, func(chapter models.Chapter) string { return chapter.ID }, func(chapter models.Chapter, _ ui.ListRow) {
			current := currentChapter != nil && currentChapter.ID == chapter.ID
			rowStyle := []style.Attr{
				style.Width(style.Fill),
				style.Padding(Space1, Space2),
				style.Radius(RadiusTight),
				motionSurface,
			}
			rowStyle = append(rowStyle, deskStyle(c, func(p palette) style.Attr {
				if current {
					return style.Background(p.Selected)
				}
				return style.Hover(style.Background(p.Hover))
			}))
			row := clickableBase().Label(chapter.Title).Style(rowStyle...).FocusRing(false).AccessSelected(current)
			row.Children(func() {
				weight := 400
				if current {
					weight = 600
				}
				ui.Text(chapter.Title).Style(
					style.FontSize(TypeSmallSize),
					style.LineHeight(TypeSmallLine),
					style.FontWeight(style.Weight(weight)),
					style.MaxLines(1),
					deskStyle(c, func(p palette) style.Attr {
						color := p.InkMuted
						if current {
							color = p.Ink
						}
						return style.TextColor(color)
					}),
				)
			})
			row.OnClick(func() {
				s.JumpReaderChapter(chapter)
				a.Invalidate()
			})
		}).RowLabel(func(chapter models.Chapter) string { return chapter.Title }).Scrollbars(false).Style(style.Grow(1))
	})
}

func (a *App) readerText(s *Session, narrow bool) {
	modeKey := "read"
	if s.ReaderTranslationMode {
		modeKey = "translate"
	}
	ui.Column().Key("reader-mode:"+modeKey).Style(
		style.Grow(1),
		style.Height(style.Fill),
		style.MinHeight(0),
		motionTabSwap,
	).Children(func() {
		ui.Dynamic(func() {
			s.readerBodySignal().Get()
			a.readerTextBody(s, narrow)
		})
	})
}

func (a *App) readerTextBody(s *Session, narrow bool) {
	c := ui.Current()
	if s.ReaderTranslationMode {
		translated := s.TranslatedParagraphs()
		if len(translated) == 0 {
			ui.Column().Style(
				style.Grow(1),
				style.Align(style.Center),
				style.Justify(style.Center),
				style.Padding(Space6),
			).Children(func() {
				emptyState(iconTranslate, "暂无译文", "先在翻译工作台完成翻译。", "前往翻译工作台", func() {
					a.pushPage("/translate/" + s.Project.ID)
				})
			})
			return
		}
		ui.List(translated, func(paragraph models.Paragraph) int { return paragraph.UTF16 }, func(paragraph models.Paragraph, _ ui.ListRow) {
			ui.Row().Style(
				style.Justify(style.Center),
				style.Padding(0, 0, float32(a.settings.EffectiveReaderParagraphGap()), 0),
			).Children(func() {
				ui.Column().Style(style.Width(a.readerTextWidth(narrow))).Children(func() {
					ui.Text(readerIndent(paragraph.Text)).Style(
						style.Font(a.readerFontFamily()),
						style.FontSize(float32(a.settings.EffectiveReaderFontSize())),
						style.LineHeight(float32(a.settings.EffectiveReaderLineHeight())),
						style.TextColor(style.Palette.Text),
						style.Width(style.Fill),
					)
				})
			})
		}).RowLabel(func(paragraph models.Paragraph) string { return preview(paragraph.Text, 40) }).Scrollbars(false).Style(style.Padding(Space6, 0, Space6, 0), style.Grow(1))
		return
	}

	if s.readerParagraphCount() == 0 {
		ui.Column().Style(
			style.Grow(1),
			style.Align(style.Center),
			style.Justify(style.Center),
			style.Padding(Space6),
		).Children(func() {
			emptyState(iconRead, "暂无正文", "写作内容会自动在此排版显示。", "", nil)
		})
		return
	}
	count := s.readerParagraphCount()
	indexes := make([]int, count)
	for i := range indexes {
		indexes[i] = i
	}
	s.ReaderList = ui.List(indexes, func(i int) int { return s.readerParagraphUTF16(i) }, func(i int, _ ui.ListRow) {
		paragraph, _ := s.readerParagraphAt(i)
		currentMatch := len(s.ReaderMatches) > 0 && s.ReaderMatch < len(s.ReaderMatches) && s.ReaderMatches[s.ReaderMatch] == i
		ui.Row().Style(
			style.Justify(style.Center),
			style.Padding(0, 0, float32(a.settings.EffectiveReaderParagraphGap()), 0),
		).Children(func() {
			ui.Column().Style(style.Width(a.readerTextWidth(narrow))).Children(func() {
				if i == 0 {
					ui.Column().Style(
						style.Width(style.Fill),
						style.Padding(Space6, 0, Space4, 0),
						style.Gap(Space2),
					).Children(func() {
						ui.Text(s.Project.Title).Style(
							style.Font(a.readerFontFamily()),
							style.FontSize(TypeTitleSize),
							style.FontWeight(600),
							style.LineHeight(TypeTitleLine),
							style.TextColor(style.Palette.Text),
						)
						ui.Textf("%d 章 · %s 字", len(s.Payload.Chapters), formatCount(s.WordCount)).Style(
							style.FontSize(TypeCaptionSize),
							style.FontFeatures("tnum"),
							style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
						)
						ui.Box().Style(
							style.Width(28),
							style.Height(2),
							style.Radius(RadiusPill),
							style.Background(deskColor(c, func(p palette) style.Color { return p.Accent.Alpha(0.55) })),
						)
					})
				}
				chapter := s.ReaderChapterAt(paragraph.UTF16)
				if chapter != nil && chapter.Location == paragraph.UTF16 {
					ui.Text(chapter.Title).Style(
						style.Font(a.readerFontFamily()),
						style.FontSize(ChapterTitleSize),
						style.FontWeight(600),
						style.LineHeight(ChapterTitleLine),
						style.Padding(Space8, 0, Space4, 0),
						style.TextColor(style.Palette.Text),
					)
					return
				}
				bodyStyle := []style.Attr{
					style.Font(a.readerFontFamily()),
					style.FontSize(float32(a.settings.EffectiveReaderFontSize())),
					style.LineHeight(float32(a.settings.EffectiveReaderLineHeight())),
					style.Width(style.Fill),
				}
				if currentMatch {
					bodyStyle = append(bodyStyle, style.TextColor(deskColor(c, func(p palette) style.Color { return p.Accent })))
				} else {
					bodyStyle = append(bodyStyle, style.TextColor(style.Palette.Text))
				}
				ui.Text(readerIndent(paragraph.Text)).Style(bodyStyle...)
			})
		})
	}).RowLabel(func(i int) string {
		paragraph, _ := s.readerParagraphAt(i)
		return preview(paragraph.Text, 40)
	})
	s.ReaderList.Style(style.Padding(Space4, 0, Space8, 0), style.Grow(1)).Scrollbars(false)
	if s.readerJumpRow > 0 && s.readerJumpRow <= count {
		row := s.readerJumpRow - 1
		s.readerJumpRow = 0
		s.ReaderList.ScrollTo(row, style.Start)
	}
}

func (a *App) readerTextWidth(narrow bool) float32 {
	width := a.pageWidth() - 56
	if !narrow {
		width = a.pageWidth() - 120
	}
	if limit := bodyMeasure(float64(a.settings.EffectiveReaderFontSize())) * 46 / 36; width > limit {
		width = limit
	}
	if width < 260 {
		width = 260
	}
	return width
}

func (a *App) readerBandWidth(narrow bool) float32 {
	return a.readerTextWidth(narrow) + Space6*2
}

func (a *App) readerInk() style.Color {
	c := ui.Current()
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
