package app

import "github.com/egoist/mygo/ui"

// syncSignal writes a changed persisted setting through an existing signal on
// the UI thread, leaving a nil signal for its lazily creating getter.
func syncSignal[T comparable](a *App, slot **ui.Signal[T], value T) {
	if *slot == nil || (*slot).Peek() == value {
		return
	}
	writeSignal(a, *slot, value)
}
