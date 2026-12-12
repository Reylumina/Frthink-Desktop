package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
)

// library is the shelf dashboard: the page title, one quiet summary line and a
// grid of covers. The same grid switches to the trash.
func (a *App) library(c *ui.Context) {
	theme := c.Theme()
	projects := a.visibleProjects(a.showTrash)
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

	ui.Column(c).Fill().Children(func() {
		ui.Column(c).Width(a.libraryWidth(c)).AlignSelf(ui.Center).FillHeight().MinHeight(0).
			Padding(Space6, 0, Space4, 0).Gap(Space5).Children(func() {
			p := deskPalette(theme)
			colophon := fmt.Sprintf("%d 本书 · %s 字", len(projects), formatCount(total))
			if len(projects) > 0 {
				colophon += " · 最近 " + projects[0].UpdatedAt.Format("01-02 15:04")
			}
			ui.Row(c).FillWidth().Shrink(0).AlignItems(ui.End).Gap(Space4).Children(func() {
				ui.Row(c).Grow(1).MinWidth(0).Gap(Space3).AlignItems(ui.Baseline).Children(func() {
					ui.Text(c, title).Font(a.uiFontFamily()).FontSize(pageTitleSize(c)).
						FontWeight(600).LineHeight(TypeTitleLine).LetterSpacing(-0.5)
					ui.Text(c, colophon).FontSize(TypeSmallSize).TextColor(p.InkTertiary).FontFeatures("tnum").MaxLines(1)
				})
				ui.Row(c).Gap(Space2).AlignItems(ui.Center).Children(func() {
					label := fmt.Sprintf("回收站 %d", trashCount)
					if a.showTrash {
						label = "返回书架"
					}
					if secondaryButton(c, label).Clicked() {
						a.showTrash = !a.showTrash
					}
					if secondaryButton(c, "导入存档").Clicked() {
						a.ImportArchive()
					}
					if !a.showTrash {
						if len(projects) == 0 {
							if primaryButton(c, "新建书项目").Clicked() {
								a.NewProject("")
							}
						} else if secondaryButton(c, "新建书项目").Clicked() {
							a.NewProject("")
						}
					}
				})
			})

			ui.Column(c).Key(fmt.Sprintf("library-view:%t", a.showTrash)).FillWidth().Grow(1).MinHeight(0).
				Gap(Space5).Transition(motionTabSwap).Children(func() {
				if a.showTrash {
					ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).FillWidth().Grow(1).MinHeight(0).Children(func() {
						a.trashGrid(c, projects)
					})
					return
				}
				if len(projects) == 0 {
					a.libraryEmpty(c)
					return
				}
				if len(projects) > 2 || strings.TrimSpace(a.librarySearch) != "" {
					ui.Row(c).FillWidth().Shrink(0).Gap(Space2).AlignItems(ui.Center).Children(func() {
						kit.SearchField(c, &a.librarySearch, "搜索书名或简介…").Width(280)
						if strings.TrimSpace(a.librarySearch) != "" {
							if quietButton(c, "清除").Clicked() {
								a.librarySearch = ""
							}
						}
					})
				}
				filtered := filterShelfProjects(projects, a.librarySearch)
				if len(filtered) == 0 {
					ui.Column(c).FillWidth().Padding(Space8, 0).Gap(Space2).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "没有匹配的书项目").FontSize(TypeUISize).FontWeight(600)
						ui.Text(c, "换个关键词试试，或清除筛选。").FontSize(TypeSmallSize).TextColor(p.InkMuted)
					})
					return
				}
				if strings.TrimSpace(a.librarySearch) == "" && len(filtered) > 0 {
					a.shelfHeroCard(c, filtered[0], p)
				}
				ruledSectionHead(c, "全部书目", fmt.Sprintf("%d 本", len(filtered)), nil)
				a.shelfGrid(c, filtered)
			})
		})
	})
	a.bookInfoDialog(c)
}

// shelfRow is how many cards fit side by side in the shelf: never one in a wide
// window, never more than six.
func (a *App) shelfRow(c *ui.Context) int {
	available := a.libraryWidth(c) - Space6*2
	columns := int((available + Space5) / (shelfCardWidth + Space5))
	if columns < 2 {
		columns = 2
	}
	if columns > 6 {
		columns = 6
	}
	return columns
}

// shelfGrid lays the books out in rows of whole cards. A grid with a fixed column
// count spreads the leftover space across its columns, which leaves the gaps
// between cards uneven as soon as the last row is short.
func (a *App) shelfGrid(c *ui.Context, projects []models.Project) {
	perRow := a.shelfRow(c)
	rowCount := (len(projects) + perRow - 1) / perRow
	const approxRowHeight float32 = 296 // card (~276 DIP) + Space5 (20 DIP)
	_, viewH := c.Size()
	if viewH <= 0 {
		viewH = 820
	}
	scrollY := max(float32(0), a.shelfScroll.Y)
	firstRow := max(0, int((scrollY-approxRowHeight)/approxRowHeight))
	lastRow := min(rowCount, int((scrollY+viewH+approxRowHeight)/approxRowHeight)+1)
	if firstRow > lastRow {
		firstRow = lastRow
	}
	ui.Scroll(c).TrackScroll(&a.shelfScroll).Scrollbars(false).KeepScrollbars(false).FillWidth().Grow(1).MinHeight(0).Children(func() {
		ui.Column(c).FillWidth().Children(func() {
			if firstRow > 0 {
				ui.Box(c).Height(float32(firstRow) * approxRowHeight)
			}
			for row := firstRow; row < lastRow; row++ {
				start := row * perRow
				end := min(start+perRow, len(projects))
				ui.Row(c).Key(fmt.Sprintf("shelf-row-%d", row)).FillWidth().Padding(0, 0, Space5, 0).Gap(Space5).AlignItems(ui.Start).Children(func() {
					for _, project := range projects[start:end] {
						a.libraryCard(c, project)
					}
				})
			}
			if lastRow < rowCount {
				ui.Box(c).Height(float32(rowCount-lastRow) * approxRowHeight)
			}
		})
	})
}

// Shelf card geometry, in DIP. A card is a cover with its title beneath it, the
// shape a shelf has on paper, so a library of one book reads as a shelf rather
// than as a page with a hole in it.
const (
	shelfCardWidth   float32 = 168
	shelfCoverWidth  float32 = 144
	shelfCoverHeight float32 = 192
)

func (a *App) libraryContextMenu(target ui.Element, project models.Project) {
	target.PopoverMenu(func(m *ui.Menu) {
		if project.IsTrashed() {
			if m.Item("恢复").Chosen() {
				a.RestoreProject(project)
			}
			m.Separator()
			if m.Item("永久删除").Danger().Chosen() {
				a.DeleteProjectForever(project)
			}
			return
		}
		if m.Item("继续写").Chosen() {
			a.OpenProject(project)
		}
		if m.Item("阅读").Chosen() {
			a.openProjectTo(project, "/read/"+project.ID)
		}
		if m.Item("分支").Chosen() {
			a.pushPage("/branches/" + project.ID)
		}
		if m.Item("编辑信息").Chosen() {
			a.beginBookInfo(project)
		}
		m.Separator()
		// Two ways of taking the book away, grouped because they are file-level
		// operations on a book the author has not opened.
		m.Submenu("导出", func(m *ui.Menu) {
			if m.Item("书项目 JSON").Chosen() {
				a.exportProject(project)
			}
			if m.Item("兼容存档 (.frthink)").Chosen() {
				a.exportProjectCompat(project)
			}
			if m.Item("正文 Markdown").Chosen() {
				a.exportProjectBody(project)
			}
		})
		m.Separator()
		if m.Item("重置本书…").Chosen() {
			a.askConfirm("重置「"+project.Title+"」？", "保留正文与章节，清空档案、剧情、规则与对话。", true, func() {
				a.resetBookState(project)
			})
		}
		if m.Item("移到回收站").Danger().Chosen() {
			a.TrashProject(project)
		}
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
func (a *App) shelfHeroCard(c *ui.Context, project models.Project, p palette) {
	hero := ui.Row(c).FillWidth().Shrink(0).Padding(Space6).Gap(Space6).
		Radius(RadiusSheet).Background(p.Sheet).
		Border(1, p.Rule.Alpha(0.75)).
		InsetShadow(0, 1, 0, 0, p.Rim).
		AlignItems(ui.Center)
	if !c.Theme().Dark {
		_, _, shadow := elevation(p, 1)
		hero.Shadow(0, 4, 18, 0, shadow.Alpha(0.55))
	}
	hero.Children(func() {
		a.bookCover(c, project, 84, 116)
		ui.Column(c).Grow(1).MinWidth(0).Gap(Space2).Children(func() {
			ui.Row(c).Gap(Space2).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "最近在写").FontSize(TypeCaptionSize).FontWeight(600).TextColor(p.Accent).MaxLines(1)
				ui.Text(c, "·").FontSize(TypeCaptionSize).TextColor(p.InkTertiary)
				ui.Text(c, cardMeta(project)).FontSize(TypeCaptionSize).TextColor(p.InkTertiary).FontFeatures("tnum")
			})
			ui.Text(c, project.Title).Font(a.uiFontFamily()).FontSize(pageTitleSize(c)).
				LineHeight(TypeTitleLine).FontWeight(600).TextColor(p.Ink).MaxLines(1)
			if syn := strings.TrimSpace(project.Synopsis); syn != "" {
				ui.Text(c, preview(syn, 90)).FontSize(TypeSmallSize).TextColor(p.InkMuted).MaxLines(2)
			}
		})
		ui.Row(c).Gap(Space2).AlignItems(ui.Center).Children(func() {
			if quietButton(c, "阅读").Clicked() {
				a.openProjectTo(project, "/read/"+project.ID)
			}
			if primaryButton(c, "继续写").Clicked() {
				a.OpenProject(project)
			}
		})
	})
}

func (a *App) libraryCard(c *ui.Context, project models.Project) {
	t := c.Theme()
	p := deskPalette(t)
	card := clickableBase(c).Key(project.ID).Label(project.Title).Width(shelfCardWidth).
		Padding(Space3).Gap(Space3).Radius(RadiusSheet).Background(p.Sheet).Border(1, p.Rule).
		InsetShadow(0, 1, 0, 0, p.Rim).Transition(motionSurface)
	if !t.Dark {
		dy, blur, shadow := elevation(p, 1)
		card.Shadow(0, dy, blur, 0, shadow)
	}
	a.libraryContextMenu(card, project)
	hovered := card.Hovered()
	if hovered {
		card.BorderColor(p.Edge)
		if !t.Dark {
			dy2, blur2, shadow2 := elevation(p, 2)
			card.Shadow(0, dy2, blur2, 0, shadow2)
		}
	}
	if card.Pressed() {
		card.Scale(0.98, 0.98)
	}
	card.Children(func() {
		// The card stacks the cover over the title. The old layout kept the button's row
		// direction, so a 144-DIP cover left the title a sliver beside it.
		ui.Column(c).FillWidth().Gap(Space2).AlignItems(ui.Start).Children(func() {
			ui.Box(c).Width(shelfCoverWidth).Height(shelfCoverHeight).Children(func() {
				a.bookCoverWithCaption(c, project, shelfCoverWidth, shelfCoverHeight, false)
				if hovered {
					ui.Box(c).Absolute().Right(Space2).Bottom(Space2).
						Padding(2, Space2).Radius(RadiusPill).Background(p.Sheet.Alpha(0.92)).
						Border(1, p.Rule).Transition(motionOverlay).Children(func() {
						ui.Text(c, "继续写").FontSize(TypeCaptionSize).FontWeight(600).TextColor(p.Accent)
					})
				}
			})
			ui.Column(c).Width(shelfCoverWidth).Gap(Space1).Children(func() {
				ui.Text(c, project.Title).FontSize(TypeSmallSize).LineHeight(TypeSmallLine).
					FontWeight(600).TextColor(p.Ink).MaxLines(2)
				ui.Text(c, cardMeta(project)).FontSize(TypeCaptionSize).LineHeight(TypeCaptionLine).
					TextColor(p.InkTertiary).MaxLines(1).FontFeatures("tnum")
			})
		})
	})
	if card.Clicked() {
		a.OpenProject(project)
	}
}

// cardMeta is the line under a shelf title: the book's size and when it changed.
func cardMeta(project models.Project) string {
	count := 0
	if project.BodyCharacterCount != nil {
		count = *project.BodyCharacterCount
	}
	return fmt.Sprintf("%s 字 · %s", formatCount(count), project.UpdatedAt.Format("01-02 15:04"))
}

func (a *App) trashGrid(c *ui.Context, projects []models.Project) {
	theme := c.Theme()
	if len(projects) == 0 {
		ui.Column(c).FillWidth().Padding(56, Space6).Gap(Space3).Children(func() {
			ui.Text(c, "回收站是空的").FontSize(TypeSubtitleSize).FontWeight(600)
			ui.Text(c, "被移入回收站的书会留在这里。").FontSize(TypeCaptionSize).TextColor(theme.TextMuted)
		})
		return
	}
	ui.Column(c).FillWidth().Gap(Space2).Children(func() {
		for _, project := range projects {
			p := deskPalette(theme)
			row := ui.Row(c).FillWidth().Padding(Space3, Space4).Gap(Space4).Radius(RadiusControl).
				Background(p.Sheet).Border(1, p.Rule).AlignItems(ui.Center).Transition(motionPress)
			if row.Hovered() {
				row.Background(p.Hover).BorderColor(p.Edge)
			}
			row.Children(func() {
				a.bookCover(c, project, 48, 62)
				ui.Column(c).Grow(1).Gap(3).Children(func() {
					ui.Text(c, project.Title).FontSize(TypeUISize).FontWeight(600)
					ui.Text(c, shelfSubtitle(project)).FontSize(TypeCaptionSize).TextColor(theme.TextMuted)
				})
				if textAction(c, "恢复").Clicked() {
					a.RestoreProject(project)
				}
				if dangerAction(c, "彻底删除").Clicked() {
					a.confirmDelete("彻底删除「"+project.Title+"」？", func() {
						a.DeleteProjectForever(project)
					})
				}
			})
		}
	})
}

func (a *App) libraryEmpty(c *ui.Context) {
	p := deskPalette(c.Theme())
	ui.Column(c).FillWidth().Padding(Space12, 0).Gap(Space3).AlignItems(ui.Center).Children(func() {
		ui.Row(c).Gap(Space1).Children(func() {
			for i := 0; i < 3; i++ {
				ui.Box(c).Width(34).Height(58).Radius(RadiusTight).
					Background(p.Sheet.Alpha(0.62)).Border(1, p.Rule)
			}
		})
		ui.Text(c, "还没有书项目").FontSize(TypeSubtitleSize).LineHeight(TypeSubtitleLine).FontWeight(600)
		ui.Text(c, "新建一本，或导入已有的书项目存档。").FontSize(TypeSmallSize).
			LineHeight(TypeSmallLine).TextColor(p.InkMuted)
		ui.Row(c).Gap(Space2).Padding(Space2, 0, 0, 0).Children(func() {
			if primaryButton(c, "新建书项目").Clicked() {
				a.NewProject("")
			}
			if secondaryButton(c, "导入存档").Clicked() {
				a.ImportArchive()
			}
		})
	})
}

func (a *App) bookCover(c *ui.Context, project models.Project, width, height float32) {
	a.bookCoverWithCaption(c, project, width, height, true)
}

// bookCoverWithCaption draws the cover, with the title written across its foot
// only where nothing else shows the title. A shelf card puts the title beneath
// the cover, so the same words twice on one card read as a mistake.
func (a *App) bookCoverWithCaption(c *ui.Context, project models.Project, width, height float32, caption bool) {
	if project.CoverImagePayload != nil {
		if source := a.coverImage(*project.CoverImagePayload); source != nil {
			ui.Image(c, source).Size(width, height).Fit(ui.Cover).Radius(2, 8, 8, 2)
			return
		}
	}
	from, to := design.CoverGradient(project.ID)
	spine := max(4, width*0.06)
	ui.Box(c).Width(width).Height(height).Radius(2, 8, 8, 2).Gradient(to, from, 155).
		Border(1, design.CoverEdge).InsetShadow(0, 1, 0, 0, design.CoverEdge).Clip().Children(func() {
		ui.Box(c).Absolute().Left(0).Top(0).Bottom(0).Width(spine).Background(design.CoverSpine)
		ui.Box(c).Absolute().Left(spine).Top(0).Bottom(0).Width(1).Background(design.CoverCrease)
		ui.Column(c).Fill().Padding(Space2, Space2).Justify(ui.SpaceBetween).Children(func() {
			mark := min(float32(40), max(float32(18), width*0.30))
			ui.Box(c).FillWidth().Grow(1).Center().Children(func() {
				if width >= 96 {
					badge := mark * 1.65
					ui.Box(c).Size(badge, badge).Radius(RadiusPill).
						Background(design.CoverSpine).Border(1, design.CoverEdge).Center().Children(func() {
						ui.Icon(c, shelfCoverMark(project.ID)).Size(mark, mark).TextColor(design.CoverInk)
					})
				} else {
					ui.Icon(c, shelfCoverMark(project.ID)).Size(mark, mark).TextColor(design.CoverInk)
				}
			})
			if caption {
				ui.Text(c, coverCaption(project.Title)).FontSize(TypeCaptionSize).
					TextColor(design.CoverInkMuted).MaxLines(1)
			}
		})
	})
}

// shelfCoverMarks are the marks a cover without an image can carry: four closed-book
// coverThumbnails are rendered in a single stroke weight per book.
// same reason, since a title's first character is the same glyph for every book that
// shares a first word and says nothing about the one behind it.
var shelfCoverMarks = []*ui.SVG{iconBook, iconBookBand, iconBookPages, iconBookShelf}

func shelfCoverMark(seed string) *ui.SVG {
	return shelfCoverMarks[design.CoverMark(seed)%len(shelfCoverMarks)]
}

func coverCaption(title string) string {
	runes := []rune(strings.TrimSpace(title))
	if len(runes) <= 8 {
		return title
	}
	return string(runes[:8])
}

func (a *App) libraryWidth(c *ui.Context) float32 {
	return a.contentWidth(c)
}
