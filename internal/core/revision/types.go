// Package revision implements the pure, zero-UI v0.8.405 Bubble Self-Revision
// (气泡自修改) domain engine: sentence splitting, token-budget batch packing,
// strict prompt assembly, JSON op parsing, hard safety validation, and
// deterministic application with checkpoint metadata.
package revision

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
)

// Mode selects the self-revision editorial objective defined in v0.8.405.
type Mode string

const (
	// ModeStyle optimizes pacing, sentence variety, and prose texture.
	ModeStyle Mode = "STYLE"
	// ModeStructure trims filler, redundant explanations, and forced uplift.
	ModeStructure Mode = "STRUCTURE"
)

// Label returns the short Simplified Chinese display label for m.
func (m Mode) Label() string {
	switch m {
	case ModeStructure:
		return "结构自修改"
	default:
		return "文风自修改"
	}
}

// Description returns the v0.8.405 instruction summary for m.
func (m Mode) Description() string {
	switch m {
	case ModeStructure:
		return "审核结构：做减法，清除废话、重复解释与强行升华，保持叙事逻辑连贯。"
	default:
		return "优化文体：改善叙事节奏、句式变化与语言质感，消除 AI 味。"
	}
}

// NormalizeMode returns a valid Mode, defaulting to ModeStyle.
func NormalizeMode(m Mode) Mode {
	switch strings.ToUpper(strings.TrimSpace(string(m))) {
	case string(ModeStructure):
		return ModeStructure
	default:
		return ModeStyle
	}
}

// Action classifies an atomic sentence edit operation.
type Action string

const (
	// ActionDelete removes the target sentence.
	ActionDelete Action = "delete"
	// ActionReplace replaces the target sentence with a validated single sentence.
	ActionReplace Action = "replace"
)

// Oversized reasons matching Android v0.8.405 AbstractC1907r.m2478X.
const (
	ReasonPromptExceedsInputBudget = "输入预算不足以容纳提示词"
	ReasonSentenceExceedsInput     = "单句超出可用输入预算"
	ReasonSentenceExceedsOutput    = "单句超出可用输出预算"
)

// Default budget constants matching Android v0.8.405.
const (
	MinInputBudgetTokens  = 1024
	MaxInputBudgetTokens  = 1_000_000
	MinOutputBudgetTokens = 1024
	MaxOutputBudgetTokens = 100_000
	OutputReserveTokens   = 96
	NeighborCount         = 1
	NeighborMaxRunes      = 160
	PrevSentenceMaxRunes  = 80
	MaxOpsCount           = 4096
)

// QuoteSpan records one recognized dialogue/quote segment in a sentence.
type QuoteSpan struct {
	Start int    `json:"start"`
	End   int    `json:"end"`
	Text  string `json:"text"`
}

// Sentence is one split sentence from a bubble with byte offsets and safety metadata.
type Sentence struct {
	Index             int         `json:"index"`
	ID                string      `json:"id"`
	Text              string      `json:"text"`
	Start             int         `json:"start"`
	End               int         `json:"end"`
	EndsWithNewline   bool        `json:"endsWithNewline,omitzero"`
	HasDialogue       bool        `json:"hasDialogue,omitzero"`
	DialogueFragments []string    `json:"dialogueFragments,omitzero"`
	QuoteSpans        []QuoteSpan `json:"quoteSpans,omitzero"`
	QuoteMarkers      string      `json:"quoteMarkers,omitzero"`
	Numbers           []string    `json:"numbers,omitzero"`
	AlnumCount        int         `json:"alnumCount,omitzero"`
	Hints             []string    `json:"hints,omitzero"`
}

// CharacterVoice captures read-only speech-habit notes for one character.
type CharacterVoice struct {
	Name  string `json:"name"`
	Voice string `json:"voice"`
}

// Context holds read-only editorial references passed to each revision batch.
type Context struct {
	EnabledRules     []string         `json:"enabledRules,omitzero"`
	ImitationExcerpt string           `json:"imitationExcerpt,omitzero"`
	CharacterVoices  []CharacterVoice `json:"characterVoices,omitzero"`
	PrecedingContext string           `json:"precedingContext,omitzero"`
	POVNote          string           `json:"povNote,omitzero"`
	Instruction      string           `json:"instruction,omitzero"`
	Truncated        bool             `json:"truncated,omitzero"`
}

// Budget records the six token-budget values computed per spec §3.3.
type Budget struct {
	MaxInputTokens        int `json:"maxInputTokens"`
	MaxOutputTokens       int `json:"maxOutputTokens"`
	FixedPromptTokens     int `json:"fixedPromptTokens"`
	OutputReserveTokens   int `json:"outputReserveTokens"`
	AvailableInputTokens  int `json:"availableInputTokens"`
	AvailableOutputTokens int `json:"availableOutputTokens"`
}

// Batch is one pack of editable target sentences plus adjacent read-only neighbors.
type Batch struct {
	Index           int        `json:"index"`
	Total           int        `json:"total"`
	Sentences       []Sentence `json:"sentences,omitzero"`
	PrevNeighbors   []Sentence `json:"prevNeighbors,omitzero"`
	NextNeighbors   []Sentence `json:"nextNeighbors,omitzero"`
	EstimatedInput  int        `json:"estimatedInput,omitzero"`
	EstimatedOutput int        `json:"estimatedOutput,omitzero"`
	Oversized       bool       `json:"oversized,omitzero"`
	OversizedReason string     `json:"oversizedReason,omitzero"`
}

// Label returns the human-readable batch label ("第 i/n 批").
func (b Batch) Label() string {
	total := max(b.Total, 1)
	return fmt.Sprintf("第 %d/%d 批", b.Index+1, total)
}

// SentenceIDs returns the uppercase IDs of editable target sentences in b.
func (b Batch) SentenceIDs() []string {
	ids := make([]string, len(b.Sentences))
	for i, s := range b.Sentences {
		ids[i] = s.ID
	}
	return ids
}

// Plan summarizes the packed batches and oversized sentences for a bubble.
type Plan struct {
	Budget         Budget  `json:"budget"`
	Batches        []Batch `json:"batches,omitzero"`
	Oversized      []Batch `json:"oversized,omitzero"`
	OversizedCount int     `json:"oversizedCount,omitzero"`
}

// Op is one validated or parsed sentence-level revision operation.
type Op struct {
	Action      Action `json:"op"`
	SentenceID  string `json:"id"`
	Replacement string `json:"replacement,omitzero"`
	Reason      string `json:"reason,omitzero"`
}

// Issue records a validation rejection, conflict, or checkpoint notice.
type Issue struct {
	Code       string `json:"code"`
	SentenceID string `json:"sentenceId,omitzero"`
	Message    string `json:"message"`
	EntryIndex int    `json:"entryIndex,omitzero"`
}

// DiffEntry pairs an original sentence with its proposed revised outcome.
type DiffEntry struct {
	SentenceID string `json:"sentenceId"`
	Action     Action `json:"action"`
	Original   string `json:"original"`
	Revised    string `json:"revised"`
	Reason     string `json:"reason,omitzero"`
	Selected   bool   `json:"selected"`
}

// TokenUsage mirrors the Android v0.8.405 TokenUsage record for batch metrics.
type TokenUsage struct {
	PromptTokens          int  `json:"promptTokens,omitzero"`
	CompletionTokens      int  `json:"completionTokens,omitzero"`
	TotalTokens           int  `json:"totalTokens,omitzero"`
	Estimated             bool `json:"estimated,omitzero"`
	PromptCacheHitTokens  int  `json:"promptCacheHitTokens,omitzero"`
	PromptCacheMissTokens int  `json:"promptCacheMissTokens,omitzero"`
	CacheMetricsRequests  int  `json:"cacheMetricsRequests,omitzero"`
}

// TaskIdentity uniquely fingerprints a self-revision job for resume and version guard.
type TaskIdentity struct {
	CoreIdentity             string `json:"coreIdentity,omitzero"`
	ProjectID                string `json:"projectId"`
	MessageID                string `json:"messageId"`
	VersionID                string `json:"versionId"`
	VersionIndex             int    `json:"versionIndex"`
	Mode                     Mode   `json:"mode"`
	ContentFingerprint       string `json:"contentFingerprint"`
	ContextFingerprint       string `json:"contextFingerprint,omitzero"`
	RulesFingerprint         string `json:"rulesFingerprint,omitzero"`
	ModelID                  string `json:"modelId,omitzero"`
	InputBudgetTokens        int    `json:"inputBudgetTokens,omitzero"`
	OutputBudgetTokens       int    `json:"outputBudgetTokens,omitzero"`
	ModelContextWindowTokens int    `json:"modelContextWindowTokens,omitzero"`
	ModelMaxOutputTokens     int    `json:"modelMaxOutputTokens,omitzero"`
	BatchPlanFingerprint     string `json:"batchPlanFingerprint,omitzero"`
	SourceVersion            string `json:"sourceVersion,omitzero"`
	RouteFingerprint         string `json:"routeFingerprint,omitzero"`
}

// Key returns a filesystem-safe checkpoint key for this task identity.
func (id TaskIdentity) Key() string {
	raw := strings.Join([]string{
		id.ProjectID,
		id.MessageID,
		fmt.Sprintf("%d", id.VersionIndex),
		string(NormalizeMode(id.Mode)),
		id.ContentFingerprint,
	}, "|")
	sum := sha256.Sum256([]byte(raw))
	return "rev_" + hex.EncodeToString(sum[:16])
}

// BatchCheckpoint persists the completed result of one revision batch.
type BatchCheckpoint struct {
	Identity     TaskIdentity `json:"identity"`
	BatchIndex   int          `json:"batchIndex"`
	BatchCount   int          `json:"batchCount"`
	SentenceIDs  []string     `json:"sentenceIds,omitzero"`
	RequestID    string       `json:"requestId,omitzero"`
	Status       string       `json:"status"`
	Ops          []Op         `json:"ops,omitzero"`
	Issues       []Issue      `json:"issues,omitzero"`
	Usage        TokenUsage   `json:"usage,omitzero"`
	FinishReason string       `json:"finishReason,omitzero"`
	CompletedAt  int64        `json:"completedAt,omitzero"`
	Journal      []string     `json:"journal,omitzero"`
}

// Manifest tracks the task identity and per-batch checkpoints stored in CheckpointStore.
type Manifest struct {
	Identity   TaskIdentity      `json:"identity"`
	Batches    []BatchCheckpoint `json:"batches,omitzero"`
	BatchCount int               `json:"batchCount"`
	UpdatedAt  int64             `json:"updatedAt,omitzero"`
}

// Catalog indexes resumable revision tasks by identity key.
type Catalog struct {
	Tasks map[string]Manifest `json:"tasks,omitzero"`
}

// Result is the full task-level output of a bubble self-revision run.
type Result struct {
	Identity            TaskIdentity      `json:"identity"`
	Sentences           []Sentence        `json:"sentences,omitzero"`
	Batches             []BatchCheckpoint `json:"batches,omitzero"`
	CompletedBatchCount int               `json:"completedBatchCount"`
	TotalBatches        int               `json:"totalBatches"`
	Ops                 []Op              `json:"ops,omitzero"`
	Issues              []Issue           `json:"issues,omitzero"`
	Diff                []DiffEntry       `json:"diff,omitzero"`
	RevisedText         string            `json:"revisedText,omitzero"`
	Error               string            `json:"error,omitzero"`
	FailedBatchIndex    int               `json:"failedBatchIndex,omitzero"`
	ValidEmpty          bool              `json:"validEmpty,omitzero"`
	ReusedBatchCount    int               `json:"reusedBatchCount,omitzero"`
	CheckpointNotice    string            `json:"checkpointNotice,omitzero"`
	BatchUsage          []TokenUsage      `json:"batchUsage,omitzero"`
}

// ContentFingerprint returns the lowercase SHA-256 hex digest of text.
func ContentFingerprint(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// FormatNotice builds the v0.8.405 checkpoint/validation summary (m2045b).
func FormatNotice(issues []Issue) string {
	var invalidCount, conflictCount, checkpointCount int
	for _, issue := range issues {
		switch {
		case strings.HasPrefix(issue.Code, "checkpoint_"):
			checkpointCount++
		case issue.Code == "duplicate_conflict":
			conflictCount++
		default:
			invalidCount++
		}
	}
	var parts []string
	if invalidCount > 0 {
		parts = append(parts, fmt.Sprintf("（已忽略 %d 条无效建议）", invalidCount))
	}
	if conflictCount > 0 {
		parts = append(parts, fmt.Sprintf("（%d 句建议冲突，已保留原文）", conflictCount))
	}
	if checkpointCount > 0 {
		parts = append(parts, fmt.Sprintf("（已处理 %d 条断点记录）", checkpointCount))
	}
	return strings.Join(parts, "")
}
