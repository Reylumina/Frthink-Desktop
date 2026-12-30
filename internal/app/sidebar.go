package app

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/app/sidebarview"
	"frthink/internal/core/models"
	"frthink/internal/core/taskrun"
)

// bookSwitcherName is the switcher's accessible name, kept package-local for
// existing layout tests.
const bookSwitcherName = sidebarview.BookSwitcherName

func (a *App) sidebar(narrow bool) {
	showsChapters := a.sidebarShowsChapters()
	ctxKey := "shelf"
	if showsChapters {
		ctxKey = "chapters:" + a.session.Project.ID
	}
	props := sidebarview.Props{
		Narrow:                 narrow,
		NarrowWidth:            SidebarWidthNarrow,
		UIFont:                 a.uiFontFamily(),
		WritePath:              a.bookNavPath(routeWrite),
		ReadPath:               a.bookNavPath(routeRead),
		WorldPath:              a.bookNavPath(routeWorld),
		ShowsChapters:          showsChapters,
		ContextKey:             ctxKey,
		UpdateNoticeLabel:      a.updateNoticeLabel(),
		VisibleProjects:        a.shelf.visibleProjects(false),
		IconChevron:            iconChevron,
		IconPlus:               iconPlus,
		IconSpark:              iconSpark,
		MotionPress:            motionPress,
		MotionSwap:             motionTabSwap,
		RenderCover:            a.shelf.bookCover,
		RenderNavRow:           func(label, path string) { a.navRow(nil, label, path) },
		RenderNavIcon:          func(label, path string) { a.navIcon(nil, label, path) },
		RenderAppearanceButton: a.appearanceCycleButton,
		RenderContext: func() {
			if showsChapters {
				a.renderSidebarBook()
			} else {
				a.renderSidebarShelf()
			}
		},
		RenderTasks: func() {
			ui.Dynamic(func() {
				if a.tasksRev != nil {
					a.tasksRev.Get()
				}
				snapshot := a.tasks.Snapshot()
				if len(snapshot) == 0 {
					return
				}
				items := make([]sidebarview.TaskItem, 0, len(snapshot))
				activeCount, failedCount := 0, 0
				for _, entry := range snapshot {
					switch entry.Status {
					case taskrun.StatusRunning:
						activeCount++
					case taskrun.StatusFailed:
						failedCount++
					}
					items = append(items, sidebarview.TaskItem{
						Kind:    string(entry.Kind),
						Label:   entry.Label,
						Status:  string(entry.Status),
						Stage:   entry.Stage,
						Done:    entry.Done,
						Total:   entry.Total,
						Message: entry.Message,
						Err:     entry.Err,
					})
				}
				sidebarview.RenderTasks(sidebarview.TasksProps{
					Items:       items,
					ActiveCount: activeCount,
					FailedCount: failedCount,
					Narrow:      narrow,
					Open:        a.tasksOpen,
					MotionPress: motionPress,
				})
			})
		},
		OnOpenTrash: func() {
			a.shelf.setShowTrash(true)
			a.invalidateSidebar()
			a.switchPage("/library")
		},
		OnNewProject:  func() { a.shelf.NewProject("") },
		OnOpenProject: a.shelf.OpenProject,
		OnOpenUpdates: func() { a.switchPage(settingsRoute(settingsTabAbout)) },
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

// sidebarActiveChapterID resolves the chapter highlighted in the rail for the
// current page: the reader viewport on the Reader page and the editor cursor on
// the full-screen Manuscript page.
func sidebarActiveChapterID(s *Session, path string) string {
	if s == nil {
		return ""
	}
	switch {
	case isReadRoute(path):
		if current := s.reader.ReaderChapterAt(s.reader.readerTopOffset()); current != nil {
			return current.ID
		}
	case isManuscriptRoute(path):
		if current, ok := chapterAtCursor(s); ok {
			return current.ID
		}
	}
	return ""
}

func (a *App) renderSidebarBook() {
	s := a.session
	path := ui.Untrack(a.router.Path)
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
		InitialActiveID: ui.Untrack(func() string { return sidebarActiveChapterID(s, path) }),
		CurrentActiveID: func() string { return sidebarActiveChapterID(s, path) },
		FilterChapters:  func(query string) []int { return s.sidebarFilteredChapters(chapters, query) },
		MotionPress:     motionPress,
		OnSelectChapter: func(index int, chapter models.Chapter) {
			s.Payload.ReaderOffset = chapter.Location
			switch current := a.router.Path(); {
			case isManuscriptRoute(current):
				a.goToChapter(s, index)
			case isWriteRoute(current):
				s.reader.JumpReaderChapter(chapter)
				a.switchPage(routeRead(s.Project.ID))
			default:
				s.reader.JumpReaderChapter(chapter)
				a.invalidateSidebar()
			}
		},
	})
}

func (s *Session) sidebarFilteredChapters(chapters []models.Chapter, query string) []int {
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
		MetaFor:     func(project models.Project) string { return sidebarMeta(project, a.shelf.branchCounts) },
		RenderCover: a.shelf.bookCover,
		OnBackToShelf: func() {
			a.shelf.setShowTrash(false)
			a.invalidateSidebar()
			if a.router.Path() != "/library" {
				a.switchPage("/library")
			}
		},
		OnSelect: func(project models.Project) {
			if project.IsTrashed() {
				a.switchPage("/library")
			} else {
				a.shelf.OpenProject(project)
			}
		},
	})
}
