package models

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
)

// StyleAnalysis captures the eight literary analysis dimensions from Android v0.8.405.
type StyleAnalysis struct {
	Vocabulary      string `json:"vocabulary,omitempty"`
	Syntax          string `json:"syntax,omitempty"`
	Rhythm          string `json:"rhythm,omitempty"`
	Rhetoric        string `json:"rhetoric,omitempty"`
	Description     string `json:"description,omitempty"`
	LanguageQuality string `json:"language_quality,omitempty"`
	Tone            string `json:"tone,omitempty"`
	Punctuation     string `json:"punctuation,omitempty"`
}

// StyleExample holds one comparative or reference example attached to a StyleSkill.
// Original/Styled/Features match the v0.8.405 style-learning contract while Title/Text/Note
// map directly into prompts.StyleExample.
type StyleExample struct {
	Title    string   `json:"title,omitempty"`
	Original string   `json:"original,omitempty"`
	Styled   string   `json:"styled,omitempty"`
	Features []string `json:"features,omitempty"`
	Text     string   `json:"text,omitempty"`
	Note     string   `json:"note,omitempty"`
}

// EffectiveText returns the rendered example text for prompt injection.
func (e StyleExample) EffectiveText() string {
	if text := strings.TrimSpace(e.Text); text != "" {
		return text
	}
	orig := strings.TrimSpace(e.Original)
	styled := strings.TrimSpace(e.Styled)
	switch {
	case orig != "" && styled != "":
		return "原句：" + orig + "\n改写：" + styled
	case styled != "":
		return styled
	default:
		return orig
	}
}

// EffectiveNote returns the explanatory note for prompt injection.
func (e StyleExample) EffectiveNote() string {
	if note := strings.TrimSpace(e.Note); note != "" {
		return note
	}
	if len(e.Features) == 0 {
		return ""
	}
	var cleaned []string
	for _, f := range e.Features {
		if trimmed := strings.TrimSpace(f); trimmed != "" {
			cleaned = append(cleaned, trimmed)
		}
	}
	return strings.Join(cleaned, "；")
}

// StyleSkill is a learned or imported writing style profile.
type StyleSkill struct {
	ID            string         `json:"id"`
	Name          string         `json:"name"`
	Enabled       bool           `json:"enabled"`
	Summary       string         `json:"summary,omitempty"`
	Tags          []string       `json:"tags,omitempty"`
	Analysis      StyleAnalysis  `json:"analysis,omitzero"`
	SkillPrompt   string         `json:"skillPrompt,omitempty"`
	AvoidPatterns []string       `json:"avoidPatterns,omitempty"`
	Examples      []StyleExample `json:"examples,omitempty"`
	SourceText    string         `json:"sourceText,omitempty"`
	SourceHash    string         `json:"sourceHash,omitempty"`
	CreatedAt     Date           `json:"createdAt,omitzero"`
	UpdatedAt     Date           `json:"updatedAt,omitzero"`
}

// Normalize repairs nil slices and missing IDs on the style skill.
func (s *StyleSkill) Normalize() {
	if s.ID == "" {
		s.ID = NewID()
	}
	ensureSlice(&s.Tags)
	ensureSlice(&s.AvoidPatterns)
	ensureSlice(&s.Examples)
	for i := range s.Examples {
		ensureSlice(&s.Examples[i].Features)
	}
}

// StyleCheckpoint records resumable progress across the three style-learning stages
// (analyze -> skill -> examples) defined in Android v0.8.405.
type StyleCheckpoint struct {
	Completed  int                        `json:"completed"`
	Parts      map[string]json.RawMessage `json:"parts,omitempty"`
	Exclusions []string                   `json:"exclusions,omitempty"`
	ResultID   string                     `json:"resultId,omitempty"`
}

// Normalize repairs nil collections and assigns a result ID when missing.
func (c *StyleCheckpoint) Normalize() {
	if c.Parts == nil {
		c.Parts = make(map[string]json.RawMessage)
	}
	ensureSlice(&c.Exclusions)
	if c.ResultID == "" {
		c.ResultID = NewID()
	}
}

// SavedStyleTask stores resumable metadata for an interrupted or completed
// style-learning run.
type SavedStyleTask struct {
	ID          string           `json:"id"`
	ProjectID   string           `json:"projectId,omitempty"`
	SourceLabel string           `json:"sourceLabel,omitempty"`
	SourceText  string           `json:"sourceText,omitempty"`
	SourceHash  string           `json:"sourceHash,omitempty"`
	Status      string           `json:"status,omitempty"`
	Stage       string           `json:"stage,omitempty"`
	Message     string           `json:"message,omitempty"`
	Err         string           `json:"err,omitempty"`
	CreatedAt   Date             `json:"createdAt,omitzero"`
	UpdatedAt   Date             `json:"updatedAt,omitzero"`
	Checkpoint  *StyleCheckpoint `json:"checkpoint,omitempty"`
}

// StyleLibrary holds the global collection of learned/imported style skills.
type StyleLibrary struct {
	Skills   []StyleSkill `json:"skills"`
	Selected string       `json:"selected,omitempty"`
}

// Normalize ensures slices and IDs inside the style library are valid.
func (l *StyleLibrary) Normalize() {
	ensureSlice(&l.Skills)
	for i := range l.Skills {
		l.Skills[i].Normalize()
	}
}

// Find returns a pointer to the style skill with id, or nil if absent.
func (l *StyleLibrary) Find(id string) *StyleSkill {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil
	}
	for i := range l.Skills {
		if l.Skills[i].ID == id {
			return &l.Skills[i]
		}
	}
	return nil
}

// ActiveEnabled returns the enabled style skill selected for the book, falling
// back to the library's globally selected enabled skill when projectSelectedID
// is empty.
func (l StyleLibrary) ActiveEnabled(projectSelectedID string) *StyleSkill {
	targetID := strings.TrimSpace(projectSelectedID)
	if targetID == "" {
		targetID = strings.TrimSpace(l.Selected)
	}
	if targetID == "" {
		return nil
	}
	for i := range l.Skills {
		if l.Skills[i].ID == targetID && l.Skills[i].Enabled {
			return new(CloneStyleSkill(l.Skills[i]))
		}
	}
	return nil
}

// NameReplacement maps an original proper name to its anonymized replacement.
type NameReplacement struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// ImportedAsset represents the result of a pure format conversion for an
// imported skill or writing style (Android v0.8.405).
type ImportedAsset struct {
	Name          string            `json:"name"`
	Summary       string            `json:"summary,omitempty"`
	Tags          []string          `json:"tags,omitempty"`
	SkillPrompt   string            `json:"skill_prompt,omitempty"`
	AvoidPatterns []string          `json:"avoid_patterns,omitempty"`
	Category      string            `json:"category,omitempty"`
	Instruction   string            `json:"instruction,omitempty"`
	Replacements  []NameReplacement `json:"replacements,omitempty"`
}

// CloneStyleSkill deep-copies a StyleSkill and its nested slices.
func CloneStyleSkill(src StyleSkill) StyleSkill {
	out := src
	out.Tags = slices.Clone(src.Tags)
	out.AvoidPatterns = slices.Clone(src.AvoidPatterns)
	if src.Examples != nil {
		out.Examples = slices.Clone(src.Examples)
		for i := range out.Examples {
			out.Examples[i].Features = slices.Clone(src.Examples[i].Features)
		}
	}
	return out
}

// CloneStyleLibrary deep-copies a StyleLibrary and all skills it holds.
func CloneStyleLibrary(src StyleLibrary) StyleLibrary {
	out := src
	if src.Skills != nil {
		out.Skills = make([]StyleSkill, len(src.Skills))
		for i, skill := range src.Skills {
			out.Skills[i] = CloneStyleSkill(skill)
		}
	}
	return out
}

// CloneStyleCheckpoint deep-copies a StyleCheckpoint.
func CloneStyleCheckpoint(src *StyleCheckpoint) *StyleCheckpoint {
	if src == nil {
		return nil
	}
	out := *src
	if src.Parts != nil {
		out.Parts = make(map[string]json.RawMessage, len(src.Parts))
		for k, v := range maps.All(src.Parts) {
			out.Parts[k] = slices.Clone(v)
		}
	}
	out.Exclusions = slices.Clone(src.Exclusions)
	return &out
}
