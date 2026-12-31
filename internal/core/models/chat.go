package models

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"
)

// ChatRole is the author of a chat message.
type ChatRole string

// Chat roles as the OpenAI wire spells them.
const (
	RoleUser      ChatRole = "user"
	RoleAssistant ChatRole = "assistant"
	RoleSystem    ChatRole = "system"
)

// MessageContextMode controls how a chat message enters a model request.
// The local transcript always keeps the full content.
type MessageContextMode string

// How a chat message enters the next request.
const (
	MessageContextNormal      MessageContextMode = "normal"
	MessageContextSummaryOnly MessageContextMode = "summaryOnly"
	MessageContextExcluded    MessageContextMode = "excluded"
)

// ChatMessage is one turn in the writing chat. Regenerations append a
// variant instead of a new message, so the body anchor stays valid.
type ChatMessage struct {
	ID                string             `json:"id"`
	Role              ChatRole           `json:"role"`
	Variants          []string           `json:"variants"`
	SelectedVariant   int                `json:"selectedVariant"`
	CreatedAt         Date               `json:"createdAt"`
	Model             *string            `json:"model,omitempty"`
	VariantReasonings []string           `json:"variantReasonings,omitempty"`
	ContextMode       MessageContextMode `json:"contextMode,omitempty"`
	PrunedSummary     string             `json:"prunedSummary,omitempty"`
	WritingPlanDraft  *WritingPlan       `json:"writingPlanDraft,omitempty"`
	Enhanced          bool               `json:"enhanced,omitempty"`
	NPCNotes          []string           `json:"npcNotes,omitempty"`
}

// ContextModeValue returns the normalized context mode.
func (m ChatMessage) ContextModeValue() MessageContextMode {
	if m.ContextMode == "" {
		return MessageContextNormal
	}
	return m.ContextMode
}

// NewChatMessage creates a message with one variant.
func NewChatMessage(role ChatRole, content string) ChatMessage {
	return ChatMessage{
		ID:              NewID(),
		Role:            role,
		Variants:        []string{content},
		SelectedVariant: 0,
		CreatedAt:       Now(),
		ContextMode:     MessageContextNormal,
	}
}

// Content returns the selected variant.
func (m ChatMessage) Content() string {
	if m.SelectedVariant < 0 || m.SelectedVariant >= len(m.Variants) {
		return ""
	}
	return m.Variants[m.SelectedVariant]
}

// SetContent replaces the selected variant, or appends the first one.
func (m *ChatMessage) SetContent(text string) {
	if m.SelectedVariant >= 0 && m.SelectedVariant < len(m.Variants) {
		m.Variants[m.SelectedVariant] = text
		return
	}
	if len(m.Variants) == 0 {
		m.Variants = []string{text}
		m.SelectedVariant = 0
	}
}

// Reasoning returns the selected variant's thinking text, if any.
func (m ChatMessage) Reasoning() string {
	if m.SelectedVariant < 0 || m.SelectedVariant >= len(m.VariantReasonings) {
		return ""
	}
	return m.VariantReasonings[m.SelectedVariant]
}

// SetReasoning stores thinking text for one variant.
func (m *ChatMessage) SetReasoning(text string, variant int) {
	if text == "" && m.VariantReasonings == nil {
		return
	}
	list := m.VariantReasonings
	if list == nil {
		list = make([]string, len(m.Variants))
	}
	for len(list) < len(m.Variants) {
		list = append(list, "")
	}
	if variant >= 0 && variant < len(list) {
		list[variant] = text
	}
	m.VariantReasonings = list
}

// AddVariant appends a new assistant variant and selects it.
func (m *ChatMessage) AddVariant(text string) {
	m.Variants = append(m.Variants, text)
	m.SelectedVariant = len(m.Variants) - 1
}

// HasBranches reports whether the message has more than one variant.
func (m ChatMessage) HasBranches() bool {
	return len(m.Variants) > 1
}

// TranslationSegment is a cached translation of one source segment.
type TranslationSegment struct {
	ID         string `json:"id"`
	Owner      string `json:"owner"`
	Project    string `json:"project"`
	Target     string `json:"target"`
	SourceHash string `json:"sourceHash"`
	ChunkHash  string `json:"chunkHash,omitempty"`
	Segment    int    `json:"segment"`
	Payload    string `json:"payload"`
	UpdatedAt  Date   `json:"updatedAt"`
}

// DefaultTranslationTarget is the marker used for manuscript translations.
const DefaultTranslationTarget = "body"

// ManualTranslationTarget stores manually imported manuscript translations so
// they coexist with AI-generated segments without overwriting them.
const ManualTranslationTarget = "body:manual"

// NewTranslationSegment builds a segment with the default target.
func NewTranslationSegment(owner, project, sourceHash string, segment int, payload string) TranslationSegment {
	return TranslationSegment{
		ID:         NewID(),
		Owner:      owner,
		Project:    project,
		Target:     DefaultTranslationTarget,
		SourceHash: sourceHash,
		ChunkHash:  ContentHash(payload),
		Segment:    segment,
		Payload:    payload,
		UpdatedAt:  Now(),
	}
}

// UnmarshalJSON accepts both the desktop segment/payload keys and the Android
// index/text keys.
func (t *TranslationSegment) UnmarshalJSON(data []byte) error {
	var raw struct {
		ID         string `json:"id"`
		Owner      string `json:"owner"`
		Project    string `json:"project"`
		Target     string `json:"target"`
		SourceHash string `json:"sourceHash"`
		ChunkHash  string `json:"chunkHash"`
		Segment    *int   `json:"segment"`
		Index      *int   `json:"index"`
		Payload    string `json:"payload"`
		Text       string `json:"text"`
		UpdatedAt  *Date  `json:"updatedAt"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if raw.SourceHash == "" {
		// A bad or older row must not reject the whole archive. The cache
		// builder skips empty hashes, so the rest of the workspace survives.
		t.SourceHash = ""
	} else {
		t.SourceHash = raw.SourceHash
	}
	t.ChunkHash = raw.ChunkHash
	if t.ChunkHash == "" {
		t.ChunkHash = t.SourceHash
	}
	t.ID = raw.ID
	if t.ID == "" {
		t.ID = NewID()
	}
	t.Owner = raw.Owner
	t.Project = raw.Project
	t.Target = raw.Target
	if t.Target == "" || t.Target == "zh-CN" {
		t.Target = DefaultTranslationTarget
	}
	if raw.Segment != nil {
		t.Segment = *raw.Segment
	} else if raw.Index != nil {
		t.Segment = *raw.Index
	}
	t.Payload = raw.Payload
	if t.Payload == "" {
		t.Payload = raw.Text
	}
	if raw.UpdatedAt != nil {
		t.UpdatedAt = *raw.UpdatedAt
	} else {
		t.UpdatedAt = Now()
	}
	return nil
}

// SummaryKey builds and validates the Android conversation-summary keys.
type SummaryKey struct{}

// MessageKey returns user:<id>:<sha256(content)>.
func (SummaryKey) MessageKey(id, content string) string {
	return "user:" + id + ":" + sha256Hex(content)
}

// MessageID extracts the message id from a user: key.
func (SummaryKey) MessageID(key string) string {
	rest, ok := strings.CutPrefix(key, "user:")
	if !ok {
		return ""
	}
	before, _, ok := strings.CutLast(rest, ":")
	if !ok {
		return ""
	}
	id := before
	if id == "" {
		return ""
	}
	return id
}

// SourceHash hashes the deduplicated, sorted keys.
func (SummaryKey) SourceHash(keys []string) string {
	seen := make(map[string]struct{}, len(keys))
	unique := make([]string, 0, len(keys))
	for _, key := range keys {
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		unique = append(unique, key)
	}
	slices.Sort(unique)
	return sha256Hex(strings.Join(unique, "\n"))
}

func sha256Hex(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}
