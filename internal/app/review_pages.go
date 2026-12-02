package app

import (
	"github.com/egoist/mygo/ui"
)

// styleReportPage is the 行文观感 secondary page, opened from the writer menu
// and from the world rules section, as StyleLintCardView is in the iOS app.
func (a *App) styleReportPage(c *ui.Context, id string) {
	s := a.session
	if s == nil || s.Project.ID != id {
		ui.Column(c).Fill().Center().Children(func() {
			ui.Text(c, "正在打开行文观感…").TextColor(deskPalette(c.Theme()).InkMuted)
		})
		return
	}
	a.reviewPageFrame(c, s, "行文观感", "返回创作", "/write/"+id, func() {
		moduleCard(c, moduleHead{Title: "旁白检查"}, func() {
			a.styleLintCard(c, s)
		})
	})
}

// memoryAuditPage is the 世界核查 secondary page, opened from the world
// header, as DreamingAuditView is in the iOS app.
func (a *App) memoryAuditPage(c *ui.Context, id string) {
	s := a.session
	if s == nil || s.Project.ID != id {
		ui.Column(c).Fill().Center().Children(func() {
			ui.Text(c, "正在打开世界核查…").TextColor(deskPalette(c.Theme()).InkMuted)
		})
		return
	}
	a.reviewPageFrame(c, s, "世界核查", "返回世界", "/world/"+id, func() {
		moduleCard(c, moduleHead{Title: "核查与整理"}, func() {
			a.memoryAuditCard(c, s)
		})
	})
}

// reviewPageFrame is the masthead, back button and content band the two book
// checks share, so they read as pages of the book rather than as settings.
func (a *App) reviewPageFrame(c *ui.Context, s *Session, title, backLabel, backPath string, body func()) {
	p := deskPalette(c.Theme())
	ui.Column(c).Fill().Children(func() {
		ui.Column(c).FillWidth().Background(p.Paper).Children(func() {
			ui.Column(c).Width(a.contentWidth(c)).AlignSelf(ui.Center).Padding(Space6, 0, Space4, 0).Children(func() {
				pageHeader(c, "", title, s.Project.Title, func() {
					if secondaryButton(c, backLabel).Clicked() {
						a.router.Push(backPath)
					}
				})
			})
		})
		divider(c)
		ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).Grow(1).Children(func() {
			ui.Column(c).FillWidth().Width(a.contentWidth(c)).AlignSelf(ui.Center).
				Padding(Space5, 0, Space6, 0).Children(body)
		})
	})
}
