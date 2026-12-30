// Package libraryview renders the shelf dashboard: the hero card, the
// virtualized cover grid, the trash grid and the book context menu.
package libraryview

import (
	"fmt"
	"math"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
	"frthink/internal/textutil"
)

// Props describes everything the shelf page needs from its owner.
type Props struct {
	UIFont       string
	ContentWidth float32
	ShowTrash    bool
	TrashCount   int
	Projects     []models.Project
	ProjectsRev  uint64
	CoverRev     *ui.Signal[uint64]
	Search       *ui.Signal[string]
	Scroll       *ui.ScrollState
	Filtered     func() []models.Project
	Columns      func() int
	Cover        func(models.Project) Cover

	OnToggleTrash    func()
	OnImport         func()
	OnNewProject     func()
	OnOpen           func(models.Project)
	OnRead           func(models.Project)
	OnBranches       func(models.Project)
	OnEditInfo       func(models.Project)
	OnExportJSON     func(models.Project)
	OnExportMarkdown func(models.Project)
	OnReset          func(models.Project)
	OnTrash          func(models.Project)
	OnRestore        func(models.Project)
	OnDeleteForever  func(models.Project)
}

// Render draws the shelf dashboard: the page title, one quiet summary line and
// a grid of covers. The same grid switches to the trash.
func Render(p Props) {
	if p.UIFont == "" {
		p.UIFont = design.FontFamily
	}
	if p.Search == nil {
		p.Search = ui.NewSignal("")
	}
	if p.Scroll == nil {
		p.Scroll = ui.NewScrollState()
	}
	if p.Filtered == nil {
		projects := p.Projects
		p.Filtered = func() []models.Project { return projects }
	}
	title := "书架"
	if p.ShowTrash {
		title = "回收站"
	}
	total := 0
	for _, project := range p.Projects {
		if project.BodyCharacterCount != nil {
			total += *project.BodyCharacterCount
		}
	}
	colophon := fmt.Sprintf("%d 本书 · %s 字", len(p.Projects), textutil.FormatCount(total))
	if len(p.Projects) > 0 {
		colophon += " · 最近 " + p.Projects[0].UpdatedAt.Format("01-02 15:04")
	}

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
				if p.ShowTrash {
					trashGrid(p)
					return
				}
				if len(p.Projects) == 0 {
					emptyState(p)
					return
				}
				if len(p.Projects) > 2 || strings.TrimSpace(p.Search.Peek()) != "" {
					ui.Row().Style(style.Width(style.Fill), style.NoShrink(true), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
						kit.SearchField(p.Search, "搜索书名或简介…").Style(style.Width(280))
						ui.Show(func() bool { return strings.TrimSpace(p.Search.Get()) != "" }, func() {
							kit.QuietButton("清除").OnClick(func() {
								p.Search.Set("")
							})
						})
					})
				}
				ui.Dynamic(func() {
					query := p.Search.Get()
					filtered := p.Filtered()
					if len(filtered) == 0 {
						ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.Justify(style.Center)).Children(func() {
							kit.EmptyState(kit.IconSearch, "没有匹配的书项目", "换个关键词试试，或清除筛选。", "", nil)
						})
						return
					}
					if strings.TrimSpace(query) == "" {
						heroCard(p, filtered[0])
					}
					ruledSectionHead("全部书目", fmt.Sprintf("%d 本", len(filtered)))
					grid(p, filtered)
				})
			})
		})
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
				if p.OnToggleTrash != nil {
					p.OnToggleTrash()
				}
			})
			kit.QuietButton("导入存档").OnClick(func() {
				if p.OnImport != nil {
					p.OnImport()
				}
			})
			if !p.ShowTrash && len(p.Projects) > 0 {
				kit.QuietButton("新建书项目").OnClick(func() {
					if p.OnNewProject != nil {
						p.OnNewProject()
					}
				})
			}
		})
	})
}

// columnCount is how many cards fit side by side in the shelf: never one in a
// wide window, never more than six.
func columnCount(p Props) int {
	if p.Columns != nil {
		return p.Columns()
	}
	available := p.ContentWidth - design.Space6*2
	return min(max(int((available+design.Space5)/(CardWidth+design.Space5)), 2), 6)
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
	ui.ScrollView().TrackScroll(p.Scroll).Scrollbars(false).KeepScrollbars(false).Style(
		style.Width(style.Fill),
		style.Grow(1),
		style.MinHeight(0),
	).Children(func() {
		ui.DynamicOn(func() gridWindow {
			viewHeight := c.Size().Get().Height
			if viewHeight <= 0 {
				viewHeight = 820
			}
			perRow := columnCount(p)
			rowCount := (len(projects) + perRow - 1) / perRow
			scrollY := max(float32(0), p.Scroll.Y())
			firstRow := max(0, int((scrollY-RowHeight)/RowHeight))
			lastRow := min(rowCount, int((scrollY+viewHeight+RowHeight)/RowHeight)+1)
			if firstRow > lastRow {
				firstRow = lastRow
			}
			var coverRev uint64
			if p.CoverRev != nil {
				coverRev = p.CoverRev.Get()
			}
			return gridWindow{firstRow: firstRow, lastRow: lastRow, perRow: perRow, revision: revision, coverRev: coverRev}
		}, func(window gridWindow) {
			rowCount := (len(projects) + window.perRow - 1) / window.perRow
			ui.Column().Style(style.Width(style.Fill)).Children(func() {
				if window.firstRow > 0 {
					ui.Box().Style(style.Height(float32(window.firstRow) * RowHeight))
				}
				for row := window.firstRow; row < window.lastRow; row++ {
					start := row * window.perRow
					end := min(start+window.perRow, len(projects))
					ui.Row().Key(fmt.Sprintf("shelf-row-%d", row)).Style(
						style.Width(style.Fill),
						style.Padding(0, 0, RowGap, 0),
						style.Gap(design.Space5),
						style.Align(style.Start),
					).Children(func() {
						ui.For(projects[start:end], func(project models.Project) string { return project.ID }, func(project models.Project) {
							bookCard(p, project)
						})
					})
				}
				if window.lastRow < rowCount {
					ui.Box().Style(style.Height(float32(rowCount-window.lastRow) * RowHeight))
				}
			})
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
					if p.OnRestore != nil {
						p.OnRestore(project)
					}
				})
				kit.DangerAction("彻底删除").OnClick(func() {
					if p.OnDeleteForever != nil {
						p.OnDeleteForever(project)
					}
				})
			})
		}).CellSize(trashCellMinWidth, trashCellHeight).Style(style.Gap(design.Space3), style.Grow(1), style.MinHeight(0))
}

func emptyState(p Props) {
	kit.CardMaterial().Style(style.Width(style.Fill)).Children(func() {
		kit.EmptyState(kit.IconBookShelf, "还没有书项目",
			"新建一本，或导入已有的书项目存档。", "新建书项目", func() {
				if p.OnNewProject != nil {
					p.OnNewProject()
				}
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

const (
	titleCompactWidth float32 = 1200
	titleWideWidth    float32 = 1440
)

func fluidSize(width, minWidth, maxWidth, minSize, maxSize float32) float32 {
	if width <= minWidth {
		return minSize
	}
	if width >= maxWidth {
		return maxSize
	}
	ratio := (width - minWidth) / (maxWidth - minWidth)
	size := minSize + (maxSize-minSize)*ratio
	return float32(math.Round(float64(size)*2)) / 2
}

func pageTitleSizeStyle(c *ui.Context) style.Attr {
	return kit.SizeStyle(c, func(size ui.Size) style.Attr {
		return style.FontSize(fluidSize(size.Width, titleCompactWidth, titleWideWidth, 24, 28))
	})
}
