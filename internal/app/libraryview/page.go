// Package libraryview renders the shelf dashboard: the hero card, the
// virtualized cover grid, the trash grid and the book context menu.
package libraryview

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
	"frthink/internal/textutil"
)

// Source provides the shelf page's visible projects and cover layout.
type Source interface {
	FilteredProjects() []models.Project
	GridColumns() int
	ProjectCover(models.Project) Cover
}

// NavigationActions handles page-level navigation and creation actions.
type NavigationActions interface {
	ToggleTrash()
	ImportArchive()
	CreateProject()
	OpenProject(models.Project)
	ReadProject(models.Project)
	OpenBranches(models.Project)
	EditInfo(models.Project)
}

// BookActions handles per-book operations on shelf cards.
type BookActions interface {
	ExportJSON(models.Project)
	ExportMarkdown(models.Project)
	ResetProject(models.Project)
	TrashProject(models.Project)
	RestoreProject(models.Project)
	RequestDeleteProject(models.Project)
}

// Props describes everything the shelf page needs from its owner.
type Props struct {
	UIFont       *ui.Signal[string]
	ContentWidth float32
	ShowTrash    bool
	TrashCount   int
	Projects     []models.Project
	ProjectsRev  uint64
	CoverRev     *ui.Signal[uint64]
	Search       *ui.Signal[string]
	Scroll       *ui.ScrollState

	Source Source
	Nav    NavigationActions
	Books  BookActions
}

// Render draws the shelf dashboard: the page title, one quiet summary line and
// a grid of covers. The same grid switches to the trash.
func Render(p Props) {
	title := "书架"
	if p.ShowTrash {
		title = "回收站"
	}
	colophon := shelfColophon(p.Projects)

	ui.Column().Style(kit.FillAreaStyle).Children(func() {
		header(p, title, colophon)
		ui.Column().Style(
			style.Width(p.ContentWidth),
			style.AlignSelf(style.Center),
			style.Height(style.Fill),
			style.MinHeight(0),
			style.Padding(design.Space5, 0, design.Space4, 0),
			style.Gap(design.Space5),
		).Children(func() {
			ui.Column().Key(fmt.Sprintf("library-view:%t", p.ShowTrash)).Style(
				style.Width(style.Fill),
				style.Grow(1),
				style.MinHeight(0),
				style.Gap(design.Space5),
				kit.MotionTabSwap,
			).Children(func() {
				shelfContent(p)
			})
		})
	})
}

func shelfColophon(projects []models.Project) string {
	total := 0
	for _, project := range projects {
		if project.BodyCharacterCount != nil {
			total += *project.BodyCharacterCount
		}
	}
	colophon := fmt.Sprintf("%d 本书 · %s 字", len(projects), textutil.FormatCount(total))
	if len(projects) > 0 {
		colophon += " · 最近 " + projects[0].UpdatedAt.Format("01-02 15:04")
	}
	return colophon
}

func shelfContent(p Props) {
	if p.ShowTrash {
		trashGrid(p)
		return
	}
	if len(p.Projects) == 0 {
		emptyState(p)
		return
	}
	if len(p.Projects) > 2 || strings.TrimSpace(p.Search.Peek()) != "" {
		shelfSearchRow(p)
	}
	ui.Dynamic(func() {
		query := p.Search.Get()
		filtered := p.Source.FilteredProjects()
		if len(filtered) == 0 {
			renderNoSearchMatches()
			return
		}
		if strings.TrimSpace(query) == "" {
			heroCard(p, filtered[0])
		}
		ruledSectionHead("全部书目", fmt.Sprintf("%d 本", len(filtered)))
		grid(p, filtered)
	})
}

func shelfSearchRow(p Props) {
	ui.Row().Style(style.Width(style.Fill), style.NoShrink(true), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
		kit.SearchField(p.Search, "搜索书名或简介…").Style(style.Width(280))
		ui.Show(func() bool { return strings.TrimSpace(p.Search.Get()) != "" }, func() {
			kit.QuietButton("清除").OnClick(func() {
				p.Search.Set("")
			})
		})
	})
}

func renderNoSearchMatches() {
	ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.Justify(style.Center)).Children(func() {
		kit.EmptyState(kit.IconSearch, "没有匹配的书项目", "换个关键词试试，或清除筛选。", "", nil)
	})
}

func header(p Props, title, colophon string) {
	kit.WorkbenchTopBar(func() {
		kit.WorkbenchHeading(p.UIFont, title, colophon)
		kit.WorkbenchActions(func() {
			label := fmt.Sprintf("回收站 %d", p.TrashCount)
			if p.ShowTrash {
				label = "返回书架"
			}
			kit.QuietButton(label).OnClick(func() {
				p.Nav.ToggleTrash()
			})
			kit.QuietButton("导入存档").OnClick(func() {
				p.Nav.ImportArchive()
			})
			if !p.ShowTrash && len(p.Projects) > 0 {
				kit.QuietButton("新建书项目").OnClick(func() {
					p.Nav.CreateProject()
				})
			}
		})
	})
}

// columnCount is how many cards fit side by side in the shelf: never one in a
// wide window, never more than six.
func columnCount(p Props) int {
	return p.Source.GridColumns()
}

// gridWindow bounds the rows built for one scroll position. Equal windows keep
// the grid mounted, so scrolling inside a row never tears down its cards.
type gridWindow struct {
	firstRow int
	lastRow  int
	perRow   int
	revision uint64
	coverRev uint64
}

// grid lays the books out in rows of whole cards. A grid with a fixed
// column count spreads the leftover space across its columns, which leaves the
// gaps between cards uneven as soon as the last row is short.
func grid(p Props, projects []models.Project) {
	c := ui.Current()
	revision := p.ProjectsRev
	shelf := shelfGrid{props: p, projects: projects}
	ui.ScrollView().TrackScroll(p.Scroll).Scrollbars(false).KeepScrollbars(false).Style(
		style.Width(style.Fill),
		style.Grow(1),
		style.MinHeight(0),
	).Children(func() {
		ui.DynamicOn(func() gridWindow {
			return shelf.windowFor(c, revision)
		}, func(window gridWindow) {
			shelf.withWindow(window).renderRows()
		})
	})
}

type shelfGrid struct {
	props    Props
	projects []models.Project
	window   gridWindow
}

func (g shelfGrid) windowFor(c *ui.Context, revision uint64) gridWindow {
	viewHeight := c.Size().Get().Height
	if viewHeight <= 0 {
		viewHeight = 820
	}
	perRow := columnCount(g.props)
	rowCount := (len(g.projects) + perRow - 1) / perRow
	scrollY := max(float32(0), g.props.Scroll.Y())
	firstRow := max(0, int((scrollY-RowHeight)/RowHeight))
	lastRow := min(rowCount, int((scrollY+viewHeight+RowHeight)/RowHeight)+1)
	if firstRow > lastRow {
		firstRow = lastRow
	}
	coverRev := g.props.CoverRev.Get()
	return gridWindow{firstRow: firstRow, lastRow: lastRow, perRow: perRow, revision: revision, coverRev: coverRev}
}

func (g shelfGrid) withWindow(window gridWindow) shelfGrid {
	g.window = window
	return g
}

func (g shelfGrid) renderRows() {
	rowCount := (len(g.projects) + g.window.perRow - 1) / g.window.perRow
	ui.Column().Style(style.Width(style.Fill)).Children(func() {
		if g.window.firstRow > 0 {
			ui.Box().Style(style.Height(float32(g.window.firstRow) * RowHeight))
		}
		for row := g.window.firstRow; row < g.window.lastRow; row++ {
			g.renderRow(row)
		}
		if g.window.lastRow < rowCount {
			ui.Box().Style(style.Height(float32(rowCount-g.window.lastRow) * RowHeight))
		}
	})
}

func (g shelfGrid) renderRow(row int) {
	start := row * g.window.perRow
	end := min(start+g.window.perRow, len(g.projects))
	ui.Row().Key(fmt.Sprintf("shelf-row-%d", row)).Style(
		style.Width(style.Fill),
		style.Padding(0, 0, RowGap, 0),
		style.Gap(design.Space5),
		style.Align(style.Start),
	).Children(func() {
		ui.For(g.projects[start:end], func(project models.Project) string { return project.ID }, func(project models.Project) {
			bookCard(g.props, project)
		})
	})
}

func trashGrid(p Props) {
	c := ui.Current()
	if len(p.Projects) == 0 {
		kit.CardMaterial().Style(style.Width(style.Fill)).Children(func() {
			kit.EmptyState(kit.IconTrash, "回收站是空的", "被移入回收站的书会留在这里。", "", nil)
		})
		return
	}
	const (
		trashCellMinWidth float32 = 380
		trashCellHeight   float32 = 92
	)
	ui.GridView(
		p.Projects,
		func(project models.Project) string { return project.ID },
		func(project models.Project, _ ui.ListRow) {
			row := ui.Row().Style(
				style.Width(style.Fill),
				style.Height(style.Fill),
				style.Padding(design.Space2, design.Space3),
				style.Gap(design.Space3),
				style.Radius(design.RadiusControl),
				style.Align(style.Center),
				kit.MotionPress,
				kit.DeskStyle(c, func(p design.Palette) style.Attr {
					return style.Of(
						style.Background(p.Sheet),
						style.BorderWidth(1),
						style.BorderColor(p.Rule),
						style.Hover(style.Background(p.Hover), style.BorderColor(p.Edge)),
					)
				}),
			)
			row.Children(func() {
				BookCover(project, coverFor(p, project), CoverThumbWidth, CoverThumbHeight)
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
					ui.Text(project.Title).Style(style.FontSize(design.TypeUISize), style.FontWeight(600), style.MaxLines(1))
					ui.Text(bookSubtitle(project)).Style(
						style.FontSize(design.TypeCaptionSize),
						style.MaxLines(1),
						style.FontFeatures("tnum"),
						style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
					)
				})
				kit.TextAction("恢复").OnClick(func() {
					p.Books.RestoreProject(project)
				})
				kit.DangerAction("彻底删除").OnClick(func() {
					p.Books.RequestDeleteProject(project)
				})
			})
		}).CellSize(trashCellMinWidth, trashCellHeight).Style(style.Gap(design.Space3), style.Grow(1), style.MinHeight(0))
}

func emptyState(p Props) {
	kit.CardMaterial().Style(style.Width(style.Fill)).Children(func() {
		kit.EmptyState(kit.IconBookShelf, "还没有书项目",
			"新建一本，或导入已有的书项目存档。", "新建书项目", func() {
				p.Nav.CreateProject()
			})
	})
}

func ruledSectionHead(title, count string) {
	c := ui.Current()
	ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
			ui.Text(title).Style(style.FontSize(design.TypeHeadingSize), style.FontWeight(600), style.MaxLines(1), style.NoShrink(true))
			if count != "" {
				kit.StatusPill(count, kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted }))
			}
			ui.Spacer().Style(style.Grow(1))
		})
		ui.Box().Style(
			style.Width(style.Fill),
			style.Height(1),
			style.Background(kit.DeskColor(c, func(p design.Palette) style.Color { return p.RuleMid })),
		)
	})
}
