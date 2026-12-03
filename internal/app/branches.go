package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

// branchesPage lists the parallel drafts of one book. It is a page rather
// than a shelf filter so the current branch, word counts and creation action
// stay together.
func (a *App) branchesPage(c *ui.Context, id string) {
	var project models.Project
	found := false
	for _, candidate := range a.projects {
		if candidate.ID == id {
			project, found = candidate, true
			break
		}
	}
	if !found {
		ui.Column(c).Fill().Center().Children(func() {
			ui.Text(c, "书项目不存在").TextColor(c.Theme().TextMuted)
		})
		return
	}
	theme := c.Theme()
	p := deskPalette(theme)
	branches := a.Branches(project)

	scrollFade(ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).Fill().Background(theme.Background)).Children(func() {
		ui.Column(c).Width(760).AlignSelf(ui.Center).Padding(Space6, Space12).Gap(Space5).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.End).Gap(Space3).Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(Space1).Children(func() {
					pageTitle(c, "分支")
					ui.Text(c, fmt.Sprintf("%s · %d 条分支", project.Title, len(branches))).
						FontSize(TypeCaptionSize).TextColor(p.InkMuted).MaxLines(1)
				})
				if secondaryButton(c, "返回书架").Clicked() {
					a.router.Push("/library")
				}
				if primaryButton(c, "新建分支").Clicked() {
					a.CreateBranch(project)
				}
			})

			ui.Column(c).FillWidth().Gap(Space2).Children(func() {
				for _, branch := range branches {
					a.branchRow(c, p, branch, branch.ID == project.ID)
				}
			})
		})
	})
}

// branchRow draws one parallel draft: its order, its title with a current marker, and the
// word count line. The whole row is one control, so the pointer, the keyboard and the
// accessibility tree agree that opening this draft is what the row does. The old row put
// an 打开 link inside a clickable row, which nested two controls in one line.
func (a *App) branchRow(c *ui.Context, p palette, branch models.Project, current bool) {
	row := clickableBase(c).Label(branch.Title).FillWidth().Padding(Space3, Space3).Gap(Space3).
		Radius(RadiusSheet).Background(p.Sheet).Border(1, p.Rule).FocusRing(false).AlignItems(ui.Center).
		AccessSelected(current).Transition(motionSurface)
	if current {
		row.Background(p.Selected)
	} else if row.Hovered() {
		row.Background(p.Hover).BorderColor(p.Ink.Alpha(0.18))
	}
	row.Children(func() {
		orderLabel := "主"
		if branch.BranchOrder > 0 {
			orderLabel = fmt.Sprintf("%d", branch.BranchOrder)
		}
		ui.Box(c).Size(40, 40).Radius(RadiusControl).Background(p.Accent.Alpha(0.12)).Center().Children(func() {
			ui.Text(c, orderLabel).FontSize(TypeBodySize).FontWeight(600).TextColor(p.Accent)
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(Space1).Children(func() {
			ui.Row(c).FillWidth().Gap(Space2).AlignItems(ui.Center).Children(func() {
				ui.Text(c, branch.Title).FontSize(TypeBodySize).FontWeight(600).MaxLines(1)
				if current {
					ui.Text(c, "当前").FontSize(TypeCaptionSize).Padding(Space1, Space2).Radius(RadiusMark).
						Background(p.Accent.Alpha(0.12)).TextColor(p.Accent)
				}
			})
			ui.Text(c, branchMeta(branch)).FontSize(TypeCaptionSize).TextColor(p.InkMuted).MaxLines(1).
				FontFeatures("tnum")
		})
		// The open affordance is a hint, not a second button: the row is the button. The
		// current draft has nothing to open, so it keeps the hint off.
		if !current {
			ui.Text(c, "打开").FontSize(TypeCaptionSize).TextColor(p.InkMuted)
		}
	})
	if row.Clicked() && !current {
		a.OpenProject(branch)
	}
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
