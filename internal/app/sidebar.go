package app

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/kit"
)

// bookSwitcherName is the switcher's accessible name. The visible text is the open book,
// which changes as the writer moves between books, so tests and assistive technology need
// one label that does not.
const bookSwitcherName = "书目切换器"

func (a *App) sidebar(narrow bool) {
	if narrow {
		a.sidebarRail()
		return
	}
	// The rail is a stable column with four blocks: the open book, the
	// destinations, the context list and a two-row footer. Each fact appears
	// once — the title in the head row, the counts in the list that owns them.
	ui.Column().Style(style.Height(style.Fill)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Padding(Space4, Space3, Space2, Space4)).Children(func() {
			if a.session != nil {
				a.bookSwitcher()
			}
			a.sidebarWorkbench()
		})
		ctxKey := "shelf"
		if a.sidebarShowsChapters() {
			ctxKey = "chapters:" + a.session.Project.ID
		}
		ui.Column().Key("sidebar-ctx:"+ctxKey).Style(
			style.Grow(1),
			style.MinHeight(0),
			style.Padding(Space2, Space3, 0, Space4),
			motionTabSwap,
		).Children(func() {
			if a.sidebarShowsChapters() {
				a.sidebarBook()
			} else {
				a.sidebarShelf()
			}
		})
		a.sidebarFooter()
	})
}

// bookSwitcher is the rail's head: the cover, the open book and, only while a
// save is in flight, its state. The word count belongs to the shelf row and the
// chapter list, so it is not repeated here.
func (a *App) bookSwitcher() {
	c := ui.Current()
	title := "还没有打开的书"
	meta := ""
	if s := a.session; s != nil {
		title = s.Project.Title
		state := saveLabel(s)
		if state == "未保存" || state == "保存已暂停" {
			meta = state
		}
	}
	button := clickableBase().Label(bookSwitcherName).Style(
		style.Width(style.Fill),
		style.Height(ControlHeightRow),
		style.Padding(Space1, Space3),
		style.Gap(Space3),
		style.Align(style.Center),
		style.Radius(RadiusControl),
		deskStyle(c, func(p palette) style.Attr {
			return style.Of(
				style.Background(p.Sheet),
				style.BorderWidth(1),
				style.BorderColor(p.Rule),
				style.Hover(style.Background(p.Hover), style.BorderColor(p.Edge)),
			)
		}),
		style.Pressed(style.Scale(0.985)),
		motionPress,
	)
	button.Description(title)
	button.Children(func() {
		if s := a.session; s != nil {
			a.bookCover(s.Project, 24, 32)
		}
		ui.Text(title).Style(
			style.Font(a.uiFontFamily()),
			style.FontSize(TypeUISize),
			style.FontWeight(600),
			style.MaxLines(1),
			style.Grow(1),
		)
		if meta != "" {
			ui.Text(meta).Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
				style.MaxLines(1),
			)
		}
		ui.Icon(iconChevron).Style(
			style.Width(15),
			style.Height(15),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
		)
	})
	button.Menu(func(m *ui.Menu) {
		m.Item("回收站").OnClick(func() {
			a.showTrash = true
			a.invalidateSidebar()
			a.switchPage("/library")
			a.Invalidate()
		})
		m.Item("新建书项目").OnClick(func() {
			a.NewProject("")
		})
		m.Separator()
		for _, project := range a.visibleProjects(false) {
			label := project.Title
			if a.session != nil && a.session.Project.ID == project.ID {
				label = "● " + label
			}
			m.Item(label).OnClick(func() {
				a.OpenProject(project)
			})
		}
	})
}

// sidebarWorkbench is the destination group under the book head. The book's
// three surfaces come first; 宇宙 is shared by every book and sits with them
// because it is read beside the text, not configured like a setting.
func (a *App) sidebarWorkbench() {
	c := ui.Current()
	if a.session == nil {
		return
	}
	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(Space3, 0, Space2, 0),
		style.Gap(Space1),
	).Children(func() {
		ui.Box().Style(style.Padding(0, Space2, Space1, Space2)).Children(func() {
			ui.Text("工作台").Style(
				style.FontSize(TypeCaptionSize),
				style.FontWeight(500),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
				style.MaxLines(1),
			)
		})
		a.navRow(nil, "书架", "/library")
		a.navRow(nil, "创作", "/write/"+a.session.Project.ID)
		a.navRow(nil, "阅读", "/read/"+a.session.Project.ID)
		a.navRow(nil, "世界", "/world/"+a.session.Project.ID)
		a.navRow(nil, "宇宙", "/universe")
	})
}

// sidebarFooter holds the destinations that do not belong to the open book:
// settings and the appearance toggle. The switcher menu owns shelf and trash.
func (a *App) sidebarFooter() {
	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(Space2, Space3, Space3, Space4),
		style.Gap(Space2),
	).Children(func() {
		divider()
		a.sidebarUpdateNotice()
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(Space1)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				a.navRow(nil, "设置", "/settings")
			})
			a.appearanceCycleButton()
		})
	})
}

func (a *App) sidebarRail() {
	c := ui.Current()
	ui.Column().Style(
		style.Width(SidebarWidthNarrow),
		style.Height(style.Fill),
		style.Padding(Space2, Space2),
		style.Gap(Space2),
	).Children(func() {
		newBook := clickableBase().Label("新建书项目").Style(
			style.Width(44),
			style.Height(36),
			style.Align(style.Center),
			style.Justify(style.Center),
			style.Radius(RadiusControl),
			style.Background(style.Transparent),
			deskStyle(c, func(p palette) style.Attr {
				return style.Hover(style.Background(p.Hover))
			}),
			style.Pressed(style.Scale(0.97)),
			motionPress,
		).Tooltip("新建书项目")
		newBook.Children(func() {
			ui.Icon(iconPlus).Style(
				style.Width(18),
				style.Height(18),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.Accent })),
			)
		})
		newBook.OnClick(func() {
			a.NewProject("")
		})
		ui.Spacer().Style(style.Grow(1))
		a.navIcon(nil, "书架", "/library")
		if a.session != nil {
			a.navIcon(nil, "创作", "/write/"+a.session.Project.ID)
			a.navIcon(nil, "阅读", "/read/"+a.session.Project.ID)
			a.navIcon(nil, "世界", "/world/"+a.session.Project.ID)
			a.navIcon(nil, "宇宙", "/universe")
		}
		a.appearanceCycleButton()
		a.sidebarRailUpdateNotice()
		a.navIcon(nil, "设置", "/settings")
	})
}

// sidebarUpdateNotice advertises a newer release in the footer without
// interrupting the current page; clicking opens the update log in Settings.
func (a *App) sidebarUpdateNotice() {
	c := ui.Current()
	version := a.availableUpdateNotice()
	if version == "" {
		return
	}
	label := "发现新版本 v" + version
	item := clickableBase().Label(label).Style(
		style.Width(style.Fill),
		style.Height(34),
		style.Padding(0, Space3),
		style.Gap(Space3),
		style.Justify(style.Start),
		style.Align(style.Center),
		style.Radius(RadiusControl),
		deskStyle(c, func(p palette) style.Attr {
			return style.Hover(style.Background(p.Selection))
		}),
		style.Pressed(style.Scale(0.985)),
		motionPress,
	).Tooltip("查看更新日志并更新")
	item.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(Space3)).Children(func() {
			ui.Box().Style(
				style.Width(22),
				style.Height(34),
				style.Justify(style.Center),
				style.Align(style.Start),
			).Children(func() {
				ui.Icon(iconSpark).Style(
					style.Width(16),
					style.Height(16),
					style.TextColor(deskColor(c, func(p palette) style.Color { return p.Accent })),
				)
			})
			ui.Text(label).Style(
				style.FontSize(TypeUISize),
				style.FontWeight(600),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.Accent })),
				style.MaxLines(1),
				style.Grow(1),
			)
		})
	})
	item.OnClick(func() {
		a.switchPage("/about")
	})
}

// sidebarRailUpdateNotice is the narrow rail's version of the update notice.
func (a *App) sidebarRailUpdateNotice() {
	c := ui.Current()
	version := a.availableUpdateNotice()
	if version == "" {
		return
	}
	label := "发现新版本 v" + version
	item := clickableBase().Label(label).Style(
		style.Width(44),
		style.Height(36),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.Radius(RadiusControl),
		style.Background(deskColor(c, func(p palette) style.Color { return p.Selection })),
		style.Pressed(style.Scale(0.96)),
		motionPress,
	).Tooltip(label)
	item.Children(func() {
		ui.Icon(iconSpark).Style(
			style.Width(18),
			style.Height(18),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.Accent })),
		)
	})
	item.OnClick(func() {
		a.switchPage("/about")
	})
}

// sidebarShowsChapters reports whether the sidebar shows the open book's
// chapter directory. Only the Reader page displays the chapter TOC in the rail.
func (a *App) sidebarShowsChapters() bool {
	if a.session == nil {
		return false
	}
	return strings.HasPrefix(ui.Untrack(a.router.Path), "/read/")
}

func (a *App) sidebarBook() {
	c := ui.Current()
	s := a.session
	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(Space2, Space1, Space1, Space1),
		style.Gap(Space1),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			ui.Text("目录").Style(
				style.FontSize(TypeCaptionSize),
				style.FontWeight(500),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
				style.MaxLines(1),
			)
			ui.Spacer().Style(style.Grow(1))
			ui.Textf("%d 章", len(s.Payload.Chapters)).Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
				style.FontFeatures("tnum"),
			)
		})
		divider()
	})
	if s.BodyWindow != nil {
		ui.Textf("正文从第 %d 页载入", s.BodyWindow.StartPage+1).Style(
			style.FontSize(TypeCaptionSize),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.Warning })),
			style.Padding(Space1, Space1),
		)
	}
	chapters := s.Payload.Chapters
	if len(chapters) == 0 {
		return
	}
	querySig := s.chapterQuerySignal()
	if len(chapters) > 6 || s.ChapterQuery != "" {
		kit.SearchField(querySig, "搜索章节").Style(style.Width(style.Fill)).OnChange(func() {
			s.ChapterQuery = querySig.Peek()
		})
	}
	ui.Dynamic(func() {
		queryText := querySig.Get()
		s.ChapterQuery = queryText
		var activeID string
		if current := s.ReaderChapterAt(s.readerTopOffset()); current != nil {
			activeID = current.ID
		}
		query := strings.ToLower(strings.TrimSpace(queryText))
		var filtered []int
		if s.chapterFiltered != nil && s.chapterFilterQuery == query && s.chapterFilterCount == len(chapters) {
			filtered = s.chapterFiltered
		} else {
			filtered = make([]int, 0, len(chapters))
			for i, chapter := range chapters {
				if query == "" || strings.Contains(strings.ToLower(chapter.Title), query) {
					filtered = append(filtered, i)
				}
			}
			s.chapterFilterQuery = query
			s.chapterFilterCount = len(chapters)
			s.chapterFiltered = filtered
		}
		if len(filtered) == 0 {
			ui.Text("没有匹配的章节").Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
				style.Padding(Space2, Space1),
			)
			return
		}
		total := s.manuscriptOffset() + s.windowUTF16()
		items := append([]int(nil), filtered...)
		ui.List(items, func(index int) string { return chapters[index].ID }, func(index int, _ ui.ListRow) {
			chapter := chapters[index]
			count := total - chapter.Location
			if index+1 < len(chapters) {
				count = chapters[index+1].Location - chapter.Location
			}
			if count < 0 {
				count = 0
			}
			active := activeID != "" && chapter.ID == activeID
			rowStyle := []style.Attr{
				style.Width(style.Fill),
				style.Height(34),
				style.Padding(0, Space2),
				style.Gap(Space2),
				style.Justify(style.Start),
				style.Align(style.Center),
				style.Radius(RadiusTight),
				motionPress,
				deskStyle(c, func(p palette) style.Attr {
					if active {
						return style.Background(p.Selected)
					}
					return style.Hover(style.Background(p.Hover))
				}),
			}
			row := clickableBase().Label(chapter.Title).Style(rowStyle...).FocusRing(false).AccessSelected(active)
			row.Children(func() {
				weight := 400
				if active {
					weight = 600
					ui.Box().Style(
						style.Width(2),
						style.Height(16),
						style.Radius(1),
						style.Background(deskColor(c, func(p palette) style.Color { return p.Accent })),
					)
				}
				ui.Text(chapter.Title).Style(
					style.FontSize(TypeCaptionSize),
					style.FontWeight(style.Weight(weight)),
					style.TextColor(deskColor(c, func(p palette) style.Color {
						if active {
							return p.Ink
						}
						return p.InkMuted
					})),
					style.MaxLines(1),
					style.Grow(1),
				)
				ui.Text(formatCount(count)).Style(
					style.FontSize(TypeCaptionSize),
					style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
					style.FontFeatures("tnum"),
				)
			})
			row.OnClick(func() {
				s.Payload.ReaderOffset = chapter.Location
				s.JumpReaderChapter(chapter)
				offsets := s.chapterByteOffsets()
				path := a.router.Path()
				if index < len(offsets) && offsets[index] >= 0 {
					s.EditorState.Select(offsets[index], offsets[index])
				} else if strings.HasPrefix(path, "/manuscript/") {
					a.Toast("先载入更早的正文页")
				}
				if strings.HasPrefix(path, "/write/") {
					a.switchPage("/read/" + s.Project.ID)
				}
				a.Invalidate()
			})
		}).RowLabel(func(index int) string { return chapters[index].Title }).Scrollbars(false).Style(style.Grow(1))
	})
}

func (a *App) sidebarShelf() {
	c := ui.Current()
	projects := a.cachedSidebarProjects(a.showTrash)
	if len(projects) == 0 && !a.showTrash {
		ui.Spacer().Style(style.Grow(1))
		return
	}
	shelfLabel := "其他书目"
	if a.showTrash {
		shelfLabel = "回收站"
	}
	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(Space2, Space2, Space1, Space2),
		style.Gap(Space1),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(Space1), style.Align(style.Center)).Children(func() {
			ui.Text(shelfLabel).Style(
				style.FontSize(TypeCaptionSize),
				style.FontWeight(500),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
				style.MaxLines(1),
			)
			ui.Spacer().Style(style.Grow(1))
			if a.showTrash {
				textAction("返回书架").OnClick(func() {
					a.showTrash = false
					a.invalidateSidebar()
					if a.router.Path() != "/library" {
						a.switchPage("/library")
					}
					a.Invalidate()
				})
			}
		})
		divider()
	})
	if len(projects) == 0 {
		ui.Text("回收站是空的。").Style(
			style.FontSize(TypeCaptionSize),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			style.Padding(Space2, Space1),
		)
		ui.Spacer().Style(style.Grow(1))
		return
	}
	ui.List(
		projects,
		func(project models.Project) string { return project.ID },
		func(project models.Project, _ ui.ListRow) {
			active := a.session != nil && a.session.Project.ID == project.ID
			rowStyle := []style.Attr{
				style.Width(style.Fill),
				style.Height(40),
				style.Padding(0, Space2),
				style.Gap(Space3),
				style.Align(style.Center),
				style.Radius(RadiusControl),
				motionPress,
				deskStyle(c, func(p palette) style.Attr {
					if active {
						return style.Background(p.Selected)
					}
					return style.Hover(style.Background(p.Hover))
				}),
			}
			row := clickableBase().Label(project.Title).Style(rowStyle...)
			row.Children(func() {
				a.bookCover(project, 26, 34)
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
					weight := 400
					if active {
						weight = 600
					}
					ui.Text(project.Title).Style(style.FontSize(TypeUISize), style.FontWeight(style.Weight(weight)), style.MaxLines(1))
					ui.Text(sidebarMeta(project, a.branchCounts)).Style(
						style.FontSize(TypeCaptionSize),
						style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
						style.MaxLines(1),
						style.FontFeatures("tnum"),
					)
				},
				)
			})
			row.OnClick(func() {
				if project.IsTrashed() {
					a.switchPage("/library")
				} else {
					a.OpenProject(project)
				}
			})
		}).RowLabel(func(project models.Project) string { return project.Title }).Scrollbars(false).Style(style.Grow(1))
}
