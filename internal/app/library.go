package app

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/app/libraryview"
	"frthink/internal/core/models"
)

// shelfState holds the shelf's project list, reactive memos, cover cache and
// scroll position.
type shelfState struct {
	projects         []models.Project
	branchCounts     map[string]int
	projectHues      map[string]float64
	newTitle         string
	showTrash        bool
	projectsRevSig   ui.Signal[uint64]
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
}

func (s *shelfState) initShelfMemos() {
	if s.visibleMemo != nil {
		return
	}
	s.visibleMemo = ui.NewMemoFunc(func() []models.Project {
		_ = s.projectsRevSig.Get()
		trash := s.showTrashSig.Get()
		out := make([]models.Project, 0, len(s.projects))
		for _, project := range s.projects {
			if project.IsTrashed() == trash {
				out = append(out, project)
			}
		}
		return out
	}, nil)
	s.filteredMemo = ui.NewMemoFunc(func() []models.Project {
		visible := s.visibleMemo.Get()
		trash := s.showTrashSig.Get()
		search := s.librarySearchSig.Get()
		if trash || strings.TrimSpace(search) == "" {
			return visible
		}
		return filterShelfProjects(visible, search)
	}, nil)
	s.sidebarMemo = ui.NewMemoFunc(func() []models.Project {
		_ = s.projectsRevSig.Get()
		trash := s.showTrashSig.Get()
		openID := s.openProjectSig.Get()
		return slices.DeleteFunc(slices.Clone(s.projects), func(project models.Project) bool {
			return project.IsTrashed() != trash || project.ID == openID
		})
	}, nil)
}

func (s *shelfState) bumpProjectsRev() {
	s.projectsRevSig.Set(s.projectsRevSig.Peek() + 1)
}

func (s *shelfState) bumpCoverRev() {
	s.coverRev.Set(s.coverRev.Peek() + 1)
}

func (s *shelfState) setShowTrash(trash bool) {
	s.showTrash = trash
	if s.showTrashSig.Peek() != trash {
		s.showTrashSig.Set(trash)
	}
}

func (s *shelfState) setOpenProjectID(id string) {
	if s.openProjectSig.Peek() != id {
		s.openProjectSig.Set(id)
	}
}

func (s *shelfState) clearProjectCaches() {
	s.visibleMemo = nil
	s.filteredMemo = nil
	s.sidebarMemo = nil
	s.initShelfMemos()
}

func (s *shelfState) visibleProjectsMemo() *ui.Memo[[]models.Project] {
	s.initShelfMemos()
	return s.visibleMemo
}

func (s *shelfState) filteredProjectsMemo() *ui.Memo[[]models.Project] {
	s.initShelfMemos()
	return s.filteredMemo
}

func (s *shelfState) sidebarProjectsMemo() *ui.Memo[[]models.Project] {
	s.initShelfMemos()
	return s.sidebarMemo
}

// library is the shelf dashboard: the page title, one quiet summary line and a
// grid of covers. The same grid switches to the trash.
func (a *App) library() {
	ui.Dynamic(func() {
		trash := a.showTrashSig.Get()
		projects := a.visibleProjectsMemo().Peek()
		trashCount := len(projects)
		if !trash {
			trashCount = a.countProjects(true)
		}
		libraryview.Render(libraryview.Props{
			UIFont:       a.uiFontFamily(),
			ContentWidth: a.contentWidth(),
			ShowTrash:    trash,
			TrashCount:   trashCount,
			Projects:     projects,
			ProjectsRev:  a.projectsRevSig.Peek(),
			CoverRev:     &a.coverRev,
			Search:       a.librarySearchSignal(),
			Scroll:       a.shelfScroll,
			Columns:      a.shelfRow,
			Filtered:     func() []models.Project { return a.filteredProjectsMemo().Get() },
			Cover: func(project models.Project) libraryview.Cover {
				return libraryview.Cover{Source: a.projectCoverSource(project), Hue: a.projectHue(project.ID)}
			},
			OnToggleTrash: func() {
				a.setShowTrash(!a.showTrash)
				a.invalidateSidebar()
			},
			OnImport:         func() { a.archive.ImportArchive() },
			OnNewProject:     func() { a.NewProject("") },
			OnOpen:           a.OpenProject,
			OnRead:           func(project models.Project) { a.openProjectTo(project, routeRead(project.ID)) },
			OnBranches:       func(project models.Project) { a.pushPage(routeBranches(project.ID)) },
			OnEditInfo:       a.bookInfo.begin,
			OnExportJSON:     a.exportProject,
			OnExportMarkdown: a.exportProjectBody,
			OnReset: func(project models.Project) {
				a.confirm.ask("重置「"+project.Title+"」？", "保留正文与章节，清空档案、剧情、规则与对话。", true, func() {
					a.resetBookState(project)
				})
			},
			OnTrash:         a.TrashProject,
			OnRestore:       a.RestoreProject,
			OnDeleteForever: a.confirmDeleteProject,
		})
	})
}

func (a *App) librarySearchSignal() *ui.Signal[string] { return &a.librarySearchSig }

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
	a.confirm.confirmDelete("彻底删除「"+project.Title+"」？", func() {
		a.DeleteProjectForever(project)
	})
}

// bookCover draws the sidebar covers through the shared library renderer,
// using this app's cover cache and hue assignment.
func (a *App) bookCover(project models.Project, width, height float32) {
	ui.Dynamic(func() {
		a.coverRev.Get()
		libraryview.BookCover(project, libraryview.Cover{
			Source: a.projectCoverSource(project),
			Hue:    a.projectHue(project.ID),
		}, width, height)
	})
}
