package models

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// CurrentProjectSchemaVersion is the project payload schema written by this build.
const CurrentProjectSchemaVersion = 1

// UntitledTitle is shown when a project has no title.
const UntitledTitle = "未命名书项目"

// Project is one book on the shelf. Fields match the Android projects table
// and the desktop project.json file.
type Project struct {
	ID                 string  `json:"id"`
	Title              string  `json:"title"`
	Synopsis           string  `json:"synopsis"`
	UpdatedAt          Date    `json:"updatedAt"`
	Revision           int     `json:"revision"`
	CoverImagePayload  *string `json:"coverImagePayload,omitempty"`
	CoverImageExternal bool    `json:"-"`
	BranchRootID       string  `json:"branchRootId"`
	BranchOrder        int     `json:"branchOrder"`
	TrashedAt          *Date   `json:"trashedAt,omitempty"`
	BodyCharacterCount *int    `json:"bodyCharacterCount,omitempty"`
	BodyUTF16Length    *int    `json:"bodyUTF16Length,omitempty"`
}

// NewProject creates a project with the desktop defaults.
func NewProject(title string) Project {
	id := NewID()
	if strings.TrimSpace(title) == "" {
		title = UntitledTitle
	}
	return Project{
		ID:           id,
		Title:        title,
		UpdatedAt:    Now(),
		BranchRootID: id,
	}
}

// IsTrashed reports whether the project is in the trash.
func (p Project) IsTrashed() bool { return p.TrashedAt != nil }

// CoverSeed is the identity seed for the cover color: branches share the
// root project's seed.
func (p Project) CoverSeed() string {
	if p.BranchRootID == "" {
		return p.ID
	}
	return p.BranchRootID
}

// BodyAppendReceipt records one insertion into the manuscript for undo.
type BodyAppendReceipt struct {
	ID                  string `json:"id"`
	Location            int    `json:"location"`
	Text                string `json:"text"`
	CreatedAt           Date   `json:"createdAt"`
	GraphPreviousHeadID string `json:"graphPreviousHeadID,omitempty"`
	GraphNodeID         string `json:"graphNodeID,omitempty"`
}

// RequestSnapshot stores the exact messages and budget of one request, for
// the prompt review panel.
type RequestSnapshot struct {
	ID                       string       `json:"id"`
	CreatedAt                Date         `json:"createdAt"`
	ModelID                  string       `json:"modelId"`
	SourceIDs                []string     `json:"sourceIds"`
	Messages                 []LLMMessage `json:"messages"`
	EstimatedInputTokens     int          `json:"estimatedInputTokens"`
	InputBudgetTokens        int          `json:"inputBudgetTokens"`
	ModelContextWindowTokens int          `json:"modelContextWindowTokens"`
	OutputReserveTokens      int          `json:"outputReserveTokens"`
	OmittedHistoryMessages   int          `json:"omittedHistoryMessages"`
}

// ReaderBookmark records one saved reading position in a book.
type ReaderBookmark struct {
	ID        string `json:"id"`
	Offset    int    `json:"offset"`
	Label     string `json:"label"`
	CreatedAt Date   `json:"createdAt"`
}

// Chapter is a heading location inside the manuscript. Location is a UTF-16
// offset, matching the original app.
type Chapter struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Location int    `json:"location"`
}

// DefaultBodyPromptTailCodePoints is the default tail size sent to the model.
const DefaultBodyPromptTailCodePoints = 5000

// LocalSourceDocument mirrors Android v0.8.405's LocalSourceDocument: an attached
// local .txt/.md reference file whose enabled slice enters prompt assembly.
type LocalSourceDocument struct {
	ID                   string `json:"id"`
	Name                 string `json:"name"`
	MediaType            string `json:"mediaType"`
	Content              string `json:"content"`
	EnabledForPrompt     bool   `json:"enabledForPrompt"`
	SendWholeSource      bool   `json:"sendWholeSource"`
	PromptStartCodePoint int    `json:"promptStartCodePoint"`
	PromptEndCodePoint   int    `json:"promptEndCodePoint"`
	ImportedAt           int64  `json:"importedAt"`
}

// PromptText returns the active slice of Content for prompt injection.
func (d LocalSourceDocument) PromptText() string {
	if d.SendWholeSource || d.PromptStartCodePoint < 0 || d.PromptEndCodePoint <= d.PromptStartCodePoint {
		return d.Content
	}
	start, end := d.PromptStartCodePoint, d.PromptEndCodePoint
	startByte := -1
	bytePos, cp := 0, 0
	for cp < end && bytePos < len(d.Content) {
		if cp == start {
			startByte = bytePos
		}
		_, width := utf8.DecodeRuneInString(d.Content[bytePos:])
		bytePos += width
		cp++
	}
	if startByte < 0 {
		if cp == start {
			startByte = bytePos
		} else {
			return ""
		}
	}
	return d.Content[startByte:bytePos]
}

// WorldVersionSnapshot captures one historical WorldBook state before a
// distillation patch or world refresh is applied, enabling one-click rollback.
type WorldVersionSnapshot struct {
	ID        string    `json:"id"`
	Label     string    `json:"label"`
	CreatedAt Date      `json:"createdAt"`
	World     WorldBook `json:"world"`
}

// MaxWorldVersionSnapshots caps stored historical world versions per book.
const MaxWorldVersionSnapshots = 10

// PushWorldVersion records a snapshot of the current WorldBook before mutation.
func (p *ProjectPayload) PushWorldVersion(label string) {
	if p == nil {
		return
	}
	snap := WorldVersionSnapshot{
		ID:        NewID(),
		Label:     strings.TrimSpace(label),
		CreatedAt: Now(),
		World:     CloneWorldBook(p.World),
	}
	if snap.Label == "" {
		snap.Label = "历史世界版本"
	}
	p.WorldVersions = append([]WorldVersionSnapshot{snap}, p.WorldVersions...)
	if len(p.WorldVersions) > MaxWorldVersionSnapshots {
		p.WorldVersions = p.WorldVersions[:MaxWorldVersionSnapshots]
	}
}

// RestoreWorldVersion restores the WorldBook from the matching snapshot ID.
func (p *ProjectPayload) RestoreWorldVersion(id string) bool {
	if p == nil || id == "" {
		return false
	}
	for _, snap := range p.WorldVersions {
		if snap.ID == id {
			p.World = CloneWorldBook(snap.World)
			p.World.Normalize()
			return true
		}
	}
	return false
}

// EffectiveTranslationTypeset reports whether translated reader paragraphs
// use two-character first-line indentation (defaults to true).
func (p *ProjectPayload) EffectiveTranslationTypeset() bool {
	if p == nil || p.TranslationTypeset == nil {
		return true
	}
	return *p.TranslationTypeset
}

// ProjectPayload is everything a book owns besides its identity: the
// manuscript, chat history, world book and local UI state.
type ProjectPayload struct {
	SchemaVersion                int                           `json:"schemaVersion"`
	Manuscript                   string                        `json:"manuscript"`
	Chapters                     []Chapter                     `json:"chapters"`
	Messages                     []ChatMessage                 `json:"messages"`
	ChatRef                      *ProjectChatRef               `json:"chatRef,omitempty"`
	World                        WorldBook                     `json:"world"`
	WorldVersions                []WorldVersionSnapshot        `json:"worldVersions,omitempty"`
	ContinuationAnchor           *int                          `json:"continuationAnchor,omitempty"`
	ContinuationAnchorPrefixHash string                        `json:"continuationAnchorPrefixHash,omitempty"`
	SceneBoundaryOffset          *int                          `json:"sceneBoundaryOffset,omitempty"`
	BodyPromptSendWhole          bool                          `json:"bodyPromptSendWhole"`
	BodyPromptTailCodePoints     int                           `json:"bodyPromptTailCodePoints"`
	BodyPromptStartCodePoint     *int                          `json:"bodyPromptStartCodePoint,omitempty"`
	BodyPromptEndCodePoint       *int                          `json:"bodyPromptEndCodePoint,omitempty"`
	ReaderOffset                 int                           `json:"readerOffset"`
	ReaderBookmarkOffset         int                           `json:"readerBookmarkOffset"`
	ReaderBookmarks              []ReaderBookmark              `json:"readerBookmarks,omitempty"`
	TranslationManualMode        bool                          `json:"translationManualMode,omitempty"`
	TranslationTypeset           *bool                         `json:"translationTypeset,omitempty"`
	TranslationChineseQuotes     bool                          `json:"translationChineseQuotes,omitempty"`
	TranslationBookmarkRow       *int                          `json:"translationBookmarkRow,omitempty"`
	NarrativeSyncOffset          int                           `json:"narrativeSyncOffset"`
	EnabledUniverseEntryIDs      []string                      `json:"enabledUniverseEntryIDs"`
	SharedSourceIDs              []string                      `json:"sharedSourceIds"`
	LocalSourceDocuments         []LocalSourceDocument         `json:"localSourceDocuments,omitempty"`
	ComposerDraft                string                        `json:"composerDraft"`
	DeletedChatMessageIDs        []string                      `json:"deletedChatMessageIDs"`
	RequestSnapshots             []RequestSnapshot             `json:"requestSnapshots"`
	BodyAppendReceipts           []BodyAppendReceipt           `json:"bodyAppendReceipts"`
	LastBodyAppendUndo           *BodyAppendReceipt            `json:"lastBodyAppendUndo,omitempty"`
	LastBodyAppendRedo           *BodyAppendReceipt            `json:"lastBodyAppendRedo,omitempty"`
	GeneratingMessageID          *string                       `json:"generatingMessageID,omitempty"`
	InterruptedMessageIDs        []string                      `json:"interruptedMessageIDs,omitempty"`
	AssistantSupplement          string                        `json:"assistantSupplement"`
	OnlineDistillationCheckpoint *OnlineDistillationCheckpoint `json:"onlineDistillationCheckpoint,omitempty"`
	TranslationGlossary          []TranslationGlossaryEntry    `json:"translationGlossary,omitempty"`
	SelectedStyleSkillID         string                        `json:"selectedStyleSkillId,omitempty"`
	WritingPlan                  *WritingPlan                  `json:"writingPlan,omitempty"`
	WritingPlans                 []WritingPlan                 `json:"writingPlans,omitempty"`
}

// NewProjectPayload returns a payload with the desktop defaults.
func NewProjectPayload() ProjectPayload {
	return ProjectPayload{
		SchemaVersion:            CurrentProjectSchemaVersion,
		BodyPromptTailCodePoints: DefaultBodyPromptTailCodePoints,
		World:                    NewWorldBook(),
	}
}

// Normalize fills nil collections so JSON writes empty arrays rather than null,
// matching Android backups and desktop local files.
func (p *ProjectPayload) Normalize() {
	if p.SchemaVersion == 0 {
		p.SchemaVersion = CurrentProjectSchemaVersion
	}
	if p.Chapters == nil {
		p.Chapters = []Chapter{}
	}
	if p.Messages == nil {
		p.Messages = []ChatMessage{}
	}
	for i := range p.Messages {
		if p.Messages[i].ContextMode == "" {
			p.Messages[i].ContextMode = MessageContextNormal
		}
	}
	if p.EnabledUniverseEntryIDs == nil {
		p.EnabledUniverseEntryIDs = []string{}
	}
	if p.SharedSourceIDs == nil {
		p.SharedSourceIDs = []string{}
	}
	if p.LocalSourceDocuments == nil {
		p.LocalSourceDocuments = []LocalSourceDocument{}
	}
	if p.DeletedChatMessageIDs == nil {
		p.DeletedChatMessageIDs = []string{}
	}
	if p.RequestSnapshots == nil {
		p.RequestSnapshots = []RequestSnapshot{}
	}
	if p.BodyAppendReceipts == nil {
		p.BodyAppendReceipts = []BodyAppendReceipt{}
	}
	if p.BodyPromptTailCodePoints <= 0 {
		p.BodyPromptTailCodePoints = DefaultBodyPromptTailCodePoints
	}
	if p.SceneBoundaryOffset != nil && *p.SceneBoundaryOffset < 0 {
		p.SceneBoundaryOffset = nil
	}
	if p.NarrativeSyncOffset < 0 {
		p.NarrativeSyncOffset = 0
	}
	p.World.Normalize()
}

// RecoverInterruptedGeneration turns a stale generating id into an
// interrupted marker. It returns the message id, or "" when there was none.
func (p *ProjectPayload) RecoverInterruptedGeneration() string {
	if p.GeneratingMessageID == nil || *p.GeneratingMessageID == "" {
		return ""
	}
	id := *p.GeneratingMessageID
	p.GeneratingMessageID = nil
	if slices.Contains(p.InterruptedMessageIDs, id) {
		return id
	}
	p.InterruptedMessageIDs = append(p.InterruptedMessageIDs, id)
	return id
}

// ProjectDeletionTombstone records a permanently deleted project ID so
// cross-device sync or backup merge does not resurrect deleted books.
type ProjectDeletionTombstone struct {
	ProjectID string `json:"projectId"`
	MarkedAt  int64  `json:"markedAt"`
}
