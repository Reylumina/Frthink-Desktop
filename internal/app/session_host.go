package app

import (
	"context"

	mygo "github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"frthink/internal/app/readerview"
	"frthink/internal/core/models"
	"frthink/internal/core/taskrun"
	"frthink/internal/engine/runtime"
	"frthink/internal/engine/workspace"
)

type sessionSaveHost interface {
	Error(string)
	invalidateSidebar()
	replaceProject(models.Project)
}

type uiActions interface {
	Toast(string)
	Error(string)
	Invalidate()
	invalidateSidebar()
}

type uiNavigation interface {
	pushPage(string)
	switchPage(string)
	replacePage(string)
	goBack(string)
	ShowSettings()
}

type uiLayout interface {
	pageWidth() float32
	contentWidth() float32
	detailWidth() float32
	indexWidth() float32
	uiFontFamily() string
}

type projectActions interface {
	SaveSession()
	exportProject(models.Project)
	exportProjectBody(models.Project)
	resetBookState(models.Project)
	updateWindowTitle()
}

type settingsSaverHost interface {
	scheduleSettingsSave()
	saveNow() error
	replaceProject(models.Project)
}

type diagnosticActions interface {
	recordDiagnostic(models.DiagnosticEvent)
	bumpSignal(*ui.Signal[uint64])
}

type providerRuntimeActions interface {
	readyProvider(*models.ProviderSetting) (*models.ProviderSetting, string, bool)
	providerRuntime() *runtime.ProviderRuntime
}

type generationActions interface {
	generationFinished(*Session, string, generationStats)
	generationFailed(string, error, generationStats)
	promptSources(*Session, bool) []models.LocalSourceDocument
}

type clipboardActions interface {
	copyMessageText(string)
}

type typographyActions interface {
	BodyTypography() readerview.Typography
}

type deskViewActions interface {
	manuscriptEditor(*Session) ui.Element
	moreMenuButton(string, string, func(*popMenu)) ui.Element
	workbenchHeading(string, string)
	workbenchHeadingDynamic(string, func() string)
}

type themeActions interface {
	ApplyTheme()
}

type commonUIActions interface {
	uiActions
	uiNavigation
	uiLayout
	diagnosticActions
	settingsSaverHost
	themeActions
	providerRuntimeActions
}

type sessionPersistenceHost interface {
	sessionSaveHost
	Workspace() *workspace.Service
	Update(func())
}

type sessionTranslationSaveHost interface {
	Window() *mygo.Window
	Workspace() *workspace.Service
	Session() *Session
	Toast(string)
	Error(string)
	runOnUI(func())
}

type translationSaveHost interface {
	Workspace() *workspace.Service
	Error(string)
}

type sessionSignalHost interface {
	bumpSignal(*ui.Signal[uint64])
}

type sessionNotifyHost interface {
	sessionPersistenceHost
	Toast(string)
}

type sessionChatHost interface {
	sessionNotifyHost
	sessionSignalHost
}

type controllerUIHost interface {
	postSignal(func())
	bumpSignal(*ui.Signal[uint64])
	runOnUI(func())
	Window() *mygo.Window
}

type controllerNavigationHost interface {
	goBack(string)
	pushPage(string)
	switchPage(string)
}

type controllerRuntimeHost interface {
	controllerUIHost
	controllerNavigationHost
	Toast(string)
	Error(string)
	invalidateSidebar()
	Workspace() *workspace.Service
	Session() *Session
	lifecycleContext() context.Context
	recordDiagnostic(models.DiagnosticEvent)
	isClosed() bool
}

type controllerAsyncHost interface {
	taskRegistry() *taskrun.Registry
	providerRuntime() *runtime.ProviderRuntime
}

type slotTaskHost interface {
	lifecycleContext() context.Context
	taskRegistry() *taskrun.Registry
	Update(func())
}

type rewriteConfigHost interface {
	readyProvider(*models.ProviderSetting) (*models.ProviderSetting, string, bool)
	currentSettings() models.AppSettings
	snapshot() models.AppSettings
}

type rewriteHost interface {
	controllerRuntimeHost
	controllerAsyncHost
	sessionPersistenceHost
	rewriteConfigHost
}

type bookInfoShelf interface {
	projectByID(string) (models.Project, bool)
	replaceProject(models.Project) bool
	coverImageFor(key, raw string) ui.ImageSource
	coverEntry(string) (coverCacheEntry, bool)
	touchCoverOrder(string)
	putCoverEntry(string, coverCacheEntry)
	invalidateCover(string)
	bumpCoverRev()
}

type providerKeySource interface {
	providerAPIKey(*models.ProviderSetting) string
}

type rulesShelf interface {
	visibleProjects(bool) []models.Project
}

type rulesSettingsHost interface {
	currentSettings() models.AppSettings
}

type rulesHost interface {
	controllerRuntimeHost
	controllerAsyncHost
	sessionPersistenceHost
	rulesSettingsHost
}

type generationStreamHost interface {
	sessionPersistenceHost
	sessionSignalHost
	agentModeEnabled() bool
}

type generationPromptHost interface {
	Workspace() *workspace.Service
	agentModeEnabled() bool
	activeAgentProfile() models.AgentProfile
	snapshot() models.AppSettings
	liveSnapshot() models.AppSettings
	promptSources(*Session, bool) []models.LocalSourceDocument
}

type generationRunHost interface {
	Toast(string)
	Window() *mygo.Window
	runOnUI(func())
	lifecycleContext() context.Context
	providerRuntime() *runtime.ProviderRuntime
}

type generationConfigHost interface {
	readyProvider(*models.ProviderSetting) (*models.ProviderSetting, string, bool)
	currentSettings() models.AppSettings
}

type generationEffectsHost interface {
	generationFinished(*Session, string, generationStats)
	generationFailed(string, error, generationStats)
}

type translationConfigHost interface {
	currentSettings() models.AppSettings
	readyProvider(*models.ProviderSetting) (*models.ProviderSetting, string, bool)
	providerRuntime() *runtime.ProviderRuntime
	lifecycleContext() context.Context
}

type translationEffectsHost interface {
	Update(func())
	taskRegistry() *taskrun.Registry
	recordDiagnostic(models.DiagnosticEvent)
}

type translationRunHost interface {
	sessionTranslationSaveHost
	sessionSignalHost
	translationConfigHost
	translationEffectsHost
}

type translationDocumentHost interface {
	sessionPersistenceHost
	sessionSignalHost
}

type translationPageHost interface {
	translationRunHost
	sessionPersistenceHost
	copyMessageText(string)
	switchPage(string)
	goBack(string)
}

type generationHost interface {
	generationStreamHost
	generationPromptHost
	generationRunHost
	generationConfigHost
	generationEffectsHost
}

type sessionBodyHost interface {
	sessionNotifyHost
	Window() *mygo.Window
	Session() *Session
	runOnUI(func())
}

type readerHost interface {
	sessionBodyHost
	sessionSignalHost
	pushPage(string)
	goBack(string)
	exportProjectBody(models.Project)
	scheduleSettingsSave()
	setReaderFont(models.ReaderFontChoice)
	setReaderDisplayTypography(size, lineHeight, gap float64)
}

func (s *appLifecycleState) bumpSignal(sig *ui.Signal[uint64]) {
	if s == nil || sig == nil || s.closed.Load() {
		return
	}
	s.postSignal(func() {
		sig.Set(sig.Peek() + 1)
	})
}

func (a *App) providerRuntime() *runtime.ProviderRuntime {
	return a.ai
}

func (a *App) promptSources(s *Session, clone bool) []models.LocalSourceDocument {
	if !clone {
		return a.sharedSources.documentsFor(s)
	}
	if s == nil || len(s.Payload.SharedSourceIDs) == 0 {
		return nil
	}
	docs := make([]models.LocalSourceDocument, 0, len(s.Payload.SharedSourceIDs))
	for _, id := range s.Payload.SharedSourceIDs {
		doc := a.sharedSources.byID(id)
		if doc == nil {
			continue
		}
		copied := *doc
		copied.EnabledForPrompt = true
		docs = append(docs, copied)
	}
	return docs
}

func (a *App) generationFinished(s *Session, messageID string, stats generationStats) {
	if stats.Reported && (stats.PromptTokens > 0 || stats.CacheReadTokens > 0) {
		hit := stats.CacheReadTokens
		if hit > stats.PromptTokens && stats.PromptTokens > 0 {
			hit = stats.PromptTokens
		}
		a.settings.GlobalPromptCacheHitTokens += int64(hit)
		a.settings.GlobalPromptCacheMissTokens += int64(max(stats.PromptTokens-hit, 0))
		a.settings.GlobalCacheMetricsRequests++
		a.scheduleSettingsSave()
	}
	_ = a.saveNow()
	a.rules.maybeAutoSummarize(s)
	a.recordDiagnostic(runtime.BuildChatCompleteDiagnostic(messageID, a.settings.ReservedOutputTokens, runtime.ChatDiagnosticStats{
		ElapsedMs:       stats.Duration.Milliseconds(),
		InputTokens:     stats.PromptTokens,
		OutputTokens:    stats.CompletionTokens,
		VisibleChunks:   stats.VisibleChunks,
		ReasoningChunks: stats.ReasoningChunks,
		RetryCount:      stats.RetryCount,
		FinishReason:    stats.FinishReason,
	}))
}

func (a *App) generationFailed(messageID string, err error, stats generationStats) {
	if err == nil || runtime.IsCancelled(err) {
		return
	}
	a.recordDiagnostic(runtime.BuildChatErrorDiagnostic(messageID, err, runtime.ChatDiagnosticStats{
		ElapsedMs:       stats.Duration.Milliseconds(),
		VisibleChunks:   stats.VisibleChunks,
		ReasoningChunks: stats.ReasoningChunks,
		RetryCount:      stats.RetryCount,
	}))
}
