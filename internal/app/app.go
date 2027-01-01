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
}

type appLifecycleState struct {
	closed atomic.Bool
	// offUI counts background callbacks running inline for a headless test.
	// Signal writes from them are posted to the next UI frame instead of
	// touching the reactive graph on the worker goroutine.
	offUI      atomic.Int32
	lifeCtx    context.Context
	lifeCancel context.CancelFunc
}

// App is the whole application state. MyGo calls View on the UI thread.
type App struct {
	// Domain-owned UI state lives on named controllers so App stays a thin shell.
	themes themeCacheState
	*settingsService
	saver *settingsSaver

	ws     *workspace.Service
	window *mygo.Window
	uiCtx  *ui.Context
	router *ui.Router
	// rev wakes the routed page after page state changes on the UI thread.
	rev *ui.Signal[uint64]
	// sidebarRev wakes the shell rail beside the page.
	sidebarRev *ui.Signal[uint64]
	// tasksRev wakes the sidebar background task indicator.
	tasksRev *ui.Signal[uint64]
	// tasksOpen controls the sidebar background task popover.
	tasksOpen *ui.Signal[bool]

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

	session *Session
	md      markdown.Options
	icon    ui.ImageSource

	pendingToasts []string
	lastError     string

	appLifecycleState

	// overflowMenuKey names the one three-dot popover that is open, shared by
	// every moreMenuButton so two menus never show at once.
	overflowMenuKey *ui.Signal[string]
	railHidden      *ui.Signal[bool]

	diagnostics *diagnostics.Recorder
	ai          *runtime.ProviderRuntime
	tasks       *taskrun.Registry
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
	a := &App{
		ws:              ws,
		router:          router,
		rev:             ui.NewSignal[uint64](0),
		sidebarRev:      ui.NewSignal[uint64](0),
		tasksRev:        ui.NewSignal[uint64](0),
		tasksOpen:       ui.NewSignal(false),
		overflowMenuKey: ui.NewSignal(""),
		railHidden:      ui.NewSignal(false),
		lastRoutePath:   router.Path(),
		lifeCtx:         lifeCtx,
		lifeCancel:      lifeCancel,
	}
	a.tasks = taskrun.NewRegistry(func() {
		if a.closed.Load() {
			return
		}
		a.Update(func() {
			if rev := a.tasksRev; rev != nil {
				rev.Set(rev.Peek() + 1)
			}
		})
	})
	a.settingsCtrl = newSettingsController(a)
	a.writer = newWriterController(a)
	a.providerCtrl = newProvidersController(a, secrets)
	a.shelf = newShelfController(a)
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
		a.lastError = err.Error()
		settings = models.NewSettings()
	}
	a.settingsService = newSettings(settings)
	a.ai = runtime.NewProviderRuntime(func(tokens int) {
		a.Update(func() {
			a.settings.TokenUsageTotal += tokens
			writeSignal(a, &a.settingsCtrl.usageRev, a.settingsCtrl.usageRev.Peek()+1)
		})
	})
	a.saver = newSaver(ws, a.Update, a.reportSaveError)
	a.appearance = newAppearanceController(a)
	a.applyDefaultTheme()
	a.syncThemeSignals()
	// Construct every controller before running migrations so a migration can
	// never observe a half-wired App.
	a.world = newWorldController(a)
	a.roleplay = newRoleplayController(a)
	a.sharedSources = newSharedSourcesController(a)
	a.promptReview = newPromptReviewController(a)
	a.pcCoreCtrl = newPCCoreController(a)
	a.universe = newUniverseController(a)
	a.updater = newUpdateController(a)
	a.corpus = newCorpusController(a)
	a.rewrite = newRewriteController(a)
	a.bookInfo = newBookInfoController(a)
	a.rules = newRulesController(a)
	a.skills = newSkillsController(a)
	a.palette = newPaletteController(a)
	a.confirm = newConfirmController()
	a.fileDialog = newFileDialogController(a)
	a.archive = newArchiveController(a)
	a.providerCtrl.ensureCredentialProfiles()
	if len(a.settings.Skills) == 0 {
		a.settings.Skills = DefaultSkills()
	}
	projects, err := ws.LoadProjects()
	if err != nil {
		a.lastError = err.Error()
	}
	a.shelf.setProjects(projects)
	a.shelf.initShelfMemos()
	a.shelf.purgeExpiredTrash()
	a.pcCoreCtrl.enableRuntime()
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
	a.rev.Set(a.rev.Peek() + 1)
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
					a.sidebarRegion(layout.narrow)
				}
				a.mainContentRegion()
			})
		})
		a.dialogsView()
	})
}

// sidebarRegion draws the workspace rail in its narrow or wide shell slot.
func (a *App) sidebarRegion(narrow bool) {
	draw := func() {
		a.sidebarRev.Get()
		_ = a.router.Path()
		a.sidebar(narrow)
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

// bannerRegion keeps the error banner on the page revision without rebuilding
// the pages beneath it.
func (a *App) bannerRegion() {
	ui.Dynamic(func() {
		a.rev.Get()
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
		a.corpus.stopExtraction()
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

// BuildMenu composes the native application menu with the owning controllers.
func BuildMenu(a *App) *mygo.Menu {
	return mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu},
		{Label: "文件", Submenu: []*mygo.MenuItem{
			{Label: "新建书项目", Accelerator: "CmdOrCtrl+N", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.shelf.NewProject("")
			}},
			{Label: "导入书项目存档…", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.archive.ImportArchive()
			}},
			{Label: "导入全量存档…", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.archive.ImportFullBackup()
			}},
			{Label: "导出当前书…", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.archive.exportCurrentProject()
			}},
			{Label: "导出全量存档…", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.archive.ExportFullBackup()
			}},
			{Label: "关闭书项目", Accelerator: "CmdOrCtrl+W", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.shelf.CloseProject()
			}},
			mygo.Separator(),
			{Label: "设置", Accelerator: "CmdOrCtrl+,", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.ShowSettings()
			}},
			mygo.Separator(),
			{Role: mygo.RoleQuit},
		}},
		{Role: mygo.RoleEditMenu},
		{Role: mygo.RoleViewMenu},
		{Role: mygo.RoleWindowMenu},
	})
}

// DefaultSkills returns the built-in skills a new settings file starts with.
// Android v0.8.405 removed the legacy builtin-free-writing-agent skill (P01).
func DefaultSkills() []models.Skill {
	return []models.Skill{}
}
