// Package app is the native MyGo desktop interface: the shelf, the
// writing desk and settings. It keeps UI state in plain structs and builds
// the interface with ui.Column, ui.List, ui/editor and ui/markdown, as
// MyGo's own examples do.
package app

import (
	"context"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"

	"frthink/internal/core/diagnostics"
	"frthink/internal/core/models"
	"frthink/internal/core/pccore"
	"frthink/internal/core/prompts"
	"frthink/internal/core/store"
	"frthink/internal/version"
)

type tagDraft struct {
	draft  string
	synced string
}

type rangeDraft struct {
	start       string
	end         string
	syncedStart int
	syncedEnd   int
}

// App is the whole application state. MyGo calls View on the UI thread.
type App struct {
	store  *store.Store
	window *mygo.Window
	router *ui.Router

	settings models.AppSettings
	projects []models.Project

	projectList  ui.ListState
	branchCounts map[string]int
	newTitle     string
	showTrash    bool

	session *Session
	md      markdown.Options
	icon    ui.ImageSource

	toasts    []toastEntry
	nextToast uint64
	lastError string

	settingsProvider int
	apiKeyDraft      string
	apiKeyTimer      *time.Timer
	settingsStatus   string
	apiKeys          map[string]string
	closed           bool
	settingsTimer    *time.Timer
	settingsWriting  bool
	settingsPending  bool
	settingsMu       sync.Mutex

	worldSection       string
	worldCharacter     int
	worldEvent         int
	worldWorldbook     int
	worldCharacterList ui.ListState
	worldEventList     ui.ListState
	worldWorldbookList ui.ListState
	newCharacterName   string
	newEventTitle      string
	newWorldbookTitle  string
	worldCharQuery     string
	worldCharSortByNew bool
	worldGroupOpen     bool
	charLibraryOpen    bool
	worldEventQuery    string
	worldBookQuery     string
	worldKeysFor       string
	worldKeysDraft     string

	promptSnapshots ui.ListState
	selectedPrompt  int

	translationList ui.ListState

	// chatSelection is the transcript's multi-select mode. While it is on the
	// composer gives its place to the selection bar and every turn takes a check
	// box, the way iOS replaces the input with WriterSelectionBar.
	chatSelection bool
	chatSelected  map[string]bool
	// rail holds the anchor rail's drag and click-jump state. It lives in
	// chat_rail.go beside the code that drives it.
	rail                chatRailState
	rulesUpdating       bool
	rulesStatus         string
	rulesRun            int
	rulesStop           context.CancelFunc
	rulesAuto           bool
	rulesProjectID      string
	rulesEditing        bool
	rulesDraft          string
	rulesLoadedFor      string
	rulesNotice         string
	bodyMenuOpen        bool
	replyMenuID         string
	writerMaterialsOpen bool
	writerMoreOpen      bool
	archiveProjectID    string
	storageBytes        int64
	storageMeasured     bool
	focusMode           bool
	railHidden          bool
	sidebarWidth        float32
	// previewWidth is the manuscript column beside the conversation.
	previewWidth       float32
	chatStatsOpen      bool
	chatThinkingOpen   map[string]bool
	chatReplyOpen      map[string]bool
	modelMenuOpen      bool
	chatModelOptions   map[string][]string
	chatModelBusy      map[string]bool
	chatModelErr       map[string]string
	modelSearch        string
	paletteOpen        bool
	paletteQuery       string
	paletteIndex       int
	fileDialogOpen     bool
	fileDialog         fileDialogState
	lastFileDir        string
	confirmOpen        bool
	confirmTitle       string
	confirmMessage     string
	confirmDestructive bool
	confirmAccept      func()
	rewriteOpen        bool
	rewriteInstruction string
	rewriteResult      string
	rewriteSelected    string
	rewriteBefore      string
	rewriteAfter       string
	rewriteStartByte   int
	rewriteEndByte     int
	rewriteError       string
	rewriteLoading     bool
	rewriteRun         int
	rewriteStop        context.CancelFunc
	bookInfoOpen       bool
	bookInfoID         string
	bookTitleDraft     string
	bookSynopsisDraft  string
	bookCoverPayload   string
	coverCache         map[string]ui.ImageSource
	coverOrder         []string
	rulesCacheID       string
	rulesCacheWorld    models.WorldBook
	rulesCacheLoaded   bool

	corpusLibrary      int
	newCorpusName      string
	newCorpusTitle     string
	newCorpusCategory  string
	newCorpusText      string
	corpusSearch       string
	corpusExtractDraft string
	corpusExtracting   bool
	tagDrafts          map[string]tagDraft
	rangeDrafts        map[string]rangeDraft
	newShortcutName    string
	newShortcutText    string
	librarySearch      string
	shelfScroll        ui.ScrollState

	cachedThemeDark   bool
	cachedThemeName   string
	cachedUIFont      models.ReaderFontChoice
	cachedTheme       *ui.Theme
	cachedEditorTheme *editor.Theme
	cachedMDKey       string
	cachedMDTheme     *markdown.Theme

	universeSelected string
	skillsSelected   string

	worldRefreshing       bool
	worldRefreshRun       int
	worldRefresh          string
	worldRefreshStop      context.CancelFunc
	worldOverviewExpanded bool

	// openRun counts project opens. A load runs its store reads on a goroutine, and
	// its result is dropped when another open started in between.
	openRun int
	// pendingRoute is pushed once the book that was asked for is installed, so the
	// writer never appears before its session exists.
	pendingRoute string
	readerLeftAt time.Time
	// withdrawn is the stretch of dialog the last 撤回 removed, offered back above the
	// composer until the author takes it or moves on.
	withdrawn *withdrawnTurns

	diagnostics   *diagnostics.Recorder
	pcCore        *pccore.Server
	corePortDraft string
	agentMode     bool
	activeAgentID string
}

// New loads settings and the shelf. The window is attached later, once
// MyGo has one.
func New(st *store.Store) *App {
	router := ui.NewRouter("/library")
	router.Transition = ui.TransitionMatch
	router.Animation = &springRoute
	a := &App{
		store:        st,
		router:       router,
		apiKeys:      map[string]string{},
		coverCache:   map[string]ui.ImageSource{},
		tagDrafts:    map[string]tagDraft{},
		rangeDrafts:  map[string]rangeDraft{},
		worldSection: "故事设定",
		sidebarWidth: SidebarWidthWide,
		previewWidth: PreviewWidth,
	}
	settings, err := st.LoadSettings()
	if err != nil {
		a.lastError = err.Error()
		settings = models.NewSettings()
	}
	a.settings = settings
	a.applyDefaultTheme()
	if len(a.settings.Skills) == 0 {
		a.settings.Skills = DefaultSkills()
	}
	projects, err := st.LoadProjects()
	if err != nil {
		a.lastError = err.Error()
	}
	a.projects = projects
	a.rebuildBranchCounts()
	a.purgeExpiredTrash()
	a.initPCCoreAndDiagnostics()
	return a
}

// SetWindow attaches the window used for UI-thread updates.
func (a *App) SetWindow(win *mygo.Window) {
	a.window = win
	a.ApplyTheme()
	a.updateWindowTitle()
}

// updateWindowTitle keeps the native title bar tied to the open book.
func (a *App) updateWindowTitle() {
	if a.window == nil {
		return
	}
	title := version.AppName
	if a.session != nil && a.session.Project.Title != "" {
		title = a.session.Project.Title + " · " + version.AppName
	}
	a.window.SetTitle(title)
}

// runOnUI runs fn on the UI thread and waits. Unlike Update, the caller can
// rely on the closure having finished when this returns.
func (a *App) runOnUI(fn func()) {
	if a.window == nil {
		fn()
		return
	}
	mygo.RunOnMain(fn)
}

// Update runs fn on the UI thread without waiting.
func (a *App) Update(fn func()) {
	if a.closed {
		return
	}
	if a.window == nil {
		fn()
		return
	}
	a.window.Update(fn)
}

// Invalidate asks for a new frame.
func (a *App) Invalidate() {
	if a.closed {
		return
	}
	if a.window != nil {
		a.window.Invalidate()
	}
}

type toastEntry struct {
	id   uint64
	text string
	at   time.Time
}

const (
	toastStackLimit = 3
	toastDuration   = 3 * time.Second
)

// Toast shows a short message for three seconds, stacking up to three items.
func (a *App) Toast(text string) {
	if text == "" {
		return
	}
	a.nextToast++
	id := a.nextToast
	now := time.Now()
	// Refresh an identical active toast in place instead of duplicating it.
	for i := range a.toasts {
		if a.toasts[i].text == text {
			a.toasts[i].id = id
			a.toasts[i].at = now
			a.Invalidate()
			a.scheduleToastExpire(id)
			return
		}
	}
	a.toasts = append(a.toasts, toastEntry{id: id, text: text, at: now})
	if len(a.toasts) > toastStackLimit {
		a.toasts = a.toasts[len(a.toasts)-toastStackLimit:]
	}
	a.Invalidate()
	a.scheduleToastExpire(id)
}

func (a *App) scheduleToastExpire(id uint64) {
	time.AfterFunc(toastDuration, func() {
		a.Update(func() {
			for i := range a.toasts {
				if a.toasts[i].id == id && time.Since(a.toasts[i].at) >= toastDuration {
					a.toasts = append(a.toasts[:i], a.toasts[i+1:]...)
					a.Invalidate()
					return
				}
			}
		})
	})
}

func (a *App) dismissToast(id uint64) {
	for i := range a.toasts {
		if a.toasts[i].id == id {
			a.toasts = append(a.toasts[:i], a.toasts[i+1:]...)
			a.Invalidate()
			return
		}
	}
}

// Error records an error for the banner.
func (a *App) Error(text string) {
	a.lastError = text
	a.Invalidate()
}

// ApplyTheme maps the app setting to MyGo's window appearance.
func (a *App) ApplyTheme() {
	switch a.settings.Theme {
	case models.ThemeDark:
		mygo.Theme.SetSource(mygo.ThemeDark)
	case models.ThemeLight:
		mygo.Theme.SetSource(mygo.ThemeLight)
	default:
		mygo.Theme.SetSource(mygo.ThemeSystem)
	}
}

// View builds the window: a shelf sidebar beside the routed page.
// SetIcon sets the mark shown in the app-drawn title bar and the sidebar.
func (a *App) SetIcon(icon ui.ImageSource) {
	a.icon = icon
}

func (a *App) View(c *ui.Context) {
	a.applyDesign(c)
	c.SetMenuPresentation(ui.PopoverMenus)
	a.ensureSessionForRoute()
	theme := c.Theme()
	narrow := isNarrow(c)
	if c.Vibrancy() {
		c.Root().Background(ui.Transparent)
	} else {
		c.Root().Background(deskPalette(theme).Shell)
	}
	ui.Column(c).Fill().Background(shellBackground(c)).Children(func() {
		c.OnWindowShortcut(ui.Cmd, ui.KeyB, func() {
			a.railHidden = !a.railHidden
			a.Invalidate()
		})
		c.OnWindowShortcut(ui.Cmd|ui.Shift, ui.KeyF, func() {
			a.focusMode = !a.focusMode
			a.Invalidate()
		})
		c.OnWindowShortcut(ui.Cmd, ui.KeyK, func() {
			a.paletteOpen = !a.paletteOpen
			if a.paletteOpen {
				a.paletteQuery = ""
				a.paletteIndex = 0
			}
			a.Invalidate()
		})
		// The three keys every word processor has: save, settings, and the pages the author
		// moves between while writing.
		c.OnWindowShortcut(ui.Cmd, ui.KeyS, func() {
			if a.session == nil {
				return
			}
			a.SaveSession()
			a.Toast("已保存")
		})
		c.OnWindowShortcut(ui.Cmd, ui.KeyComma, func() {
			a.ShowSettings()
		})
		c.OnWindowShortcut(ui.Cmd, ui.Key1, func() {
			a.showWriterPage()
		})
		c.OnWindowShortcut(ui.Cmd, ui.Key2, func() {
			a.showReaderPage()
		})
		a.windowBar(c)
		ui.Row(c).Grow(1).AlignItems(ui.Stretch).Children(func() {
			switch {
			case a.railHidden:
				a.mainContent(c)
			case narrow:
				a.sidebar(c, true)
				ui.Box(c).Width(1).FillHeight().Background(theme.Border)
				a.mainContent(c)
			default:
				ui.Box(c).Width(SidebarWidthWide).FillHeight().Children(func() {
					a.sidebar(c, false)
				})
				a.mainContent(c)
			}
			a.toastView(c)
		})
	})
	ui.Modal(c, &a.paletteOpen, func() {
		a.palette(c)
	})
	ui.Modal(c, &a.fileDialogOpen, func() {
		a.fileDialogView(c)
	})
	ui.Modal(c, &a.confirmOpen, func() {
		a.confirmView(c)
	})
}

func (a *App) SaveSession() {
	if a.session == nil {
		return
	}
	a.session.SaveNow(a)
}

// SaveAll is called when the window closes. It writes a queued settings change
// before the process ends, since the debounce cannot promise that on its own.
func (a *App) SaveAll() {
	a.SaveSession()
	a.flushSettingsSave()
}

// showWriterPage routes to the open book's writer, which is what Cmd+1 does. A book
// that is not open yet stays on the shelf rather than opening a blank page.
func (a *App) showWriterPage() {
	if a.session == nil {
		a.router.Push("/library")
		return
	}
	a.router.Push("/write/" + a.session.Project.ID)
}

// showReaderPage routes to the open book's reader, the target of Cmd+2.
func (a *App) showReaderPage() {
	if a.session == nil {
		a.router.Push("/library")
		return
	}
	a.router.Push("/read/" + a.session.Project.ID)
}

// ShowSettings routes to the settings page and loads the selected key once.
func (a *App) ShowSettings() {
	a.ensureAPIKeyDraft()
	a.router.Push("/settings")
}

// Close stops background work and saves before the window goes.
func (a *App) Close() {
	a.SaveAll()
	if a.pcCore != nil {
		a.pcCore.Stop()
	}
	if a.session != nil {
		a.session.Stop(a)
		a.session.StopTranslation(a)
	}
	a.closed = true
}

func DefaultSkills() []models.Skill {
	return []models.Skill{{
		ID:      "builtin-free-writing-agent",
		Name:    "自由写作 Agent 基础规范",
		Content: prompts.FreeWritingAgentBase,
		Enabled: true,
	}}
}
