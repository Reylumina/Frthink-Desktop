// Package app is Trama's native MyGo interface: the shelf, the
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
	"github.com/egoist/mygo/ui/markdown"

	"frthink/internal/core/models"
	"frthink/internal/core/narrative"
	"frthink/internal/core/prompts"
	"frthink/internal/core/store"
	"frthink/internal/version"
)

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

	toast     string
	toastAt   time.Time
	lastError string

	settingsProvider int
	apiKeyDraft      string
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
	worldKeysFor       string
	worldKeysDraft     string

	promptSnapshots ui.ListState
	selectedPrompt  int

	translationList ui.ListState

	narrativeEntity           int
	narrativeGraphList        ui.ListState
	narrativeEntityName       string
	narrativeEntityEditing    bool
	narrativeEntityDraftID    string
	narrativeEntityAliases    string
	narrativeEntitySummary    string
	narrativeEntityIdentity   string
	narrativeEntityVoice      string
	narrativeEntityBoundaries string
	narrativeFactAttr         string
	narrativeFactValue        string
	narrativeDirective        string
	narrativeThreadGoal       string
	eventFilter               int
	eventDraft                eventDraftState
	consistencyBusy           bool
	consistencyStatus         string
	consistencyIssues         []narrative.ConsistencyIssue
	consistencyRun            int
	consistencyStop           context.CancelFunc
	narrativeBranchName       string
	narrativeExtracting       bool
	narrativeExtractStatus    string
	narrativeExtractRun       int
	narrativeSyncing          bool
	narrativeSyncStatus       string
	narrativeSyncRun          int
	narrativeSyncStop         context.CancelFunc
	commitExtracting          bool
	commitExtractStatus       string
	commitExtractRun          int
	entityExtracting          bool
	entityExtractStatus       string
	entityExtractRun          int
	storyChoicesOpen          bool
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
	writerPOVOpen       bool
	writerMaterialsOpen bool
	writerMoreOpen      bool
	archiveProjectID    string
	storageBytes        int64
	storageMeasured     bool
	focusMode           bool
	railHidden          bool
	sidebarWidth        float32
	inspectorWidth      float32
	inspectorHidden     bool
	// inspectorTab is the page the right column shows. The column holds the
	// writing desk's standing context — the plot map, the materials that go into
	// the prompt and the request log — as tabs rather than as three separate
	// sheets, because a desktop can show one of them continuously.
	inspectorTab string
	// previewWidth is the manuscript column beside the conversation.
	previewWidth             float32
	chatStatsOpen            bool
	chatThinkingOpen         map[string]bool
	modelMenuOpen            bool
	chatModelOptions         map[string][]string
	chatModelBusy            map[string]bool
	chatModelErr             map[string]string
	modelCustomOpen          bool
	modelDraft               string
	modelSearch              string
	paletteOpen              bool
	paletteQuery             string
	paletteIndex             int
	fileDialogOpen           bool
	fileDialog               fileDialogState
	lastFileDir              string
	confirmOpen              bool
	confirmTitle             string
	confirmMessage           string
	confirmDestructive       bool
	confirmAccept            func()
	rewriteOpen              bool
	rewriteInstruction       string
	rewriteResult            string
	rewriteSelected          string
	rewriteBefore            string
	rewriteAfter             string
	rewriteStartByte         int
	rewriteEndByte           int
	rewriteError             string
	rewriteLoading           bool
	rewriteRun               int
	rewriteStop              context.CancelFunc
	pruneOpen                bool
	pruneMessageID           string
	pruneDraft               string
	pruneError               string
	pruneDistilling          bool
	pruneRun                 int
	pruneStop                context.CancelFunc
	bookInfoOpen             bool
	bookInfoID               string
	bookTitleDraft           string
	bookSynopsisDraft        string
	bookCoverPayload         string
	coverCache               map[string]ui.ImageSource
	storyChoicesLoading      bool
	storyChoices             []narrative.StoryChoice
	storyChoicesError        string
	storyChoicesRun          int
	pyramidConsolidating     bool
	pyramidConsolidateStatus string
	pyramidConsolidateRun    int

	corpusLibrary     int
	newCorpusName     string
	newCorpusTitle    string
	newCorpusCategory string
	newCorpusText     string

	universeSelected string
	skillsSelected   string

	worldRefreshing  bool
	worldRefreshRun  int
	worldRefresh     string
	worldRefreshStop context.CancelFunc

	// openRun counts project opens. A load runs its store reads on a goroutine, and
	// its result is dropped when another open started in between.
	openRun int
	// pendingRoute is pushed once the book that was asked for is installed, so the
	// writer never appears before its session exists.
	pendingRoute string
	// withdrawn is the stretch of dialog the last 撤回 removed, offered back above the
	// composer until the author takes it or moves on.
	withdrawn *withdrawnTurns

	styleDistilling  bool
	styleDistillRun  int
	styleDistill     string
	styleDistillStop context.CancelFunc
	// styleDistillBusy is the same fact as styleDistilling, published atomically:
	// the fields beside it are written on the run's goroutine, and a reader outside
	// the UI thread needs a signal with a defined order.
	styleDistillBusy atomic.Bool
}

// New loads settings and the shelf. The window is attached later, once
// MyGo has one.
func New(st *store.Store) *App {
	a := &App{
		store:             st,
		router:            ui.NewRouter("/library"),
		apiKeys:           map[string]string{},
		coverCache:        map[string]ui.ImageSource{},
		worldSection:      "故事设定",
		narrativeFactAttr: "地点",
		sidebarWidth:      SidebarWidthWide,
		inspectorWidth:    InspectorWidth,
		previewWidth:      PreviewWidth,
		// The plot column starts folded: the conversation is the page, and the
		// structure opens when the author asks for it.
		inspectorHidden: true,
		inspectorTab:    inspectorTabPlot,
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

// Toast shows a short message for three seconds.
func (a *App) Toast(text string) {
	a.toast = text
	a.toastAt = time.Now()
	a.Invalidate()
	time.AfterFunc(3*time.Second, func() {
		a.Update(func() {
			if a.toast == text && time.Since(a.toastAt) >= 3*time.Second {
				a.toast = ""
				a.Invalidate()
			}
		})
	})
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
	a.ensureSessionForRoute()
	theme := c.Theme()
	narrow := isNarrow(c)
	if c.Vibrancy() {
		c.Root().Background(ui.Transparent)
	} else {
		c.Root().Background(theme.Background)
	}
	ui.Column(c).Fill().Children(func() {
		c.OnWindowShortcut(ui.Cmd, ui.KeyB, func() {
			a.railHidden = !a.railHidden
			a.Invalidate()
		})
		c.OnWindowShortcut(ui.Cmd|ui.Shift, ui.KeyF, func() {
			a.focusMode = !a.focusMode
			a.Invalidate()
		})
		c.OnWindowShortcut(ui.Cmd|ui.Shift, ui.KeyB, func() {
			a.inspectorHidden = !a.inspectorHidden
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
				ui.Split(c, &a.sidebarWidth, func() {
					a.sidebar(c, false)
				}, func() {
					a.mainContent(c)
				}).SplitLimits(ui.SplitLimits{FirstMin: SidebarMinWidth, FirstMax: SidebarMaxWidth}).
					SplitReset(SidebarWidthWide).SplitGap(0).Fill()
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
