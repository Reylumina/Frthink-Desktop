package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// pageMove is how a route change arrives. iOS navigation slides a pushed page
// in from the right and a popped page from the left; switching a top-level
// section, as a tab bar does, replaces the page at once.
type pageMove uint8

const (
	pageSwitch pageMove = iota
	pageForward
	pageBack
)

// pageEntry returns the motion for the page now shown and consumes the pending
// navigation. Keeping the motion for the lifetime of the entry means a rebuild
// mid-flight cannot retarget it; the motion expires once the slide is over so a
// later remount cannot replay it. now is the frame's time, which the tester
// advances, rather than the wall clock.
func (a *App) pageEntry(now time.Time) (pageMove, ui.Motion) {
	if path := a.router.Path(); path != a.lastRoutePath {
		a.lastRoutePath = path
		a.pageMove = a.pendingMove
		a.pendingMove = pageSwitch
		a.pageAt = now
	}
	if a.pageMove == pageSwitch || now.Sub(a.pageAt) > pageEnterFor {
		a.pageMove = pageSwitch
		return pageSwitch, pageMotion(pageSwitch)
	}
	return a.pageMove, pageMotion(a.pageMove)
}

// pageMotion is where a page arrives from: the right going deeper, the left
// coming back, and nowhere when a section replaces another.
func pageMotion(move pageMove) ui.Motion {
	switch move {
	case pageForward:
		return ui.Motion{X: pageSlide, Opacity: 1}
	case pageBack:
		return ui.Motion{X: -pageSlide, Opacity: 1}
	default:
		return ui.Motion{Opacity: 1}
	}
}

// goForward returns to the page the user came back from.
func (a *App) goForward() {
	a.navigate(pageForward, func() { a.router.Forward() })
}

// navigate applies one page policy, reports whether the route moved, and
// forgets the policy when it did not, so a press on the current page cannot
// affect the next one.
func (a *App) navigate(move pageMove, run func()) bool {
	before := a.router.Path()
	a.pendingMove = move
	run()
	if a.router.Path() == before {
		a.pendingMove = pageSwitch
		return false
	}
	return true
}

// pushPage opens a page below the current one.
func (a *App) pushPage(path string) {
	a.navigate(pageForward, func() { a.router.Push(path) })
}

// switchPage changes a top-level section, as a tab bar does.
func (a *App) switchPage(path string) {
	a.navigate(pageSwitch, func() { a.router.Push(path) })
}

// replacePage swaps the current page without a navigation slide.
func (a *App) replacePage(path string) {
	a.navigate(pageSwitch, func() { a.router.Replace(path) })
}

// settleReaderCache frees parsed reader paragraphs once the page has slid
// away, so a quick return reuses the parse. A zero time means the reader is
// open or its cache is already released.
func (a *App) settleReaderCache() {
	s := a.session
	if s == nil || !s.ReaderPrepared {
		return
	}
	if strings.HasPrefix(a.router.Path(), "/read/") {
		a.readerLeftAt = time.Time{}
		a.stopReaderCacheTimer()
		return
	}
	if a.readerLeftAt.IsZero() {
		a.readerLeftAt = time.Now()
		a.stopReaderCacheTimer()
		a.readerCacheTimer = time.AfterFunc(readerCacheDelay, func() {
			a.Update(func() {
				a.releaseReaderCache()
			})
		})
		return
	}
	a.releaseReaderCache()
}

// stopReaderCacheTimer cancels the deferred reader cache release.
func (a *App) stopReaderCacheTimer() {
	if a.readerCacheTimer != nil {
		a.readerCacheTimer.Stop()
		a.readerCacheTimer = nil
	}
}

// releaseReaderCache drops the cache once the reader stayed closed for the
// whole delay. It runs both from the frame and from the timer, so the guard
// also covers a reader reopened in between.
func (a *App) releaseReaderCache() {
	s := a.session
	if s == nil || !s.ReaderPrepared || a.readerLeftAt.IsZero() ||
		strings.HasPrefix(a.router.Path(), "/read/") ||
		time.Since(a.readerLeftAt) < readerCacheDelay {
		return
	}
	s.releaseReaderCache()
	a.readerLeftAt = time.Time{}
	a.stopReaderCacheTimer()
}

// mainContent is the routed page beside the rail. It is one builder for both
// shells: the rail is either a resizable split or a fixed icon strip, and the
// page itself must not change shape between them.
func (a *App) mainContent(c *ui.Context) {
	a.settleReaderCache()
	a.settleRulesCache()
	p := deskPalette(c.Theme())
	move, enter := a.pageEntry(c.Now())
	// On wide windows with the rail open, the active page rests as a seamless
	// borderless rounded folio sheet on the deeper studio desk (pure tonal
	// separation between p.Shell and p.Paper, zero seam or shadow clipping).
	if !a.railHidden && !isNarrow(c) {
		ui.Column(c).Grow(1).MinWidth(0).Padding(0, Space3, Space3, Space1).Children(func() {
			sheet := ui.Column(c).Fill().Background(p.Paper).Radius(RadiusSheet).Clip()
			sheet.Children(func() {
				a.banner(c)
				a.routedPage(c, move, enter)
			})
		})
		return
	}
	content := ui.Column(c).Grow(1).MinWidth(0).Background(p.Paper)
	content.Children(func() {
		a.banner(c)
		a.routedPage(c, move, enter)
	})
}

// routerMove classifies a change the Router made itself: a back leaves a page
// to go forward to, while a forward at the end of history, or a link push,
// does not. A forward with more ahead reads as a back, reversing only that
// rare step's slide.
func (a *App) routerMove() pageMove {
	if a.router.CanGoForward() {
		return pageBack
	}
	return pageForward
}

// routedPage is the frame every page enters through: a switch replaces it at
// once, while a push or pop slides only the arriving page.
func (a *App) routedPage(c *ui.Context, move pageMove, enter ui.Motion) {
	start := a.router.Path()
	page := ui.Column(c).Key("route:" + start).Grow(1).MinWidth(0).MinHeight(0).Clip()
	if move != pageSwitch {
		page.Transition(ui.ElementTransition{Animation: &springPage, Enter: &enter})
	}
	page.Children(func() {
		a.router.View(c, func(r *ui.Route) {
			// MyGo's Router takes Back, Forward, Alt+arrows and Cmd+[ ] itself
			// and calls the router directly. The Router's own page element is
			// the focused one, so registering here hears the key before the
			// Router does and records the direction.
			rp := r.Page()
			rp.OnShortcut(0, ui.KeyBack, func() { a.goBack("") })
			rp.OnShortcut(0, ui.KeyForward, func() { a.goForward() })
			rp.OnShortcut(ui.Alt, ui.KeyLeft, func() { a.goBack("") })
			rp.OnShortcut(ui.Alt, ui.KeyRight, func() { a.goForward() })
			rp.OnShortcut(ui.Super, ui.KeyBracketLeft, func() { a.goBack("") })
			rp.OnShortcut(ui.Super, ui.KeyBracketRight, func() { a.goForward() })
			ui.Column(c).Grow(1).MinWidth(0).MinHeight(0).Children(func() { a.routePage(c, r) })
		})
	})
	// The Router can change the page while it builds, for a key or a link it
	// takes itself. Mount the page under the path it ended at, with the
	// direction that change has, so the slide starts in this frame.
	if end := a.router.Path(); end != start {
		move := a.routerMove()
		a.lastRoutePath, a.pageMove, a.pageAt = end, move, c.Now()
		a.pendingMove = pageSwitch
		enter := pageMotion(move)
		page.Key("route:" + end)
		page.Transition(ui.ElementTransition{Animation: &springPage, Enter: &enter})
	}
}

// goBack returns to the previous route in history so every page goes back to
// where the user came from; when already at the root of history it falls back
// to the page's natural parent.
func (a *App) goBack(fallback string) {
	if a.navigate(pageBack, func() { a.router.Back() }) {
		return
	}
	if fallback != "" && fallback != a.router.Path() {
		a.navigate(pageBack, func() { a.router.Replace(fallback) })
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
	case r.Match("/skills"),
		r.Match("/materials"),
		r.Match("/materials/skills"),
		r.Match("/materials/corpus"),
		r.Match("/materials/rules"),
		r.Match("/materials/worldbuild"),
		r.Match("/materials/prompts"),
		r.Match("/archive"),
		r.Match("/storage"),
		r.Match("/about"),
		r.Match("/appearance"),
		r.Match("/settings"):
		a.settingsPage(c)
	default:
		ui.Text(c, "未找到页面").Padding(Space4)
	}
}
