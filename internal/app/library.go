package app

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/app/libraryview"
	"frthink/internal/core/models"
)

// shelfController owns the shelf's project list, reactive memos, cover cache,
// scroll position and in-flight project open state.
type shelfController struct {
	app *App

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

func newShelfController(a *App) *shelfController {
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

func (c *shelfController) mutateProjects(fn func(list *[]models.Project) bool) {
	if fn == nil || !fn(&c.projects) {
		return
	}
	c.syncProjectsStore()
	c.rebuildBranchCounts()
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
			Columns:      c.shelfRow,
			Filtered:     func() []models.Project { return c.filteredProjectsMemo().Get() },
			Cover: func(project models.Project) libraryview.Cover {
				return libraryview.Cover{Source: c.projectCoverSource(project), Hue: c.projectHue(project.ID)}
			},
			OnToggleTrash: func() {
				c.setShowTrash(!c.showTrashSig.Peek())
				a.invalidateSidebar()
			},
			OnImport:         func() { a.archive.ImportArchive() },
			OnNewProject:     func() { c.NewProject("") },
			OnOpen:           c.OpenProject,
			OnRead:           func(project models.Project) { c.openProjectTo(project, routeRead(project.ID)) },
			OnBranches:       func(project models.Project) { a.pushPage(routeBranches(project.ID)) },
			OnEditInfo:       a.bookInfo.begin,
			OnExportJSON:     a.exportProject,
			OnExportMarkdown: a.exportProjectBody,
			OnReset: func(project models.Project) {
				a.confirm.ask("重置「"+project.Title+"」？", "保留正文与章节，清空档案、剧情、规则与对话。", true, func() {
					a.resetBookState(project)
				})
			},
			OnTrash:         c.TrashProject,
			OnRestore:       c.RestoreProject,
			OnDeleteForever: c.confirmDeleteProject,
		})
	})
}

func (c *shelfController) librarySearchSignal() *ui.Signal[string] { return &c.librarySearchSig }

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

// bookCover draws the sidebar covers through the shared library renderer,
// using this controller's cover cache and hue assignment.
func (c *shelfController) bookCover(project models.Project, width, height float32) {
	ui.Dynamic(func() {
		c.coverRev.Get()
		libraryview.BookCover(project, libraryview.Cover{
			Source: c.projectCoverSource(project),
			Hue:    c.projectHue(project.ID),
		}, width, height)
	})
}
