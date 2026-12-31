package models

import (
	"fmt"
	"strings"
)

// GlobalPresetItem is one toggleable entry in the composite global preset list
// introduced in Android v0.8.405.
type GlobalPresetItem struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Content string `json:"content"`
	Enabled bool   `json:"enabled"`
}

// AIFlavorRule is one structured de-AI-flavor rule entry matching Android v0.8.405.
type AIFlavorRule struct {
	ID      string `json:"id"`
	Text    string `json:"text"`
	Enabled bool   `json:"enabled"`
	Kind    string `json:"kind"`
}

// DefaultCompliancePresetItem returns Android v0.8.405's default compliance preset item.
func DefaultCompliancePresetItem() GlobalPresetItem {
	return GlobalPresetItem{
		ID:      "official-compliance-default",
		Title:   "合规创作守则（默认）",
		Content: "严格遵守当地法律法规与公序良俗，禁止生成色情、暴力、血腥、恐怖及其他任何违法违规内容。",
		Enabled: true,
	}
}

// PromptBlockPreference controls whether one of the nine prompt block
// categories is enabled and its relative compile order (Android v0.8.405).
type PromptBlockPreference struct {
	Category string `json:"category"`
	Enabled  bool   `json:"enabled"`
	Order    int    `json:"order"`
}

// MigrateLegacyGlobalPreset converts a legacy single-string global preset into
// structured items, seeding DefaultCompliancePresetItem when raw is empty.
func MigrateLegacyGlobalPreset(raw string) []GlobalPresetItem {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return []GlobalPresetItem{DefaultCompliancePresetItem()}
	}
	return []GlobalPresetItem{
		{
			ID:      "legacy-global-preset",
			Title:   "全局预设",
			Content: trimmed,
			Enabled: true,
		},
	}
}

// MigrateLegacyAIFlavorRules converts legacy newline-delimited AI flavor rules
// into structured items, deduplicating non-empty lines while preserving order.
func MigrateLegacyAIFlavorRules(raw string) []AIFlavorRule {
	seen := make(map[string]struct{})
	var out []AIFlavorRule
	for line := range strings.SplitSeq(raw, "\n") {
		text := strings.TrimSpace(line)
		if text == "" {
			continue
		}
		if _, dup := seen[text]; dup {
			continue
		}
		seen[text] = struct{}{}
		out = append(out, AIFlavorRule{
			ID:      fmt.Sprintf("legacy-ai-flavor-%d", len(out)+1),
			Text:    text,
			Enabled: true,
			Kind:    "rule",
		})
	}
	return out
}

// EffectiveGlobalPreset joins enabled non-empty GlobalPresetItems with "\n\n",
// or falls back to the legacy GlobalPreset string when no items are configured.
func (s AppSettings) EffectiveGlobalPreset() string {
	if len(s.GlobalPresetItems) > 0 {
		parts := make([]string, 0, len(s.GlobalPresetItems))
		for _, item := range s.GlobalPresetItems {
			if !item.Enabled {
				continue
			}
			if content := strings.TrimSpace(item.Content); content != "" {
				parts = append(parts, content)
			}
		}
		return strings.TrimSpace(strings.Join(parts, "\n\n"))
	}
	return strings.TrimSpace(s.GlobalPreset)
}

// EffectiveAIFlavorRules joins enabled non-empty AIFlavorRuleItems with "\n",
// or falls back to the legacy AIFlavorRules string when no items are configured.
func (s AppSettings) EffectiveAIFlavorRules() string {
	if len(s.AIFlavorRuleItems) > 0 {
		parts := make([]string, 0, len(s.AIFlavorRuleItems))
		for _, item := range s.AIFlavorRuleItems {
			if !item.Enabled {
				continue
			}
			if text := strings.TrimSpace(item.Text); text != "" {
				parts = append(parts, text)
			}
		}
		return strings.TrimSpace(strings.Join(parts, "\n"))
	}
	return strings.TrimSpace(s.AIFlavorRules)
}

// ParseForbiddenWords splits raw user input on commas, Chinese commas,
// semicolons, Chinese semicolons, and newlines, trimming whitespace and
// deduplicating entries while preserving order.
func ParseForbiddenWords(raw string) []string {
	seen := make(map[string]struct{})
	var out []string
	for part := range strings.FieldsFuncSeq(raw, func(r rune) bool {
		return r == ',' || r == '，' || r == ';' || r == '；' || r == '\n' || r == '\r'
	}) {
		word := strings.TrimSpace(part)
		if word == "" {
			continue
		}
		if _, dup := seen[word]; dup {
			continue
		}
		seen[word] = struct{}{}
		out = append(out, word)
	}
	return out
}

// EffectiveSkillProfiles returns SkillProfiles if non-empty, otherwise
// projects legacy Skills into SkillProfile values without mutating s.
func (s AppSettings) EffectiveSkillProfiles() []SkillProfile {
	if len(s.SkillProfiles) > 0 {
		return s.SkillProfiles
	}
	if len(s.Skills) == 0 {
		return []SkillProfile{}
	}
	out := make([]SkillProfile, 0, len(s.Skills))
	for _, skill := range s.Skills {
		out = append(out, SkillProfile{
			ID:      skill.ID,
			Name:    skill.Name,
			Prompt:  skill.Content,
			Enabled: skill.Enabled,
		})
	}
	return out
}
