// Package branchesview renders the parallel-branch list for one book.
package branchesview

import (
	"fmt"
	"math"
	"strconv"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
	"frthink/internal/textutil"
)

// Props describes everything the branches page needs from its owner.
type Props struct {
	Found    bool
	Project  models.Project
	Branches []models.Project
	OnBack   func()
	OnCreate func()
	OnOpen   func(models.Project)
}

// Render draws the branches page.
func Render(p Props) {
	c := ui.Current()
	if !p.Found {
		ui.Column().Style(kit.CenterFillStyle).Children(func() {
			ui.Text("书项目不存在").Style(
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
			)
		})
		return
	}
	ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Background(kit.DeskColor(c, func(p design.Palette) style.Color { return p.Paper })),
	).Children(func() {
		ui.Column().Style(
			style.Width(760),
			style.AlignSelf(style.Center),
			style.Padding(design.Space6, design.Space12),
			style.Gap(design.Space5),
		).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.End), style.Gap(design.Space3)).Children(func() {
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(design.Space1)).Children(func() {
					pageTitle("分支")
					ui.Textf("%s · %d 条分支", p.Project.Title, len(p.Branches)).Style(
						style.FontSize(design.TypeCaptionSize),
						style.MaxLines(1),
						style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
					)
				})
				kit.SecondaryButton("返回").OnClick(func() {
					if p.OnBack != nil {
						p.OnBack()
					}
				})
				kit.PrimaryButton("新建分支").OnClick(func() {
					if p.OnCreate != nil {
						p.OnCreate()
					}
				})
			})

			ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
				type branchItem struct {
					branch  models.Project
					current bool
				}
				items := make([]branchItem, len(p.Branches))
				for i, branch := range p.Branches {
					items[i] = branchItem{branch: branch, current: branch.ID == p.Project.ID}
				}
				ui.For(items, func(item branchItem) string { return item.branch.ID }, func(item branchItem) {
					branchRow(p, item.branch, item.current)
				})
			})
		})
	})
}

func branchRow(p Props, branch models.Project, current bool) {
	c := ui.Current()
	rowStyle := []style.Attr{
		style.Width(style.Fill),
		style.Padding(design.Space3, design.Space3),
		style.Gap(design.Space3),
		style.Radius(design.RadiusSheet),
		style.Align(style.Center),
		kit.MotionSurface,
	}
	rowStyle = append(rowStyle, kit.DeskStyle(c, func(p design.Palette) style.Attr {
		attrs := style.Of(
			style.Background(p.Sheet),
			style.BorderWidth(1),
			style.BorderColor(p.Rule),
		)
		if current {
			return style.Of(attrs, style.Background(p.Selected))
		}
		return style.Of(attrs, style.Hover(style.Background(p.Hover), style.BorderColor(p.Ink.Alpha(0.18))))
	}))
	row := kit.Clickable().Label(branch.Title).Style(rowStyle...).FocusRing(false).AccessSelected(current)
	row.Children(func() {
		orderLabel := "主"
		if branch.BranchOrder > 0 {
			orderLabel = strconv.Itoa(branch.BranchOrder)
		}
		ui.Box().Style(
			style.Width(40),
			style.Height(40),
			style.Radius(design.RadiusControl),
			style.Align(style.Center),
			style.Justify(style.Center),
			style.Background(kit.DeskColor(c, func(p design.Palette) style.Color { return p.Accent.Alpha(0.12) })),
		).Children(func() {
			ui.Text(orderLabel).Style(
				style.FontSize(design.TypeBodySize),
				style.FontWeight(600),
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.Accent })),
			)
		})
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(design.Space1)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
				ui.Text(branch.Title).Style(style.FontSize(design.TypeBodySize), style.FontWeight(600), style.MaxLines(1))
				if current {
					ui.Text("当前").Style(
						style.FontSize(design.TypeCaptionSize),
						style.Padding(design.Space1, design.Space2),
						style.Radius(design.RadiusMark),
						kit.DeskStyle(c, func(p design.Palette) style.Attr {
							return style.Of(
								style.Background(p.Accent.Alpha(0.12)),
								style.TextColor(p.Accent),
							)
						}),
					)
				}
			})
			ui.Text(branchMeta(branch)).Style(
				style.FontSize(design.TypeCaptionSize),
				style.MaxLines(1),
				style.FontFeatures("tnum"),
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
			)
		})
		if !current {
			ui.Text("打开").Style(
				style.FontSize(design.TypeCaptionSize),
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
			)
		}
	})
	row.OnClick(func() {
		if !current && p.OnOpen != nil {
			p.OnOpen(branch)
		}
	})
}

func branchMeta(project models.Project) string {
	order := "主线"
	if project.BranchOrder > 0 {
		order = "分支 " + strconv.Itoa(project.BranchOrder)
	}
	count := 0
	if project.BodyCharacterCount != nil {
		count = *project.BodyCharacterCount
	}
	return fmt.Sprintf("%s · %s 字 · %s", order, textutil.FormatCount(count), project.UpdatedAt.Format("01-02 15:04"))
}

const (
	titleCompactWidth float32 = 1200
	titleWideWidth    float32 = 1440
	pageTitleTracking float32 = -0.5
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

func pageTitle(text string) {
	c := ui.Current()
	ui.Text(text).Style(
		pageTitleSizeStyle(c),
		style.FontWeight(600),
		style.LineHeight(design.TypeTitleLine),
		style.LetterSpacing(pageTitleTracking),
	)
}

func pageTitleSizeStyle(c *ui.Context) style.Attr {
	return kit.SizeStyle(c, func(size ui.Size) style.Attr {
		return style.FontSize(fluidSize(size.Width, titleCompactWidth, titleWideWidth, 24, 28))
	})
}
