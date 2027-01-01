package worldview

import "frthink/internal/core/models"

// DraftActions persists edits made to a bound field.
type DraftActions interface {
	Change()
}

// ChangeActions persists an edit and refreshes dependent world panes.
type ChangeActions interface {
	DraftActions
	Changed()
}

// PageActions handles world page navigation and background task control.
type PageActions interface {
	StopWorldTask()
	BackToWrite()
	SaveWorld()
	SelectSection(Section)
	RenderSection(Section)
}

// MaterialKind identifies the document material extracted into the world book.
type MaterialKind uint8

const (
	// MaterialPlot extracts plot events from the manuscript.
	MaterialPlot MaterialKind = iota
	// MaterialStyle extracts style notes from the manuscript.
	MaterialStyle
)

// MaterialActions starts standalone extraction from the manuscript.
type MaterialActions interface {
	ExtractFromDocument(MaterialKind)
}

// SettingActions handles overview-level world actions.
type SettingActions interface {
	ChangeActions
	RefreshWorld()
	StartHeavyDistill()
	OpenRoleplay()
	ToggleOverview()
}

// LocalSourceActions manages local reference documents and their range drafts.
type LocalSourceActions interface {
	ChangeActions
	LoadRangeDraft(doc *models.LocalSourceDocument) RangeDraft
	SaveRangeDraft(docID string, draft RangeDraft)
	ImportLocal()
	PromoteLocal(index int)
	RemoveLocal(index int, docID string)
}

// SharedSourceActions manages shared reference documents linked into the world.
type SharedSourceActions interface {
	ImportShared()
	ManageShared()
	ToggleSharedLink(id string, linked bool)
	EditShared(id string)
}

// HeavyJobActions controls remote heavy distillation jobs and presets.
type HeavyJobActions interface {
	PauseHeavyJob()
	ResumeHeavyJob()
	DeleteHeavyJob()
	SelectHeavyPreset(key string)
	SelectHeavyMaxChars(limit int)
}

// DistillV2Actions controls evidence-first quick distillation.
type DistillV2Actions interface {
	DraftActions
	RunQuickDistill()
	VerifyEvidenceFacts()
	ApplyVerifiedFacts()
}

// HeavyReviewActions controls the heavy distillation review workspace.
type HeavyReviewActions interface {
	ToggleReviewCharacter(index int, selected bool)
	ToggleReviewEvent(index int, selected bool)
	ToggleReviewImitation(selected bool)
	ToggleReviewConflict(index int, adopt bool)
	AdoptAllReviewConflicts()
	KeepAllReviewConflicts()
	ApplyReview()
	CancelReview()
}

// HistoryActions restores a saved world version.
type HistoryActions interface {
	RestoreWorldVersion(id string)
}

// CharacterActions handles character card editing and library operations.
type CharacterActions interface {
	ChangeActions
	RenameCharacter()
	SaveCharacterToLibrary()
	DeleteCharacter()
}

// EventActions handles event card editing and extraction.
type EventActions interface {
	DraftActions
	MaterialActions
	RenameEvent()
	DeleteEvent()
}

// EntryActions handles worldbook entry editing.
type EntryActions interface {
	ChangeActions
	RenameEntry()
	DeleteEntry()
}

// StyleActions handles world rules, style notes and extraction.
type StyleActions interface {
	DraftActions
	MaterialActions
	StopRules()
	UpdateRules()
}

// CreateEntityActions creates an entity from an inline index input.
type CreateEntityActions interface {
	CreateEntity(name string)
}

// EntityIndexActions handles the shared world entity index pane.
type EntityIndexActions interface {
	CreateEntityActions
	RenderIndexActions()
	SelectEntity(index int)
}
