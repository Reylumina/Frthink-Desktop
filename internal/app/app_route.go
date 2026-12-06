package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// mainContent is the routed page beside the rail. It is one builder for both
// shells: the rail is either a resizable split or a fixed icon strip, and the
// page itself must not change shape between them.
func (a *App) mainContent(c *ui.Context) {
	if a.session != nil && a.session.ReaderPrepared {
		if strings.HasPrefix(a.router.Path(), "/read/") {
			a.readerLeftAt = time.Time{}
		} else {
			if a.readerLeftAt.IsZero() {
				a.readerLeftAt = time.Now()
				time.AfterFunc(readerCacheDelay, func() {
					a.Update(func() {
						if a.session != nil && a.session.ReaderPrepared && !strings.HasPrefix(a.router.Path(), "/read/") &&
							!a.readerLeftAt.IsZero() && time.Since(a.readerLeftAt) >= springRoute.Spring.Duration {
							a.session.releaseReaderCache()
							a.readerLeftAt = time.Time{}
						}
					})
				})
			} else if time.Since(a.readerLeftAt) >= springRoute.Spring.Duration {
				a.session.releaseReaderCache()
				a.readerLeftAt = time.Time{}
			}
		}
	}
	p := deskPalette(c.Theme())
	// On wide windows with the rail open, the active page rests as a seamless
	// borderless rounded folio sheet on the deeper studio desk (pure tonal
	// separation between p.Shell and p.Paper, zero seam or shadow clipping).
	if !a.railHidden && !isNarrow(c) {
		ui.Column(c).Grow(1).MinWidth(0).Padding(0, Space3, Space3, Space1).Children(func() {
			sheet := ui.Column(c).Fill().Background(p.Paper).Radius(16).Clip()
			sheet.Children(func() {
				a.banner(c)
				a.router.View(c, func(r *ui.Route) {
					ui.Column(c).Grow(1).MinWidth(0).MinHeight(0).Children(func() { a.routePage(c, r) })
				})
			})
		})
		return
	}
	content := ui.Column(c).Grow(1).MinWidth(0).Background(p.Paper)
	content.Children(func() {
		a.banner(c)
		a.router.View(c, func(r *ui.Route) {
			ui.Column(c).Grow(1).MinWidth(0).MinHeight(0).Children(func() { a.routePage(c, r) })
		})
	})
}

// goBack returns to the previous route in history so every page goes back to
// where the user came from; when already at the root of history it falls back
// to the page's natural parent.
func (a *App) goBack(fallback string) {
	before := a.router.Path()
	a.router.Back()
	if a.router.Path() == before && fallback != "" && fallback != before {
		a.router.Replace(fallback)
	}
}

// routePage builds the page the route names.
func (a *App) routePage(c *ui.Context, r *ui.Route) {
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
	case r.Match("/translate/{id}"):
		a.translationPage(c, r.Param("id"))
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
	case r.Match("/materials/worldbuild"):
		a.settingsPage(c)
	case r.Match("/materials/prompts"):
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
}
