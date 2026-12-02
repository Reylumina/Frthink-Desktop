package app

import (
	"fmt"
	"strings"

	"frthink/internal/core/models"
	"frthink/internal/core/store"
)

func (a *App) ensureSessionForRoute() {
	// The writer page loads its session when opened from the shelf. A deep
	// link or a restart lands here with no session, so load it once.
	if a.session != nil {
		return
	}
	path := a.router.Path()
	for _, prefix := range []string{"/write/", "/read/", "/world/", "/prompts/", "/style/", "/audit/", "/translate/", "/narrative/"} {
		if !strings.HasPrefix(path, prefix) {
			continue
		}
		id := strings.TrimPrefix(path, prefix)
		for _, project := range a.projects {
			if project.ID == id {
				a.loadProject(project)
				return
			}
		}
		a.router.Replace("/library")
		return
	}
}

// RefreshProjects rereads the shelf.
func (a *App) RefreshProjects() {
	projects, err := a.store.LoadProjects()
	if err != nil {
		a.Error(err.Error())
		return
	}
	a.projects = projects
	a.rebuildBranchCounts()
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
}

// NewProject creates a book and opens it.
func (a *App) NewProject(title string) {
	title = strings.TrimSpace(title)
	if title == "" {
		title = models.UntitledTitle
	}
	project, err := a.store.CreateProject(title)
	if err != nil {
		a.Error(err.Error())
		return
	}
	a.newTitle = ""
	a.showTrash = false
	a.RefreshProjects()
	a.OpenProject(project)
}

// checkPayloadPresent fails when a project directory has no payload.json. The
// message matches the open path's wording so the toast reads the same wherever the
// fault is caught.
func checkPayloadPresent(st *store.Store, project models.Project) error {
	exists, err := st.HasPayload(project.ID)
	if err != nil {
		return fmt.Errorf("打开书项目失败：%w", err)
	}
	if !exists {
		return fmt.Errorf("打开书项目失败：payload.json 不存在")
	}
	return nil
}

// openBodyWindow loads the paged tail of a book and returns the window the writer
// scrolls through, plus a message when the pages and their metadata disagree. A book
// whose payload still carries the whole manuscript opens without pages, and a damaged
// page set falls back to the body file so the author can still read the text.
func openBodyWindow(st *store.Store, project models.Project, payload *models.ProjectPayload) (*BodyWindow, string) {
	meta, err := st.LoadBodyMeta(project.ID)
	if err != nil {
		return nil, "正文分页信息读取失败：" + err.Error()
	}
	if meta == nil {
		if st.HasBodyPages(project.ID) {
			return nil, "正文页文件存在，但分页元信息缺失"
		}
		return nil, ""
	}
	if meta.PageCount <= 0 {
		return nil, ""
	}
	empty := payload.Manuscript == ""
	if !empty && utf16Length(payload.Manuscript) != meta.UTF16Length {
		return nil, ""
	}
	if len(payload.Chapters) == 0 {
		payload.Chapters = meta.Chapters
	}
	window, tail, message := loadTailWindow(st, project, meta, empty)
	if tail != "" {
		payload.Manuscript = tail
	}
	if window == nil && payload.Manuscript == "" {
		if body, exists, bodyErr := st.LoadBody(project.ID); bodyErr != nil {
			message = "正文分页读取失败：" + bodyErr.Error()
		} else if exists {
			payload.Manuscript = body
		}
	}
	return window, message
}

// loadTailWindow reads the last two pages a book opens on. Only a book with no
// manuscript in its payload reports a damaged tail, because that payload is the only
// copy of the text the writer would otherwise present.
func loadTailWindow(st *store.Store, project models.Project, meta *store.BodyMeta, manuscriptEmpty bool) (*BodyWindow, string, string) {
	if meta.PageCount <= 2 {
		return nil, "", ""
	}
	startPage := meta.PageCount - 2
	start := startPage * meta.PageSize
	if startPage < len(meta.PageStarts) {
		start = meta.PageStarts[startPage]
	}
	tail, err := st.LoadBodyRange(project.ID, startPage, meta.PageCount)
	switch {
	case err != nil:
		return nil, "", damagedTail("正文尾页读取失败："+err.Error(), manuscriptEmpty)
	case start+utf16Length(tail) != meta.UTF16Length:
		return nil, "", damagedTail("正文尾页长度与元信息不一致", manuscriptEmpty)
	}
	prefix := meta.CharacterCount - len([]rune(tail))
	if prefix < 0 {
		return nil, "", damagedTail("正文页字符数与元信息不一致", manuscriptEmpty)
	}
	window := &BodyWindow{
		StartPage: startPage, StartUTF16: start, PrefixCharacterCount: prefix,
		TotalUTF16: meta.UTF16Length, TotalCharacterCount: meta.CharacterCount,
	}
	return window, tail, ""
}

// damagedTail reports a page fault only when the payload has no text to fall back on.
func damagedTail(message string, manuscriptEmpty bool) string {
	if manuscriptEmpty {
		return message
	}
	return ""
}

// OpenProject saves the current book, loads the chosen one and routes to it. The
// route is pushed by the load once the session exists, so a book whose payload is
// missing reports on the shelf instead of opening an empty writer.
func (a *App) OpenProject(project models.Project) {
	if a.session != nil && a.session.Project.ID == project.ID {
		a.router.Push("/write/" + project.ID)
		return
	}
	a.SaveSession()
	a.pendingRoute = "/write/" + project.ID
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
	st := a.store
	if a.window == nil {
		a.applyProjectSnapshot(readProjectSnapshot(st, project))
		return
	}
	a.Toast("正在打开「" + project.Title + "」…")
	go func() {
		snapshot := readProjectSnapshot(st, project)
		a.runOnUI(func() {
			if a.openRun != run {
				return
			}
			a.applyProjectSnapshot(snapshot)
		})
	}()
}

// resetProjectTransient drops what belonged to the book being left and stops its
// streaming work. iOS cancels both when its pane goes away; a reply that keeps
// running here would only produce deltas the session guards throw away.
func (a *App) resetProjectTransient(project models.Project) {
	a.openRun++
	a.withdrawn = nil
	if a.worldRefreshStop != nil {
		a.worldRefreshStop()
		a.worldRefreshStop = nil
	}
	a.worldRefreshing = false
	a.worldRefreshRun++
	a.worldRefresh = ""
	if a.session != nil && a.session.Project.ID != project.ID {
		a.session.Stop(a)
		a.session.cancelTranslation()
		a.cancelStyleDistill()
	}
	a.narrativeExtractRun++
	a.narrativeExtracting = false
	a.narrativeExtractStatus = ""
	a.entityExtractRun++
	a.entityExtracting = false
	a.entityExtractStatus = ""
	a.narrativeEntity = 0
	a.narrativeEntityEditing = false
	a.narrativeEntityDraftID = ""
	a.storyChoicesRun++
	a.storyChoicesOpen = false
	a.storyChoicesLoading = false
	a.storyChoices = nil
	a.storyChoicesError = ""
	a.pyramidConsolidateRun++
	a.pyramidConsolidating = false
	a.pyramidConsolidateStatus = ""
}

// projectSnapshot is everything one open reads from the store, kept together so the
// reads can happen off the UI thread and land in one step.
type projectSnapshot struct {
	project        models.Project
	payload        models.ProjectPayload
	window         *BodyWindow
	bodyError      string
	source         string
	sourceErr      error
	translations   []models.TranslationSegment
	translationErr error
	narrativeData  []byte
	narrativeErr   error
	graphData      []byte
	graphErr       error
	graphLog       []byte
	graphLogErr    error
	failed         error
}

// readProjectSnapshot is the blocking half of an open: store reads only, no App
// state, so it is safe to run on a goroutine.
func readProjectSnapshot(st *store.Store, project models.Project) projectSnapshot {
	snapshot := projectSnapshot{project: project}
	// A project is created together with its payload, so a missing file means the
	// directory lost it. Opening it as an empty book would let the next save
	// overwrite what is left, so the open stops here the way iOS reports
	// payloadUnavailable.
	if err := checkPayloadPresent(st, project); err != nil {
		snapshot.failed = err
		return snapshot
	}
	payload, err := st.LoadPayload(project.ID)
	if err != nil {
		snapshot.failed = fmt.Errorf("打开书项目失败：%w", err)
		return snapshot
	}
	snapshot.payload = payload
	snapshot.window, snapshot.bodyError = openBodyWindow(st, project, &snapshot.payload)
	snapshot.source, snapshot.sourceErr = st.LoadSource(project.ID)
	snapshot.translations, snapshot.translationErr = st.LoadTranslations(project.ID)
	snapshot.narrativeData, snapshot.narrativeErr = st.LoadNarrative(project.ID)
	snapshot.graphData, snapshot.graphErr = st.LoadStoryGraph(project.ID)
	snapshot.graphLog, snapshot.graphLogErr = st.LoadStoryGraphWAL(project.ID)
	return snapshot
}

// applyProjectSnapshot installs a loaded book on the UI thread.
func (a *App) applyProjectSnapshot(snapshot projectSnapshot) {
	if snapshot.failed != nil {
		a.pendingRoute = ""
		a.Error(snapshot.failed.Error())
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
	a.session = NewSession(snapshot.project, payload, snapshot.source, snapshot.translations)
	a.updateWindowTitle()
	a.session.BodyError = snapshot.bodyError
	if snapshot.window != nil {
		a.session.BodyWindow = snapshot.window
		a.session.Payload.Manuscript = ""
		a.session.WordCount = snapshot.window.TotalCharacterCount
	}
	a.session.SourceLoadFailed = snapshot.sourceErr != nil
	a.session.TranslationFailed = snapshot.translationErr != nil
	if snapshot.narrativeErr != nil {
		a.Toast("剧情线读取失败：" + snapshot.narrativeErr.Error())
		a.session.NarrativeError = snapshot.narrativeErr.Error()
	} else if err := a.session.LoadNarrative(snapshot.narrativeData); err != nil {
		a.Toast("剧情线解析失败：" + err.Error())
		a.session.NarrativeError = err.Error()
	}
	if snapshot.graphErr != nil {
		a.Toast("剧情线读取失败：" + snapshot.graphErr.Error())
		a.session.NarrativeGraphError = snapshot.graphErr.Error()
	} else if err := a.session.LoadStoryGraph(snapshot.graphData); err != nil {
		a.Toast("剧情线解析失败：" + err.Error())
		a.session.NarrativeGraphError = err.Error()
	} else if snapshot.graphLogErr != nil {
		a.Toast("剧情线增量日志读取失败：" + snapshot.graphLogErr.Error())
		a.session.NarrativeGraphError = snapshot.graphLogErr.Error()
	} else if _, err := a.session.LoadStoryGraphLog(snapshot.graphLog, graphLogOpen(a.store)); err != nil {
		a.Toast("剧情线增量日志解析失败：" + err.Error())
		a.session.NarrativeGraphError = err.Error()
	}
	a.session.EnsureNarrativeGraph(a)
	a.session.warmAnchorIndex(a)
	if route := a.pendingRoute; route != "" {
		a.pendingRoute = ""
		a.router.Push(route)
	}
}

// CloseProject saves and returns to the shelf.
func (a *App) CloseProject() {
	// A load still running must not install a session after the book was closed.
	a.openRun++
	if a.worldRefreshStop != nil {
		a.worldRefreshStop()
		a.worldRefreshStop = nil
	}
	a.worldRefreshing = false
	a.worldRefreshRun++
	a.worldRefresh = ""
	a.SaveSession()
	if a.session != nil {
		a.session.Stop(a)
		a.session.StopTranslation(a)
	}
	a.session = nil
	a.router.Push("/library")
	a.updateWindowTitle()
}

// SaveSession persists the open book.
