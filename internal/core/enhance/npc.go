package enhance

import (
	"encoding/json"
	"slices"
	"strings"

	"frthink/internal/core/models"
	"frthink/internal/textutil"
)

const (
	// MaxMatchedNPCs caps independent character reasoning per creative turn.
	MaxMatchedNPCs = 4

	npcIdentityLimit      = 400
	npcPersonalityLimit   = 500
	npcGoalsLimit         = 400
	npcBoundariesLimit    = 400
	npcRelationshipsLimit = 500
	npcVoiceLimit         = 300
	npcVoiceSampleCount   = 4
	npcVoiceSampleLimit   = 160
	npcSituationTailLimit = 3000
	npcTurnContextLimit   = 1200

	npcBriefingHeader = "【本轮出场角色独立推演简报】自然呈现独立意志、动作与语言风格，不照抄分析。"
)

// MatchNPCs matches active character cards against mentionText by name and
// aliases, deduplicates matches, and returns at most 4 cards in card order.
func MatchNPCs(mentionText string, characters []models.CharacterCard) []models.CharacterCard {
	haystack := strings.ToLower(strings.TrimSpace(mentionText))
	if haystack == "" || len(characters) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, MaxMatchedNPCs)
	out := make([]models.CharacterCard, 0, MaxMatchedNPCs)
	for _, card := range characters {
		key, ok := eligibleNPCCard(haystack, card, seen)
		if !ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, card)
		if len(out) >= MaxMatchedNPCs {
			break
		}
	}
	return out
}

func eligibleNPCCard(haystack string, card models.CharacterCard, seen map[string]struct{}) (string, bool) {
	if card.Enabled != nil && !*card.Enabled {
		return "", false
	}
	if strings.TrimSpace(card.Name) == "" {
		return "", false
	}
	key := npcDedupKey(card)
	if _, dup := seen[key]; dup {
		return "", false
	}
	if !npcCardMatched(haystack, card) {
		return "", false
	}
	return key, true
}

func npcDedupKey(card models.CharacterCard) string {
	if key := strings.ToLower(card.ID); key != "" {
		return key
	}
	return strings.ToLower(strings.TrimSpace(card.Name))
}

func npcCardMatched(haystack string, card models.CharacterCard) bool {
	if strings.Contains(haystack, strings.ToLower(strings.TrimSpace(card.Name))) {
		return true
	}
	return slices.ContainsFunc(card.Aliases, func(alias string) bool {
		a := strings.TrimSpace(alias)
		return a != "" && strings.Contains(haystack, strings.ToLower(a))
	})
}

type npcProfilePayload struct {
	Name          string   `json:"name"`
	Identity      string   `json:"identity,omitempty"`
	Personality   string   `json:"personality,omitempty"`
	Goals         string   `json:"goals,omitempty"`
	Boundaries    string   `json:"boundaries,omitempty"`
	Relationships string   `json:"relationships,omitempty"`
	Voice         string   `json:"voice,omitempty"`
	VoiceSamples  []string `json:"voice_samples,omitempty"`
}

// extractVoiceSamples pulls up to 4 sample lines from card.VoiceSamples first,
// falling back to character custom entries whose title references dialogue/voice samples.
func extractVoiceSamples(card models.CharacterCard) []string {
	var samples []string
	for _, sample := range card.VoiceSamples {
		var done bool
		samples, done = appendVoiceSample(samples, sample)
		if done {
			return samples
		}
	}
	for _, entry := range card.CustomEntries {
		body := strings.TrimSpace(entry.Body)
		if body == "" || !isVoiceSampleEntry(entry.Title) {
			continue
		}
		for line := range strings.Lines(body) {
			var done bool
			samples, done = appendVoiceSample(samples, line)
			if done {
				return samples
			}
		}
	}
	return samples
}

func appendVoiceSample(samples []string, raw string) ([]string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return samples, false
	}
	samples = append(samples, textutil.HeadRunes(trimmed, npcVoiceSampleLimit))
	return samples, len(samples) >= npcVoiceSampleCount
}

func isVoiceSampleEntry(title string) bool {
	lowered := strings.ToLower(strings.TrimSpace(title))
	for _, keyword := range [...]string{"台词", "口吻", "示例", "sample", "voice"} {
		if strings.Contains(lowered, keyword) {
			return true
		}
	}
	return false
}

// BuildNPCPrompt builds the exact v0.8.405 single-character independent
// reasoning prompt with strict field truncation bounds.
func BuildNPCPrompt(card models.CharacterCard, recentSituation, turnContext string) []models.LLMMessage {
	name := strings.TrimSpace(card.Name)
	profile := npcProfilePayload{
		Name:          name,
		Identity:      textutil.HeadRunes(strings.TrimSpace(card.Identity), npcIdentityLimit),
		Personality:   textutil.HeadRunes(strings.TrimSpace(card.Personality), npcPersonalityLimit),
		Goals:         textutil.HeadRunes(strings.TrimSpace(card.Goals), npcGoalsLimit),
		Boundaries:    textutil.HeadRunes(strings.TrimSpace(card.Boundaries), npcBoundariesLimit),
		Relationships: textutil.HeadRunes(strings.TrimSpace(card.RelationshipAttitudes), npcRelationshipsLimit),
		Voice:         textutil.HeadRunes(strings.TrimSpace(card.Voice), npcVoiceLimit),
		VoiceSamples:  extractVoiceSamples(card),
	}
	profileJSON, err := json.Marshal(profile)
	if err != nil {
		profileJSON = []byte("{}")
	}
	situation := textutil.TailRunes(strings.TrimSpace(recentSituation), npcSituationTailLimit)
	turn := textutil.HeadRunes(strings.TrimSpace(turnContext), npcTurnContextLimit)

	var b strings.Builder
	b.WriteString("完全代入")
	b.WriteString(name)
	b.WriteString("，只凭本人档案与眼前局面，以第一人称简述真实心理盘算、表面反应、下一步行动意图和1~2句符合口吻的潜台词或台词。不得代替他人决策。\n")
	b.WriteString("本人档案：")
	b.Write(profileJSON)
	b.WriteString("\n局面：")
	b.WriteString(situation)
	b.WriteString("\n本轮情境：")
	b.WriteString(turn)

	return []models.LLMMessage{
		{Role: string(models.RoleUser), Content: b.String()},
	}
}

// FormatNPCBriefing formats non-empty NPC notes into the draft prompt prefix block.
func FormatNPCBriefing(notes []string) string {
	clean := make([]string, 0, len(notes))
	for _, n := range notes {
		if trimmed := strings.TrimSpace(n); trimmed != "" {
			clean = append(clean, trimmed)
		}
	}
	if len(clean) == 0 {
		return ""
	}
	return npcBriefingHeader + "\n" + strings.Join(clean, "\n") + "\n"
}
