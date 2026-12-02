package app

import (
	"strings"

	"frthink/internal/core/models"
)

// mergeWorldRefresh matches a card by its canonical name or any alias, appends
// only unseen lines to prose fields and never deletes an existing field.
func mergeWorldRefresh(world *models.WorldBook, payload worldRefreshPayload) (added, updated int) {
	now := models.Now()
	for _, incoming := range payload.Characters {
		name := strings.TrimSpace(incoming.Name)
		if name == "" {
			continue
		}
		aliases := cleanAliases([]string(incoming.Aliases))
		index := worldCharacterIndex(world.Characters, name, aliases)
		if index < 0 {
			card := models.NewCharacterCard(name)
			card.Aliases = aliasesExceptName(aliases, name)
			card.Identity = strings.TrimSpace(string(incoming.Identity))
			card.Personality = strings.TrimSpace(string(incoming.Personality))
			card.Voice = strings.TrimSpace(string(incoming.Voice))
			card.Goals = strings.TrimSpace(string(incoming.Goals))
			card.Boundaries = strings.TrimSpace(string(incoming.Boundaries))
			card.PersonalMemory = strings.TrimSpace(string(incoming.personalMemory()))
			card.RelationshipAttitudes = strings.TrimSpace(string(incoming.relationshipAttitudes()))
			card.UpdatedAt = now
			world.Characters = append(world.Characters, card)
			added++
			continue
		}
		card := &world.Characters[index]
		card.Identity = appendWorldText(card.Identity, string(incoming.Identity))
		card.Personality = appendWorldText(card.Personality, string(incoming.Personality))
		card.Voice = appendWorldText(card.Voice, string(incoming.Voice))
		card.Goals = appendWorldText(card.Goals, string(incoming.Goals))
		card.Boundaries = appendWorldText(card.Boundaries, string(incoming.Boundaries))
		card.PersonalMemory = appendWorldText(card.PersonalMemory, string(incoming.personalMemory()))
		card.RelationshipAttitudes = appendWorldText(card.RelationshipAttitudes, string(incoming.relationshipAttitudes()))
		card.Aliases = mergeAliases(card.Aliases, aliasesExceptName(aliases, card.Name))
		card.UpdatedAt = now
		updated++
	}
	if !payload.NoAdditions {
		if notes := strings.TrimSpace(string(payload.StyleNotes)); notes != "" {
			world.StyleNotes = appendWorldText(world.StyleNotes, notes)
		}
		if plot := strings.TrimSpace(string(payload.PlotEvents)); plot != "" {
			world.PlotOutline = appendWorldText(world.PlotOutline, plot)
		}
	}
	return added, updated
}

func (c worldRefreshCharacter) personalMemory() worldProse {
	if c.PersonalMemory != "" {
		return c.PersonalMemory
	}
	return c.PersonalMemory2
}

func (c worldRefreshCharacter) relationshipAttitudes() worldProse {
	if c.RelationshipAttitudes != "" {
		return c.RelationshipAttitudes
	}
	return c.RelationshipAttitudes2
}

func worldCharacterIndex(cards []models.CharacterCard, name string, aliases []string) int {
	targets := append([]string{name}, aliases...)
	for i := range cards {
		if namesOverlap(cards[i].Name, cards[i].Aliases, targets) {
			return i
		}
	}
	return -1
}

func namesOverlap(name string, aliases, targets []string) bool {
	own := append([]string{name}, aliases...)
	for _, left := range own {
		left = normalizeEntityName(left)
		if left == "" {
			continue
		}
		for _, right := range targets {
			if left == normalizeEntityName(right) {
				return true
			}
		}
	}
	return false
}

func normalizeEntityName(name string) string {
	return strings.ToLower(strings.Join(strings.Fields(name), ""))
}

func cleanAliases(aliases []string) []string {
	out := make([]string, 0, len(aliases))
	seen := map[string]bool{}
	for _, alias := range aliases {
		alias = strings.TrimSpace(alias)
		key := normalizeEntityName(alias)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, alias)
	}
	return out
}

func mergeAliases(existing, incoming []string) []string {
	return cleanAliases(append(append([]string(nil), existing...), incoming...))
}

func aliasesExceptName(aliases []string, name string) []string {
	canonical := normalizeEntityName(name)
	out := make([]string, 0, len(aliases))
	for _, alias := range aliases {
		if normalizeEntityName(alias) == canonical {
			continue
		}
		out = append(out, alias)
	}
	return out
}

func appendUniqueInt(values []int, value int) []int {
	for _, existing := range values {
		if existing == value {
			return values
		}
	}
	return append(values, value)
}

func appendWorldText(existing, incoming string) string {
	incoming = strings.TrimSpace(incoming)
	if incoming == "" || isNoAdditions(incoming) {
		return existing
	}
	seen := map[string]bool{}
	for _, line := range strings.Split(existing, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			seen[line] = true
		}
	}
	lines := make([]string, 0)
	for _, line := range strings.Split(incoming, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || seen[line] {
			continue
		}
		seen[line] = true
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return existing
	}
	if strings.TrimSpace(existing) == "" {
		return strings.Join(lines, "\n")
	}
	return strings.TrimRight(existing, "\n") + "\n" + strings.Join(lines, "\n")
}
