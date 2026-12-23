// Package libraryview renders the shelf dashboard: the hero card, the
// virtualized cover grid, the trash grid and the book context menu.
package libraryview

import (
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
)

// Cover holds the artwork for one book card: a decoded image when the owner
// has one, otherwise the hue used to draw the placeholder cloth cover.
type Cover struct {
	Source ui.ImageSource
	Hue    float64
}

// Props describes everything the shelf page needs from its owner.
type Props struct {
	UIFont       string
	ContentWidth float32
	ShowTrash    bool
	TrashCount   int
	Projects     []models.Project
	ProjectsRev  uint64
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

// Shelf card geometry, in DIP. A card is a cover with its title beneath it, the
// shape a shelf has on paper, so a library of one book reads as a shelf rather
// than as a page with a hole in it.
const (
	CardWidth        float32 = 168
	CoverWidth       float32 = 144
	CoverHeight      float32 = 192
	CoverThumbWidth  float32 = 48
	CoverThumbHeight float32 = 62
	captionHeight    float32 = 17
	// Card = 2*Space2 padding + cover + gap + caption; each grid row adds RowGap.
	CardHeight = 2*design.Space2 + CoverHeight + design.Space2 + captionHeight
	RowGap     = design.Space5
	RowHeight  = CardHeight + RowGap
)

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
	colophon := fmt.Sprintf("%d 本书 · %s 字", len(p.Projects), formatCount(total))
	if len(p.Projects) > 0 {
		colophon += " · 最近 " + p.Projects[0].UpdatedAt.Format("01-02 15:04")
	}

	ui.Column().Style(kit.FillAreaStyle).Children(func() {
		libraryHeader(p, title, colophon)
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
					libraryEmpty(p)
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
					if strings.TrimSpace(query) == "" && len(filtered) > 0 {
						shelfHeroCard(p, filtered[0])
					}
					ruledSectionHead("全部书目", fmt.Sprintf("%d 本", len(filtered)))
					shelfGrid(p, filtered)
				})
			})
		})
	})
}

func libraryHeader(p Props, title, colophon string) {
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

// shelfRow is how many cards fit side by side in the shelf: never one in a wide
// window, never more than six.
func shelfRow(p Props) int {
	if p.Columns != nil {
		return p.Columns()
	}
	available := p.ContentWidth - design.Space6*2
	return min(max(int((available+design.Space5)/(CardWidth+design.Space5)), 2), 6)
}

// shelfGridWindow bounds the rows built for one scroll position. Equal windows
// keep the grid mounted, so scrolling inside a row never tears down its cards.
type shelfGridWindow struct {
	firstRow int
	lastRow  int
	perRow   int
	rev      uint64
}

// shelfGrid lays the books out in rows of whole cards. A grid with a fixed
// column count spreads the leftover space across its columns, which leaves the
// gaps between cards uneven as soon as the last row is short.
func shelfGrid(p Props, projects []models.Project) {
	c := ui.Current()
	rev := p.ProjectsRev
	ui.ScrollView().TrackScroll(p.Scroll).Scrollbars(false).KeepScrollbars(false).Style(
		style.Width(style.Fill),
		style.Grow(1),
		style.MinHeight(0),
	).Children(func() {
		ui.DynamicOn(func() shelfGridWindow {
			viewH := c.Size().Get().Height
			if viewH <= 0 {
				viewH = 820
			}
			perRow := shelfRow(p)
			rowCount := (len(projects) + perRow - 1) / perRow
			scrollY := max(float32(0), p.Scroll.Y())
			firstRow := max(0, int((scrollY-RowHeight)/RowHeight))
			lastRow := min(rowCount, int((scrollY+viewH+RowHeight)/RowHeight)+1)
			if firstRow > lastRow {
				firstRow = lastRow
			}
			return shelfGridWindow{firstRow: firstRow, lastRow: lastRow, perRow: perRow, rev: rev}
		}, func(window shelfGridWindow) {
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
						for _, project := range projects[start:end] {
							libraryCard(p, project)
						}
					})
				}
				if window.lastRow < rowCount {
					ui.Box().Style(style.Height(float32(rowCount-window.lastRow) * RowHeight))
				}
			})
		})
	})
}

func libraryContextMenu(p Props, target ui.Element, project models.Project) {
	target.PopoverMenu(func(m *ui.Menu) {
		if project.IsTrashed() {
			m.Item("恢复").OnClick(func() {
				if p.OnRestore != nil {
					p.OnRestore(project)
				}
			})
			m.Separator()
			m.Item("永久删除").Danger().OnClick(func() {
				if p.OnDeleteForever != nil {
					p.OnDeleteForever(project)
				}
			})
			return
		}
		m.Item("继续写").OnClick(func() {
			if p.OnOpen != nil {
				p.OnOpen(project)
			}
		})
		m.Item("阅读").OnClick(func() {
			if p.OnRead != nil {
				p.OnRead(project)
			}
		})
		m.Item("分支").OnClick(func() {
			if p.OnBranches != nil {
				p.OnBranches(project)
			}
		})
		m.Item("编辑信息").OnClick(func() {
			if p.OnEditInfo != nil {
				p.OnEditInfo(project)
			}
		})
		m.Separator()
		// Two ways of taking the book away, grouped because they are file-level
		// operations on a book the author has not opened.
		m.Submenu("导出", func(m *ui.Menu) {
			m.Item("书项目 JSON").OnClick(func() {
				if p.OnExportJSON != nil {
					p.OnExportJSON(project)
				}
			})
			m.Item("正文 Markdown").OnClick(func() {
				if p.OnExportMarkdown != nil {
					p.OnExportMarkdown(project)
				}
			})
		})
		m.Separator()
		m.Item("重置本书…").OnClick(func() {
			if p.OnReset != nil {
				p.OnReset(project)
			}
		})
		m.Item("移到回收站").Danger().OnClick(func() {
			if p.OnTrash != nil {
				p.OnTrash(project)
			}
		})
	})
}

// shelfHeroCard highlights the most recently edited book at the top of the
// shelf with its synopsis, stats, and primary Continue action.
func shelfHeroCard(p Props, project models.Project) {
	c := ui.Current()
	hero := ui.Row().Style(
		style.Width(style.Fill),
		style.NoShrink(true),
		style.Padding(design.Space6),
		style.Gap(design.Space6),
		style.Radius(design.RadiusSheet),
		style.Align(style.Center),
		kit.DeskCardStyle(c),
	)
	hero.Children(func() {
		BookCover(project, coverFor(p, project), 84, 116)
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(design.Space2)).Children(func() {
			ui.Row().Style(style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
				ui.Text("最近在写").Style(
					style.FontSize(design.TypeCaptionSize),
					style.FontWeight(600),
					style.MaxLines(1),
					style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.Accent })),
				)
				ui.Text("·").Style(
					style.FontSize(design.TypeCaptionSize),
					style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkTertiary })),
				)
				ui.Text(shelfSubtitle(project)).Style(
					style.FontSize(design.TypeCaptionSize),
					style.FontFeatures("tnum"),
					style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkTertiary })),
				)
			})
			ui.Text(project.Title).Style(
				style.Font(p.UIFont),
				pageTitleSizeStyle(c),
				style.LineHeight(design.TypeTitleLine),
				style.FontWeight(600),
				style.MaxLines(1),
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.Ink })),
			)
			if syn := strings.TrimSpace(project.Synopsis); syn != "" {
				ui.Text(preview(syn, 90)).Style(
					style.FontSize(design.TypeSmallSize),
					style.MaxLines(2),
					style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
				)
			}
		})
		ui.Row().Style(style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
			kit.QuietButton("阅读").OnClick(func() {
				if p.OnRead != nil {
					p.OnRead(project)
				}
			})
			kit.PrimaryButton("继续写").OnClick(func() {
				if p.OnOpen != nil {
					p.OnOpen(project)
				}
			})
		})
	})
}

func libraryCard(p Props, project models.Project) {
	c := ui.Current()
	card := kit.Clickable().Key(project.ID).Label(project.Title).Style(
		style.Width(CardWidth),
		style.Padding(design.Space2),
		style.Gap(design.Space2),
		style.Radius(design.RadiusSheet),
		style.Background(style.Transparent),
		style.Pressed(style.Scale(0.98)),
		kit.MotionSurface,
		kit.DeskStyle(c, func(p design.Palette) style.Attr {
			return style.Hover(style.Background(p.Hover))
		}),
	)
	libraryContextMenu(p, card, project)
	card.Children(func() {
		// The card stacks the cover over the title. The old layout kept the button's row
		// direction, so a 144-DIP cover left the title a sliver beside it.
		ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Start)).Children(func() {
			ui.Box().Style(style.Width(CoverWidth), style.Height(CoverHeight)).Children(func() {
				BookCover(project, coverFor(p, project), CoverWidth, CoverHeight)
				ui.Box().Style(
					style.Position(style.Absolute),
					style.Right(design.Space2),
					style.Bottom(design.Space2),
					style.Padding(2, design.Space2),
					style.Radius(design.RadiusPill),
					style.Background(kit.DeskColor(c, func(p design.Palette) style.Color { return p.Sheet.Alpha(0.92) })),
					style.BorderWidth(1),
					style.BorderColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.Rule })),
					style.Opacity(0),
					style.GroupHover(style.Opacity(1)),
					kit.MotionOverlay,
				).Children(func() {
					ui.Text("继续写").Style(
						style.FontSize(design.TypeCaptionSize),
						style.FontWeight(600),
						style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.Accent })),
					)
				})
			})
			ui.Column().Style(style.Width(CoverWidth), style.Gap(design.Space1)).Children(func() {
				// The title is printed on the cover, so only the size and date sit here.
				ui.Text(shelfSubtitle(project)).Style(
					style.FontSize(design.TypeCaptionSize),
					style.LineHeight(design.TypeCaptionLine),
					style.MaxLines(1),
					style.FontFeatures("tnum"),
					style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkTertiary })),
				)
			})
		})
	})
	card.OnClick(func() {
		if p.OnOpen != nil {
			p.OnOpen(project)
		}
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
					ui.Text(shelfSubtitle(project)).Style(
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

func libraryEmpty(p Props) {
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

func coverFor(p Props, project models.Project) Cover {
	if p.Cover != nil {
		return p.Cover(project)
	}
	return Cover{Hue: design.CoverHue(project.ID, nil)}
}

// BookCover draws a book's cover as a rounded rectangle: its image when it has
// one, otherwise the gradient with one default book mark and the title under it.
// Tiles under 64 DIP are too small for text and carry the mark alone.
func BookCover(project models.Project, cover Cover, width, height float32) {
	c := ui.Current()
	radius := design.RadiusControl
	if width < 64 {
		radius = design.RadiusTight
	}
	if cover.Source != nil {
		ui.Image(func() ui.ImageSource { return cover.Source }).Fit(ui.Cover).Style(
			style.Width(width),
			style.Height(height),
			style.Radius(radius),
		)
		return
	}
	hue := cover.Hue
	ink := kit.DeskColor(c, func(p design.Palette) style.Color {
		_, _, ink, _ := design.CoverStyle(p, hue)
		return ink
	})
	box := ui.Box().Style(
		style.Width(width),
		style.Height(height),
		style.Radius(radius),
		style.Overflow(style.Clip),
		kit.DeskStyle(c, func(p design.Palette) style.Attr {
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
	box.Children(func() {
		if width >= 64 {
			// Soft upper-left paper sheen using Oklab radial gradient.
			ui.Box().Style(
				kit.AbsoluteFillStyle,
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
			ui.Box().Style(kit.CenterFillStyle).Children(func() {
				ui.Icon(kit.IconCoverBook).Style(style.Width(mark), style.Height(mark), style.TextColor(ink))
			})
			return
		}
		mark := min(float32(40), width*0.3)
		ui.Column().Style(
			kit.CenterFillStyle,
			style.Padding(design.Space3),
			style.Gap(design.Space3),
		).Children(func() {
			ui.Icon(kit.IconCoverBook).Style(style.Width(mark), style.Height(mark), style.TextColor(ink))
			ui.Text(strings.TrimSpace(project.Title)).Style(
				style.FontSize(design.TypeSmallSize),
				style.LineHeight(design.TypeSmallLine),
				style.FontWeight(600),
				style.TextColor(ink),
				style.TextAlign(style.Center),
				style.MaxLines(3),
				style.Width(style.Fill),
			)
		})
	})
}

func shelfSubtitle(project models.Project) string {
	count := 0
	if project.BodyCharacterCount != nil {
		count = *project.BodyCharacterCount
	}
	return fmt.Sprintf("%s 字 · %s", formatCount(count), project.UpdatedAt.Format("01-02 15:04"))
}

func formatCount(n int) string {
	if n >= 10000 {
		return fmt.Sprintf("%.1f 万", float64(n)/10000)
	}
	return fmt.Sprintf("%d", n)
}

func preview(text string, limit int) string {
	if limit < 0 {
		limit = 0
	}
	if !strings.ContainsAny(text, "\r\n") {
		count := 0
		for offset := 0; offset < len(text); {
			if count == limit {
				return text[:offset] + "…"
			}
			_, size := utf8.DecodeRuneInString(text[offset:])
			if size == 0 {
				break
			}
			offset += size
			count++
		}
		return text
	}
	var b strings.Builder
	b.Grow(min(len(text), limit*3+3))
	runes := 0
	truncated := false
	writePart := func(part string) bool {
		for offset := 0; offset < len(part); {
			if runes >= limit {
				truncated = true
				return false
			}
			r, size := utf8.DecodeRuneInString(part[offset:])
			if size == 0 {
				break
			}
			b.WriteRune(r)
			offset += size
			runes++
		}
		return true
	}
	first := true
	start := 0
	for i := 0; i <= len(text); i++ {
		if i < len(text) && text[i] != '\r' && text[i] != '\n' {
			continue
		}
		part := strings.TrimSpace(text[start:i])
		start = i + 1
		if part == "" {
			continue
		}
		if !first && !writePart("；") {
			break
		}
		first = false
		if !writePart(part) {
			break
		}
	}
	if truncated {
		b.WriteString("…")
	}
	return b.String()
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
	t := (width - minWidth) / (maxWidth - minWidth)
	size := minSize + (maxSize-minSize)*t
	return float32(math.Round(float64(size)*2)) / 2
}

func pageTitleSizeStyle(c *ui.Context) style.Attr {
	return kit.SizeStyle(c, func(size ui.Size) style.Attr {
		return style.FontSize(fluidSize(size.Width, titleCompactWidth, titleWideWidth, 24, 28))
	})
}
