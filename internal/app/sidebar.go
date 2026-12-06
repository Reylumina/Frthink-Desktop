package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/kit"
)

// bookSwitcherName is the switcher's accessible name. The visible text is the open book,
// which changes as the writer moves between books, so tests and assistive technology need
// one label that does not.
const bookSwitcherName = "书目切换器"

func (a *App) sidebar(c *ui.Context, narrow bool) {
	if narrow {
		a.sidebarRail(c)
		return
	}
	// The rail is a stable column with four blocks: the open book, the
	// destinations, the context list and a two-row footer. Each fact appears
	// once — the title in the head row, the counts in the list that owns them.
	ui.Column(c).FillHeight().Children(func() {
		ui.Column(c).FillWidth().Padding(Space4, Space3, Space2, Space4).Children(func() {
			if a.session != nil {
				a.bookSwitcher(c)
			}
			a.sidebarWorkbench(c)
		})
		ctxKey := "shelf"
		if a.sidebarShowsChapters() {
			ctxKey = "chapters:" + a.session.Project.ID
		}
		ui.Column(c).Key("sidebar-ctx:"+ctxKey).Grow(1).MinHeight(0).Padding(Space2, Space3, 0, Space4).
			Transition(ui.ElementTransition{
				Animation: &springRoute,
				Colors:    true,
				Enter:     &ui.Motion{Y: 6, Opacity: 0},
			}).Children(func() {
			if a.sidebarShowsChapters() {
				a.sidebarBook(c)
			} else {
				a.sidebarShelf(c)
			}
		})
		a.sidebarFooter(c)
	})
}

// bookSwitcher is the rail's head: the cover, the open book and, only while a
// save is in flight, its state. The word count belongs to the shelf row and the
// chapter list, so it is not repeated here.
func (a *App) bookSwitcher(c *ui.Context) {
	p := deskPalette(c.Theme())
	title := "还没有打开的书"
	meta := ""
	if s := a.session; s != nil {
		title = s.Project.Title
		state := saveLabel(s)
		if state == "未保存" || state == "保存已暂停" {
			meta = state
		}
	}
	_, _, shadow := elevation(p, 1)
	button := clickableBase(c).Label(bookSwitcherName).FillWidth().Height(46).
		Padding(Space1, Space3).Gap(Space3).AlignItems(ui.Center).Radius(12).
		Background(p.Sheet.Alpha(0.75)).Border(1, p.Rule.Alpha(0.6)).
		InsetShadow(0, 1, 0, 0, p.Rim).Shadow(0, 1, 4, 0, shadow.Alpha(0.35)).
		Transition(motionPress)
	button.Description(title)
	if button.Hovered() {
		button.Background(p.Sheet).BorderColor(p.Edge)
	}
	if button.Pressed() {
		button.Scale(0.985, 0.985)
	}
	button.Children(func() {
		if s := a.session; s != nil {
			a.bookCoverWithCaption(c, s.Project, 24, 32, false)
		}
		ui.Text(c, title).Font(a.uiFontFamily()).FontSize(TypeUISize).FontWeight(600).MaxLines(1).Grow(1)
		if meta != "" {
			ui.Text(c, meta).FontSize(TypeCaptionSize).TextColor(p.InkTertiary).MaxLines(1)
		}
		ui.Icon(c, iconChevron).Size(15, 15).TextColor(p.InkMuted)
	})
	button.Menu(func(m *ui.Menu) {
		if m.Item("回收站").Chosen() {
			a.showTrash = true
			a.router.Push("/library")
		}
		if m.Item("新建书项目").Chosen() {
			a.NewProject("")
		}
		m.Separator()
		for _, project := range a.visibleProjects(false) {
			label := project.Title
			if a.session != nil && a.session.Project.ID == project.ID {
				label = "● " + label
			}
			if m.Item(label).Chosen() {
				a.OpenProject(project)
			}
		}
	})
}

// sidebarWorkbench is the destination group under the book head. The book's
// three surfaces come first; 宇宙 is shared by every book and sits with them
// because it is read beside the text, not configured like a setting.
func (a *App) sidebarWorkbench(c *ui.Context) {
	if a.session == nil {
		return
	}
	p := deskPalette(c.Theme())
	ui.Column(c).FillWidth().Padding(Space3, 0, Space2, 0).Gap(Space1).Children(func() {
		ui.Box(c).Padding(0, Space2, Space1, Space2).Children(func() {
			ui.Text(c, "工作台").FontSize(TypeCaptionSize).FontWeight(500).TextColor(p.InkTertiary).MaxLines(1)
		})
		a.navRow(c, nil, "书架", "/library")
		a.navRow(c, nil, "创作", "/write/"+a.session.Project.ID)
		a.navRow(c, nil, "阅读", "/read/"+a.session.Project.ID)
		a.navRow(c, nil, "世界", "/world/"+a.session.Project.ID)
		a.navRow(c, nil, "宇宙", "/universe")
	})
}

// sidebarFooter holds the destinations that do not belong to the open book:
// settings and the appearance toggle. The switcher menu owns shelf and trash.
func (a *App) sidebarFooter(c *ui.Context) {
	ui.Column(c).FillWidth().Padding(Space2, Space3, Space3, Space4).Gap(Space2).Children(func() {
		divider(c)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space1).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				a.navRow(c, nil, "设置", "/settings")
			})
			a.appearanceCycleButton(c)
		})
	})
}

func (a *App) sidebarRail(c *ui.Context) {
	theme := c.Theme()
	ui.Column(c).Width(SidebarWidthNarrow).FillHeight().
		Padding(Space2, Space2).Gap(Space2).Children(func() {
		newBook := clickableBase(c).Label("新建书项目").Size(44, 36).Center().Radius(RadiusControl).
			Background(ui.Transparent).Transition(motionPress).Tooltip("新建书项目")
		if newBook.Hovered() {
			newBook.Background(theme.SurfaceHover)
		}
		newBook.Children(func() {
			ui.Icon(c, iconPlus).Size(18, 18).TextColor(theme.Accent)
		})
		if newBook.Clicked() {
			a.NewProject("")
		}
		ui.Spacer(c).Grow(1)
		a.navIcon(c, nil, "书架", "/library")
		if a.session != nil {
			a.navIcon(c, nil, "创作", "/write/"+a.session.Project.ID)
			a.navIcon(c, nil, "阅读", "/read/"+a.session.Project.ID)
			a.navIcon(c, nil, "世界", "/world/"+a.session.Project.ID)
			a.navIcon(c, nil, "宇宙", "/universe")
		}
		a.appearanceCycleButton(c)
		a.navIcon(c, nil, "设置", "/settings")
	})
}

// sidebarShowsChapters reports whether the sidebar shows the open book's
// chapter directory. Only the Reader page displays the chapter TOC in the rail.
func (a *App) sidebarShowsChapters() bool {
	if a.session == nil {
		return false
	}
	return strings.HasPrefix(a.router.Path(), "/read/")
}

func (a *App) sidebarBook(c *ui.Context) {
	theme := c.Theme()
	s := a.session
	p := deskPalette(theme)
	ui.Column(c).FillWidth().Padding(Space2, Space1, Space1, Space1).Gap(Space1).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "目录").FontSize(TypeCaptionSize).FontWeight(500).TextColor(p.InkTertiary).MaxLines(1)
			ui.Spacer(c).Grow(1)
			ui.Text(c, fmt.Sprintf("%d 章", len(s.Payload.Chapters))).FontSize(TypeCaptionSize).
				TextColor(p.InkTertiary).FontFeatures("tnum")
		})
		divider(c)
	})
	if s.BodyWindow != nil {
		ui.Text(c, fmt.Sprintf("正文从第 %d 页载入", s.BodyWindow.StartPage+1)).
			FontSize(TypeCaptionSize).TextColor(theme.Warning).Padding(Space1, Space1)
	}
	chapters := s.Payload.Chapters
	if len(chapters) == 0 {
		return
	}
	if len(chapters) > 6 || s.ChapterQuery != "" {
		kit.SearchField(c, &s.ChapterQuery, "搜索章节").FillWidth()
	}
	active := currentChapterIndex(s)
	query := strings.ToLower(strings.TrimSpace(s.ChapterQuery))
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
		ui.Text(c, "没有匹配的章节").FontSize(TypeCaptionSize).TextColor(theme.TextMuted).Padding(Space2, Space1)
		return
	}
	total := s.manuscriptOffset() + s.windowUTF16()
	s.SidebarChapterList.Key = func(i int) any { return chapters[filtered[i]].ID }
	s.SidebarChapterList.Label = func(i int) string { return chapters[filtered[i]].Title }
	scrollFade(ui.List(c, &s.SidebarChapterList, len(filtered), func(i int) {
		index := filtered[i]
		chapter := chapters[index]
		count := total - chapter.Location
		if index+1 < len(chapters) {
			count = chapters[index+1].Location - chapter.Location
		}
		if count < 0 {
			count = 0
		}
		row := clickableBase(c).Label(chapter.Title).FillWidth().Height(34).Padding(0, Space2).Gap(Space2).
			Justify(ui.Start).AlignItems(ui.Center).Radius(RadiusTight).FocusRing(false).Transition(motionPress)
		if index == active {
			row.Background(p.Selected)
		} else if row.Hovered() {
			row.Background(p.Hover)
		}
		row.Children(func() {
			color, weight := p.InkMuted, 400
			if index == active {
				color, weight = p.Ink, 600
				ui.Box(c).Width(2).Height(16).Radius(1).Background(p.Accent)
			}
			ui.Text(c, chapter.Title).FontSize(TypeCaptionSize).FontWeight(weight).TextColor(color).MaxLines(1).Grow(1)
			ui.Text(c, formatCount(count)).FontSize(TypeCaptionSize).TextColor(p.InkTertiary).FontFeatures("tnum")
		})
		if row.Clicked() {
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
				a.router.Push("/read/" + s.Project.ID)
			}
			a.Invalidate()
		}
	}).Scrollbars(false).Grow(1))
}

func (a *App) sidebarShelf(c *ui.Context) {
	theme := c.Theme()
	p := deskPalette(theme)
	projects := make([]models.Project, 0, len(a.projects))
	for _, project := range a.projects {
		if project.IsTrashed() != a.showTrash {
			continue
		}
		if a.session != nil && a.session.Project.ID == project.ID {
			continue
		}
		projects = append(projects, project)
	}
	if len(projects) == 0 && !a.showTrash {
		ui.Spacer(c).Grow(1)
		return
	}
	shelfLabel := "其他书目"
	if a.showTrash {
		shelfLabel = "回收站"
	}
	ui.Column(c).FillWidth().Padding(Space2, Space2, Space1, Space2).Gap(Space1).Children(func() {
		ui.Row(c).FillWidth().Gap(Space1).AlignItems(ui.Center).Children(func() {
			ui.Text(c, shelfLabel).FontSize(TypeCaptionSize).FontWeight(500).TextColor(p.InkTertiary).MaxLines(1)
			ui.Spacer(c).Grow(1)
			if a.showTrash {
				if textAction(c, "返回书架").Clicked() {
					a.showTrash = false
					if a.router.Path() != "/library" {
						a.router.Push("/library")
					}
				}
			}
		})
		divider(c)
	})
	a.projectList.Key = func(i int) any { return projects[i].ID }
	a.projectList.Label = func(i int) string { return projects[i].Title }
	if len(projects) == 0 {
		ui.Text(c, "回收站是空的。").FontSize(TypeCaptionSize).TextColor(theme.TextMuted).Padding(Space2, Space1)
		ui.Spacer(c).Grow(1)
		return
	}
	ui.List(c, &a.projectList, len(projects), func(i int) {
		project := projects[i]
		active := a.session != nil && a.session.Project.ID == project.ID
		row := clickableBase(c).Label(project.Title).FillWidth().Height(40).Padding(0, Space2).Gap(Space3).
			AlignItems(ui.Center).Radius(RadiusControl).Transition(motionPress)
		if active {
			row.Background(deskPalette(theme).Selected)
		} else if row.Hovered() {
			row.Background(theme.SurfaceHover)
		}
		row.Children(func() {
			a.bookCoverWithCaption(c, project, 26, 34, false)
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				weight := 400
				if active {
					weight = 600
				}
				ui.Text(c, project.Title).FontSize(TypeUISize).FontWeight(weight).MaxLines(1)
				ui.Text(c, sidebarMeta(project, a.branchCounts)).
					FontSize(TypeCaptionSize).TextColor(theme.TextMuted).
					MaxLines(1).FontFeatures("tnum")
			})
		})
		if row.Clicked() {
			if project.IsTrashed() {
				a.router.Push("/library")
			} else {
				a.OpenProject(project)
			}
		}
	}).Scrollbars(false).Grow(1)
}

// sidebarFootnote was the quiet tally under the context list. The shelf rows
// and the page header already carry those counts, so the footer ends at the
// destination rows.
