package app

import (
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"frthink/internal/app/libraryview"
	"frthink/internal/core/models"
	"frthink/internal/engine/runtime"
	"frthink/internal/engine/workspace"
)

// shelfController owns the shelf's project list, reactive memos, cover cache,
// scroll position and in-flight project open state.
type shelfController struct {
	app *shelfPort

	projects         []models.Project
	projectsStore    *ui.Store[[]models.Project]
	projectsRev      uint64
	branchCounts     map[string]int
	projectHues      map[string]float64
	newTitle         string
	showTrashSig     ui.Signal[bool]
	openProjectSig   ui.Signal[string]
	visibleMemo      *ui.Memo[[]models.Project]
	filteredMemo     *ui.Memo[[]models.Project]
	sidebarMemo      *ui.Memo[[]models.Project]
	coverCache       map[string]coverCacheEntry
	coverOrder       []string
	coverBytes       int
	coverSeq         uint64
	coverRev         ui.Signal[uint64]
	librarySearchSig ui.Signal[string]
	shelfScroll      *ui.ScrollState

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

type shelfPort struct {
	*appLifecycleState
	*appSessionState
	*settingsService
	ws              *workspace.Service
	router          *ui.Router
	archive         *archiveController
	bookInfo        *bookInfoController
	confirm         *confirmController
	corpus          *corpusController
	overflowMenuKey *ui.Signal[string]
	pcCoreCtrl      *pcCoreController
	promptReview    *promptReviewController
	railHidden      *ui.Signal[bool]
	rewrite         *rewriteController
	rules           *rulesController
	world           *worldController
	writer          *writerController
	fnError         func(string)
	fnToast         func(string)
	fnInvalidate    func()
	fnSidebar       func()
	fnSaveSession   func()
	fnPush          func(string)
	fnReplace       func(string)
	fnSwitch        func(string)
	fnExport        func(models.Project)
	fnExportBody    func(models.Project)
	fnResetBook     func(models.Project)
	fnGoBack        func(string)
	fnScheduleSave  func()
	fnBumpSignal    func(*ui.Signal[uint64])
	fnReplaceProj   func(models.Project)
	fnDiagnostic    func(models.DiagnosticEvent)
	fnReady         func(*models.ProviderSetting) (*models.ProviderSetting, string, bool)
	fnRuntime       func() *runtime.ProviderRuntime
	fnUIFont        func() string
	fnContentWidth  func() float32
	fnUpdateTitle   func()
}

func (p *shelfPort) Error(text string) { p.fnError(text) }

func (p *shelfPort) Toast(text string) { p.fnToast(text) }

func (p *shelfPort) Invalidate() { p.fnInvalidate() }

func (p *shelfPort) invalidateSidebar() { p.fnSidebar() }

func (p *shelfPort) SaveSession() { p.fnSaveSession() }

func (p *shelfPort) pushPage(path string) { p.fnPush(path) }

func (p *shelfPort) replacePage(path string) { p.fnReplace(path) }

func (p *shelfPort) switchPage(path string) { p.fnSwitch(path) }

func (p *shelfPort) exportProject(project models.Project) { p.fnExport(project) }

func (p *shelfPort) exportProjectBody(project models.Project) { p.fnExportBody(project) }

func (p *shelfPort) resetBookState(project models.Project) { p.fnResetBook(project) }

func (p *shelfPort) Workspace() *workspace.Service { return p.ws }

func (p *shelfPort) goBack(fallback string) { p.fnGoBack(fallback) }

func (p *shelfPort) scheduleSettingsSave() { p.fnScheduleSave() }

func (p *shelfPort) bumpSignal(sig *ui.Signal[uint64]) { p.fnBumpSignal(sig) }

func (p *shelfPort) replaceProject(project models.Project) { p.fnReplaceProj(project) }

func (p *shelfPort) recordDiagnostic(ev models.DiagnosticEvent) { p.fnDiagnostic(ev) }

func (p *shelfPort) readyProvider(provider *models.ProviderSetting) (*models.ProviderSetting, string, bool) {
	return p.fnReady(provider)
}

func (p *shelfPort) providerRuntime() *runtime.ProviderRuntime { return p.fnRuntime() }

func (p *shelfPort) uiFontFamily() string { return p.fnUIFont() }

func (p *shelfPort) contentWidth() float32 { return p.fnContentWidth() }

func (p *shelfPort) updateWindowTitle() { p.fnUpdateTitle() }

func newShelfController(a *shelfPort) *shelfController {
	return &shelfController{
		app:         a,
		coverCache:  map[string]coverCacheEntry{},
		shelfScroll: ui.NewScrollState(),
	}
}

func (c *shelfController) initShelfMemos() {
	if c.projectsStore == nil {
		c.projectsStore = ui.NewStore(slices.Clone(c.projects))
	}
	if c.visibleMemo != nil {
		return
	}
	c.visibleMemo = ui.NewMemoFunc(func() []models.Project {
		projects := c.projectsStore.Get()
		trash := c.showTrashSig.Get()
		out := make([]models.Project, 0, len(projects))
		for _, project := range projects {
			if project.IsTrashed() == trash {
				out = append(out, project)
			}
		}
		return out
	}, nil)
	c.filteredMemo = ui.NewMemoFunc(func() []models.Project {
		visible := c.visibleMemo.Get()
		trash := c.showTrashSig.Get()
		search := c.librarySearchSig.Get()
		if trash || strings.TrimSpace(search) == "" {
			return visible
		}
		return filterShelfProjects(visible, search)
	}, nil)
	c.sidebarMemo = ui.NewMemoFunc(func() []models.Project {
		projects := c.projectsStore.Get()
		trash := c.showTrashSig.Get()
		openID := c.openProjectSig.Get()
		return slices.DeleteFunc(slices.Clone(projects), func(project models.Project) bool {
			return project.IsTrashed() != trash || project.ID == openID
		})
	}, nil)
}

func (c *shelfController) setProjects(projects []models.Project) {
	c.projects = projects
	c.syncProjectsStore()
	c.rebuildBranchCounts()
}

func (c *shelfController) replaceProject(project models.Project) bool {
	for i := range c.projects {
		if c.projects[i].ID != project.ID {
			continue
		}
		c.projects[i] = project
		slices.SortStableFunc(c.projects, compareProjectUpdated)
		c.syncProjectsStore()
		c.rebuildBranchCounts()
		return true
	}
	return false
}

func (c *shelfController) projectByID(id string) (models.Project, bool) {
	for _, project := range c.projects {
		if project.ID == id {
			return project, true
		}
	}
	return models.Project{}, false
}

func (c *shelfController) projectSnapshot() []models.Project {
	return slices.Clone(c.projects)
}

func (c *shelfController) setPendingRoute(route string) {
	c.pendingRoute = route
}

func compareProjectUpdated(left, right models.Project) int {
	return right.UpdatedAt.Truncate(time.Second).Compare(left.UpdatedAt.Truncate(time.Second))
}

func (c *shelfController) syncProjectsStore() {
	c.projectsRev++
	if c.projectsStore == nil {
		c.projectsStore = ui.NewStore(slices.Clone(c.projects))
		return
	}
	reconcileStore(c.projectsStore, c.projects, func(p models.Project) string { return p.ID })
}

func (c *shelfController) bumpCoverRev() {
	c.coverRev.Set(c.coverRev.Peek() + 1)
}

func (c *shelfController) setShowTrash(trash bool) {
	if c.showTrashSig.Peek() != trash {
		c.showTrashSig.Set(trash)
	}
}

func (c *shelfController) setOpenProjectID(id string) {
	if c.openProjectSig.Peek() != id {
		c.openProjectSig.Set(id)
	}
}

func (c *shelfController) clearProjectCaches() {
	c.visibleMemo = nil
	c.filteredMemo = nil
	c.sidebarMemo = nil
	c.initShelfMemos()
}

func (c *shelfController) visibleProjectsMemo() *ui.Memo[[]models.Project] {
	c.initShelfMemos()
	return c.visibleMemo
}

func (c *shelfController) filteredProjectsMemo() *ui.Memo[[]models.Project] {
	c.initShelfMemos()
	return c.filteredMemo
}

func (c *shelfController) sidebarProjectsMemo() *ui.Memo[[]models.Project] {
	c.initShelfMemos()
	return c.sidebarMemo
}

// library is the shelf dashboard: the page title, one quiet summary line and a
// grid of covers. The same grid switches to the trash.
func (c *shelfController) library() {
	a := c.app
	ui.Dynamic(func() {
		trash := c.showTrashSig.Get()
		projects := c.visibleProjectsMemo().Get()
		trashCount := len(projects)
		if !trash {
			trashCount = c.countProjects(true)
		}
		libraryview.Render(libraryview.Props{
			UIFont:       a.uiFontFamily(),
			ContentWidth: a.contentWidth(),
			ShowTrash:    trash,
			TrashCount:   trashCount,
			Projects:     projects,
			ProjectsRev:  c.projectsRev,
			CoverRev:     &c.coverRev,
			Search:       c.librarySearchSignal(),
			Scroll:       c.shelfScroll,
			Source:       c,
			Nav:          c,
			Books:        c,
		})
	})
}

func (c *shelfController) FilteredProjects() []models.Project {
	return c.filteredProjectsMemo().Get()
}

func (c *shelfController) GridColumns() int {
	return c.shelfRow()
}

func (c *shelfController) ProjectCover(project models.Project) libraryview.Cover {
	return libraryview.Cover{Source: c.projectCoverSource(project), Hue: c.projectHue(project.ID)}
}

func (c *shelfController) ToggleTrash() {
	c.setShowTrash(!c.showTrashSig.Peek())
	c.app.invalidateSidebar()
}

func (c *shelfController) ImportArchive() {
	c.app.archive.ImportArchive()
}

func (c *shelfController) CreateProject() {
	c.NewProject("")
}

func (c *shelfController) ReadProject(project models.Project) {
	c.openProjectTo(project, routeRead(project.ID))
}

func (c *shelfController) OpenBranches(project models.Project) {
	c.app.pushPage(routeBranches(project.ID))
}

func (c *shelfController) EditInfo(project models.Project) {
	c.app.bookInfo.begin(project)
}

func (c *shelfController) ExportJSON(project models.Project) {
	c.app.exportProject(project)
}

func (c *shelfController) ExportMarkdown(project models.Project) {
	c.app.exportProjectBody(project)
}

func (c *shelfController) ResetProject(project models.Project) {
	c.app.confirm.ask("重置「"+project.Title+"」？", "保留正文与章节，清空档案、剧情、规则与对话。", true, func() {
		c.app.resetBookState(project)
	})
}

func (c *shelfController) RequestDeleteProject(project models.Project) {
	c.confirmDeleteProject(project)
}

func (c *shelfController) librarySearchSignal() *ui.Signal[string] {
	return &c.librarySearchSig
}

// shelfRow is how many cards fit side by side in the shelf: never one in a wide
// window, never more than six.
func (c *shelfController) shelfRow() int {
	available := c.app.contentWidth() - Space6*2
	columns := min(max(int((available+Space5)/(shelfCardWidth+Space5)), 2), 6)
	return columns
}

// Shelf card geometry, kept under the package-local names the shelf layout
// tests already read.
const (
	shelfCardWidth   = libraryview.CardWidth
	shelfCoverHeight = libraryview.CoverHeight
	shelfRowHeight   = libraryview.RowHeight
)

func (c *shelfController) confirmDeleteProject(project models.Project) {
	c.app.confirm.confirmDelete("彻底删除「"+project.Title+"」？", func() {
		c.DeleteProjectForever(project)
	})
}

// RenderCover draws the sidebar covers through the shared library renderer,
// using this controller's cover cache and hue assignment.
func (c *shelfController) RenderCover(project models.Project, width, height float32) {
	ui.Dynamic(func() {
		c.coverRev.Get()
		libraryview.BookCover(project, libraryview.Cover{
			Source: c.projectCoverSource(project),
			Hue:    c.projectHue(project.ID),
		}, width, height)
	})
}

func (c *shelfController) Meta(project models.Project) string {
	return sidebarMeta(project, c.branchCounts)
}
