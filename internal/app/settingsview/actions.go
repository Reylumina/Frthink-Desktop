package settingsview

import (
	"frthink/internal/core/models"
	"frthink/internal/design"
)

// AppearancePreviewSource resolves the current typography snapshot for the
// appearance preview.
type AppearancePreviewSource interface {
	PreviewTypography() AppearanceTypography
}

// AppearanceActions owns the appearance controls' theme, font, and typography
// mutations.
type AppearanceActions interface {
	AppearanceButton()
	SelectThemeName(name design.ThemeName)
	FontChanged(isUI bool)
	TypographyChanged()
}

// TypographyChangeActions notifies the owner after a typography slider change.
type TypographyChangeActions interface {
	TypographyChanged()
}

// ArchiveActions owns archive selection, retention, import, and export actions.
type ArchiveActions interface {
	SelectProject(id string)
	RetentionChanged()
	ExportProject(project models.Project, ok bool)
	ImportArchive()
	ExportAllProjects()
	ExportFullBackup()
	ImportFullBackup()
}

// StorageActions owns storage recalculation.
type StorageActions interface {
	Recalculate()
}

// UsageCardRenderer renders the token usage card.
type UsageCardRenderer interface {
	RenderUsageCard()
}

// DiagnosticsCardRenderer renders the diagnostics card.
type DiagnosticsCardRenderer interface {
	RenderDiagnosticsCard()
}

// AboutActions owns the updater card and crash report actions.
type AboutActions interface {
	RenderUpdaterCard()
	CopyCrashReport(report string)
	ClearCrashReport()
}

// ModelRolesActions owns model-role and translation-provider changes.
type ModelRolesActions interface {
	ProviderLabel(id string) string
	TranslationProviderChanged(id string)
	RoleChanged(role models.ModelRole)
}

// PCCoreLocalActions owns the local PC Core server controls.
type PCCoreLocalActions interface {
	ChangeDistillBackend(label string)
	SetServerEnabled(enabled bool)
	ChangeBindMode(label string)
	CommitPort()
	CommitToken()
	GenerateToken()
	CopyToken()
	ApplyRestart()
	CopyAddress(url string)
}

// PCCoreRemoteActions owns the remote PC Core connection controls.
type PCCoreRemoteActions interface {
	ChangeRemoteMode(mode string)
	SelectRemoteLAN(id string)
	AddRemoteLAN()
	DeleteRemoteLAN(id string)
	SaveRemote()
	TestRemote()
	RefreshRemoteModels()
	CopyRemoteModel(modelID string)
	RefreshRemoteTasks()
}

// PCCoreRemoteTaskActions owns remote translation task controls.
type PCCoreRemoteTaskActions interface {
	PauseRemoteTask(id string)
	ResumeRemoteTask(id string)
	DeleteRemoteTask(id string)
}

// DiagnosticsActions owns diagnostic queries and mutations.
type DiagnosticsActions interface {
	Count() int
	Events() []DiagnosticItem
	CopyError(text string)
	Export()
	Clear()
}

// PromptOverviewActions owns prompt overview navigation.
type PromptOverviewActions interface {
	Navigate(path string)
	OpenPromptReview()
}

// WritingOverviewActions owns writing overview actions and nested cards.
type WritingOverviewActions interface {
	OpenPrompts()
	ToggleCorpus()
	ToggleAssistantHistory()
	RenderStreamSwitch()
	RenderSummaryCard()
	RenderChatShortcutsCard()
	RenderAgentCard()
}

// ConversationSummaryActions notifies the owner after a summary setting change.
type ConversationSummaryActions interface {
	SummaryChanged()
}

// WorldBuildActions owns world-building instruction editing actions.
type WorldBuildActions interface {
	BackToWriting()
	ResetAllWritingInstructions()
	ResetPlotOutlineInstruction()
	ResetImitationInstruction()
	WritingInstructionsChanged()
}

// ChatShortcutsActions owns chat shortcut mutations.
type ChatShortcutsActions interface {
	AddChatShortcut(name, text string)
	SaveChatShortcuts()
	RemoveChatShortcut(id string)
}

// RulesPageActions owns long-term rules page navigation and editing.
type RulesPageActions interface {
	UpdatedLabel(millis int64) string
	Back()
	SelectProject(id string)
	StartEdit(world models.WorldBook)
	SaveEdit(projectID string)
	CancelEdit()
	RestorePrevious(projectID string)
}
