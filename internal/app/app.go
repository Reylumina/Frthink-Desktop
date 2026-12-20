// Package app is the native MyGo desktop interface: the shelf, the
// writing desk and settings. It keeps UI state in plain structs and builds
// the interface with ui.Column, ui.List, ui/editor and ui/markdown, as
// MyGo's own examples do.
package app

import (
	"context"
	"sync"
	"sync/atomic"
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
	"frthink/internal/kit"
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

	// pendingMove is the navigation the next path change performs; pageMove is
	// the one the page shown entered with, kept only for the slide's duration.
	pendingMove   pageMove
	pageMove      pageMove
	pageAt        time.Time
	lastRoutePath string
	// readerLeftAt is when the reader page was left; the parsed paragraphs
	// stay cached for readerCacheDelay after it, then are released.
	readerLeftAt     time.Time
	readerCacheTimer *time.Timer

	settings models.AppSettings
	projects []models.Project

	projectList    ui.ListState
	branchCounts   map[string]int
	projectHues    map[string]float64
	newTitle       string
	showTrash      bool
	trashGridState ui.GridState

	projectsRev     uint64
	shelfVisibleKey shelfVisibleKey
	shelfVisible    []models.Project
	shelfVisibleOK  bool
	shelfFilterKey  shelfFilterKey
	shelfFiltered   []models.Project
	shelfFilterOK   bool
	sidebarListKey  shelfSidebarKey
	sidebarList     []models.Project
	sidebarListOK   bool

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
	closed           atomic.Bool
	lifeCtx          context.Context
	lifeCancel       context.CancelFunc
	settingsTimer    *time.Timer
	settingsWriting  bool
	settingsPending  bool
	settingsMu       sync.Mutex
	settingsSeq      atomic.Uint64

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
	worldFilterKey     worldIndexCacheKey
	worldFiltered      []int
	worldFilterValid   bool

	promptSnapshots   ui.ListState
	selectedPrompt    int
	promptMessages    ui.ListState
	promptMessagesFor string

	translationList ui.ListState

	// chatSelection is the transcript's multi-select mode. While it is on the
	// composer gives its place to the selection bar and every turn takes a check
	// box, the way iOS replaces the input with WriterSelectionBar.
	chatSelection bool
	chatSelected  map[string]bool
	// rail holds the anchor rail's drag and click-jump state. It lives in
	// chat_rail.go beside the code that drives it.
	rail           chatRailState
	rulesStatus    string
	rulesTask      bgTask
	rulesAuto      bool
	rulesProjectID string
	rulesEditing   bool
	rulesDraft     string
	rulesLoadedFor string
	rulesNotice    string
	bodyMenuOpen   bool
	// overflowMenuKey names the one three-dot popover that is open, shared by
	// every moreMenuButton so two menus never show at once.
	overflowMenuKey     string
	writerMaterialsOpen bool
	writerMoreOpen      bool
	archiveProjectID    string
	storageBytes        int64
	storageMeasured     bool
	storageBusy         bool
	storageRun          int
	settingsTabState    settingsTab
	focusMode           bool
	railHidden          bool
	// previewWidth is the manuscript column beside the conversation.
	previewWidth       float32
	previewHidden      bool
	previewOpenForced  bool
	chatStatsOpen      bool
	chatThinkingOpen   map[string]bool
	chatReplyOpen      map[string]bool
	modelMenuOpen      bool
	chatModelList      ui.ListState
	chatModelOptions   map[string][]string
	chatModelBusy      map[string]bool
	chatModelErr       map[string]string
	chatModelMatchKey  chatModelMatchKey
	chatModelMatched   []string
	chatModelMatchSet  bool
	reasoningCaps      map[string]map[string]models.ReasoningCapability
	reasoningBusy      map[string]bool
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
	rewriteVersion     uint64
	rewriteVersionSet  bool
	rewriteError       string
	rewriteTask        bgTask
	rewriteStreamMu    sync.Mutex
	rewriteStreamBuf   []byte
	rewriteStreamSched bool
	bookInfoOpen       bool
	bookInfoID         string
	bookTitleDraft     string
	bookSynopsisDraft  string
	bookCoverPayload   string
	bookCoverDirty     bool
	bookCoverLoading   bool
	bookCoverLoadSeq   uint64
	// sharedSources is the app-wide reference index. Books cite documents by
	// id; document text lives in encrypted store files and loads on demand.
	sharedSources      []models.LocalSourceDocument
	sharedSourcesErr   string
	sharedSourceRunes  map[string]int
	sharedSourcePrev   map[string]string
	sharedSourceOpen   bool
	sharedSourceDraft  models.LocalSourceDocument
	sharedSourceStart  string
	sharedSourceEnd    string
	sharedSourceIsNew  bool
	fullImportBusy     bool
	coverCache         map[string]coverCacheEntry
	coverOrder         []string
	coverBytes         int
	coverSeq           uint64
	rulesCacheID       string
	rulesCacheWorld    models.WorldBook
	rulesCacheLoaded   bool
	rulesCacheFailed   bool
	rulesCacheFailedID string
	rulesCacheLoading  bool
	rulesCacheRun      int

	corpusLibrary      int
	newCorpusName      string
	newCorpusTitle     string
	newCorpusCategory  string
	newCorpusText      string
	corpusSearch       string
	corpusExtractDraft string
	corpusTask         bgTask
	tagDrafts          map[string]tagDraft
	rangeDrafts        map[string]rangeDraft
	corpusList         ui.ListState
	corpusSelected     string
	corpusFilterKey    corpusFilterKey
	corpusFiltered     []int
	corpusFilterValid  bool
	corpusRev          uint64
	newShortcutName    string
	newShortcutText    string
	librarySearch      string
	shelfScroll        ui.ScrollState

	cachedThemeDark       bool
	cachedThemeName       string
	cachedUIFont          models.ReaderFontChoice
	cachedTheme           *ui.Theme
	cachedReaderDarkKey   readerDarkThemeKey
	cachedReaderDarkTheme *ui.Theme
	cachedEditorThemeKey  editorThemeKey
	cachedEditorTheme     *editor.Theme
	cachedMDKey           markdownThemeKey
	cachedMDTheme         *markdown.Theme
	settingsRev           uint64
	universeCacheKey      universeCacheKey
	universeCache         []models.UniverseEntry
	universeCacheValid    bool

	universeSelected   string
	universeCreateOpen bool
	skillsSelected     string

	worldTask             bgTask
	worldRefresh          string
	worldTaskLabel        string
	ingestTask            bgTask
	worldOverviewExpanded bool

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
	// withdrawn is the stretch of dialog the last 撤回 removed, offered back above the
	// composer until the author takes it or moves on.
	withdrawn *withdrawnTurns

	diagnostics      *diagnostics.Recorder
	pcCore           *pccore.Server
	coreState        atomic.Pointer[coreRuntimeState]
	pcSyncMu         sync.Mutex
	pcSyncSeq        atomic.Uint64
	coreClosing      atomic.Bool
	interfaceIPsAt   time.Time
	lanIPs           []string
	tailscaleIPs     []string
	corePortDraft    string
	agentMode        bool
	activeAgentID    string
	update           updateUIState
	updateCheckTimer *time.Timer
	bgTrimTimer      *time.Timer
	bgTrimRunning    atomic.Bool
	windowHooks      []func()
}

// New loads settings and the shelf. The window is attached later, once
// MyGo has one.
func New(st *store.Store) *App {
	router := ui.NewRouter("/library")
	// The router swaps entries at once; routedPage applies the iOS push and pop
	// motion to only the arriving page, so two layouts never cross-fade.
	router.Transition = ui.TransitionNone
	lifeCtx, lifeCancel := context.WithCancel(context.Background())
	a := &App{
		store:         st,
		router:        router,
		lastRoutePath: router.Path(),
		lifeCtx:       lifeCtx,
		lifeCancel:    lifeCancel,
		apiKeys:       map[string]string{},
		coverCache:    map[string]coverCacheEntry{},
		tagDrafts:     map[string]tagDraft{},
		rangeDrafts:   map[string]rangeDraft{},
		worldSection:  "故事设定",
		previewWidth:  PreviewWidth,
	}
	settings, err := st.LoadSettings()
	if err != nil {
		a.lastError = err.Error()
		settings = models.NewSettings()
	}
	a.settings = settings
	a.applyDefaultTheme()
	a.ensureCredentialProfiles()
	if len(a.settings.Skills) == 0 {
		a.settings.Skills = DefaultSkills()
	}
	projects, err := st.LoadProjects()
	if err != nil {
		a.lastError = err.Error()
	}
	a.projects = projects
	sharedSources, err := st.LoadSharedSourcesMeta()
	if err != nil {
		a.lastError = err.Error()
		a.sharedSourcesErr = err.Error()
	}
	a.sharedSources = sharedSources.Documents
	a.sharedSourceRunes = sharedSources.ContentRunes
	a.sharedSourcePrev = sharedSources.Previews
	a.rebuildBranchCounts()
	a.purgeExpiredTrash()
	a.initPCCoreAndDiagnostics()
	return a
}

// lifecycleContext is cancelled when the app closes so background network
// work stops with it.
func (a *App) lifecycleContext() context.Context {
	if a.lifeCtx != nil {
		return a.lifeCtx
	}
	return context.Background()
}

// networkContext derives a timeout-bounded context from the app lifecycle.
func (a *App) networkContext(timeout time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(a.lifecycleContext(), timeout)
}

// SetWindow attaches the window used for UI-thread updates.
func (a *App) SetWindow(win *mygo.Window) {
	a.window = win
	a.bindWindowMemoryHooks(win)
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
	if a.closed.Load() {
		return
	}
	if a.window == nil {
		fn()
		return
	}
	mygo.RunOnMain(fn)
}

// Update runs fn on the UI thread without waiting.
func (a *App) Update(fn func()) {
	if a.closed.Load() {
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
	if a.closed.Load() {
		return
	}
	if a.window != nil {
		a.window.Invalidate()
	}
}

// ApplyTheme pushes the saved appearance to MyGo's theme source.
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

// SetIcon sets the mark shown in the app-drawn title bar and the sidebar.
func (a *App) SetIcon(icon ui.ImageSource) {
	a.icon = icon
}

// View builds the window: a shelf sidebar beside the routed page.
func (a *App) View(c *ui.Context) {
	if !a.sharedSourceOpen && a.sharedSourceDraft.Content != "" {
		a.sharedSourceDraft = models.LocalSourceDocument{}
	}
	if !a.fileDialogOpen {
		a.fileDialog = fileDialogState{}
	}
	if !a.bookInfoOpen && (a.bookInfoID != "" || a.bookCoverPayload != "" || a.bookCoverDirty || a.bookCoverLoading) {
		a.closeBookInfo()
	}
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
		a.bindShortcuts(c)
		a.windowBar(c)
		ui.Row(c).Grow(1).AlignItems(ui.Stretch).Children(func() {
			switch {
			case a.railHidden:
				a.mainContent(c)
			case narrow:
				a.sidebar(c, true)
				kit.VerticalRule(c)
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
	kit.Dialog(c, &a.paletteOpen, func() {
		a.palette(c)
	})
	kit.Dialog(c, &a.fileDialogOpen, func() {
		a.fileDialogView(c)
	})
	kit.Dialog(c, &a.confirmOpen, func() {
		a.confirmView(c)
	})
	kit.Dialog(c, &a.sharedSourceOpen, func() {
		a.sharedSourceDialog(c)
	})
}

// SaveSession writes the open book now, if one is open.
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
		a.switchPage("/library")
		return
	}
	a.switchPage("/write/" + a.session.Project.ID)
}

// showReaderPage routes to the open book's reader, the target of Cmd+2.
func (a *App) showReaderPage() {
	if a.session == nil {
		a.switchPage("/library")
		return
	}
	a.switchPage("/read/" + a.session.Project.ID)
}

// ShowSettings routes to the settings page and loads the selected key once.
func (a *App) ShowSettings() {
	a.ensureAPIKeyDraft()
	a.switchPage("/settings")
}

// Close stops background work and saves before the window goes.
func (a *App) Close() {
	if a.closed.Load() {
		return
	}
	a.stopReaderCacheTimer()
	a.unbindWindowMemoryHooks()
	if a.updateCheckTimer != nil {
		a.updateCheckTimer.Stop()
		a.updateCheckTimer = nil
	}
	if a.session != nil {
		a.session.Stop(a)
		a.session.StopTranslation(a)
		a.session.stopReaderBackgroundWork()
		a.session.stopSaveTimer()
	}
	a.cancelProjectBackgroundWork()
	a.corpusTask.stop()
	if a.apiKeyTimer != nil {
		active := a.apiKeyTimer.Stop()
		a.apiKeyTimer = nil
		if active {
			a.SaveSettings()
		}
	}
	a.SaveAll()
	a.closed.Store(true)
	if a.lifeCancel != nil {
		a.lifeCancel()
		a.lifeCancel = nil
	}
	if a.update.cancel != nil {
		a.update.cancel()
		a.update.cancel = nil
	}
	if a.diagnostics != nil {
		a.diagnostics.Close()
	}
	a.coreClosing.Store(true)
	a.pcSyncSeq.Add(1)
	a.stopPCCore(5 * time.Second)
}

// DefaultSkills returns the built-in skills a new settings file starts with.
func DefaultSkills() []models.Skill {
	return []models.Skill{{
		ID:      "builtin-free-writing-agent",
		Name:    "自由写作 Agent 基础规范",
		Content: prompts.FreeWritingAgentBase,
		Enabled: true,
	}}
}
