package app

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/core/taskrun"
	"frthink/internal/design"
	"frthink/internal/engine/runtime"
	"frthink/internal/engine/workspace"
)

func (c *shelfController) ensureSessionForRoute() {
	a := c.app
	path := ui.Untrack(a.router.Path)
	id := projectIDFromPath(path)
	if id == "" {
		return
	}
	// A project route owns the window. The session can still name an older
	// book when history changes the path without going through OpenProject.
	if a.session != nil && a.session.Project.ID == id {
		return
	}
	if c.openingProjectID == id {
		return
	}
	for _, project := range c.projects {
		if project.ID == id {
			if a.session != nil {
				a.session.Stop(a)
				a.session.translator.cancelTranslation(a)
				a.session.reader.stopReaderBackgroundWork()
				a.SaveSession()
			}
			c.pendingRoute = ""
			c.pendingRouteSwitch = false
			c.loadProject(project)
			return
		}
	}
	a.replacePage("/library")
}

// RefreshProjects rereads the shelf.
func (c *shelfController) RefreshProjects() {
	a := c.app
	projects, err := a.ws.LoadProjects()
	if err != nil {
		a.Error(err.Error())
		return
	}
	old := c.projects
	c.setProjects(projects)
	c.pruneCoverCache(old, projects)
	a.invalidateSidebar()
	a.Invalidate()
}

// rebuildBranchCounts indexes non-trashed books by branch root, so shelf rows
// and cards do not rescan the whole shelf for every visible item.
func (c *shelfController) rebuildBranchCounts() {
	counts := make(map[string]int, len(c.projects))
	for _, project := range c.projects {
		if project.IsTrashed() {
			continue
		}
		root := project.BranchRootID
		if root == "" {
			root = project.ID
		}
		counts[root]++
	}
	c.branchCounts = counts
	c.rebuildProjectHues()
}

// rebuildProjectHues settles every cover hue once per shelf change instead of
// sorting the project list again for each card on every frame.
func (c *shelfController) rebuildProjectHues() {
	ids := make([]string, 0, len(c.projects))
	for _, project := range c.projects {
		ids = append(ids, project.ID)
	}
	c.projectHues = design.CoverHues(ids)
}

func (c *shelfController) projectHue(id string) float64 {
	if hue, ok := c.projectHues[id]; ok {
		return hue
	}
	c.rebuildProjectHues()
	if hue, ok := c.projectHues[id]; ok {
		return hue
	}
	return design.CoverHue(id, nil)
}

// NewProject creates a book and opens it.
func (c *shelfController) NewProject(title string) {
	a := c.app
	title = strings.TrimSpace(title)
	if title == "" {
		title = models.UntitledTitle
	}
	project, err := a.ws.CreateProject(title)
	if err != nil {
		a.Error(err.Error())
		return
	}
	c.newTitle = ""
	c.setShowTrash(false)
	c.RefreshProjects()
	c.OpenProject(project)
}

// NewProject forwards to the shelf controller for external callers (main menu).
func (a *App) NewProject(title string) { a.shelf.NewProject(title) }

// checkPayloadPresent fails when a project directory has no payload.json.
func checkPayloadPresent(ws *workspace.Service, project models.Project) error {
	return ws.CheckPayloadPresent(project.ID)
}

// OpenProject saves the current book, loads the chosen one and routes to it. The
// route is pushed by the load once the session exists, so a book whose payload is
// missing reports on the shelf instead of opening an empty writer.
func (c *shelfController) OpenProject(project models.Project) {
	c.openProjectTo(project, routeWrite(project.ID))
}

func (c *shelfController) openProjectTo(project models.Project, route string) {
	a := c.app
	if a.session != nil && a.session.Project.ID == project.ID {
		a.pushPage(route)
		return
	}
	if a.session != nil {
		a.session.Stop(a)
		a.session.translator.cancelTranslation(a)
		a.session.reader.stopReaderBackgroundWork()
	}
	a.SaveSession()
	c.pendingRoute = route
	// A switch replaces the book already open in place; the first open from
	// the shelf is a push into a deeper page.
	c.pendingRouteSwitch = a.session != nil
	c.loadProject(project)
}

// loadProject installs a book. Every store read runs on a goroutine, because a long
// book decrypts its payload, walks its pages, and parses its translations and
// narrative graph. The result is applied on the UI thread and dropped when a newer
// open began in between. A headless test has no window, the same condition that makes
// runOnUI inline, so it takes the read directly and sees the session on return.
func (c *shelfController) loadProject(project models.Project) {
	a := c.app
	c.resetProjectTransient(project)
	run := c.openRun
	c.openingProjectID = project.ID
	ws := a.ws
	if a.window == nil {
		c.applyProjectSnapshot(readProjectSnapshot(ws, project))
		return
	}
	a.Toast("正在打开「" + project.Title + "」…")
	go func() {
		snapshot := readProjectSnapshot(ws, project)
		a.runOnUI(func() {
			if c.openRun != run {
				return
			}
			c.applyProjectSnapshot(snapshot)
		})
	}()
}

func (c *shelfController) cancelProjectWork() {
	a := c.app
	a.rewrite.stop()
	a.rules.task.Stop()
	a.tasks.Cancel(taskrun.KindLongTermRules, 0)
	a.world.stopTasks()
}

func (c *shelfController) clearConfirmDialog() {
	c.app.confirm.clear()
}

// resetProjectTransient drops what belonged to the book being left and stops its
// streaming work. A reply that keeps running after the pane goes away would only
// produce deltas the session guards throw away.
func (c *shelfController) resetProjectTransient(project models.Project) {
	a := c.app
	c.openRun++
	a.writer.withdrawn = nil
	c.clearMessageOverflowMenu()
	a.writer.exitChatSelection()
	a.rewrite.setOpen(false)
	c.clearConfirmDialog()
	c.cancelProjectWork()
	if a.session == nil || a.session.Project.ID != project.ID {
		c.clearProjectViewCaches()
	}
	if a.session != nil && a.session.Project.ID != project.ID {
		a.session.Stop(a)
		a.session.translator.cancelTranslation(a)
		a.session.reader.stopReaderBackgroundWork()
		a.session.stopSaveTimer()
	}
}

func (c *shelfController) clearMessageOverflowMenu() {
	a := c.app
	key := a.overflowMenuKey.Peek()
	if strings.HasPrefix(key, "msg:") || strings.HasPrefix(key, "reply:") {
		writeSignal(a, a.overflowMenuKey, "")
	}
}

// clearProjectViewCaches releases per-book UI state that would otherwise keep
// prompt disclosures, a rules snapshot and draft strings alive after the book
// is switched or closed.
func (c *shelfController) clearProjectViewCaches() {
	a := c.app
	a.writer.reset()
	a.promptReview.reset()
	if a.corpus != nil {
		a.corpus.reset()
	}
	a.world.reset()
	a.rules.reset()
	a.rewrite.reset()
	a.bookInfo.close()
}

// projectSnapshot is everything one open prepares from the store, kept together
// so reads and one-time body migration run off the UI thread and land in one step.
type projectSnapshot struct {
	project        models.Project
	payload        models.ProjectPayload
	window         *workspace.BodyWindow
	bodyError      string
	source         string
	sourceErr      error
	translations   []models.TranslationSegment
	translationErr error
	draftRecovered bool
	draftSkipped   bool
	failed         error
}

// readProjectSnapshot is the blocking half of an open: delegates to
// workspace.Service.OpenBook and trims request snapshots off the UI thread.
func readProjectSnapshot(ws *workspace.Service, project models.Project) projectSnapshot {
	res := ws.OpenBook(project)
	if res.Failed == nil {
		runtime.TrimRequestSnapshots(&res.Payload)
	}
	return projectSnapshot{
		project:        res.Project,
		payload:        res.Payload,
		window:         res.Window,
		bodyError:      res.BodyError,
		source:         res.Source,
		sourceErr:      res.SourceErr,
		translations:   res.Translations,
		translationErr: res.TranslationErr,
		draftRecovered: res.DraftRecovered,
		draftSkipped:   res.DraftSkipped,
		failed:         res.Failed,
	}
}

// applyProjectSnapshot installs a loaded book on the UI thread.
func (c *shelfController) applyProjectSnapshot(snapshot projectSnapshot) {
	a := c.app
	c.openingProjectID = ""
	if snapshot.failed != nil {
		c.pendingRoute = ""
		c.pendingRouteSwitch = false
		a.Error(snapshot.failed.Error())
		if a.router.Path() != "/library" {
			a.replacePage("/library")
		}
		return
	}
	payload := snapshot.payload
	payload.RecoverInterruptedGeneration()
	if snapshot.bodyError != "" {
		a.Toast(snapshot.bodyError)
	}
	if snapshot.sourceErr != nil {
		a.Toast("翻译原文读取失败：" + snapshot.sourceErr.Error())
	}
	if snapshot.translationErr != nil {
		a.Toast("译文读取失败：" + snapshot.translationErr.Error())
	}
	if snapshot.draftRecovered {
		a.Toast("已从离线草稿日志恢复未保存正文")
	} else if snapshot.draftSkipped {
		a.Toast("检测到未保存草稿，但与当前正文窗口不一致，已跳过恢复")
	}
	a.session = NewSession(snapshot.project, payload, snapshot.source, snapshot.translations)
	c.setOpenProjectID(snapshot.project.ID)
	a.session.reader.readerWS = a.ws
	a.pcCoreCtrl.refreshRuntime()
	a.updateWindowTitle()
	a.session.BodyError = snapshot.bodyError
	if snapshot.draftRecovered {
		a.session.bodyDirty = true
	}
	if snapshot.window != nil {
		a.session.BodyWindow = snapshot.window
		a.session.Payload.Manuscript = ""
		a.session.WordCount = snapshot.window.TotalCharacterCount
		a.session.initEditorCursor()
	}
	a.invalidateSidebar()
	a.session.translator.SourceLoadFailed = snapshot.sourceErr != nil
	a.session.translator.TranslationFailed = snapshot.translationErr != nil
	if route := c.pendingRoute; route != "" {
		c.pendingRoute = ""
		if c.pendingRouteSwitch {
			c.pendingRouteSwitch = false
			a.switchPage(route)
		} else {
			a.pushPage(route)
		}
	}
}

// CloseProject saves and returns to the shelf.
func (c *shelfController) CloseProject() {
	a := c.app
	// A load still running must not install a session after the book was closed.
	c.openRun++
	c.openingProjectID = ""
	c.clearConfirmDialog()
	c.cancelProjectWork()
	if a.session != nil {
		a.session.Stop(a)
		a.session.translator.StopTranslation(a)
		a.session.reader.stopReaderBackgroundWork()
		a.session.stopSaveTimer()
	}
	a.SaveSession()
	a.session = nil
	c.setOpenProjectID("")
	a.pcCoreCtrl.refreshRuntime()
	a.writer.exitChatSelection()
	c.clearProjectViewCaches()
	a.switchPage("/library")
	a.updateWindowTitle()
	a.invalidateSidebar()
	a.Invalidate()
}

// CloseProject forwards to the shelf controller for external callers (main menu).
func (a *App) CloseProject() { a.shelf.CloseProject() }

// bindShortcuts binds the app-wide keyboard shortcuts.
func (a *App) bindShortcuts() {
	nav := func(mod ui.Modifiers, key ui.Key, fn func()) {
		ui.Shortcut(mod, key, func() {
			if !a.hasModalOpen() {
				fn()
			}
		})
	}
	nav(ui.Cmd, ui.KeyB, func() {
		writeSignal(a, a.railHidden, !a.railHidden.Peek())
	})
	nav(ui.Cmd|ui.Shift, ui.KeyF, func() {
		writeSignal(a, &a.writer.focusMode, !a.writer.focusMode.Peek())
	})
	ui.Shortcut(ui.Cmd, ui.KeyK, func() {
		if a.hasModalOpen() && !a.palette.open.Peek() {
			return
		}
		open := !a.palette.open.Peek()
		if open {
			a.palette.setQuery("")
			a.palette.setIndex(0)
		}
		writeSignal(a, a.palette.open, open)
	})
	ui.Shortcut(ui.Cmd, ui.KeyS, func() {
		if a.session != nil {
			a.SaveSession()
			a.Toast("已保存")
		}
	})
	nav(ui.Cmd, ui.KeyComma, a.ShowSettings)
	nav(ui.Cmd, ui.Key1, a.showWriterPage)
	nav(ui.Cmd, ui.Key2, a.showReaderPage)
}

func (a *App) hasModalOpen() bool {
	return a.confirm.open.Peek() || a.fileDialog.open.Peek() || a.bookInfo.isOpen() || a.rewrite.open.Peek() ||
		a.world.worldGroupOpen.Peek() || a.world.charLibraryOpen.Peek() || a.sharedSources.isOpen() || a.palette.open.Peek()
}
