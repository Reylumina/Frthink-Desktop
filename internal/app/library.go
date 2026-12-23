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

// shelfState holds the shelf's project list, cached filters, cover cache and
// scroll position.
type shelfState struct {
	projects         []models.Project
	branchCounts     map[string]int
	projectHues      map[string]float64
	newTitle         string
	showTrash        bool
	projectsRev      uint64
	shelfVisibleKey  shelfVisibleKey
	shelfVisible     []models.Project
	shelfVisibleOK   bool
	shelfFilterKey   shelfFilterKey
	shelfFiltered    []models.Project
	shelfFilterOK    bool
	sidebarListKey   shelfSidebarKey
	sidebarList      []models.Project
	sidebarListOK    bool
	coverCache       map[string]coverCacheEntry
	coverOrder       []string
	coverBytes       int
	coverSeq         uint64
	librarySearch    string
	librarySearchSig *ui.Signal[string]
	shelfScroll      *ui.ScrollState
}

// library is the shelf dashboard: the page title, one quiet summary line and a
// grid of covers. The same grid switches to the trash.
func (a *App) library() {
	searchSig := a.librarySearchSignal()
	projects := a.cachedVisibleProjects(a.showTrash)
	trashCount := len(projects)
	if !a.showTrash {
		trashCount = a.countProjects(true)
	}
	title := "书架"
	if a.showTrash {
		title = "回收站"
	}
	total := 0
	for _, project := range projects {
		if project.BodyCharacterCount != nil {
			total += *project.BodyCharacterCount
		}
	}
	colophon := fmt.Sprintf("%d 本书 · %s 字", len(projects), formatCount(total))
	if len(projects) > 0 {
		colophon += " · 最近 " + projects[0].UpdatedAt.Format("01-02 15:04")
	}

	ui.Column().Style(fillAreaStyle).Children(func() {
		a.libraryHeader(title, colophon, trashCount, len(projects))
		ui.Column().Style(
			style.Width(a.contentWidth()),
			style.AlignSelf(style.Center),
			style.Height(style.Fill),
			style.MinHeight(0),
			style.Padding(Space5, 0, Space4, 0),
			style.Gap(Space5),
		).Children(func() {
			ui.Column().Key(fmt.Sprintf("library-view:%t", a.showTrash)).Style(
				style.Width(style.Fill),
				style.Grow(1),
				style.MinHeight(0),
				style.Gap(Space5),
				motionTabSwap,
			).Children(func() {
				if a.showTrash {
					a.trashGrid(projects)
					return
				}
				if len(projects) == 0 {
					a.libraryEmpty()
					return
				}
				if len(projects) > 2 || strings.TrimSpace(a.librarySearch) != "" {
					ui.Row().Style(style.Width(style.Fill), style.NoShrink(true), style.Gap(Space2), style.Align(style.Center)).Children(func() {
						kit.SearchField(searchSig, "搜索书名或简介…").Style(style.Width(280)).OnChange(func() {
							a.librarySearch = searchSig.Peek()
						})
						ui.Show(func() bool { return strings.TrimSpace(searchSig.Get()) != "" }, func() {
							quietButton("清除").OnClick(func() {
								a.setLibrarySearch("")
							})
						})
					})
				}
				ui.Dynamic(func() {
					query := searchSig.Get()
					a.librarySearch = query
					filtered := a.cachedFilteredProjects(projects, a.showTrash)
					if len(filtered) == 0 {
						ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.Justify(style.Center)).Children(func() {
							emptyState(iconSearch, "没有匹配的书项目", "换个关键词试试，或清除筛选。", "", nil)
						})
						return
					}
					if strings.TrimSpace(query) == "" && len(filtered) > 0 {
						a.shelfHeroCard(filtered[0])
					}
					ruledSectionHead("全部书目", fmt.Sprintf("%d 本", len(filtered)), nil)
					a.shelfGrid(filtered)
				})
			})
		})
	})
}

func (a *App) librarySearchSignal() *ui.Signal[string] {
	if a.librarySearchSig == nil {
		a.librarySearchSig = ui.NewSignal(a.librarySearch)
	}
	return a.librarySearchSig
}

func (a *App) setLibrarySearch(query string) {
	a.librarySearch = query
	a.librarySearchSignal().Set(query)
}

func (a *App) libraryHeader(title, colophon string, trashCount, projectCount int) {
	a.pageWorkbenchHeader(title, colophon, func() {
		label := fmt.Sprintf("回收站 %d", trashCount)
		if a.showTrash {
			label = "返回书架"
		}
		quietButton(label).OnClick(func() {
			a.showTrash = !a.showTrash
			a.invalidateSidebar()
			a.Invalidate()
		})
		quietButton("导入存档").OnClick(func() {
			a.ImportArchive()
		})
		if !a.showTrash && projectCount > 0 {
			quietButton("新建书项目").OnClick(func() {
				a.NewProject("")
			})
		}
	})
}

// shelfRow is how many cards fit side by side in the shelf: never one in a wide
// window, never more than six.
func (a *App) shelfRow() int {
	available := a.contentWidth() - Space6*2
	columns := min(max(int((available+Space5)/(shelfCardWidth+Space5)), 2), 6)
	return columns
}

// shelfGrid lays the books out in rows of whole cards. A grid with a fixed column
// count spreads the leftover space across its columns, which leaves the gaps
// between cards uneven as soon as the last row is short.
func (a *App) shelfGrid(projects []models.Project) {
	c := ui.Current()
	perRow := a.shelfRow()
	rowCount := (len(projects) + perRow - 1) / perRow
	ui.ScrollView().TrackScroll(a.shelfScroll).Scrollbars(false).KeepScrollbars(false).Style(
		style.Width(style.Fill),
		style.Grow(1),
		style.MinHeight(0),
	).Children(func() {
		ui.Dynamic(func() {
			viewH := c.Size().Get().Height
			if viewH <= 0 {
				viewH = 820
			}
			scrollY := max(float32(0), a.shelfScroll.Y())
			firstRow := max(0, int((scrollY-shelfRowHeight)/shelfRowHeight))
			lastRow := min(rowCount, int((scrollY+viewH+shelfRowHeight)/shelfRowHeight)+1)
			if firstRow > lastRow {
				firstRow = lastRow
			}
			ui.Column().Style(style.Width(style.Fill)).Children(func() {
				if firstRow > 0 {
					ui.Box().Style(style.Height(float32(firstRow) * shelfRowHeight))
				}
				for row := firstRow; row < lastRow; row++ {
					start := row * perRow
					end := min(start+perRow, len(projects))
					ui.Row().Key(fmt.Sprintf("shelf-row-%d", row)).Style(
						style.Width(style.Fill),
						style.Padding(0, 0, shelfRowGap, 0),
						style.Gap(Space5),
						style.Align(style.Start),
					).Children(func() {
						for _, project := range projects[start:end] {
							a.libraryCard(project)
						}
					})
				}
				if lastRow < rowCount {
					ui.Box().Style(style.Height(float32(rowCount-lastRow) * shelfRowHeight))
				}
			})
		})
	})
}

// Shelf card geometry, in DIP. A card is a cover with its title beneath it, the
// shape a shelf has on paper, so a library of one book reads as a shelf rather
// than as a page with a hole in it.
const (
	shelfCardWidth        float32 = 168
	shelfCoverWidth       float32 = 144
	shelfCoverHeight      float32 = 192
	shelfCoverThumbWidth  float32 = 48
	shelfCoverThumbHeight float32 = 62
	shelfCaptionHeight    float32 = 17
	// Card = 2*Space2 padding + cover + gap + caption; each grid row adds shelfRowGap.
	shelfCardHeight = 2*Space2 + shelfCoverHeight + Space2 + shelfCaptionHeight
	shelfRowGap     = Space5
	shelfRowHeight  = shelfCardHeight + shelfRowGap
)

func (a *App) libraryContextMenu(target ui.Element, project models.Project) {
	target.PopoverMenu(func(m *ui.Menu) {
		if project.IsTrashed() {
			m.Item("恢复").OnClick(func() {
				a.RestoreProject(project)
			})
			m.Separator()
			m.Item("永久删除").Danger().OnClick(func() {
				a.confirmDeleteProject(project)
			})
			return
		}
		m.Item("继续写").OnClick(func() {
			a.OpenProject(project)
		})
		m.Item("阅读").OnClick(func() {
			a.openProjectTo(project, "/read/"+project.ID)
		})
		m.Item("分支").OnClick(func() {
			a.pushPage("/branches/" + project.ID)
		})
		m.Item("编辑信息").OnClick(func() {
			a.beginBookInfo(project)
		})
		m.Separator()
		// Two ways of taking the book away, grouped because they are file-level
		// operations on a book the author has not opened.
		m.Submenu("导出", func(m *ui.Menu) {
			m.Item("书项目 JSON").OnClick(func() {
				a.exportProject(project)
			})
			m.Item("正文 Markdown").OnClick(func() {
				a.exportProjectBody(project)
			})
		})
		m.Separator()
		m.Item("重置本书…").OnClick(func() {
			a.askConfirm("重置「"+project.Title+"」？", "保留正文与章节，清空档案、剧情、规则与对话。", true, func() {
				a.resetBookState(project)
			})
		})
		m.Item("移到回收站").Danger().OnClick(func() {
			a.TrashProject(project)
		})
	})
}

func filterShelfProjects(projects []models.Project, query string) []models.Project {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return projects
	}
	out := make([]models.Project, 0, len(projects))
	for _, p := range projects {
		if strings.Contains(strings.ToLower(p.Title), q) ||
			strings.Contains(strings.ToLower(p.Synopsis), q) {
			out = append(out, p)
		}
	}
	return out
}

// shelfHeroCard highlights the most recently edited book at the top of the
// shelf with its synopsis, stats, and primary Continue action.
func (a *App) shelfHeroCard(project models.Project) {
	c := ui.Current()
	hero := ui.Row().Style(
		style.Width(style.Fill),
		style.NoShrink(true),
		style.Padding(Space6),
		style.Gap(Space6),
		style.Radius(RadiusSheet),
		style.Align(style.Center),
		deskCardStyle(c),
	)
	hero.Children(func() {
		a.bookCover(project, 84, 116)
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(Space2)).Children(func() {
			ui.Row().Style(style.Gap(Space2), style.Align(style.Center)).Children(func() {
				ui.Text("最近在写").Style(
					style.FontSize(TypeCaptionSize),
					style.FontWeight(600),
					style.MaxLines(1),
					style.TextColor(deskColor(c, func(p palette) style.Color { return p.Accent })),
				)
				ui.Text("·").Style(
					style.FontSize(TypeCaptionSize),
					style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
				)
				ui.Text(shelfSubtitle(project)).Style(
					style.FontSize(TypeCaptionSize),
					style.FontFeatures("tnum"),
					style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
				)
			})
			ui.Text(project.Title).Style(
				style.Font(a.uiFontFamily()),
				pageTitleSizeStyle(c),
				style.LineHeight(TypeTitleLine),
				style.FontWeight(600),
				style.MaxLines(1),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
			)
			if syn := strings.TrimSpace(project.Synopsis); syn != "" {
				ui.Text(preview(syn, 90)).Style(
					style.FontSize(TypeSmallSize),
					style.MaxLines(2),
					style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
				)
			}
		})
		ui.Row().Style(style.Gap(Space2), style.Align(style.Center)).Children(func() {
			quietButton("阅读").OnClick(func() {
				a.openProjectTo(project, "/read/"+project.ID)
			})
			primaryButton("继续写").OnClick(func() {
				a.OpenProject(project)
			})
		})
	})
}

func (a *App) libraryCard(project models.Project) {
	c := ui.Current()
	card := clickableBase().Key(project.ID).Label(project.Title).Style(
		style.Width(shelfCardWidth),
		style.Padding(Space2),
		style.Gap(Space2),
		style.Radius(RadiusSheet),
		style.Background(style.Transparent),
		style.Pressed(style.Scale(0.98)),
		motionSurface,
		deskStyle(c, func(p palette) style.Attr {
			return style.Hover(style.Background(p.Hover))
		}),
	)
	a.libraryContextMenu(card, project)
	card.Children(func() {
		// The card stacks the cover over the title. The old layout kept the button's row
		// direction, so a 144-DIP cover left the title a sliver beside it.
		ui.Column().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Start)).Children(func() {
			ui.Box().Style(style.Width(shelfCoverWidth), style.Height(shelfCoverHeight)).Children(func() {
				a.bookCover(project, shelfCoverWidth, shelfCoverHeight)
				ui.Box().Style(
					style.Position(style.Absolute),
					style.Right(Space2),
					style.Bottom(Space2),
					style.Padding(2, Space2),
					style.Radius(RadiusPill),
					style.Background(deskColor(c, func(p palette) style.Color { return p.Sheet.Alpha(0.92) })),
					style.BorderWidth(1),
					style.BorderColor(deskColor(c, func(p palette) style.Color { return p.Rule })),
					style.Opacity(0),
					style.GroupHover(style.Opacity(1)),
					motionOverlay,
				).Children(func() {
					ui.Text("继续写").Style(
						style.FontSize(TypeCaptionSize),
						style.FontWeight(600),
						style.TextColor(deskColor(c, func(p palette) style.Color { return p.Accent })),
					)
				})
			})
			ui.Column().Style(style.Width(shelfCoverWidth), style.Gap(Space1)).Children(func() {
				// The title is printed on the cover, so only the size and date sit here.
				ui.Text(shelfSubtitle(project)).Style(
					style.FontSize(TypeCaptionSize),
					style.LineHeight(TypeCaptionLine),
					style.MaxLines(1),
					style.FontFeatures("tnum"),
					style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
				)
			})
		})
	})
	card.OnClick(func() {
		a.OpenProject(project)
	})
}

func (a *App) trashGrid(projects []models.Project) {
	c := ui.Current()
	if len(projects) == 0 {
		cardMaterial().Style(style.Width(style.Fill)).Children(func() {
			emptyState(iconTrash, "回收站是空的", "被移入回收站的书会留在这里。", "", nil)
		})
		return
	}
	const (
		trashCellMinWidth float32 = 380
		trashCellHeight   float32 = 92
	)
	ui.GridView(
		projects,
		func(project models.Project) string { return project.ID },
		func(project models.Project, _ ui.ListRow) {
			row := ui.Row().Style(
				style.Width(style.Fill),
				style.Height(style.Fill),
				style.Padding(Space2, Space3),
				style.Gap(Space3),
				style.Radius(RadiusControl),
				style.Align(style.Center),
				motionPress,
				deskStyle(c, func(p palette) style.Attr {
					return style.Of(
						style.Background(p.Sheet),
						style.BorderWidth(1),
						style.BorderColor(p.Rule),
						style.Hover(style.Background(p.Hover), style.BorderColor(p.Edge)),
					)
				}),
			)
			row.Children(func() {
				a.bookCover(project, shelfCoverThumbWidth, shelfCoverThumbHeight)
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
					ui.Text(project.Title).Style(style.FontSize(TypeUISize), style.FontWeight(600), style.MaxLines(1))
					ui.Text(shelfSubtitle(project)).Style(
						style.FontSize(TypeCaptionSize),
						style.MaxLines(1),
						style.FontFeatures("tnum"),
						style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
					)
				})
				textAction("恢复").OnClick(func() {
					a.RestoreProject(project)
				})
				dangerAction("彻底删除").OnClick(func() {
					a.confirmDeleteProject(project)
				})
			})
		}).CellSize(trashCellMinWidth, trashCellHeight).Style(style.Gap(Space3), style.Grow(1), style.MinHeight(0))
}

func (a *App) confirmDeleteProject(project models.Project) {
	a.confirmDelete("彻底删除「"+project.Title+"」？", func() {
		a.DeleteProjectForever(project)
	},
	)
}

func (a *App) libraryEmpty() {
	cardMaterial().Style(style.Width(style.Fill)).Children(func() {
		emptyState(iconBookShelf, "还没有书项目",
			"新建一本，或导入已有的书项目存档。", "新建书项目", func() {
				a.NewProject("")
			})
	})
}

// bookCover draws a book's cover as a rounded rectangle: its image when it has
// one, otherwise the gradient with one default book mark and the title under it.
// Tiles under 64 DIP are too small for text and carry the mark alone.
func (a *App) bookCover(project models.Project, width, height float32) {
	c := ui.Current()
	radius := RadiusControl
	if width < 64 {
		radius = RadiusTight
	}
	if source := a.projectCoverSource(project); source != nil {
		ui.Image(func() ui.ImageSource { return source }).Fit(ui.Cover).Style(
			style.Width(width),
			style.Height(height),
			style.Radius(radius),
		)
		return
	}
	hue := a.projectHue(project.ID)
	ink := deskColor(c, func(p palette) style.Color {
		_, _, ink, _ := design.CoverStyle(p, hue)
		return ink
	})
	cover := ui.Box().Style(
		style.Width(width),
		style.Height(height),
		style.Radius(radius),
		style.Overflow(style.Clip),
		deskStyle(c, func(p palette) style.Attr {
			top, bottom, _, edge := design.CoverStyle(p, hue)
			return style.Of(
				ui.GradientFill(ui.LinearGradient{
					Angle: 155,
					Oklab: true,
					Stops: []ui.GradientStop{
						{Color: top, At: 0},
						{Color: top.Mix(bottom, 0.45), At: 0.5},
						{Color: bottom, At: 1},
					},
				}),
				style.BorderWidth(1),
				style.BorderColor(edge),
			)
		}),
	)
	cover.Children(func() {
		if width >= 64 {
			// Soft upper-left paper sheen using Oklab radial gradient.
			ui.Box().Style(
				absoluteFillStyle,
				ui.GradientFill(ui.RadialGradient{
					Center: ui.Point{X: 0.25, Y: 0.2},
					Oklab:  true,
					Stops: []ui.GradientStop{
						{Color: style.RGBA(255, 255, 255, 0.10), At: 0},
						{Color: style.Transparent, At: 1},
					},
				}),
			).PassThrough(true)
		}
		if width < 64 {
			mark := width * 0.62
			ui.Box().Style(centerFillStyle).Children(func() {
				ui.Icon(iconCoverBook).Style(style.Width(mark), style.Height(mark), style.TextColor(ink))
			})
			return
		}
		mark := min(float32(40), width*0.3)
		ui.Column().Style(
			centerFillStyle,
			style.Padding(Space3),
			style.Gap(Space3),
		).Children(func() {
			ui.Icon(iconCoverBook).Style(style.Width(mark), style.Height(mark), style.TextColor(ink))
			ui.Text(strings.TrimSpace(project.Title)).Style(
				style.FontSize(TypeSmallSize),
				style.LineHeight(TypeSmallLine),
				style.FontWeight(600),
				style.TextColor(ink),
				style.TextAlign(style.Center),
				style.MaxLines(3),
				style.Width(style.Fill),
			)
		})
	})
}
