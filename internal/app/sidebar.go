package app

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/app/sidebarview"
	"frthink/internal/core/models"
	"frthink/internal/core/taskrun"
)

func (a *App) sidebar(narrow bool) {
	showsChapters := a.sidebarShowsChapters()
	ctxKey := "shelf"
	if showsChapters {
		ctxKey = "chapters:" + a.session.Project.ID
	}
	props := sidebarview.Props{
		Narrow:            narrow,
		NarrowWidth:       SidebarWidthNarrow,
		UIFont:            a.uiFontFamily(),
		WritePath:         a.bookNavPath(routeWrite),
		ReadPath:          a.bookNavPath(routeRead),
		WorldPath:         a.bookNavPath(routeWorld),
		RoleplayPath:      a.bookNavPath(routeRoleplay),
		ShowsChapters:     showsChapters,
		ContextKey:        ctxKey,
		UpdateNoticeLabel: a.updateNoticeLabel(),
		VisibleProjects:   a.shelf.visibleProjects(false),
		IconChevron:       iconChevron,
		IconPlus:          iconPlus,
		IconSpark:         iconSpark,
		MotionPress:       motionPress,
		MotionSwap:        motionTabSwap,
		Cover:             a.shelf,
		Chrome:            a,
		Nav:               a,
	}
	if s := a.session; s != nil {
		props.HasSession = true
		props.ActiveID = s.Project.ID
		props.ActiveProject = s.Project
		props.ActiveTitle = s.Project.Title
		state := saveLabel(s)
		if state == "未保存" || state == "保存已暂停" {
			props.ActiveMeta = state
		}
	}
	sidebarview.Render(props)
}

// RenderContext renders either the open book's chapters or the shelf list.
func (a *App) RenderContext(showsChapters bool) {
	if showsChapters {
		a.renderSidebarBook()
		return
	}
	a.renderSidebarShelf()
}

// RenderTasks renders the sidebar's background task indicator.
func (a *App) RenderTasks(narrow bool) {
	sidebarview.RenderTasks(sidebarview.TasksProps{
		Rev:         a.tasksRev,
		Source:      a,
		Actions:     a,
		Narrow:      narrow,
		Open:        a.tasksOpen,
		MotionPress: motionPress,
	})
}

// OpenTrash opens the trash shelf.
func (a *App) OpenTrash() {
	a.shelf.setShowTrash(true)
	a.invalidateSidebar()
	a.switchPage("/library")
}

// NewProject starts creating a new book project.
func (a *App) NewProject() {
	a.shelf.NewProject("")
}

// OpenProject opens a project from the sidebar switcher.
func (a *App) OpenProject(project models.Project) {
	a.shelf.OpenProject(project)
}

// OpenUpdates opens the About settings page where updates are managed.
func (a *App) OpenUpdates() {
	a.switchPage(settingsRoute(settingsTabAbout))
}

// BackToShelf leaves the trash view and returns to the library.
func (a *App) BackToShelf() {
	a.shelf.setShowTrash(false)
	a.invalidateSidebar()
	if a.router.Path() != "/library" {
		a.switchPage("/library")
	}
}

// SelectShelfProject opens the selected shelf project unless it is trashed.
func (a *App) SelectShelfProject(project models.Project) {
	if project.IsTrashed() {
		a.switchPage("/library")
		return
	}
	a.shelf.OpenProject(project)
}

// Summary returns the current background task summary.
func (a *App) Summary() taskrun.Summary {
	return a.tasks.Summary()
}

// Cancel requests cancellation for one background task run.
func (a *App) Cancel(kind taskrun.Kind, run uint64) {
	a.tasks.RequestCancel(kind, run)
}

// ClearFinished removes completed background tasks from the summary.
func (a *App) ClearFinished() {
	a.tasks.ClearFinished()
}

// SelectChapter navigates to a chapter from the sidebar directory.
func (a *App) SelectChapter(index int, chapter models.Chapter) {
	a.session.Payload.ReaderOffset = chapter.Location
	switch current := a.router.Path(); {
	case isManuscriptRoute(current):
		a.goToChapter(a.session, index)
	case isWriteRoute(current):
		a.session.reader.JumpReaderChapter(chapter)
		a.switchPage(routeRead(a.session.Project.ID))
	default:
		a.session.reader.JumpReaderChapter(chapter)
		a.invalidateSidebar()
	}
}

// ActiveChapterID returns the chapter highlighted for the current page.
func (a *App) ActiveChapterID() string {
	if a.session == nil {
		return ""
	}
	switch path := ui.Untrack(a.router.Path); {
	case isReadRoute(path):
		if current := a.session.reader.ReaderChapterAt(a.session.reader.readerTopOffset()); current != nil {
			return current.ID
		}
	case isManuscriptRoute(path):
		if current, ok := chapterAtCursor(a.session); ok {
			return current.ID
		}
	}
	return ""
}

// FilterChapters returns chapter indexes matching the directory query.
func (a *App) FilterChapters(query string) []int {
	s := a.session
	chapters := s.Payload.Chapters
	r := s.reader
	if r.chapterFiltered != nil && r.chapterFilterQuery == query && r.chapterFilterCount == len(chapters) {
		return r.chapterFiltered
	}
	filtered := make([]int, 0, len(chapters))
	for i, chapter := range chapters {
		if query == "" || strings.Contains(strings.ToLower(chapter.Title), query) {
			filtered = append(filtered, i)
		}
	}
	r.chapterFilterQuery = query
	r.chapterFilterCount = len(chapters)
	r.chapterFiltered = filtered
	return filtered
}

func (a *App) bookNavPath(route func(string) string) string {
	if a.session == nil {
		return ""
	}
	return route(a.session.Project.ID)
}

func (a *App) updateNoticeLabel() string {
	version := a.updater.availableNotice()
	if version == "" {
		return ""
	}
	return "发现新版本 v" + version
}

// sidebarShowsChapters reports whether the sidebar shows the open book's
// chapter directory. The Reader and full-screen Manuscript pages both show it.
func (a *App) sidebarShowsChapters() bool {
	if a.session == nil {
		return false
	}
	path := ui.Untrack(a.router.Path)
	return isReadRoute(path) || isManuscriptRoute(path)
}

func (a *App) renderSidebarBook() {
	s := a.session
	chapters := s.Payload.Chapters
	startPage := 0
	if s.BodyWindow != nil {
		startPage = s.BodyWindow.StartPage
	}
	sidebarview.RenderBook(sidebarview.BookProps{
		Chapters:        chapters,
		TotalLength:     s.manuscriptOffset() + s.windowUTF16(),
		BodyStartPage:   startPage,
		QuerySig:        s.reader.chapterQuerySignal(),
		InitialActiveID: ui.Untrack(a.ActiveChapterID),
		MotionPress:     motionPress,
		Source:          a,
	})
}

func (a *App) renderSidebarShelf() {
	activeID := ""
	if a.session != nil {
		activeID = a.session.Project.ID
	}
	sidebarview.RenderShelf(sidebarview.ShelfProps{
		Projects:    a.shelf.sidebarProjectsMemo().Peek(),
		ShowTrash:   a.shelf.showTrashSig.Peek(),
		ActiveID:    activeID,
		MotionPress: motionPress,
		Source:      a.shelf,
		Cover:       a.shelf,
		Actions:     a,
	})
}
