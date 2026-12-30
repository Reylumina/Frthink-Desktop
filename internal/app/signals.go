package app

import "github.com/egoist/mygo/ui"

// postSignal runs fn immediately on the UI thread, or posts it to the next UI
// frame when called from a background callback running inline for a headless
// test.
func postSignal(a *App, fn func()) {
	if a != nil && a.window == nil && a.uiCtx != nil && a.offUI.Load() > 0 {
		a.Update(fn)
		return
	}
	fn()
}

// writeSignal sets a UI signal from application code. A background callback
// running inline for a headless test queues the write for the next UI frame,
// so the reactive graph always runs on the UI goroutine.
func writeSignal[T comparable](a *App, sig *ui.Signal[T], v T) {
	if sig == nil {
		return
	}
	postSignal(a, func() {
		sig.Set(v)
	})
}

// bumpRevSignal increments a fine-grained revision signal without rebuilding
// the routed page. Safe to call from both UI handlers and worker goroutines.
func bumpRevSignal(a *App, sig *ui.Signal[uint64]) {
	if a == nil || sig == nil || a.closed.Load() {
		return
	}
	postSignal(a, func() {
		sig.Set(sig.Peek() + 1)
	})
}

// syncSignal writes a changed persisted setting through an existing signal on
// the UI thread, leaving a nil signal for its lazily creating getter.
func syncSignal[T comparable](a *App, slot **ui.Signal[T], value T) {
	if *slot == nil || (*slot).Peek() == value {
		return
	}
	writeSignal(a, *slot, value)
}
