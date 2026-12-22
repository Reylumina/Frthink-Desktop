package app

import "time"

type toastEntry struct {
	id   uint64
	text string
	at   time.Time
}

const (
	toastStackLimit = 3
	toastDuration   = 3 * time.Second
)

// Toast shows a short message for three seconds, stacking up to three items.
func (a *App) Toast(text string) {
	if text == "" {
		return
	}
	a.nextToast++
	id := a.nextToast
	now := time.Now()
	// Refresh an identical active toast in place instead of duplicating it.
	// Its id and key stay, so the row does not replay its entrance.
	for i := range a.toasts {
		if a.toasts[i].text == text {
			a.toasts[i].at = now
			a.invalidateToasts()
			a.scheduleToastExpire(a.toasts[i].id)
			return
		}
	}
	a.toasts = append(a.toasts, toastEntry{id: id, text: text, at: now})
	if len(a.toasts) > toastStackLimit {
		a.toasts = a.toasts[len(a.toasts)-toastStackLimit:]
	}
	a.invalidateToasts()
	a.scheduleToastExpire(id)
}

func (a *App) scheduleToastExpire(id uint64) {
	time.AfterFunc(toastDuration, func() {
		a.Update(func() {
			for i := range a.toasts {
				if a.toasts[i].id == id && time.Since(a.toasts[i].at) >= toastDuration {
					a.toasts = append(a.toasts[:i], a.toasts[i+1:]...)
					a.invalidateToasts()
					return
				}
			}
		})
	})
}

func (a *App) dismissToast(id uint64) {
	for i := range a.toasts {
		if a.toasts[i].id == id {
			a.toasts = append(a.toasts[:i], a.toasts[i+1:]...)
			a.invalidateToasts()
			return
		}
	}
}

// Error records an error for the banner.
func (a *App) Error(text string) {
	a.lastError = text
	a.Invalidate()
}

// ApplyTheme maps the app setting to MyGo's window appearance.
