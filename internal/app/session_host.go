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

func (a *App) Window() *mygo.Window { return a.window }
func (a *App) Store() *store.Store  { return a.store }
func (a *App) Session() *Session    { return a.session }
