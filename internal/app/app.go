// Package app is the native MyGo desktop interface: the shelf, the writing
// desk and settings. It keeps UI state in domain-owned structs and signals and
// builds retained views with ui.Column, ui.List, ui/richtext and ui/markdown.
package app

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"frthink/internal/core/diagnostics"
	"frthink/internal/core/models"
	"frthink/internal/core/taskrun"
	"frthink/internal/engine/runtime"
	"frthink/internal/engine/workspace"
	"frthink/internal/kit"
	"frthink/internal/version"
)

type rangeDraft struct {
	start       string
	end         string
	syncedStart int
	syncedEnd   int
}

type appControllers struct {
	settingsCtrl  *settingsController
	writer        *writerController
	providerCtrl  *providersController
	shelf         *shelfController
	world         *worldController
	roleplay      *roleplayController
	pcCoreCtrl    *pcCoreController
	sharedSources *sharedSourcesController
	promptReview  *promptReviewController
	universe      *universeController
	updater       *updateController
	corpus        *corpusController
	rewrite       *rewriteController
	bookInfo      *bookInfoController
	rules         *rulesController
	skills        *skillsController
	palette       *paletteController
	confirm       *confirmController
	fileDialog    *fileDialogController
	appearance    *appearanceController
	archive       *archiveController
	sidebar       *sidebarController
	reader        *readerController
	manuscript    *manuscriptController
}

type appLifecycleState struct {
	closed atomic.Bool
	// offUI counts background callbacks running inline for a headless test.
	// Signal writes from them are posted to the next UI frame instead of
	// touching the reactive graph on the worker goroutine.
	offUI           atomic.Int32
	lifeCtx         context.Context
	lifeCancel      context.CancelFunc
	tasks           *taskrun.Registry
	window          *mygo.Window
	uiCtx           *ui.Context
	router          *ui.Router
	ws              *workspace.Service
	overflowMenuKey *ui.Signal[string]
	themes          themeCacheState
	railHidden      ui.Signal[bool]
	ai              *runtime.ProviderRuntime
	// rev wakes the routed page after page state changes on the UI thread.
	rev ui.Signal[uint64]
	// sidebarRev wakes the shell rail beside the page.
	sidebarRev ui.Signal[uint64]
	// uiFont carries the resolved interface font family to view props, so a
	// font change restyles in place instead of rebuilding the routed page.
	uiFont ui.Signal[string]
}

func (s *appLifecycleState) taskRegistry() *taskrun.Registry {
	return s.tasks
}

func (s *appLifecycleState) Window() *mygo.Window {
	return s.window
}

func (s *appLifecycleState) isClosed() bool {
	return s.closed.Load()
}

func (s *appLifecycleState) routePath() string {
	return s.router.Path()
}

func (s *appLifecycleState) routeQuery(name string) string {
	return s.router.Query(name)
}

func (s *appLifecycleState) uiFontSignal() *ui.Signal[string] {
	return &s.uiFont
}

func (s *appLifecycleState) Workspace() *workspace.Service {
	return s.ws
}

// appSessionState owns the open book pointer so controllers share a stable
// session accessor without reaching back into App.
type appSessionState struct {
	session *Session
}

func (s *appSessionState) Session() *Session {
	return s.session
}

func (s *appSessionState) setSession(session *Session) {
	s.session = session
}

// appRuntime bundles the shared lifecycle, session and settings services that
// controllers need. Embedding it once keeps ports from repeating the same
// three service fields.
type appRuntime struct {
	*appLifecycleState
	*appSessionState
	*settingsService
}

// App is the whole application state. MyGo calls View on the UI thread.
type App struct {
	// Domain-owned UI state lives on named controllers so App stays a thin shell.
	*appRuntime
	saver *settingsSaver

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

	icon ui.ImageSource

	pendingToasts []string
	lastError     ui.Signal[string]

	diagnostics *diagnostics.Recorder
	appControllers
	bgTrimTimer   *time.Timer
	bgTrimRunning atomic.Bool
	windowHooks   []func()
}

// New loads settings and the shelf. The window is attached later, once
// MyGo has one.
func New(ws *workspace.Service) *App {
	return newApp(ws, keyringSecretStore{})
}

// newApp is the two-phase composition root. Every controller is wired before
// credential/settings migrations run, and the PC Core runtime snapshot is
// published once after those migrations finish.
func newApp(ws *workspace.Service, secrets secretStore) *App {
	router := ui.NewRouter("/library")
	// The router swaps entries at once; routedPage applies the push and pop
	// motion to only the arriving page, so two layouts never cross-fade.
	router.Transition = ui.PageNone
	lifeCtx, lifeCancel := context.WithCancel(context.Background())
	rt := &appRuntime{
		appLifecycleState: &appLifecycleState{
			lifeCtx:         lifeCtx,
			lifeCancel:      lifeCancel,
			router:          router,
			ws:              ws,
			overflowMenuKey: ui.NewSignal(""),
		},
		appSessionState: &appSessionState{},
	}
	a := &App{
		appRuntime:    rt,
		lastRoutePath: router.Path(),
	}
	a.tasks = taskrun.NewRegistry(func() {
		if a.closed.Load() {
			return
		}
		a.Update(func() {
			if a.sidebar != nil {
				a.sidebar.bumpTasks()
			}
		})
	})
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
	settings, err := ws.LoadSettings()
	if err != nil {
		a.lastError.Set(err.Error())
		settings = models.NewSettings()
	}
	rt.settingsService = newSettings(settings)
	rt.ai = runtime.NewProviderRuntime(func(tokens int) {
		a.Update(func() {
			a.settings.TokenUsageTotal += tokens
			writeSignal(a, &a.settingsCtrl.usageRev, a.settingsCtrl.usageRev.Peek()+1)
		})
	})
	a.saver = newSaver(ws, a.Update, a.reportSaveError)
	shelfPort := &shelfPort{
		appRuntime:      rt,
		commonUIActions: a,
		projectActions:  a,
	}
	a.shelf = newShelfController(shelfPort)
	writerPort := &writerPort{
		appRuntime:    rt,
		writerActions: a,
	}
	a.writer = newWriterController(writerPort)
	a.reader = newReaderController(rt)
	manuscriptPort := &manuscriptPort{appRuntime: rt, commonUIActions: a}
	a.manuscript = newManuscriptController(manuscriptPort, a.writer)
	writerPort.manuscript = a.manuscript
	settingsPort := &settingsPort{
		appRuntime:      rt,
		commonUIActions: a,
		shelf:           a.shelf,
	}
	a.settingsCtrl = newSettingsController(settingsPort)
	providers := &providersPort{
		appRuntime:      rt,
		commonUIActions: a,
		writer:          a.writer,
	}
	a.providerCtrl = newProvidersController(providers, secrets)
	settingsPort.providerCtrl = a.providerCtrl
	writerPort.providerCtrl = a.providerCtrl
	a.appearance = newAppearanceController(a)
	settingsPort.appearance = a.appearance
	a.applyDefaultTheme()
	a.syncThemeSignals()
	// Construct every controller before running migrations so a migration can
	// never observe a half-wired App.
	a.confirm = newConfirmController()
	settingsPort.confirm = a.confirm
	shelfPort.confirm = a.confirm
	writerPort.confirm = a.confirm
	a.fileDialog = newFileDialogController(a)
	writerPort.fileDialog = a.fileDialog
	worldPort := &worldPort{
		appRuntime:   rt,
		worldActions: a,
		confirm:      a.confirm,
		fileDialog:   a.fileDialog,
		providerCtrl: a.providerCtrl,
		settingsCtrl: a.settingsCtrl,
		writer:       a.writer,
	}
	a.world = newWorldController(worldPort)
	shelfPort.world = a.world
	writerPort.world = a.world
	a.roleplay = newRoleplayController(a, a.shelf, a.confirm, a.fileDialog)
	worldPort.roleplay = a.roleplay
	imports := &importState{}
	a.sharedSources = newSharedSourcesController(a, imports, a.confirm, a.fileDialog)
	worldPort.sharedSources = a.sharedSources
	if a.sharedSources.err != "" {
		a.lastError.Set(a.sharedSources.err)
	}
	a.promptReview = newPromptReviewController(a)
	shelfPort.promptReview = a.promptReview
	pcCorePort := &pcCorePort{
		appRuntime:    rt,
		pcCoreActions: a,
		confirm:       a.confirm,
		fileDialog:    a.fileDialog,
		providerCtrl:  a.providerCtrl,
		shelf:         a.shelf,
		world:         a.world,
	}
	a.pcCoreCtrl = newPCCoreController(pcCorePort)
	a.diagnostics = pcCorePort.diagnostics
	providers.pcCoreCtrl = a.pcCoreCtrl
	settingsPort.pcCoreCtrl = a.pcCoreCtrl
	shelfPort.pcCoreCtrl = a.pcCoreCtrl
	writerPort.pcCoreCtrl = a.pcCoreCtrl
	worldPort.pcCoreCtrl = a.pcCoreCtrl
	a.universe = newUniverseController(a, a.sharedSources, a.confirm)
	a.updater = newUpdateController(a, &a.themes.md, func(theme *ui.Theme) *markdown.Theme {
		return chatMarkdownTheme(&a.themes, a.BodyTypography(), a.settings.ThemeName, theme)
	})
	sidebarPort := &sidebarPort{appRuntime: rt, commonUIActions: a}
	a.sidebar = newSidebarController(sidebarPort, a.shelf, a.tasks, a.updater, a.appearance)
	a.corpus = newCorpusController(a, a.confirm)
	settingsPort.corpus = a.corpus
	shelfPort.corpus = a.corpus
	a.rewrite = newRewriteController(a)
	shelfPort.rewrite = a.rewrite
	writerPort.rewrite = a.rewrite
	a.bookInfo = newBookInfoController(a, a.shelf, a.fileDialog)
	shelfPort.bookInfo = a.bookInfo
	a.rules = newRulesController(a, a.providerCtrl, a.shelf, a.confirm)
	settingsPort.rules = a.rules
	shelfPort.rules = a.rules
	worldPort.rules = a.rules
	writerPort.settingsCtrl = a.settingsCtrl
	writerPort.shelf = a.shelf
	a.skills = newSkillsController(a, a.settingsService, a.providerCtrl, a.confirm, a.universe)
	settingsPort.skills = a.skills
	a.palette = newPaletteController(a, a.shelf, a.archive, &a.writer.focusMode, &rt.railHidden)
	a.archive = newArchiveController(a, a.shelf, a.sharedSources, a.settingsCtrl, a.pcCoreCtrl, a.updater, a.fileDialog, imports, a.router, func() ui.ImageSource { return a.icon })
	settingsPort.archive = a.archive
	shelfPort.archive = a.archive
	writerPort.archive = a.archive
	shelfPort.writer = a.writer
	a.providerCtrl.ensureCredentialProfiles()
	if len(a.settings.Skills) == 0 {
		a.settings.Skills = DefaultSkills()
	}
	projects, err := ws.LoadProjects()
	if err != nil {
		a.lastError.Set(err.Error())
	}
	a.shelf.setProjects(projects)
	a.shelf.initShelfMemos()
	a.shelf.purgeExpiredTrash()
	a.pcCoreCtrl.enableRuntime()
	return a
}

// lifecycleContext is cancelled when the app closes so background network
// work stops with it.
func (s *appLifecycleState) lifecycleContext() context.Context {
	if s.lifeCtx != nil {
		return s.lifeCtx
	}
	return context.Background()
}

// networkContext derives a timeout-bounded context from the app lifecycle.
func (s *appLifecycleState) networkContext(timeout time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(s.lifecycleContext(), timeout)
}

// SetWindow attaches the window used for UI-thread updates and starts the
// window-dependent PC Core and update services.
func (a *App) SetWindow(win *mygo.Window) {
	a.window = win
	a.bindWindowMemoryHooks(win)
	a.ApplyTheme()
	a.updateWindowTitle()
	a.pcCoreCtrl.StartIfEnabled()
	a.updater.StartAutoUpdateCheck()
}

// updateWindowTitle keeps the native title bar tied to the open book.
func (a *App) updateWindowTitle() {
	if a.window == nil {
		return
	}
	title := version.AppName
	if a.session != nil && a.session.Project.Title != "" {
		title = a.session.Project.Title + " - " + version.AppName
	}
	a.window.SetTitle(title)
}

// runOnUI runs fn on the UI thread and waits. Unlike Update, the caller can
// rely on the closure having finished when this returns.
func (s *appLifecycleState) runOnUI(fn func()) {
	if s.closed.Load() {
		return
	}
	if s.window == nil {
		s.offUI.Add(1)
		defer s.offUI.Add(-1)
		fn()
		return
	}
	mygo.RunOnMain(fn)
}

// Update runs fn on the UI thread without waiting.
func (s *appLifecycleState) Update(fn func()) {
	if s.closed.Load() {
		return
	}
	if s.window == nil {
		if s.uiCtx != nil {
			s.uiCtx.Post(fn)
			return
		}
		fn()
		return
	}
	s.window.Update(fn)
}

// bumpProviderRev wakes the settings provider section and its rail summary
// after provider state changes, leaving the rest of the page mounted.
func (c *providersController) bumpProviderRev() {
	if c.app.closed.Load() {
		return
	}
	c.app.Update(func() {
		c.app.syncProvidersFromSettings()
		c.providerRev.Set(c.providerRev.Peek() + 1)
	})
}

// invalidateSidebar wakes only the workspace rail beside the page.
func (s *appLifecycleState) invalidateSidebar() {
	if s.closed.Load() {
		return
	}
	s.Update(func() {
		s.sidebarRev.Set(s.sidebarRev.Peek() + 1)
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
}

// prepareView runs the one-time per-mount cleanups and applies the design and
// menu presentation before the retained regions are built.
func (a *App) prepareView(c *ui.Context) {
	if !a.sharedSources.isOpen() && a.sharedSources.draft.Content != "" {
		a.sharedSources.draft = models.LocalSourceDocument{}
	}
	if !a.fileDialog.open.Peek() {
		a.fileDialog.state = fileDialogState{}
	}
	if !a.bookInfo.isOpen() && a.bookInfo.hasStaleState() {
		a.bookInfo.Close()
	}
	a.applyDesign()
	c.SetMenuPresentation(ui.PopoverMenus)
	a.shelf.ensureSessionForRoute()
	a.flushPendingToasts(c)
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
	a.toastViewport()
	a.bindShortcuts()
	ui.Column().Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Dynamic(func() style.Attr { return style.Background(shellBackground()) }),
	).Children(func() {
		a.windowBar()
		ui.Row().Style(style.Grow(1), style.Align(style.Stretch)).Children(func() {
			ui.DynamicOn(a.shellLayout, func(layout shellLayoutKey) {
				if !layout.railHidden {
					a.sidebar.region(layout.narrow)
				}
				a.mainContentRegion()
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
	ui.DynamicOn(a.shellLayout, func(shellLayoutKey) {
		a.mainContent()
	})
}

// bannerRegion keeps the error banner on its own signal without rebuilding
// the pages beneath it.
func (a *App) bannerRegion() {
	ui.Dynamic(func() {
		a.banner()
	})
}

// dialogsView mounts the app's modal sheets from their own signals or
// ui.DialogFor item signals so each dialog refreshes only its own layer.
func (a *App) dialogsView() {
	kit.Dialog(a.palette.open, func() {
		a.palette.view()
	})
	kit.Dialog(a.fileDialog.open, func() {
		a.fileDialog.view()
	})
	kit.ModalShell(a.confirm.open, 420, func() {
		a.confirm.view()
	})
	ui.DialogFor(a.sharedSources.modalID, func(_ string, panel ui.Element) {
		kit.StyleDialogPanel(panel)
		ui.Column().Style(style.Width(560), style.Gap(Space4)).Children(func() {
			a.sharedSources.dialog()
		})
	})
	ui.DialogFor(a.bookInfo.projectID, func(_ string, panel ui.Element) {
		kit.StyleDialogPanel(panel)
		ui.Column().Style(style.Width(460), style.Gap(Space4)).Children(func() {
			a.bookInfo.dialog()
		})
	})
	kit.Dialog(a.world.charLibraryOpen, func() {
		if s := a.session; s != nil {
			a.world.charLibraryDialog(s)
		}
	})
	kit.Dialog(a.world.worldGroupOpen, func() {
		if s := a.session; s != nil {
			a.world.worldGroupDialog(s)
		}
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
	a.flush()
}

// showWriterPage routes to the open book's writer, which is what Cmd+1 does. A book
// that is not open yet stays on the shelf rather than opening a blank page.
func (a *App) showWriterPage() {
	if a.session == nil {
		a.switchPage("/library")
		return
	}
	a.switchPage(routeWrite(a.session.Project.ID))
}

// showReaderPage routes to the open book's reader, the target of Cmd+2.
func (a *App) showReaderPage() {
	if a.session == nil {
		a.switchPage("/library")
		return
	}
	a.switchPage(routeRead(a.session.Project.ID))
}

// ShowSettings routes to provider configuration and loads the selected key once.
func (a *App) ShowSettings() {
	a.providerCtrl.ensureAPIKeyDraft()
	a.switchPage(settingsRoute(settingsTabProviders))
}

// Close stops background work and saves before the window goes.
func (a *App) Close() {
	if a.closed.Load() {
		return
	}
	a.stopReaderCacheTimer()
	a.unbindWindowMemoryHooks()
	if a.updater != nil {
		a.updater.stopTimer()
	}
	if a.session != nil {
		a.session.Stop(a)
		a.session.translator.StopTranslation(a)
		a.session.reader.stopReaderBackgroundWork()
		a.session.stopSaveTimer()
	}
	a.shelf.cancelProjectWork()
	if a.corpus != nil {
		a.corpus.StopExtract()
	}
	if a.providerCtrl.apiKeyTimer != nil {
		active := a.providerCtrl.apiKeyTimer.Stop()
		a.providerCtrl.apiKeyTimer = nil
		if active {
			a.providerCtrl.SaveSettings()
		}
	}
	a.SaveAll()
	a.closed.Store(true)
	if a.lifeCancel != nil {
		a.lifeCancel()
		a.lifeCancel = nil
	}
	if a.updater != nil {
		a.updater.stop()
	}
	if a.diagnostics != nil {
		a.diagnostics.Close()
	}
	a.pcCoreCtrl.stop(5 * time.Second)
}
