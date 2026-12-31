package app

import (
	mygo "github.com/egoist/mygo"

	"frthink/internal/core/models"
	"frthink/internal/engine/workspace"
)

type sessionSaveHost interface {
	Error(string)
	invalidateSidebar()
	replaceProject(models.Project)
}

type sessionPersistenceHost interface {
	sessionSaveHost
	Workspace() *workspace.Service
	Update(func())
}

type sessionTranslationSaveHost interface {
	Window() *mygo.Window
	Workspace() *workspace.Service
	Session() *Session
	Toast(string)
	Error(string)
	runOnUI(func())
}

type translationSaveHost interface {
	Workspace() *workspace.Service
	Error(string)
}

// Window returns the app window, or nil in a headless test.
func (a *App) Window() *mygo.Window {
	return a.window
}

// Workspace returns the active workspace service.
func (a *App) Workspace() *workspace.Service {
	return a.ws
}

// Session returns the open book session, or nil when no book is open.
func (a *App) Session() *Session {
	return a.session
}
