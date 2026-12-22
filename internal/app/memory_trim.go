package app

import (
	"runtime/debug"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

// backgroundTrimDelay is how long an unfocused window stays idle in the
// background before transient caches and heap pages are released to the OS.
var backgroundTrimDelay = 15 * time.Second

// bindWindowMemoryHooks attaches minimize, hide, and background focus hooks so
// an idle desktop window returns transient caches and Go heap pages promptly.
func (a *App) bindWindowMemoryHooks(win *mygo.Window) {
	a.unbindWindowMemoryHooks()
	if win == nil {
		return
	}
	onInactiveNow := func() {
		a.Update(func() {
			a.cancelBackgroundTrim()
			a.releaseInactiveMemory(true)
		})
	}
	a.windowHooks = []func(){
		win.OnMinimize(onInactiveNow),
		win.OnHide(onInactiveNow),
		win.OnBlur(func() {
			a.Update(func() {
				a.scheduleBackgroundTrim()
			})
		}),
		win.OnFocus(func() {
			a.Update(func() {
				a.cancelBackgroundTrim()
			})
		}),
		win.OnRestore(func() {
			a.Update(func() {
				a.cancelBackgroundTrim()
			})
		}),
		win.OnShow(func() {
			a.Update(func() {
				a.cancelBackgroundTrim()
			})
		}),
	}
}

func (a *App) unbindWindowMemoryHooks() {
	a.cancelBackgroundTrim()
	for _, off := range a.windowHooks {
		if off != nil {
			off()
		}
	}
	a.windowHooks = nil
}

func (a *App) cancelBackgroundTrim() {
	if a.bgTrimTimer != nil {
		a.bgTrimTimer.Stop()
		a.bgTrimTimer = nil
	}
}

func (a *App) scheduleBackgroundTrim() {
	a.cancelBackgroundTrim()
	if a.closed.Load() {
		return
	}
	delay := backgroundTrimDelay
	if delay <= 0 {
		a.releaseInactiveMemory(false)
		return
	}
	a.bgTrimTimer = time.AfterFunc(delay, func() {
		a.Update(func() {
			a.bgTrimTimer = nil
			if a.closed.Load() {
				return
			}
			if a.window != nil && a.window.IsVisible() && !a.window.IsMinimized() && a.window.IsFocused() {
				return
			}
			a.releaseInactiveMemory(false)
		})
	})
}

// releaseInactiveMemory drops reloadable UI caches on the UI thread and asks
// the Go runtime and OS to reclaim unused heap pages in the background.
func (a *App) releaseInactiveMemory(aggressive bool) {
	clear(a.coverCache)
	a.coverOrder = nil
	a.coverBytes = 0
	a.coverSeq++
	a.chatModelMatched = nil
	a.chatModelMatchSet = false
	a.shelfVisible = nil
	a.shelfVisibleOK = false
	a.shelfFiltered = nil
	a.shelfFilterOK = false
	a.sidebarList = nil
	a.sidebarListOK = false
	a.corpusFiltered = nil
	a.corpusFilterValid = false
	a.worldFiltered = nil
	a.worldFilterValid = false
	a.universeCache = nil
	a.universeCacheValid = false
	a.cachedReaderDarkTheme = nil
	if !a.fileDialogOpen.Peek() {
		a.fileDialog = fileDialogState{}
	}
	if !a.bookInfoOpen.Peek() {
		a.closeBookInfo()
	}
	a.settleRulesCache()
	path := ""
	if a.router != nil {
		path = a.router.Path()
	}
	if s := a.session; s != nil {
		s.resetReaderPageCache()
		s.tokenCache = nil
		s.chapterFiltered = nil
		s.chapterFilterQuery = ""
		s.chapterFilterCount = 0
		if aggressive && !strings.HasPrefix(path, "/read/") {
			s.ReaderParagraphs = nil
			s.ReaderPrepared = false
			s.translatedCache = nil
			s.translatedCacheValid = false
			s.readerBoundaryText = nil
		}
	}
	a.reclaimOSMemoryAsync()
}

func (a *App) reclaimOSMemoryAsync() {
	if a.window == nil {
		return
	}
	if !a.bgTrimRunning.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer a.bgTrimRunning.Store(false)
		debug.FreeOSMemory()
		trimOSProcessMemory()
	}()
}
