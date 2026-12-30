package app

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
	"frthink/internal/kit"
)

// pageMove is how a route change arrives. Navigation slides a pushed page in from
// the right and a popped page from the left; switching a top-level section replaces
// the page at once.
type pageMove uint8

const (
	pageSwitch pageMove = iota
	pageForward
	pageBack
)

// pageEntry returns the navigation direction for the page now shown and
// consumes the pending move. The direction expires once the slide is over so a
// later remount cannot replay it. now is the frame's time, which the tester
// advances, rather than the wall clock.
func (a *App) pageEntry(path string, now time.Time) pageMove {
	if path != a.lastRoutePath {
		a.lastRoutePath = path
		a.pageMove = a.pendingMove
		a.pendingMove = pageSwitch
		a.pageAt = now
	}
	if a.pageMove == pageSwitch || now.Sub(a.pageAt) > pageEnterFor {
		a.pageMove = pageSwitch
		return pageSwitch
	}
	return a.pageMove
}

// pageMotionX is the horizontal offset a page arrives from: the right going
// deeper, the left coming back, and nowhere when a section replaces another.
func pageMotionX(move pageMove) float32 {
	switch move {
	case pageForward:
		return pageSlide
	case pageBack:
		return -pageSlide
	default:
		return 0
	}
}

// pageEnterAttrs builds the entrance for a routed page: a pushed or popped
// page slides in 40 DIP over the page spring, while a section switch arrives
// in place.
func pageEnterAttrs(move pageMove) style.Attr {
	if move == pageSwitch {
		return style.Attr{}
	}
	return style.Of(
		ui.Animate(&ui.Transition{
			Animation: springPage,
			Position:  true,
			Opacity:   true,
		}),
		style.Enter(style.X(pageMotionX(move))),
	)
}

// navigate applies one page policy, reports whether the route moved, and
// forgets the policy when it did not, so a press on the current page cannot
// affect the next one.
func (a *App) navigate(move pageMove, run func()) bool {
	before := a.router.Path()
	a.pendingMove = move
	a.pendingMoveExplicit = true
	run()
	a.pendingMoveExplicit = false
	if a.router.Path() == before {
		a.pendingMove = pageSwitch
		return false
	}
	a.Invalidate()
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
	if s == nil || !s.reader.ReaderPrepared {
		return
	}
	if isReadRoute(ui.Untrack(a.router.Path)) {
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
	if s == nil || !s.reader.ReaderPrepared || a.readerLeftAt.IsZero() ||
		isReadRoute(ui.Untrack(a.router.Path)) ||
		time.Since(a.readerLeftAt) < readerCacheDelay {
		return
	}
	s.reader.releaseReaderCache()
	a.readerLeftAt = time.Time{}
	a.stopReaderCacheTimer()
}

// mainContent is the routed page beside the rail. It is one builder for both
// shells: the rail is either a resizable split or a fixed icon strip, and the
// page itself must not change shape between them.
func (a *App) mainContent() {
	c := ui.Current()
	a.settleReaderCache()
	a.rules.settleCache()
	// On wide windows with the rail open, the active page rests as a seamless
	// borderless rounded folio sheet on the deeper studio desk (pure tonal
	// separation between p.Shell and p.Paper, zero seam or shadow clipping).
	if !a.railHidden.Peek() && !isNarrow() {
		ui.Column().Style(
			style.Grow(1),
			style.MinWidth(0),
			style.Padding(0, Space3, Space3, Space1),
		).Children(func() {
			sheet := ui.Column().Style(
				style.Width(style.Fill),
				style.Height(style.Fill),
				deskStyle(c, func(p design.Palette) style.Attr {
					return style.Background(p.Paper)
				}),
				style.Radius(RadiusSheet),
				style.Overflow(style.Clip),
			)
			sheet.Children(func() {
				a.bannerRegion()
				a.routedPage()
			})
		})
		return
	}
	content := ui.Column().Style(
		style.Grow(1),
		style.MinWidth(0),
		deskStyle(c, func(p design.Palette) style.Attr {
			return style.Background(p.Paper)
		}),
	)
	content.Children(func() {
		a.bannerRegion()
		a.routedPage()
	})
}

// routedPage is the frame every page enters through: a switch replaces it at
// once, while a push or pop slides only the arriving page. Only a route change
// remakes this frame; page state updates wake the inner content alone.
func (a *App) routedPage() {
	ui.DynamicOn(func() string { return a.router.Path() }, func(path string) {
		move := a.pageEntry(path, ui.Current().Now())
		page := ui.Column().Key("route:"+path).Style(
			style.Grow(1),
			style.MinWidth(0),
			style.MinHeight(0),
			style.Overflow(style.Clip),
			pageEnterAttrs(move),
		)
		page.Children(func() {
			a.router.View(func(r *ui.Route) {
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.MinHeight(0)).Children(func() {
					ui.Errored(renderRouteError, func() {
						ui.Dynamic(func() {
							a.rev.Get()
							a.routePage(r)
						})
					})
				})
			})
		})
	})
}

func renderRouteError(err error, reset func()) {
	ctx := ui.Current()
	ui.Column().Style(
		style.Grow(1),
		style.Width(style.Fill),
		style.Padding(Space6),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.Gap(Space3),
	).Children(func() {
		ui.Text("页面渲染异常").Style(
			style.FontSize(TypeHeadingSize),
			style.FontWeight(600),
			style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.Ink })),
		)
		ui.Text(err.Error()).Style(
			style.FontSize(TypeSmallSize),
			style.LineHeight(TypeSmallLine),
			style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
			style.MaxLines(6),
		)
		kit.PrimaryButton("重试").OnClick(reset)
	})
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
func (a *App) routePage(r *ui.Route) {
	switch {
	case r.Match("/library"):
		a.shelf.library()
	case r.Match(routeWritePattern):
		a.writer.writer(r.Param("id"))
	case r.Match(routeManuscriptPattern):
		a.manuscriptPage(r.Param("id"))
	case r.Match(routeReadPattern):
		a.readerPage(r.Param("id"))
	case r.Match(routeBranchesPattern):
		a.branchesPage(r.Param("id"))
	case r.Match(routeWorldPattern):
		a.world.worldPage(r.Param("id"))
	case r.Match(routePromptsPattern):
		a.promptReview.page(r.Param("id"))
	case r.Match(routeTranslatePattern):
		a.translationPage(r.Param("id"))
	case r.Match("/universe"):
		a.universe.page()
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
		a.settingsCtrl.settingsPage()
	default:
		ui.Text("未找到页面").Style(style.Padding(Space4))
	}
}
