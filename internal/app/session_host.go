package app

import (
	mygo "github.com/egoist/mygo"

	"frthink/internal/core/models"
	"frthink/internal/core/store"
)

type sessionSaveHost interface {
	Error(string)
	invalidateSidebar()
	Invalidate()
	replaceProject(models.Project)
}

type sessionTranslationSaveHost interface {
	Window() *mygo.Window
	Store() *store.Store
	Session() *Session
	Toast(string)
	Error(string)
	runOnUI(func())
}

// Window returns the app window, or nil in a headless test.
func (a *App) Window() *mygo.Window { return a.window }

// Store returns the active data store.
func (a *App) Store() *store.Store { return a.store }

// Session returns the open book session, or nil when no book is open.
func (a *App) Session() *Session { return a.session }
