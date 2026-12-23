package app

import (
	"github.com/egoist/mygo/ui"

	"frthink/internal/app/libraryview"
	"frthink/internal/core/models"
)

// shelfState holds the shelf's project list, cached filters, cover cache and
// scroll position.
type shelfState struct {
	projects         []models.Project
	branchCounts     map[string]int
	projectHues      map[string]float64
	newTitle         string
	showTrash        bool
	projectsRev      uint64
	shelfVisibleKey  shelfVisibleKey
	shelfVisible     []models.Project
	shelfVisibleOK   bool
	shelfFilterKey   shelfFilterKey
	shelfFiltered    []models.Project
	shelfFilterOK    bool
	sidebarListKey   shelfSidebarKey
	sidebarList      []models.Project
	sidebarListOK    bool
	coverCache       map[string]coverCacheEntry
	coverOrder       []string
	coverBytes       int
	coverSeq         uint64
	librarySearchSig *ui.Signal[string]
	shelfScroll      *ui.ScrollState
}

// library is the shelf dashboard: the page title, one quiet summary line and a
// grid of covers. The same grid switches to the trash.
func (a *App) library() {
	projects := a.cachedVisibleProjects(a.showTrash)
	trashCount := len(projects)
	if !a.showTrash {
		trashCount = a.countProjects(true)
	}
	libraryview.Render(libraryview.Props{
		UIFont:       a.uiFontFamily(),
		ContentWidth: a.contentWidth(),
		ShowTrash:    a.showTrash,
		TrashCount:   trashCount,
		Projects:     projects,
		ProjectsRev:  a.projectsRev,
		Search:       a.librarySearchSignal(),
		Scroll:       a.shelfScroll,
		Columns:      a.shelfRow,
		Filtered:     func() []models.Project { return a.cachedFilteredProjects(projects, a.showTrash) },
		Cover: func(project models.Project) libraryview.Cover {
			return libraryview.Cover{Source: a.projectCoverSource(project), Hue: a.projectHue(project.ID)}
		},
		OnToggleTrash: func() {
			a.showTrash = !a.showTrash
			a.invalidateSidebar()
			a.Invalidate()
		},
		OnImport:         a.ImportArchive,
		OnNewProject:     func() { a.NewProject("") },
		OnOpen:           a.OpenProject,
		OnRead:           func(project models.Project) { a.openProjectTo(project, routeRead(project.ID)) },
		OnBranches:       func(project models.Project) { a.pushPage(routeBranches(project.ID)) },
		OnEditInfo:       a.beginBookInfo,
		OnExportJSON:     a.exportProject,
		OnExportMarkdown: a.exportProjectBody,
		OnReset: func(project models.Project) {
			a.askConfirm("重置「"+project.Title+"」？", "保留正文与章节，清空档案、剧情、规则与对话。", true, func() {
				a.resetBookState(project)
			})
		},
		OnTrash:         a.TrashProject,
		OnRestore:       a.RestoreProject,
		OnDeleteForever: a.confirmDeleteProject,
	})
}

func (a *App) librarySearchSignal() *ui.Signal[string] {
	if a.librarySearchSig == nil {
		a.librarySearchSig = ui.NewSignal("")
	}
	return a.librarySearchSig
}

// shelfRow is how many cards fit side by side in the shelf: never one in a wide
// window, never more than six.
func (a *App) shelfRow() int {
	available := a.contentWidth() - Space6*2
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

func (a *App) confirmDeleteProject(project models.Project) {
	a.confirmDelete("彻底删除「"+project.Title+"」？", func() {
		a.DeleteProjectForever(project)
	})
}

// bookCover draws the sidebar covers through the shared library renderer,
// using this app's cover cache and hue assignment.
func (a *App) bookCover(project models.Project, width, height float32) {
	libraryview.BookCover(project, libraryview.Cover{
		Source: a.projectCoverSource(project),
		Hue:    a.projectHue(project.ID),
	}, width, height)
}
