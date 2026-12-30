package app

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/core/taskrun"
	"frthink/internal/design"
	"frthink/internal/engine/runtime"
	"frthink/internal/engine/workspace"
)

type projectOpenState struct {
	// openRun counts project opens. A load runs its store reads on a goroutine, and
	// its result is dropped when another open started in between.
	openRun int
	// openingProjectID names the book whose store reads are in flight, so the
	// per-frame route guard does not restart the same open on every frame.
	openingProjectID string
	// pendingRoute is pushed once the book that was asked for is installed, so the
	// writer never appears before its session exists; pendingRouteSwitch says the
	// request replaces the book already open rather than opening the first one.
	pendingRoute       string
	pendingRouteSwitch bool
}

func (a *App) ensureSessionForRoute() {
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
	if a.openingProjectID == id {
		return
	}
	for _, project := range a.projects {
		if project.ID == id {
			if a.session != nil {
				a.session.Stop(a)
				a.session.translator.cancelTranslation(a)
				a.session.reader.stopReaderBackgroundWork()
				a.SaveSession()
			}
			a.pendingRoute = ""
			a.pendingRouteSwitch = false
			a.loadProject(project)
			return
		}
	}
	a.replacePage("/library")
}

// RefreshProjects rereads the shelf.
func (a *App) RefreshProjects() {
	projects, err := a.ws.LoadProjects()
	if err != nil {
		a.Error(err.Error())
		return
	}
	old := a.projects
	a.projects = projects
	a.bumpProjectsRev()
	a.rebuildBranchCounts()
	a.pruneCoverCache(old, projects)
	a.invalidateSidebar()
	a.Invalidate()
}

// rebuildBranchCounts indexes non-trashed books by branch root, so shelf rows
// and cards do not rescan the whole shelf for every visible item.
func (a *App) rebuildBranchCounts() {
	counts := make(map[string]int, len(a.projects))
	for _, project := range a.projects {
		if project.IsTrashed() {
			continue
		}
		root := project.BranchRootID
		if root == "" {
			root = project.ID
		}
		counts[root]++
	}
	a.branchCounts = counts
	a.rebuildProjectHues()
}

// rebuildProjectHues settles every cover hue once per shelf change instead of
// sorting the project list again for each card on every frame.
func (a *App) rebuildProjectHues() {
	ids := make([]string, 0, len(a.projects))
	for _, project := range a.projects {
		ids = append(ids, project.ID)
	}
	a.projectHues = design.CoverHues(ids)
}

func (a *App) projectHue(id string) float64 {
	if hue, ok := a.projectHues[id]; ok {
		return hue
	}
	a.rebuildProjectHues()
	if hue, ok := a.projectHues[id]; ok {
		return hue
	}
	return design.CoverHue(id, nil)
}

// NewProject creates a book and opens it.
func (a *App) NewProject(title string) {
	title = strings.TrimSpace(title)
	if title == "" {
		title = models.UntitledTitle
	}
	project, err := a.ws.CreateProject(title)
	if err != nil {
		a.Error(err.Error())
		return
	}
	a.newTitle = ""
	a.setShowTrash(false)
	a.RefreshProjects()
	a.OpenProject(project)
}

// checkPayloadPresent fails when a project directory has no payload.json. The
// message matches the open path's wording so the toast reads the same wherever the
// fault is caught.
func checkPayloadPresent(ws *workspace.Service, project models.Project) error {
	exists, err := ws.HasPayload(project.ID)
	if err != nil {
		return fmt.Errorf("打开书项目失败：%w", err)
	}
	if !exists {
		return fmt.Errorf("打开书项目失败：payload.json 不存在")
	}
	return nil
}

// openBodyWindow loads the paged tail of a book and returns the window the writer
// scrolls through. Inline books open without pages; missing metadata over existing
// pages or a tail that disagrees with its metadata returns an error and blocks saves.
func openBodyWindow(ws *workspace.Service, project models.Project, payload *models.ProjectPayload) (*workspace.BodyWindow, string) {
	meta, err := ws.LoadBodyMeta(project.ID)
	if err != nil {
		return nil, "正文分页信息读取失败：" + err.Error()
	}
	if meta == nil {
		if ws.HasBodyPages(project.ID) {
			return nil, "正文页文件存在，但分页元信息缺失"
		}
		return nil, ""
	}
	if meta.PageCount <= 0 {
		return nil, ""
	}
	if !workspace.BodyInline(meta.PageCount) && meta.ParagraphFormat < models.BodyParagraphFormat {
		var migrateErr string
		meta, migrateErr = migrateLegacyPagedBody(ws, project.ID, payload, meta)
		if migrateErr != "" {
			return nil, migrateErr
		}
	}
	if len(payload.Chapters) == 0 {
		payload.Chapters = slices.Clone(meta.Chapters)
	}
	window, tail, message := loadTailWindow(ws, project, meta)
	if tail != "" {
		payload.Manuscript = tail
	}
	if window == nil && payload.Manuscript == "" {
		if body, exists, bodyErr := ws.LoadBody(project.ID); bodyErr != nil {
			message = "正文分页读取失败：" + bodyErr.Error()
		} else if exists {
			payload.Manuscript = body
		}
	}
	return window, message
}

// migrateLegacyPagedBody rewrites a paged book whose pages still use blank-line
// paragraphs, so the tail window, prefix pages and stored offsets all describe
// the same text before the editor opens.
func migrateLegacyPagedBody(ws *workspace.Service, projectID string, payload *models.ProjectPayload, meta *workspace.BodyMeta) (*workspace.BodyMeta, string) {
	full, exists, err := ws.LoadBody(projectID)
	if err != nil {
		return nil, "正文分页读取失败：" + err.Error()
	}
	if !exists {
		return nil, "正文分页文件缺失"
	}
	if len(payload.Chapters) == 0 {
		payload.Chapters = slices.Clone(meta.Chapters)
	}
	payload.Manuscript = full
	payload.NormalizeBodyText(0)

	chapters := payload.Chapters
	if len(chapters) == 0 {
		chapters = models.ScanChapters(payload.Manuscript)
	}
	updated, err := ws.SaveBodyWindow(projectID, payload.Manuscript, 0, 0, 0, chapters)
	if err != nil {
		return nil, "正文分页规范化失败：" + err.Error()
	}
	payload.Manuscript = ""
	payload.Chapters = updated.Chapters
	return updated, ""
}

// loadTailWindow reads and validates the last two pages a paged book opens on.
func loadTailWindow(ws *workspace.Service, project models.Project, meta *workspace.BodyMeta) (*workspace.BodyWindow, string, string) {
	if workspace.BodyInline(meta.PageCount) {
		return nil, "", ""
	}
	startPage := meta.PageCount - 2
	start := startPage * meta.PageSize
	if startPage < len(meta.PageStarts) {
		start = meta.PageStarts[startPage]
	}
	tail, err := ws.LoadBodyRange(project.ID, startPage, meta.PageCount)
	switch {
	case err != nil:
		return nil, "", "正文尾页读取失败：" + err.Error()
	case start+models.UTF16Length(tail) != meta.UTF16Length:
		return nil, "", "正文尾页长度与元信息不一致"
	}
	prefix := meta.CharacterCount - utf8.RuneCountInString(tail)
	if prefix < 0 {
		return nil, "", "正文页字符数与元信息不一致"
	}
	window := &workspace.BodyWindow{
		StartPage: startPage, StartUTF16: start, PrefixCharacterCount: prefix,
		TotalUTF16: meta.UTF16Length, TotalCharacterCount: meta.CharacterCount,
		PageStarts: slices.Clone(meta.PageStarts), PageSize: meta.PageSize,
	}
	return window, tail, ""
}

// OpenProject saves the current book, loads the chosen one and routes to it. The
// route is pushed by the load once the session exists, so a book whose payload is
// missing reports on the shelf instead of opening an empty writer.
func (a *App) OpenProject(project models.Project) {
	a.openProjectTo(project, routeWrite(project.ID))
}

func (a *App) openProjectTo(project models.Project, route string) {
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
	a.pendingRoute = route
	// A switch replaces the book already open in place; the first open from
	// the shelf is a push into a deeper page.
	a.pendingRouteSwitch = a.session != nil
	a.loadProject(project)
}

// loadProject installs a book. Every store read runs on a goroutine, because a long
// book decrypts its payload, walks its pages, and parses its translations and
// narrative graph. The result is applied on the UI thread and dropped when a newer
// open began in between. A headless test has no window, the same condition that makes
// runOnUI inline, so it takes the read directly and sees the session on return.
func (a *App) loadProject(project models.Project) {
	a.resetProjectTransient(project)
	run := a.openRun
	a.openingProjectID = project.ID
	ws := a.ws
	if a.window == nil {
		a.applyProjectSnapshot(readProjectSnapshot(ws, project))
		return
	}
	a.Toast("正在打开「" + project.Title + "」…")
	go func() {
		snapshot := readProjectSnapshot(ws, project)
		a.runOnUI(func() {
			if a.openRun != run {
				return
			}
			a.applyProjectSnapshot(snapshot)
		})
	}()
}

func (a *App) cancelProjectWork() {
	a.rewrite.stop()
	a.rules.task.Stop()
	a.tasks.Cancel(taskrun.KindLongTermRules, 0)
	a.world.stopTasks()
}

func (a *App) clearConfirmDialog() {
	a.confirm.clear()
}

// resetProjectTransient drops what belonged to the book being left and stops its
// streaming work. A reply that keeps running after the pane goes away would only
// produce deltas the session guards throw away.
func (a *App) resetProjectTransient(project models.Project) {
	a.openRun++
	a.withdrawn = nil
	a.clearMessageOverflowMenu()
	a.exitChatSelection()
	a.rewrite.setOpen(false)
	a.clearConfirmDialog()
	a.cancelProjectWork()
	if a.session == nil || a.session.Project.ID != project.ID {
		a.clearProjectViewCaches()
	}
	if a.session != nil && a.session.Project.ID != project.ID {
		a.session.Stop(a)
		a.session.translator.cancelTranslation(a)
		a.session.reader.stopReaderBackgroundWork()
		a.session.stopSaveTimer()
	}
}

func (a *App) clearMessageOverflowMenu() {
	key := a.overflowMenuKey.Peek()
	if strings.HasPrefix(key, "msg:") || strings.HasPrefix(key, "reply:") {
		writeSignal(a, a.overflowMenuKey, "")
	}
}

// clearProjectViewCaches releases per-book UI state that would otherwise keep
// prompt disclosures, a rules snapshot and draft strings alive after the book
// is switched or closed.
func (a *App) clearProjectViewCaches() {
	a.reset(a)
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

// readProjectSnapshot is the blocking half of an open: store reads and the
// one-time legacy paged-body rewrite, with no App state, so it is safe to run on
// a goroutine.
func readProjectSnapshot(ws *workspace.Service, project models.Project) projectSnapshot {
	snapshot := projectSnapshot{project: project}
	// A project is created together with its payload, so a missing file means the
	// directory lost it. Opening it as an empty book would let the next save
	// overwrite what is left, so the open stops here and reports that payload.json
	// is missing.
	if err := checkPayloadPresent(ws, project); err != nil {
		snapshot.failed = err
		return snapshot
	}
	payload, err := ws.LoadPayload(project.ID)
	if err != nil {
		snapshot.failed = fmt.Errorf("打开书项目失败：%w", err)
		return snapshot
	}
	runtime.TrimRequestSnapshots(&payload)
	snapshot.payload = payload
	snapshot.window, snapshot.bodyError = openBodyWindow(ws, project, &snapshot.payload)
	if journal, jErr := ws.LoadDraftJournal(project.ID); jErr == nil &&
		len(journal.Deltas) > 0 && journal.BaseVersion == project.Revision {
		last := journal.Deltas[len(journal.Deltas)-1]
		switch {
		case snapshot.window == nil:
			snapshot.payload.Manuscript = last.Text
			snapshot.draftRecovered = true
		case last.Start == snapshot.window.StartUTF16:
			snapshot.payload.Manuscript = last.Text
			snapshot.draftRecovered = true
		case last.Start >= 0 && last.Start < snapshot.window.StartUTF16 &&
			models.UTF16Length(last.Text) == snapshot.window.TotalUTF16-last.Start:
			// The draft was written after the author expanded earlier pages;
			// trim its extra prefix back to the default tail window.
			snapshot.payload.Manuscript = utf16Suffix(last.Text, snapshot.window.StartUTF16-last.Start)
			snapshot.draftRecovered = true
		default:
			snapshot.draftSkipped = true
		}
	}
	snapshot.source, snapshot.sourceErr = ws.LoadSource(project.ID)
	snapshot.translations, snapshot.translationErr = ws.LoadTranslations(project.ID)
	if snapshot.bodyError == "" {
		normalizeLoadedProjectBody(&snapshot.payload, snapshot.window)
	}
	return snapshot
}

// normalizeLoadedProjectBody applies the single-newline convention to the
// loaded body and keeps the paged window totals aligned with it.
func normalizeLoadedProjectBody(payload *models.ProjectPayload, window *workspace.BodyWindow) {
	base := 0
	if window != nil {
		base = window.StartUTF16
	}
	body := payload.NormalizeBodyText(base)
	if window != nil {
		window.TotalUTF16 = base + body.UTF16Len()
		window.TotalCharacterCount = window.PrefixCharacterCount + body.RuneLen()
	}
}

// applyProjectSnapshot installs a loaded book on the UI thread.
func (a *App) applyProjectSnapshot(snapshot projectSnapshot) {
	a.openingProjectID = ""
	if snapshot.failed != nil {
		a.pendingRoute = ""
		a.pendingRouteSwitch = false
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
	a.setOpenProjectID(snapshot.project.ID)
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
	if route := a.pendingRoute; route != "" {
		a.pendingRoute = ""
		if a.pendingRouteSwitch {
			a.pendingRouteSwitch = false
			a.switchPage(route)
		} else {
			a.pushPage(route)
		}
	}
}

// CloseProject saves and returns to the shelf.
func (a *App) CloseProject() {
	// A load still running must not install a session after the book was closed.
	a.openRun++
	a.openingProjectID = ""
	a.clearConfirmDialog()
	a.cancelProjectWork()
	if a.session != nil {
		a.session.Stop(a)
		a.session.translator.StopTranslation(a)
		a.session.reader.stopReaderBackgroundWork()
		a.session.stopSaveTimer()
	}
	a.SaveSession()
	a.session = nil
	a.setOpenProjectID("")
	a.pcCoreCtrl.refreshRuntime()
	a.exitChatSelection()
	a.clearProjectViewCaches()
	a.switchPage("/library")
	a.updateWindowTitle()
	a.invalidateSidebar()
	a.Invalidate()
}

// SaveSession persists the open book.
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
		a.focusMode = !a.focusMode
		a.Invalidate()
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
