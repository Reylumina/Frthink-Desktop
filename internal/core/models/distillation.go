package models

// DistillationPatchSchemaVersion is the wire schema for VerifiedPatch.
const DistillationPatchSchemaVersion = "distillation.patch.v1"

// DistillationCapabilities describes what the PC Core distillation engine supports.
type DistillationCapabilities struct {
	Schema               string `json:"schema"`
	ContextTokens        int    `json:"context_tokens"`
	ChunkChars           int    `json:"chunk_chars"`
	OverlapChars         int    `json:"overlap_chars"`
	FTS                  string `json:"fts"`
	Preemptible          bool   `json:"preemptible"`
	Model                string `json:"model"`
	Backend              string `json:"backend"`
	TaskIsolationVersion int    `json:"taskIsolationVersion,omitzero"`
	WorkspaceProtocol    string `json:"workspaceProtocol,omitempty"`
}

// DistillationJobBinding binds a distillation job to a specific book, world
// version, selection, and baseline hash (v0.8.405).
type DistillationJobBinding struct {
	ProjectKey    string `json:"projectKey"`
	VersionKey    string `json:"versionKey"`
	SelectionHash string `json:"selectionHash"`
	BaselineHash  string `json:"baselineHash"`
}

// DistillationSource represents a manuscript or text source uploaded for heavy distillation.
type DistillationSource struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	CharCount int    `json:"char_count"`
	State     string `json:"state"`
	Duplicate bool   `json:"duplicate"`
	CreatedAt string `json:"created_at"`
}

// CreateSourceRequest registers a source text for distillation.
type CreateSourceRequest struct {
	Title  string `json:"title"`
	Text   string `json:"text"`
	Origin string `json:"origin,omitempty"`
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
	SourceID           string             `json:"sourceId"`
	SourceSHA256       string             `json:"sourceSha256"`
	BaselineRevision   int                `json:"baselineRevision"`
	Cursor             DistillationCursor `json:"cursor"`
	Characters         []CharacterCard    `json:"characters,omitempty"`
	PlotEvents         []EventCard        `json:"plotEvents,omitempty"`
	ImitationTemplate  string             `json:"imitationTemplate,omitempty"`
	MaxCharacters      int                `json:"maxCharacters,omitzero"`
	GlobalPersona      string             `json:"globalPersona,omitempty"`
	DistillInstruction string             `json:"distillInstruction,omitempty"`
}

// CreateJobRequest starts a distillation job on PC Core.
type CreateJobRequest struct {
	SourceID          string                  `json:"source_id"`
	IdempotencyKey    string                  `json:"idempotency_key,omitempty"`
	ClientRequestID   string                  `json:"clientRequestId,omitempty"`
	Mode              string                  `json:"mode,omitempty"`
	ModelID           string                  `json:"model_id,omitempty"`
	Binding           *DistillationJobBinding `json:"binding,omitempty"`
	WorkspaceProtocol string                  `json:"workspaceProtocol,omitempty"`
	Baseline          *DistillationBaseline   `json:"baseline,omitempty"`
}

// DistillationJob tracks a background heavy distillation job on PC Core.
type DistillationJob struct {
	ID                string                  `json:"id"`
	SourceID          string                  `json:"source_id"`
	State             string                  `json:"state"`
	Stage             int                     `json:"stage"`
	Progress          float64                 `json:"progress"`
	Rounds            int                     `json:"rounds"`
	ChunksDone        int                     `json:"chunks_done"`
	ChunksTotal       int                     `json:"chunks_total"`
	TokensPerSec      float64                 `json:"tokens_per_second,omitempty"`
	RetryCount        int                     `json:"retry_count"`
	NewRate           float64                 `json:"new_rate,omitempty"`
	CorrectionRate    float64                 `json:"correction_rate,omitempty"`
	Coverage          float64                 `json:"evidence_coverage,omitempty"`
	HighConflicts     int                     `json:"high_open_conflicts"`
	ErrorCode         string                  `json:"error_code,omitempty"`
	ErrorHint         string                  `json:"error_hint,omitempty"`
	ClientRequestID   string                  `json:"clientRequestId,omitempty"`
	Binding           *DistillationJobBinding `json:"binding,omitempty"`
	WorkspaceProtocol string                  `json:"workspaceProtocol,omitempty"`
	WorkspaceAttempt  int                     `json:"workspaceAttempt,omitzero"`
	CreatedAt         string                  `json:"created_at"`
	StartedAt         string                  `json:"started_at,omitempty"`
	FinishedAt        string                  `json:"finished_at,omitempty"`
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
	Key         string   `json:"key"`
	Title       string   `json:"title"`
	Content     string   `json:"content"`
	EvidenceIDs []string `json:"evidenceIds,omitempty"`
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
	EvidenceID  string `json:"evidenceId"`
	ChunkID     string `json:"chunkId,omitempty"`
	StartUTF16  int    `json:"startUtf16"`
	EndUTF16    int    `json:"endUtf16"`
	QuoteSHA256 string `json:"quoteSha256,omitempty"`
	Quote       string `json:"quote"`
}

// OpenQuestion records an unresolved ambiguity discovered during distillation.
type OpenQuestion struct {
	QuestionID  string   `json:"questionId"`
	Question    string   `json:"question"`
	ChunkIDs    []string `json:"chunkIds,omitempty"`
	EvidenceIDs []string `json:"evidenceIds,omitempty"`
}

// PatchStats summarizes a VerifiedPatch.
type PatchStats struct {
	Rounds                 int     `json:"rounds"`
	VerifiedAtoms          int     `json:"verifiedAtoms"`
	NewAtoms               int     `json:"newAtoms"`
	SupersededAtoms        int     `json:"supersededAtoms"`
	EvidenceCoverage       float64 `json:"evidenceCoverage"`
	QuoteRatio             float64 `json:"quoteRatio"`
	HighOpenConflicts      int     `json:"highOpenConflicts"`
	TotalChunkCount        int     `json:"totalChunkCount,omitzero"`
	ValidChunkCount        int     `json:"validChunkCount,omitzero"`
	EmptyChunkCount        int     `json:"emptyChunkCount,omitzero"`
	TruncatedResponseCount int     `json:"truncatedResponseCount,omitzero"`
	InvalidSchemaCount     int     `json:"invalidSchemaCount,omitzero"`
	EffectiveChunkCoverage float64 `json:"effectiveChunkCoverage,omitzero"`
	GeneratedAt            string  `json:"generatedAt,omitempty"`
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
	PlotOverview     string             `json:"plotOverview,omitempty"`
	Relationships    []string           `json:"relationships,omitempty"`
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

// OnlineDistillationCheckpoint tracks resumable online distillation progress.
type OnlineDistillationCheckpoint struct {
	SourceHash      string          `json:"sourceHash"`
	InstructionHash string          `json:"instructionHash"`
	Start           int             `json:"start"`
	Stage           int             `json:"stage,omitempty"`
	Index           int             `json:"index,omitempty"`
	Characters      []CharacterCard `json:"characters,omitempty"`
	Style           string          `json:"style,omitempty"`
	Events          []EventCard     `json:"events,omitempty"`
}
