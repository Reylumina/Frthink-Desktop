package models

// DistillationPatchSchemaVersion is the wire schema for VerifiedPatch.
const DistillationPatchSchemaVersion = "distillation.patch.v1"

// DistillationCapabilities describes what the PC Core distillation engine supports.
type DistillationCapabilities struct {
	Schema        string `json:"schema"`
	ContextTokens int    `json:"contextTokens"`
	ChunkChars    int    `json:"chunkChars"`
	OverlapChars  int    `json:"overlapChars"`
	FTS           bool   `json:"fts"`
	Preemptible   bool   `json:"preemptible"`
	Model         string `json:"model"`
	Backend       string `json:"backend"`
}

// DistillationSource represents a manuscript or text source uploaded for heavy distillation.
type DistillationSource struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	CharCount int    `json:"charCount"`
	State     string `json:"state"`
	Duplicate bool   `json:"duplicate"`
	CreatedAt int64  `json:"createdAt"`
}

// CreateSourceRequest registers a source text for distillation.
type CreateSourceRequest struct {
	ProjectID string `json:"projectId,omitempty"`
	Title     string `json:"title"`
	Text      string `json:"text"`
	SHA256    string `json:"sha256,omitempty"`
}

// DistillationSourceListResponse wraps /v1/distillation/sources.
type DistillationSourceListResponse struct {
	Sources []DistillationSource `json:"sources"`
}

// DistillationCursor tracks incremental distillation progress across a source.
type DistillationCursor struct {
	ProcessedUTF16 int    `json:"processedUtf16"`
	PrefixHash     string `json:"prefixHash"`
	PromptHash     string `json:"promptHash"`
}

// DistillationBaseline supplies existing world state so distillation only emits additions.
type DistillationBaseline struct {
	SourceID          string             `json:"sourceId"`
	SourceSHA256      string             `json:"sourceSha256"`
	BaselineRevision  int                `json:"baselineRevision"`
	Cursor            DistillationCursor `json:"cursor"`
	Characters        []CharacterCard    `json:"characters,omitempty"`
	PlotEvents        []EventCard        `json:"plotEvents,omitempty"`
	ImitationTemplate string             `json:"imitationTemplate,omitempty"`
	BlendMode         string             `json:"blendMode,omitempty"`
}

// CreateJobRequest starts a distillation job on PC Core.
type CreateJobRequest struct {
	SourceID string                `json:"sourceId"`
	Baseline *DistillationBaseline `json:"baseline,omitempty"`
}

// DistillationJob tracks a background heavy distillation job on PC Core.
type DistillationJob struct {
	ID             string  `json:"id"`
	SourceID       string  `json:"sourceId"`
	State          string  `json:"state"`
	Stage          string  `json:"stage"`
	Progress       float64 `json:"progress"`
	Rounds         int     `json:"rounds"`
	ChunksDone     int     `json:"chunksDone"`
	ChunksTotal    int     `json:"chunksTotal"`
	TokensPerSec   float64 `json:"tokensPerSecond"`
	RetryCount     int     `json:"retryCount"`
	NewRate        float64 `json:"newRate"`
	CorrectionRate float64 `json:"correctionRate"`
	Coverage       float64 `json:"coverage"`
	HighConflicts  int     `json:"highConflicts"`
	ErrorCode      string  `json:"errorCode,omitempty"`
	CreatedAt      int64   `json:"createdAt"`
	StartedAt      int64   `json:"startedAt,omitempty"`
	FinishedAt     int64   `json:"finishedAt,omitempty"`
}

// DistillationJobListResponse wraps /v1/distillation/jobs.
type DistillationJobListResponse struct {
	Jobs []DistillationJob `json:"jobs"`
}

// CharacterPatch is an incremental character update produced by distillation.
type CharacterPatch struct {
	ID                    string   `json:"id"`
	Name                  string   `json:"name"`
	Aliases               []string `json:"aliases,omitempty"`
	Identity              string   `json:"identity,omitempty"`
	Personality           string   `json:"personality,omitempty"`
	Voice                 string   `json:"voice,omitempty"`
	Goals                 string   `json:"goals,omitempty"`
	Boundaries            string   `json:"boundaries,omitempty"`
	PersonalMemory        string   `json:"personalMemory,omitempty"`
	RelationshipAttitudes string   `json:"relationshipAttitudes,omitempty"`
	AppendOnly            bool     `json:"appendOnly"`
	EvidenceIDs           []string `json:"evidenceIds,omitempty"`
}

// PlotEventPatch is an incremental plot event produced by distillation.
type PlotEventPatch struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Scene       string   `json:"scene,omitempty"`
	Characters  []string `json:"characters,omitempty"`
	Cause       string   `json:"cause,omitempty"`
	Development string   `json:"development,omitempty"`
	Consequence string   `json:"consequence,omitempty"`
	AppendOnly  bool     `json:"appendOnly"`
	EvidenceIDs []string `json:"evidenceIds,omitempty"`
}

// ImitationSection is one categorized rule section in an imitation patch.
type ImitationSection struct {
	Key     string `json:"key"`
	Title   string `json:"title"`
	Content string `json:"content"`
}

// ImitationPatch carries incremental style/imitation rules.
type ImitationPatch struct {
	TemplateAppend string             `json:"templateAppend,omitempty"`
	Sections       []ImitationSection `json:"sections,omitempty"`
	QuoteRatio     float64            `json:"quoteRatio,omitempty"`
}

// ConflictCase flags a discrepancy between baseline and newly extracted facts.
type ConflictCase struct {
	ConflictID  string   `json:"conflictId"`
	Kind        string   `json:"kind"`
	Priority    string   `json:"priority"`
	Subject     string   `json:"subject"`
	AtomIDs     []string `json:"atomIds,omitempty"`
	Detail      string   `json:"detail"`
	Resolution  string   `json:"resolution,omitempty"`
	EvidenceIDs []string `json:"evidenceIds,omitempty"`
}

// ResolveConflictRequest settles a pending distillation conflict.
type ResolveConflictRequest struct {
	Resolution string `json:"resolution"`
	Note       string `json:"note,omitempty"`
}

// EvidenceRef points to a source span supporting a distilled fact.
type EvidenceRef struct {
	ID      string `json:"id"`
	Start   int    `json:"start"`
	End     int    `json:"end"`
	Excerpt string `json:"excerpt"`
}

// OpenQuestion records an unresolved ambiguity discovered during distillation.
type OpenQuestion struct {
	ID       string `json:"id"`
	Subject  string `json:"subject"`
	Question string `json:"question"`
}

// PatchStats summarizes a VerifiedPatch.
type PatchStats struct {
	CharactersAdded int `json:"charactersAdded"`
	EventsAdded     int `json:"eventsAdded"`
	ConflictsCount  int `json:"conflictsCount"`
}

// VerifiedPatch is the complete output of a heavy distillation job.
type VerifiedPatch struct {
	SchemaVersion    string             `json:"schemaVersion"`
	SourceID         string             `json:"sourceId"`
	BaselineRevision int                `json:"baselineRevision"`
	BaselineSHA256   string             `json:"baselineSha256"`
	Cursor           DistillationCursor `json:"cursor"`
	Characters       []CharacterPatch   `json:"characters,omitempty"`
	Imitation        *ImitationPatch    `json:"imitation,omitempty"`
	PlotEvents       []PlotEventPatch   `json:"plotEvents,omitempty"`
	Conflicts        []ConflictCase     `json:"conflicts,omitempty"`
	OpenQuestions    []OpenQuestion     `json:"openQuestions,omitempty"`
	Evidences        []EvidenceRef      `json:"evidences,omitempty"`
	Stats            PatchStats         `json:"stats"`
}

// DistillationEvent is an ordered server-sent / replayable event on /v1/events.
type DistillationEvent struct {
	Seq       int64  `json:"seq"`
	Type      string `json:"type"`
	JobID     string `json:"jobId,omitempty"`
	SourceID  string `json:"sourceId,omitempty"`
	Stage     string `json:"stage,omitempty"`
	Message   string `json:"message,omitempty"`
	Timestamp int64  `json:"timestamp"`
}
