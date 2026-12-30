// Package enhance implements the v0.8.405 5-stage local Enhanced Writing
// pipeline, NPC independent reasoning prompt builder, forbidden-word prescan,
// strict JSON edit validation, and symmetric blind voting.
package enhance

import (
	"context"

	"frthink/internal/core/models"
)

// Mode selects the v0.8.405 Enhanced Writing behavior.
type Mode string

// Supported Enhanced Writing modes.
const (
	ModeFaithful Mode = "faithful"
	ModeCreative Mode = "creative"
)

// NormalizeMode returns a valid Mode, defaulting to ModeFaithful.
func NormalizeMode(mode Mode) Mode {
	if mode == ModeCreative {
		return ModeCreative
	}
	return ModeFaithful
}

// Label returns the Simplified Chinese display name for mode.
func (m Mode) Label() string {
	if m == ModeCreative {
		return "发散"
	}
	return "遵循"
}

// StepStatus tracks the execution state of one pipeline stage.
type StepStatus string

// Pipeline step states matching v0.8.405.
const (
	StepPending StepStatus = "pending"
	StepRunning StepStatus = "running"
	StepDone    StepStatus = "done"
	StepSkipped StepStatus = "skipped"
)

// Step represents a single stage or NPC reasoning task reported to the UI.
type Step struct {
	ID     string     `json:"id"`
	Label  string     `json:"label"`
	Status StepStatus `json:"status"`
	Detail string     `json:"detail,omitempty"`
}

// Edit represents one strict JSON search-and-replace operation.
type Edit struct {
	Old string `json:"old"`
	New string `json:"new"`
}

// ForbiddenHit describes one forbidden word detected by ScanForbidden.
type ForbiddenHit struct {
	Word  string `json:"word"`
	Kind  string `json:"kind"` // "exact", "normalized", or "fuzzy"
	Match string `json:"match,omitempty"`
}

// Input supplies all context required to execute the local 5-stage pipeline.
type Input struct {
	Mode            Mode
	UserPrompt      string
	RecentContext   string
	GlobalPersona   string
	WorldSummary    string
	Relationships   string
	CurrentState    string
	Characters      []models.CharacterCard
	MentionText     string
	PlotSummary     string
	StyleTemplate   string
	StyleSkillBlock string
	GlobalSkill     string
	CorpusNotes     string
	AIFlavorRules   []string
	ForbiddenWords  []string
	AIReviewEnabled bool
	POVHint         string
	MaxOutputTokens int
	WritingModel    string
}

// Result captures the final output and stage trace of an Enhanced Writing run.
type Result struct {
	FinalText       string         `json:"finalText"`
	DraftText       string         `json:"draftText"`
	RevisedText     string         `json:"revisedText"`
	AdoptedRevision bool           `json:"adoptedRevision"`
	Steps           []Step         `json:"steps"`
	NPCNotes        []string       `json:"npcNotes,omitempty"`
	ForbiddenHits   []ForbiddenHit `json:"forbiddenHits,omitempty"`
	StatusNote      string         `json:"statusNote"`
	WritingModel    string         `json:"writingModel,omitempty"`
}

// Caller executes one non-streaming LLM call routed by model role.
// attemptID is non-empty for the draft stage ("scene-draft-...") so the
// OpenAI transport attaches X-Scene-Draft: 1.
type Caller interface {
	Call(ctx context.Context, role models.ModelRole, messages []models.LLMMessage, attemptID string) (string, error)
}

func truncateRunesHead(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes])
}

func truncateRunesTail(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[len(r)-maxRunes:])
}
