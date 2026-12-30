package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/kit"
	"frthink/internal/textutil"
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
			a.bookSwitcher()
			a.sidebarWorkbench()
		})
		showsChapters := a.sidebarShowsChapters()
		ctxKey := "shelf"
		if showsChapters {
			ctxKey = "chapters:" + a.session.Project.ID
		}
		ui.Column().Key("sidebar-ctx:"+ctxKey).Style(
			style.Grow(1),
			style.MinHeight(0),
			style.Padding(Space2, Space3, 0, Space4),
			motionTabSwap,
		).Children(func() {
			if showsChapters {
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
				kit.TextTertiary(),
				style.MaxLines(1),
			)
		}
		ui.Icon(iconChevron).Style(
			style.Width(15),
			style.Height(15),
			kit.TextMuted(),
		)
	})
	button.Menu(func(m *ui.Menu) {
		m.Item("回收站").OnClick(func() {
			a.setShowTrash(true)
			a.invalidateSidebar()
			a.switchPage("/library")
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
func (a *App) bookNavPath(route func(string) string) string {
	if a.session == nil {
		return ""
	}
	return route(a.session.Project.ID)
}

func (a *App) sidebarWorkbench() {
	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(Space3, 0, Space2, 0),
		style.Gap(Space1),
	).Children(func() {
		ui.Box().Style(style.Padding(0, Space2, Space1, Space2)).Children(func() {
			ui.Text("工作台").Style(
				style.FontSize(TypeCaptionSize),
				style.FontWeight(500),
				kit.TextTertiary(),
				style.MaxLines(1),
			)
		})
		a.navRow(nil, "书架", "/library")
		a.navRow(nil, "创作", a.bookNavPath(routeWrite))
		a.navRow(nil, "阅读", a.bookNavPath(routeRead))
		a.navRow(nil, "世界", a.bookNavPath(routeWorld))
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
			kit.HoverBg(),
			style.Pressed(style.Scale(0.97)),
			motionPress,
		).Tooltip("新建书项目")
		newBook.Children(func() {
			ui.Icon(iconPlus).Style(
				style.Width(18),
				style.Height(18),
				kit.TextAccent(),
			)
		})
		newBook.OnClick(func() {
			a.NewProject("")
		})
		ui.Spacer().Style(style.Grow(1))
		a.navIcon(nil, "书架", "/library")
		a.navIcon(nil, "创作", a.bookNavPath(routeWrite))
		a.navIcon(nil, "阅读", a.bookNavPath(routeRead))
		a.navIcon(nil, "世界", a.bookNavPath(routeWorld))
		a.navIcon(nil, "宇宙", "/universe")
		a.appearanceCycleButton()
		a.sidebarRailUpdateNotice()
		a.navIcon(nil, "设置", "/settings")
	})
}

func (a *App) updateNoticeLabel() string {
	version := a.updater.availableNotice()
	if version == "" {
		return ""
	}
	return "发现新版本 v" + version
}

// sidebarUpdateNotice advertises a newer release in the footer without
// interrupting the current page; clicking opens the update log in Settings.
func (a *App) sidebarUpdateNotice() {
	c := ui.Current()
	label := a.updateNoticeLabel()
	if label == "" {
		return
	}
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
					kit.TextAccent(),
				)
			})
			ui.Text(label).Style(
				style.FontSize(TypeUISize),
				style.FontWeight(600),
				kit.TextAccent(),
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
	label := a.updateNoticeLabel()
	if label == "" {
		return
	}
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
			kit.TextAccent(),
		)
	})
	item.OnClick(func() {
		a.switchPage("/about")
	})
}

// sidebarShowsChapters reports whether the sidebar shows the open book's
// chapter directory. The Reader and full-screen Manuscript pages both show it.
func (a *App) sidebarShowsChapters() bool {
	if a.session == nil {
		return false
	}
	path := ui.Untrack(a.router.Path)
	return isReadRoute(path) || isManuscriptRoute(path)
}

// sidebarActiveChapterID resolves the chapter highlighted in the rail for the
// current page: the reader viewport on the Reader page and the editor cursor on
// the full-screen Manuscript page.
func sidebarActiveChapterID(s *Session, path string) string {
	if s == nil {
		return ""
	}
	switch {
	case isReadRoute(path):
		if current := s.reader.ReaderChapterAt(s.reader.readerTopOffset()); current != nil {
			return current.ID
		}
	case isManuscriptRoute(path):
		if current, ok := chapterAtCursor(s); ok {
			return current.ID
		}
	}
	return ""
}

func (a *App) sidebarBook() {
	c := ui.Current()
	s := a.session
	path := ui.Untrack(a.router.Path)
	chapters := s.Payload.Chapters
	// Reading the caret's chapter must not subscribe the rail to selection.
	activeSig := ui.NewSignal(ui.Untrack(func() string { return sidebarActiveChapterID(s, path) }))
	ui.Column().Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Padding(Space2, Space1, Space1, Space1),
		style.Gap(Space2),
	).Children(func() {
		sidebarBookHeader(len(chapters))
		if s.BodyWindow != nil && s.BodyWindow.StartPage > 0 {
			ui.Box().Style(style.Padding(0, Space2)).Children(func() {
				kit.StatusBadge(
					fmt.Sprintf("正文自第 %d 页", s.BodyWindow.StartPage+1),
					kit.StatusWarning,
				)
			})
		}
		if len(chapters) == 0 {
			return
		}
		querySig := s.reader.chapterQuerySignal()
		if len(chapters) > 6 || querySig.Peek() != "" {
			kit.SearchField(querySig, "搜索章节").Style(style.Width(style.Fill))
		}
		ui.Dynamic(func() {
			queryText := querySig.Get()
			query := strings.ToLower(strings.TrimSpace(queryText))
			filtered := s.sidebarFilteredChapters(chapters, query)
			if len(filtered) == 0 {
				sidebarBookNoMatch()
				return
			}
			a.sidebarChapterList(c, s, chapters, filtered, activeSig, path)
		})
	})
}

func sidebarBookHeader(count int) {
	ui.Row().Style(
		style.Width(style.Fill),
		style.Padding(0, Space2),
		style.Align(style.Center),
		style.Gap(Space1),
	).Children(func() {
		ui.Text("目录").Style(
			style.FontSize(TypeCaptionSize),
			style.FontWeight(500),
			kit.TextTertiary(),
			style.MaxLines(1),
		)
		ui.Spacer().Style(style.Grow(1))
		ui.Textf("%d 章", count).Style(
			style.FontSize(TypeCaptionSize),
			kit.TextTertiary(),
			style.FontFeatures("tnum"),
			style.NoShrink(true),
		)
	})
}

func sidebarBookNoMatch() {
	ui.Text("没有匹配的章节").Style(
		style.FontSize(TypeCaptionSize),
		kit.TextMuted(),
		style.Padding(Space2, Space1),
	)
}

func (s *Session) sidebarFilteredChapters(chapters []models.Chapter, query string) []int {
	r := s.reader
	if r.chapterFiltered != nil && r.chapterFilterQuery == query && r.chapterFilterCount == len(chapters) {
		return r.chapterFiltered
	}
	filtered := make([]int, 0, len(chapters))
	for i, chapter := range chapters {
		if query == "" || strings.Contains(strings.ToLower(chapter.Title), query) {
			filtered = append(filtered, i)
		}
	}
	r.chapterFilterQuery = query
	r.chapterFilterCount = len(chapters)
	r.chapterFiltered = filtered
	return filtered
}

func (a *App) sidebarChapterList(c *ui.Context, s *Session, chapters []models.Chapter, filtered []int, activeSig *ui.Signal[string], path string) {
	total := s.manuscriptOffset() + s.windowUTF16()
	items := slices.Clone(filtered)
	list := ui.List(items, func(index int) string { return chapters[index].ID }, func(index int, _ ui.ListRow) {
		a.sidebarChapterRow(c, s, chapters, index, total, activeSig)
	})
	list.RowLabel(func(index int) string { return chapters[index].Title }).Scrollbars(false).Style(
		style.Grow(1),
		style.MinHeight(0),
	)
	scrollToActive := func(activeID string) {
		if activeID == "" {
			return
		}
		row := slices.IndexFunc(items, func(index int) bool { return chapters[index].ID == activeID })
		if row < 0 {
			return
		}
		if first, last := list.Visible(); row >= first && row < last {
			return
		}
		list.ScrollTo(row, style.Center)
	}
	scrollToActive(activeSig.Peek())
	ui.AfterFrame(func() {
		next := sidebarActiveChapterID(s, path)
		if next == activeSig.Peek() {
			return
		}
		activeSig.Set(next)
		scrollToActive(next)
	})
}

func (a *App) sidebarChapterRow(c *ui.Context, s *Session, chapters []models.Chapter, index, total int, activeSig *ui.Signal[string]) {
	chapter := chapters[index]
	count := total - chapter.Location
	if index+1 < len(chapters) {
		count = chapters[index+1].Location - chapter.Location
	}
	count = max(count, 0)
	active := func() bool {
		id := activeSig.Get()
		return id != "" && chapter.ID == id
	}
	rowStyle := []style.Attr{
		style.Width(style.Fill),
		style.Height(36),
		style.Padding(0, Space2, 0, Space1),
		style.Gap(Space2),
		style.Justify(style.Start),
		style.Align(style.Center),
		style.Radius(RadiusTight),
		motionPress,
		deskStyle(c, func(p palette) style.Attr {
			if active() {
				return style.Background(p.Selected)
			}
			return style.Hover(style.Background(p.Hover))
		}),
	}
	row := clickableBase().Label(chapter.Title).Style(rowStyle...).FocusRing(false).AccessSelected(active)
	row.Children(func() {
		ui.Box().Style(
			style.Width(2),
			style.Height(16),
			style.Radius(1),
			style.Background(deskColor(c, func(p palette) style.Color {
				if active() {
					return p.Accent
				}
				return style.Transparent
			})),
		)
		ui.Text(chapter.Title).Style(
			style.FontSize(TypeSmallSize),
			style.FontWeight(func() style.Weight {
				if active() {
					return 600
				}
				return 400
			}),
			style.TextColor(deskColor(c, func(p palette) style.Color {
				if active() {
					return p.Ink
				}
				return p.InkMuted
			})),
			style.MaxLines(1),
			style.Grow(1),
			style.MinWidth(0),
		)
		ui.Text(textutil.FormatCount(count)).Style(
			style.FontSize(TypeCaptionSize),
			kit.TextTertiary(),
			style.FontFeatures("tnum"),
			style.NoShrink(true),
		)
	})
	row.OnClick(func() {
		s.Payload.ReaderOffset = chapter.Location
		switch current := a.router.Path(); {
		case isManuscriptRoute(current):
			a.goToChapter(s, index)
			return
		case isWriteRoute(current):
			s.reader.JumpReaderChapter(chapter)
			a.switchPage(routeRead(s.Project.ID))
		default:
			s.reader.JumpReaderChapter(chapter)
			a.invalidateSidebar()
		}
	})
}

func (a *App) sidebarShelf() {
	c := ui.Current()
	projects := a.sidebarProjectsMemo().Peek()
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
				kit.TextTertiary(),
				style.MaxLines(1),
			)
			ui.Spacer().Style(style.Grow(1))
			if a.showTrash {
				textAction("返回书架").OnClick(func() {
					a.setShowTrash(false)
					a.invalidateSidebar()
					if a.router.Path() != "/library" {
						a.switchPage("/library")
					}
				})
			}
		})
		divider()
	})
	if len(projects) == 0 {
		ui.Text("回收站是空的。").Style(
			style.FontSize(TypeCaptionSize),
			kit.TextMuted(),
			style.Padding(Space2, Space1),
		)
		ui.Spacer().Style(style.Grow(1))
		return
	}
	ui.List(
		projects,
		func(project models.Project) string { return project.ID },
		func(project models.Project, _ ui.ListRow) {
			a.sidebarShelfRow(c, project)
		}).RowLabel(func(project models.Project) string { return project.Title }).Scrollbars(false).Style(style.Grow(1))
}

func (a *App) sidebarShelfRow(c *ui.Context, project models.Project) {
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
			weight := style.Weight(400)
			if active {
				weight = 600
			}
			ui.Text(project.Title).Style(style.FontSize(TypeUISize), style.FontWeight(weight), style.MaxLines(1))
			ui.Text(sidebarMeta(project, a.branchCounts)).Style(
				style.FontSize(TypeCaptionSize),
				kit.TextMuted(),
				style.MaxLines(1),
				style.FontFeatures("tnum"),
			)
		})
	})
	row.OnClick(func() {
		if project.IsTrashed() {
			a.switchPage("/library")
		} else {
			a.OpenProject(project)
		}
	})
}
