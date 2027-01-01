package app

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/app/sidebarview"
	"frthink/internal/core/models"
	"frthink/internal/core/taskrun"
	"frthink/internal/kit"
)

// sidebarController owns the workspace rail: destination navigation, chapter
// selection, update notices and the background task popover state.
type sidebarController struct {
	app        *sidebarPort
	shelf      *shelfController
	tasks      *taskrun.Registry
	updater    *updateController
	appearance *appearanceController
	tasksRev   ui.Signal[uint64]
	tasksOpen  ui.Signal[bool]
}

type sidebarPort struct {
	*appRuntime
	commonUIActions
}

func newSidebarController(
	a *sidebarPort,
	shelf *shelfController,
	tasks *taskrun.Registry,
	updater *updateController,
	appearance *appearanceController,
) *sidebarController {
	return &sidebarController{
		app:        a,
		shelf:      shelf,
		tasks:      tasks,
		updater:    updater,
		appearance: appearance,
	}
}

func (c *sidebarController) bumpTasks() {
	c.tasksRev.Set(c.tasksRev.Peek() + 1)
}

// region draws the workspace rail in its narrow or wide shell slot.
func (c *sidebarController) region(narrow bool) {
	draw := func() {
		c.app.sidebarRev.Get()
		_ = c.app.routePath()
		c.render(narrow)
	}
	if narrow {
		ui.Dynamic(draw)
		kit.VerticalRule()
		return
	}
	ui.Box().Style(style.Width(SidebarWidthWide), style.Height(style.Fill)).Children(func() {
		ui.Dynamic(draw)
	})
}

func (c *sidebarController) render(narrow bool) {
	s := c.app.Session()
	showsChapters := c.showsChapters()
	ctxKey := "shelf"
	if showsChapters {
		ctxKey = "chapters:" + s.Project.ID
	}
	activeID := ""
	if s != nil {
		activeID = s.Project.ID
	}
	props := sidebarview.Props{
		Narrow:            narrow,
		NarrowWidth:       SidebarWidthNarrow,
		UIFont:            c.app.uiFontFamily(),
		ActiveSection:     activeSection(ui.Untrack(c.app.routePath)),
		HasSession:        s != nil,
		ActiveID:          activeID,
		WritePath:         bookNavPath(s, routeWrite),
		ReadPath:          bookNavPath(s, routeRead),
		WorldPath:         bookNavPath(s, routeWorld),
		RoleplayPath:      bookNavPath(s, routeRoleplay),
		ShowsChapters:     showsChapters,
		ContextKey:        ctxKey,
		UpdateNoticeLabel: c.updateNoticeLabel(),
		VisibleProjects:   c.shelf.visibleProjects(false),
		Cover:             c.shelf,
		Books:             c.shelf,
		Updates:           c.updater,
		Nav:               c,
		Appearance:        c.appearance,
		Tasks: sidebarview.TasksProps{
			Rev:     &c.tasksRev,
			Narrow:  narrow,
			Open:    &c.tasksOpen,
			Source:  c.tasks,
			Actions: c.tasks,
		},
	}
	if s != nil {
		props.ActiveProject = s.Project
		props.ActiveTitle = s.Project.Title
		state := saveLabel(s)
		if state == "未保存" || state == "保存已暂停" {
			props.ActiveMeta = state
		}
	}
	if showsChapters {
		props.Book = c.bookProps(s)
	} else {
		props.Shelf = c.shelfProps(activeID)
	}
	sidebarview.Render(props)
}

func (c *sidebarController) bookProps(s *Session) sidebarview.BookProps {
	startPage := 0
	if s.BodyWindow != nil {
		startPage = s.BodyWindow.StartPage
	}
	return sidebarview.BookProps{
		Chapters:      s.Payload.Chapters,
		TotalLength:   s.manuscriptOffset() + s.windowUTF16(),
		BodyStartPage: startPage,
		QuerySig:      s.reader.chapterQuerySignal(),
		Source:        s.reader,
		Actions:       c,
	}
}

func (c *sidebarController) shelfProps(activeID string) sidebarview.ShelfProps {
	return sidebarview.ShelfProps{
		Projects:  c.shelf.sidebarProjectsMemo().Peek(),
		ShowTrash: c.shelf.showTrashSig.Peek(),
		ActiveID:  activeID,
		Source:    c.shelf,
		Cover:     c.shelf,
		Actions:   c.shelf,
	}
}

// OpenDestination switches to a top-level section from the sidebar rail.
func (c *sidebarController) OpenDestination(label, path string) {
	if path == "" {
		if label == "创作" {
			c.shelf.CreateProject()
			return
		}
		c.app.Toast("尚未打开书项目")
		if c.app.routePath() != "/library" {
			c.app.switchPage("/library")
		}
		return
	}
	if c.app.routePath() != path {
		c.app.switchPage(path)
	}
}

// ActiveChapterID returns the chapter highlighted for the current page.
func (c *sidebarController) ActiveChapterID() string {
	s := c.app.Session()
	if s == nil {
		return ""
	}
	switch path := ui.Untrack(c.app.routePath); {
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

// OpenChapter navigates to a chapter from the sidebar directory.
func (c *sidebarController) OpenChapter(index int, chapter models.Chapter) {
	s := c.app.Session()
	if s == nil {
		return
	}
	s.Payload.ReaderOffset = chapter.Location
	switch current := c.app.routePath(); {
	case isManuscriptRoute(current):
		goToChapter(s, c.app, index)
	case isWriteRoute(current):
		s.reader.JumpReaderChapter(chapter)
		c.app.switchPage(routeRead(s.Project.ID))
	default:
		s.reader.JumpReaderChapter(chapter)
		c.app.invalidateSidebar()
	}
}

func (c *sidebarController) updateNoticeLabel() string {
	version := c.updater.availableNotice()
	if version == "" {
		return ""
	}
	return "发现新版本 v" + version
}

// showsChapters reports whether the sidebar shows the open book's chapter
// directory. The Reader and full-screen Manuscript pages both show it.
func (c *sidebarController) showsChapters() bool {
	if c.app.Session() == nil {
		return false
	}
	path := ui.Untrack(c.app.routePath)
	return isReadRoute(path) || isManuscriptRoute(path)
}

func bookNavPath(s *Session, route func(string) string) string {
	if s == nil {
		return ""
	}
	return route(s.Project.ID)
}

func activeSection(path string) string {
	switch {
	case path == "/library":
		return "library"
	case isWriteRoute(path):
		return "write"
	case isReadRoute(path) || isTranslateRoute(path):
		return "read"
	case isWorldRoute(path):
		return "world"
	case isRoleplayRoute(path):
		return "roleplay"
	case path == "/universe":
		return "universe"
	case path == "/settings" || strings.HasPrefix(path, "/materials/"):
		return "settings"
	default:
		return ""
	}
}
