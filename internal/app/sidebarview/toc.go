package sidebarview

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
	"frthink/internal/textutil"
)

// BookSource supplies the chapter directory search for the open book.
type BookSource interface {
	FilterChapters(query string) []int
}

// ChapterActions tracks the active chapter and opens chapters from the directory.
type ChapterActions interface {
	ActiveChapterID() string
	OpenChapter(index int, chapter models.Chapter)
}

// BookProps describes the open book's chapter directory shown in the sidebar.
type BookProps struct {
	Chapters      []models.Chapter
	TotalLength   int
	BodyStartPage int
	QuerySig      *ui.Signal[string]
	Source        BookSource
	Actions       ChapterActions
}

// RenderBook renders the searchable, virtualized chapter TOC list.
func RenderBook(p BookProps) {
	c := ui.Current()
	// Reading the caret's chapter must not subscribe the rail to selection.
	activeSig := ui.NewSignal(ui.Untrack(p.Actions.ActiveChapterID))
	ui.Column().Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Padding(design.Space2, design.Space1, design.Space1, design.Space1),
		style.Gap(design.Space2),
	).Children(func() {
		renderBookHeader(len(p.Chapters))
		if p.BodyStartPage > 0 {
			ui.Box().Style(style.Padding(0, design.Space2)).Children(func() {
				kit.StatusBadge(
					fmt.Sprintf("正文自第 %d 页", p.BodyStartPage+1),
					kit.StatusWarning,
				)
			})
		}
		if len(p.Chapters) == 0 {
			return
		}
		if len(p.Chapters) > 6 || p.QuerySig.Peek() != "" {
			kit.SearchField(p.QuerySig, "搜索章节").Style(style.Width(style.Fill))
		}
		ui.Dynamic(func() {
			queryText := p.QuerySig.Get()
			query := strings.ToLower(strings.TrimSpace(queryText))
			filtered := p.Source.FilterChapters(query)
			if len(filtered) == 0 {
				renderBookNoMatch()
				return
			}
			renderChapterList(c, p, filtered, activeSig)
		})
	})
}

func renderBookHeader(count int) {
	ui.Row().Style(
		style.Width(style.Fill),
		style.Padding(0, design.Space2),
		style.Align(style.Center),
		style.Gap(design.Space1),
	).Children(func() {
		ui.Text("目录").Style(
			style.FontSize(design.TypeCaptionSize),
			style.FontWeight(500),
			kit.TextTertiary(),
			style.MaxLines(1),
		)
		ui.Spacer().Style(style.Grow(1))
		ui.Textf("%d 章", count).Style(
			style.FontSize(design.TypeCaptionSize),
			kit.TextTertiary(),
			style.FontFeatures("tnum"),
			style.NoShrink(true),
		)
	})
}

func renderBookNoMatch() {
	ui.Text("没有匹配的章节").Style(
		style.FontSize(design.TypeCaptionSize),
		kit.TextMuted(),
		style.Padding(design.Space2, design.Space1),
	)
}

func renderChapterList(c *ui.Context, p BookProps, filtered []int, activeSig *ui.Signal[string]) {
	items := slices.Clone(filtered)
	list := ui.List(items, func(index int) string { return p.Chapters[index].ID }, func(index int, _ ui.ListRow) {
		renderChapterRow(c, p, index, activeSig)
	})
	list.RowLabel(func(index int) string { return p.Chapters[index].Title }).Scrollbars(false).Style(
		style.Grow(1),
		style.MinHeight(0),
	)
	scrollToActive := func(activeID string) {
		if activeID == "" {
			return
		}
		row := slices.IndexFunc(items, func(index int) bool { return p.Chapters[index].ID == activeID })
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
		next := p.Actions.ActiveChapterID()
		if next == activeSig.Peek() {
			return
		}
		activeSig.Set(next)
		scrollToActive(next)
	})
}

func renderChapterRow(c *ui.Context, p BookProps, index int, activeSig *ui.Signal[string]) {
	chapter := p.Chapters[index]
	count := p.TotalLength - chapter.Location
	if index+1 < len(p.Chapters) {
		count = p.Chapters[index+1].Location - chapter.Location
	}
	count = max(count, 0)
	active := func() bool {
		id := activeSig.Get()
		return id != "" && chapter.ID == id
	}
	rowStyle := []style.Attr{
		style.Width(style.Fill),
		style.Height(36),
		style.Padding(0, design.Space2, 0, design.Space1),
		style.Gap(design.Space2),
		style.Justify(style.Start),
		style.Align(style.Center),
		style.Radius(design.RadiusTight),
		kit.MotionPress,
		kit.DeskStyle(c, func(pal design.Palette) style.Attr {
			if active() {
				return style.Background(pal.Selected)
			}
			return style.Hover(style.Background(pal.Hover))
		}),
	}
	row := kit.Clickable().Label(chapter.Title).Style(rowStyle...).FocusRing(false).AccessSelected(active)
	row.Children(func() {
		ui.Box().Style(
			style.Width(2),
			style.Height(16),
			style.Radius(1),
			style.Background(kit.DeskColor(c, func(pal design.Palette) style.Color {
				if active() {
					return pal.Accent
				}
				return style.Transparent
			})),
		)
		ui.Text(chapter.Title).Style(
			style.FontSize(design.TypeSmallSize),
			style.FontWeight(func() style.Weight {
				if active() {
					return 600
				}
				return 400
			}),
			style.TextColor(kit.DeskColor(c, func(pal design.Palette) style.Color {
				if active() {
					return pal.Ink
				}
				return pal.InkMuted
			})),
			style.MaxLines(1),
			style.Grow(1),
			style.MinWidth(0),
		)
		ui.Text(textutil.FormatCount(count)).Style(
			style.FontSize(design.TypeCaptionSize),
			kit.TextTertiary(),
			style.FontFeatures("tnum"),
			style.NoShrink(true),
		)
	})
	row.OnClick(func() {
		p.Actions.OpenChapter(index, chapter)
	})
}

// ShelfSource supplies metadata for sidebar book rows.
type ShelfSource interface {
	Meta(project models.Project) string
}

// ShelfActions handles sidebar shelf row actions.
type ShelfActions interface {
	BackToShelf()
	SelectShelfProject(project models.Project)
}

// ShelfProps describes the sidebar shelf/trash book list.
type ShelfProps struct {
	Projects  []models.Project
	ShowTrash bool
	ActiveID  string
	Source    ShelfSource
	Cover     Cover
	Actions   ShelfActions
}

// RenderShelf renders the sidebar's "other books" or "trash" list.
func RenderShelf(p ShelfProps) {
	c := ui.Current()
	if len(p.Projects) == 0 && !p.ShowTrash {
		ui.Spacer().Style(style.Grow(1))
		return
	}
	shelfLabel := "其他书目"
	if p.ShowTrash {
		shelfLabel = "回收站"
	}
	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(design.Space2, design.Space2, design.Space1, design.Space2),
		style.Gap(design.Space1),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space1), style.Align(style.Center)).Children(func() {
			ui.Text(shelfLabel).Style(
				style.FontSize(design.TypeCaptionSize),
				style.FontWeight(500),
				kit.TextTertiary(),
				style.MaxLines(1),
			)
			ui.Spacer().Style(style.Grow(1))
			if p.ShowTrash {
				kit.TextAction("返回书架").OnClick(func() {
					p.Actions.BackToShelf()
				})
			}
		})
		kit.HairlineRule()
	})
	if len(p.Projects) == 0 {
		ui.Text("回收站是空的。").Style(
			style.FontSize(design.TypeCaptionSize),
			kit.TextMuted(),
			style.Padding(design.Space2, design.Space1),
		)
		ui.Spacer().Style(style.Grow(1))
		return
	}
	ui.List(
		p.Projects,
		func(project models.Project) string { return project.ID },
		func(project models.Project, _ ui.ListRow) {
			renderShelfRow(c, p, project)
		}).RowLabel(func(project models.Project) string { return project.Title }).Scrollbars(false).Style(style.Grow(1))
}

func renderShelfRow(c *ui.Context, p ShelfProps, project models.Project) {
	active := p.ActiveID != "" && p.ActiveID == project.ID
	rowStyle := []style.Attr{
		style.Width(style.Fill),
		style.Height(40),
		style.Padding(0, design.Space2),
		style.Gap(design.Space3),
		style.Align(style.Center),
		style.Radius(design.RadiusControl),
		kit.MotionPress,
		kit.DeskStyle(c, func(pal design.Palette) style.Attr {
			if active {
				return style.Background(pal.Selected)
			}
			return style.Hover(style.Background(pal.Hover))
		}),
	}
	row := kit.Clickable().Label(project.Title).Style(rowStyle...)
	row.Children(func() {
		p.Cover.RenderCover(project, 26, 34)
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			weight := style.Weight(400)
			if active {
				weight = 600
			}
			ui.Text(project.Title).Style(style.FontSize(design.TypeUISize), style.FontWeight(weight), style.MaxLines(1))
			ui.Text(p.Source.Meta(project)).Style(
				style.FontSize(design.TypeCaptionSize),
				kit.TextMuted(),
				style.MaxLines(1),
				style.FontFeatures("tnum"),
			)
		})
	})
	row.OnClick(func() {
		p.Actions.SelectShelfProject(project)
	})
}
