package app

import "github.com/egoist/mygo/ui"

// mainContent is the routed page beside the rail. It is one builder for both
// shells: the rail is either a resizable split or a fixed icon strip, and the
// page itself must not change shape between them.
func (a *App) mainContent(c *ui.Context) {
	content := ui.Column(c).Grow(1).MinWidth(0).Background(c.Theme().Background)
	content.Children(func() {
		a.banner(c)
		a.router.View(c, func(r *ui.Route) {
			switch {
			case r.Match("/library"):
				a.library(c)
			case r.Match("/write/{id}"):
				a.writer(c, r.Param("id"))
			case r.Match("/manuscript/{id}"):
				a.manuscriptPage(c, r.Param("id"))
			case r.Match("/read/{id}"):
				a.readerPage(c, r.Param("id"))
			case r.Match("/branches/{id}"):
				a.branchesPage(c, r.Param("id"))
			case r.Match("/world/{id}"):
				a.worldPage(c, r.Param("id"))
			case r.Match("/prompts/{id}"):
				a.promptReviewPage(c, r.Param("id"))
			case r.Match("/style/{id}"):
				a.styleReportPage(c, r.Param("id"))
			case r.Match("/audit/{id}"):
				a.memoryAuditPage(c, r.Param("id"))
			case r.Match("/translate/{id}"):
				a.translationPage(c, r.Param("id"))
			case r.Match("/narrative/{id}"):
				a.narrativePage(c, r.Param("id"))
			case r.Match("/universe"):
				a.universePage(c)
			case r.Match("/skills"):
				a.settingsPage(c)
			case r.Match("/materials/skills"):
				a.settingsPage(c)
			case r.Match("/materials/corpus"):
				a.settingsPage(c)
			case r.Match("/materials/rules"):
				a.settingsPage(c)
			case r.Match("/materials"):
				a.settingsPage(c)
			case r.Match("/archive"):
				a.settingsPage(c)
			case r.Match("/storage"):
				a.settingsPage(c)
			case r.Match("/about"):
				a.settingsPage(c)
			case r.Match("/appearance"):
				a.settingsPage(c)
			case r.Match("/settings"):
				a.settingsPage(c)
			default:
				ui.Text(c, "未找到页面").Padding(Space4)
			}
		})
	})
}
