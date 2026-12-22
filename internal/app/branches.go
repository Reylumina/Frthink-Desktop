package app

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

// branchesPage lists the parallel drafts of one book. It is a page rather
// than a shelf filter so the current branch, word counts and creation action
// stay together.
func (a *App) branchesPage(id string) {
	c := ui.Current()
	var project models.Project
	found := false
	for _, candidate := range a.projects {
		if candidate.ID == id {
			project, found = candidate, true
			break
		}
	}
	if !found {
		ui.Column().Style(centerFillStyle).Children(func() {
			ui.Text("书项目不存在").Style(
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			)
		})
		return
	}
	branches := a.Branches(project)

	ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Background(deskColor(c, func(p palette) style.Color { return p.Paper })),
	).Children(func() {
		ui.Column().Style(
			style.Width(760),
			style.AlignSelf(style.Center),
			style.Padding(Space6, Space12),
			style.Gap(Space5),
		).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.End), style.Gap(Space3)).Children(func() {
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(Space1)).Children(func() {
					pageTitle("分支")
					ui.Textf("%s · %d 条分支", project.Title, len(branches)).Style(
						style.FontSize(TypeCaptionSize),
						style.MaxLines(1),
						style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
					)
				})
				secondaryButton("返回").OnClick(func() {
					a.goBack("/library")
				})
				primaryButton("新建分支").OnClick(func() {
					a.CreateBranch(project)
				})
			})

			ui.Column().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
				for _, branch := range branches {
					a.branchRow(branch, branch.ID == project.ID)
				}
			})
		})
	})
}

// branchRow draws one parallel draft: its order, its title with a current marker, and the
// word count line. The whole row is one control, so the pointer, the keyboard and the
// accessibility tree agree that opening this draft is what the row does. The old row put
// an 打开 link inside a clickable row, which nested two controls in one line.
func (a *App) branchRow(branch models.Project, current bool) {
	c := ui.Current()
	rowStyle := []style.Attr{
		style.Width(style.Fill),
		style.Padding(Space3, Space3),
		style.Gap(Space3),
		style.Radius(RadiusSheet),
		style.Align(style.Center),
		motionSurface,
	}
	rowStyle = append(rowStyle, deskStyle(c, func(p palette) style.Attr {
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
	row := clickableBase().Label(branch.Title).Style(rowStyle...).FocusRing(false).AccessSelected(current)
	row.Children(func() {
		orderLabel := "主"
		if branch.BranchOrder > 0 {
			orderLabel = fmt.Sprintf("%d", branch.BranchOrder)
		}
		ui.Box().Style(
			style.Width(40),
			style.Height(40),
			style.Radius(RadiusControl),
			style.Align(style.Center),
			style.Justify(style.Center),
			style.Background(deskColor(c, func(p palette) style.Color { return p.Accent.Alpha(0.12) })),
		).Children(func() {
			ui.Text(orderLabel).Style(
				style.FontSize(TypeBodySize),
				style.FontWeight(600),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.Accent })),
			)
		})
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(Space1)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Center)).Children(func() {
				ui.Text(branch.Title).Style(style.FontSize(TypeBodySize), style.FontWeight(600), style.MaxLines(1))
				if current {
					ui.Text("当前").Style(
						style.FontSize(TypeCaptionSize),
						style.Padding(Space1, Space2),
						style.Radius(RadiusMark),
						deskStyle(c, func(p palette) style.Attr {
							return style.Of(
								style.Background(p.Accent.Alpha(0.12)),
								style.TextColor(p.Accent),
							)
						}),
					)
				}
			})
			ui.Text(branchMeta(branch)).Style(
				style.FontSize(TypeCaptionSize),
				style.MaxLines(1),
				style.FontFeatures("tnum"),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			)
		})
		// The open affordance is a hint, not a second button: the row is the button. The
		// current draft has nothing to open, so it keeps the hint off.
		if !current {
			ui.Text("打开").Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			)
		}
	})
	row.OnClick(func() {
		if !current {
			a.OpenProject(branch)
		}
	})
}

func branchMeta(project models.Project) string {
	order := "主线"
	if project.BranchOrder > 0 {
		order = fmt.Sprintf("分支 %d", project.BranchOrder)
	}
	count := 0
	if project.BodyCharacterCount != nil {
		count = *project.BodyCharacterCount
	}
	return fmt.Sprintf("%s · %s 字 · %s", order, formatCount(count), project.UpdatedAt.Format("01-02 15:04"))
}
