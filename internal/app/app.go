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
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"frthink/internal/core/diagnostics"
	"frthink/internal/core/models"
	"frthink/internal/core/prompts"
	"frthink/internal/core/store"
	"frthink/internal/design"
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
	// Domain-owned UI state lives beside the feature file that owns it and is
	// embedded so field access stays unchanged across the package.
	worldState
	rulesState
	rewriteState
	corpusState
	bookInfoState
	sharedSourceState
	paletteState
	confirmState
	themeCacheState
	shelfState
	providerUIState
	writerUIState
	pcCoreUIState
	storageArchiveState

	store  *store.Store
	window *mygo.Window
	uiCtx  *ui.Context
	router *ui.Router
	// rev wakes the routed page after page state changes on the UI thread.
	rev *ui.Signal[uint64]
	// appearancePreviewRev wakes a small dynamic region whose state also lives
	// in plain settings fields.
	appearancePreviewRev *ui.Signal[uint64]
	// windowBarRev and sidebarRev wake the shell chrome, while toastRev and
	// dialogRev isolate transient surfaces from the page and from each other.
	windowBarRev *ui.Signal[uint64]
	sidebarRev   *ui.Signal[uint64]
	toastRev     *ui.Signal[uint64]
	dialogRev    *ui.Signal[uint64]
	// themeMode and themeFamily mirror the appearance settings so theme
	// controls restyle in place instead of rebuilding their region.
	themeMode   *ui.Signal[models.AppTheme]
	themeFamily *ui.Signal[design.ThemeName]

	// pendingMove is the navigation the next path change performs; pageMove is
	// the one the page shown entered with, kept only for the slide's duration.
	pendingMove         pageMove
	pendingMoveExplicit bool
	pageMove            pageMove
	pageAt              time.Time
	lastRoutePath       string
	// readerLeftAt is when the reader page was left; the parsed paragraphs
	// stay cached for readerCacheDelay after it, then are released.
	readerLeftAt     time.Time
	readerCacheTimer *time.Timer

	settings models.AppSettings

	session *Session
	md      markdown.Options
	icon    ui.ImageSource

	toasts    []toastEntry
	nextToast uint64
	lastError string

	closed atomic.Bool
	// offUI counts background callbacks running inline for a headless test.
	// Signal writes from them are posted to the next UI frame instead of
	// touching the reactive graph on the worker goroutine.
	offUI          atomic.Int32
	lifeCtx        context.Context
	lifeCancel     context.CancelFunc
	settingsTimer  *time.Timer
	settingsWriter coalescedWriter[[]byte]
	settingsMu     sync.Mutex

	selectedPrompt int
	// selectedPromptSig lets the prompt review page switch detail panes
	// without rebuilding the snapshot index.
	selectedPromptSig *ui.Signal[int]

	// overflowMenuKey names the one three-dot popover that is open, shared by
	// every moreMenuButton so two menus never show at once.
	overflowMenuKey  *ui.Signal[string]
	settingsTabState settingsTab
	settingsTabSig   *ui.Signal[settingsTab]
	railHidden       *ui.Signal[bool]
	fileDialogOpen   *ui.Signal[bool]
	fileDialog       fileDialogState
	lastFileDir      string
	newShortcutName  string
	newShortcutText  string

	settingsRev        uint64
	universeCacheKey   universeCacheKey
	universeCache      []models.UniverseEntry
	universeCacheValid bool

	universeSelected    string
	universeSelectedSig *ui.Signal[string]
	// universeRev wakes the universe index and editor after entry mutations.
	universeRev        *ui.Signal[uint64]
	universeCreateOpen *ui.Signal[bool]
	skillsSelected     string
	skillsSelectedSig  *ui.Signal[string]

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

	diagnostics      *diagnostics.Recorder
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
	router.Transition = ui.PageNone
	lifeCtx, lifeCancel := context.WithCancel(context.Background())
	a := &App{
		store:                st,
		router:               router,
		rev:                  ui.NewSignal[uint64](0),
		providerRev:          ui.NewSignal[uint64](0),
		composerPillRev:      ui.NewSignal[uint64](0),
		appearancePreviewRev: ui.NewSignal[uint64](0),
		windowBarRev:         ui.NewSignal[uint64](0),
		sidebarRev:           ui.NewSignal[uint64](0),
		toastRev:             ui.NewSignal[uint64](0),
		dialogRev:            ui.NewSignal[uint64](0),
		themeMode:            ui.NewSignal(models.ThemeSystem),
		themeFamily:          ui.NewSignal(design.ThemeEditorial),
		bodyMenuOpen:         ui.NewSignal(false),
		overflowMenuKey:      ui.NewSignal(""),
		writerMaterialsOpen:  ui.NewSignal(false),
		writerMoreOpen:       ui.NewSignal(false),
		chatStatsOpen:        ui.NewSignal(false),
		modelMenuOpen:        ui.NewSignal(false),
		rewriteOpen:          ui.NewSignal(false),
		universeCreateOpen:   ui.NewSignal(false),
		paletteOpen:          ui.NewSignal(false),
		paletteQuerySig:      ui.NewSignal(""),
		paletteIndexSig:      ui.NewSignal(0),
		fileDialogOpen:       ui.NewSignal(false),
		confirmOpen:          ui.NewSignal(false),
		sharedSourceOpen:     ui.NewSignal(false),
		bookInfoOpen:         ui.NewSignal(false),
		railHidden:           ui.NewSignal(false),
		librarySearchSig:     ui.NewSignal(""),
		shelfScroll:          ui.NewScrollState(),
		lastRoutePath:        router.Path(),
		lifeCtx:              lifeCtx,
		lifeCancel:           lifeCancel,
		apiKeys:              map[string]string{},
		coverCache:           map[string]coverCacheEntry{},
		tagDrafts:            map[string]tagDraft{},
		rangeDrafts:          map[string]rangeDraft{},
		worldSection:         worldSections[0],
		worldGroupOpen:       ui.NewSignal(false),
		charLibraryOpen:      ui.NewSignal(false),
		worldIndexRev:        ui.NewSignal[uint64](0),
		previewWidth:         ui.NewSignal[float32](PreviewWidth),
	}
	// Record the direction of navigations the Router starts itself, such as
	// Alt+Left and the Back/Forward keys. App-initiated navigations set
	// pendingMove explicitly and keep their chosen policy.
	router.BeforeNavigate = func(ev ui.NavigationEvent) bool {
		if a.pendingMoveExplicit {
			return true
		}
		switch ev.Kind {
		case ui.NavigateBack:
			a.pendingMove = pageBack
		case ui.NavigateForward:
			a.pendingMove = pageForward
		case ui.NavigateReplace:
			a.pendingMove = pageSwitch
		default:
			a.pendingMove = pageForward
		}
		return true
	}
	settings, err := st.LoadSettings()
	if err != nil {
		a.lastError = err.Error()
		settings = models.NewSettings()
	}
	a.settings = settings
	a.applyDefaultTheme()
	a.syncThemeSignals()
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
		a.offUI.Add(1)
		defer a.offUI.Add(-1)
		fn()
		return
	}
	mygo.RunOnMain(fn)
}

// writeSignal sets a UI signal from application code. A background callback
// running inline for a headless test queues the write for the next UI frame,
// so the reactive graph always runs on the UI goroutine.
func writeSignal[T comparable](a *App, sig *ui.Signal[T], v T) {
	if sig == nil {
		return
	}
	if a.window == nil && a.uiCtx != nil && a.offUI.Load() > 0 {
		a.Update(func() {
			sig.Set(v)
		})
		return
	}
	sig.Set(v)
}

// Update runs fn on the UI thread without waiting.
func (a *App) Update(fn func()) {
	if a.closed.Load() {
		return
	}
	if a.window == nil {
		if a.uiCtx != nil {
			a.uiCtx.Post(fn)
			return
		}
		fn()
		return
	}
	a.window.Update(fn)
}

// Invalidate wakes the routed page after a state change.
func (a *App) Invalidate() {
	if a.closed.Load() {
		return
	}
	a.Update(a.bumpRev)
}

func (a *App) bumpRev() {
	a.syncSelectionState(ui.Untrack(a.router.Path))
	rev := a.rev
	if rev == nil {
		return
	}
	rev.Set(rev.Peek() + 1)
}

func (a *App) watchReactiveState() {
	ui.Watch(a.router.Path, func(path, _ string) {
		a.syncSelectionState(path)
	})
}

func (a *App) syncSelectionState(path string) {
	a.applySettingsTab(settingsTabForPath(path, a.settingsTabState))
	if !validWorldSection(a.worldSection) {
		a.worldSection = worldSections[0]
	}
	a.ensureSkillSelection()
	if a.corpusLibrary >= 0 && a.corpusLibrary < len(a.settings.CorpusLibraries) {
		a.ensureCorpusSelection(&a.settings.CorpusLibraries[a.corpusLibrary])
	}
	if a.selectedUniverseEntry() == nil {
		selected := ""
		if entries := a.sortedUniverseEntries(); len(entries) > 0 {
			selected = entries[0].ID
		}
		a.setUniverseSelected(selected)
	}
	a.syncSelectionSignals()
}

func (a *App) syncSelectionSignals() {
	if a.settingsTabSig != nil && a.settingsTabSig.Peek() != a.settingsTabState {
		a.settingsTabSig.Set(a.settingsTabState)
	}
	if a.worldSectionSig != nil && a.worldSectionSig.Peek() != a.worldSection {
		a.worldSectionSig.Set(a.worldSection)
	}
	if a.skillsSelectedSig != nil && a.skillsSelectedSig.Peek() != a.skillsSelected {
		a.skillsSelectedSig.Set(a.skillsSelected)
	}
	if a.universeSelectedSig != nil && a.universeSelectedSig.Peek() != a.universeSelected {
		a.universeSelectedSig.Set(a.universeSelected)
	}
	if a.corpusSelectedSig != nil && a.corpusSelectedSig.Peek() != a.corpusSelected {
		a.corpusSelectedSig.Set(a.corpusSelected)
	}
}

// bumpProviderRev wakes the settings provider section and its rail summary
// after provider state changes, leaving the rest of the page mounted.
func (a *App) bumpProviderRev() {
	if a.closed.Load() {
		return
	}
	a.Update(func() {
		rev := a.providerRev
		if rev == nil {
			return
		}
		rev.Set(rev.Peek() + 1)
	})
}

// invalidateWindowBar wakes only the app-drawn window bar.
func (a *App) invalidateWindowBar() {
	if a.closed.Load() {
		return
	}
	a.Update(func() {
		if rev := a.windowBarRev; rev != nil {
			rev.Set(rev.Peek() + 1)
		}
	})
}

// invalidateSidebar wakes only the workspace rail beside the page.
func (a *App) invalidateSidebar() {
	if a.closed.Load() {
		return
	}
	a.Update(func() {
		if rev := a.sidebarRev; rev != nil {
			rev.Set(rev.Peek() + 1)
		}
	})
}

// invalidateChrome wakes the window bar and sidebar after shell state changes.
func (a *App) invalidateChrome() {
	if a.closed.Load() {
		return
	}
	a.Update(func() {
		if rev := a.windowBarRev; rev != nil {
			rev.Set(rev.Peek() + 1)
		}
		if rev := a.sidebarRev; rev != nil {
			rev.Set(rev.Peek() + 1)
		}
	})
}

// invalidateToasts wakes only the toast stack.
func (a *App) invalidateToasts() {
	if a.closed.Load() {
		return
	}
	a.Update(func() {
		if rev := a.toastRev; rev != nil {
			rev.Set(rev.Peek() + 1)
		}
	})
}

// invalidateDialogs wakes the open modal bodies.
func (a *App) invalidateDialogs() {
	if a.closed.Load() {
		return
	}
	a.Update(func() {
		if rev := a.dialogRev; rev != nil {
			rev.Set(rev.Peek() + 1)
		}
	})
}

// ApplyTheme pushes the saved appearance to MyGo's theme source.
func (a *App) ApplyTheme() {
	if a.window != nil {
		switch a.settings.Theme {
		case models.ThemeDark:
			mygo.Theme.SetSource(mygo.ThemeDark)
		case models.ThemeLight:
			mygo.Theme.SetSource(mygo.ThemeLight)
		default:
			mygo.Theme.SetSource(mygo.ThemeSystem)
		}
	}
	a.syncThemeSignals()
	a.applyDesign()
}

// SetIcon sets the mark shown in the app-drawn title bar and the sidebar.
func (a *App) SetIcon(icon ui.ImageSource) {
	a.icon = icon
	a.invalidateWindowBar()
}

// prepareView runs the one-time per-mount cleanups and installs the theme and
// menu presentation before the retained regions are built.
func (a *App) prepareView(c *ui.Context) {
	if !a.sharedSourceOpen.Peek() && a.sharedSourceDraft.Content != "" {
		a.sharedSourceDraft = models.LocalSourceDocument{}
	}
	if !a.fileDialogOpen.Peek() {
		a.fileDialog = fileDialogState{}
	}
	if !a.bookInfoOpen.Peek() &&
		(a.bookInfoID != "" || a.bookCoverPayload != "" || a.bookCoverDirty || a.bookCoverLoading) {
		a.closeBookInfo()
	}
	a.applyDesign()
	c.SetMenuPresentation(ui.PopoverMenus)
	a.ensureSessionForRoute()
	c.Root().Style(style.Dynamic(func() style.Attr {
		if c.Vibrancy().Get() {
			return style.Background(style.Transparent)
		}
		return style.Background(deskPalette(c.Theme()).Shell)
	}))
}

// shellLayoutKey is the small state the shell geometry follows: the narrow
// breakpoint and the rail toggle. DynamicOn rebuilds the split only when the
// key changes, not on every pixel of a resize.
type shellLayoutKey struct {
	narrow     bool
	railHidden bool
}

// View builds the window: a shelf sidebar beside the routed page. Each region
// owns a signal, so page updates rebuild only the page, shell updates only the
// chrome, and transient toasts and dialogs wake only their own layers.
func (a *App) View() {
	a.uiCtx = ui.Current()
	a.prepareView(a.uiCtx)
	a.bindShortcuts()
	a.watchReactiveState()
	ui.Column().Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Dynamic(func() style.Attr { return style.Background(shellBackground()) }),
	).Children(func() {
		ui.Dynamic(func() {
			a.windowBarRev.Get()
			_ = a.router.Path()
			a.windowBar()
		})
		ui.Row().Style(style.Grow(1), style.Align(style.Stretch)).Children(func() {
			ui.DynamicOn(a.shellLayout, func(layout shellLayoutKey) {
				switch {
				case layout.railHidden:
					a.mainContentRegion()
				case layout.narrow:
					ui.Dynamic(func() {
						a.sidebarRev.Get()
						_ = a.router.Path()
						a.sidebar(true)
					})
					kit.VerticalRule()
					a.mainContentRegion()
				default:
					ui.Box().Style(style.Width(SidebarWidthWide), style.Height(style.Fill)).Children(func() {
						ui.Dynamic(func() {
							a.sidebarRev.Get()
							_ = a.router.Path()
							a.sidebar(false)
						})
					})
					a.mainContentRegion()
				}
			})
			ui.Dynamic(func() {
				a.toastRev.Get()
				a.toastView()
			})
		})
		a.dialogsView()
	})
}

// shellLayout reads the window width and rail toggle as the key of the shell
// split, so a resize only remakes the rail and page at the narrow breakpoint.
func (a *App) shellLayout() shellLayoutKey {
	width := ui.Current().Size().Get().Width
	return shellLayoutKey{
		narrow:     width < 900,
		railHidden: a.railHidden.Get(),
	}
}

// mainContentRegion is the routed page's own reactive scope.
func (a *App) mainContentRegion() {
	ui.Dynamic(func() {
		ui.Current().Size().Get()
		a.mainContent()
	})
}

// bannerRegion keeps the error banner on the page revision without rebuilding
// the pages beneath it.
func (a *App) bannerRegion() {
	ui.Dynamic(func() {
		a.rev.Get()
		a.banner()
	})
}

// dialogsView mounts the app's modal sheets from their open signals. Each
// body subscribes to dialogRev so its own state changes refresh it without
// touching the page or chrome behind it.
func (a *App) dialogsView() {
	a.dialogBody(a.paletteOpen, func() {
		a.palette()
	})
	kit.Dialog(a.fileDialogOpen, func() {
		a.fileDialogView()
	})
	a.modalDialog(a.confirmOpen, 420, func() {
		a.confirmView()
	})
	a.modalDialog(a.sharedSourceOpen, 560, func() {
		a.sharedSourceDialog()
	})
	a.modalDialog(a.bookInfoOpen, 460, func() {
		a.bookInfoDialog()
	})
	a.dialogBody(a.charLibraryOpen, func() {
		if s := a.session; s != nil {
			a.charLibraryDialog(s)
		}
	})
	a.dialogBody(a.worldGroupOpen, func() {
		if s := a.session; s != nil {
			a.worldGroupDialog(s)
		}
	})
}

// dialogBody binds one modal body to dialogRev while its layer is open.
func (a *App) dialogBody(open *ui.Signal[bool], body func()) {
	kit.Dialog(open, func() {
		ui.Dynamic(func() {
			a.dialogRev.Get()
			body()
		})
	})
}

// modalDialog binds a fixed-width modal body to dialogRev while it is open.
func (a *App) modalDialog(open *ui.Signal[bool], width float32, body func()) {
	kit.ModalShell(open, width, func() {
		ui.Dynamic(func() {
			a.dialogRev.Get()
			body()
		})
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
