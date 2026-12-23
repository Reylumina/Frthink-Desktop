package app

import (
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	toastStackLimit = 3
	toastDuration   = 3 * time.Second
)

// Toast shows a short message for three seconds, stacking up to three items.
// Before the view mounts, toasts wait in a small queue that flushes on the
// first frame; after mount MyGo's toast layer owns their timers and lifecycle.
func (a *App) Toast(text string) {
	if text == "" {
		return
	}
	a.Update(func() {
		if a.uiCtx == nil {
			a.queueToast(text)
			return
		}
		a.uiCtx.AddToast(ui.Toast{ID: text, Title: text, Timeout: toastDuration})
	})
}

// queueToast keeps a toast raised before the first frame until the view mounts.
func (a *App) queueToast(text string) {
	if slices.Contains(a.pendingToasts, text) {
		return
	}
	a.pendingToasts = append(a.pendingToasts, text)
	if len(a.pendingToasts) > toastStackLimit {
		a.pendingToasts = a.pendingToasts[len(a.pendingToasts)-toastStackLimit:]
	}
}

// flushPendingToasts moves pre-mount toasts into the native toast layer. It
// posts them so the frame that installs the viewport runs first.
func (a *App) flushPendingToasts(c *ui.Context) {
	if len(a.pendingToasts) == 0 {
		return
	}
	pending := a.pendingToasts
	a.pendingToasts = nil
	c.Post(func() {
		if a.uiCtx == nil {
			return
		}
		for _, text := range pending {
			a.uiCtx.AddToast(ui.Toast{ID: text, Title: text, Timeout: toastDuration})
		}
	})
}

// Error records an error for the banner.
func (a *App) Error(text string) {
	a.lastError = text
	a.Invalidate()
}

// ApplyTheme maps the app setting to MyGo's window appearance.
