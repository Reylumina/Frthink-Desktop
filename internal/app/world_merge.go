package app

import (
	"strings"
	"unicode"

	"frthink/internal/core/models"
)

// mergeWorldRefresh matches a card by its canonical name or any alias, appends
// only unseen lines to prose fields and never deletes an existing field.
func mergeWorldRefresh(world *models.WorldBook, payload worldRefreshPayload) (added, updated int) {
	now := models.Now()
	index := make(map[string]int, len(world.Characters)*2)
	register := func(cardIndex int) {
		card := &world.Characters[cardIndex]
		if key := normalizeEntityName(card.Name); key != "" {
			if _, exists := index[key]; !exists {
				index[key] = cardIndex
			}
		}
		for _, alias := range card.Aliases {
			if key := normalizeEntityName(alias); key != "" {
				if _, exists := index[key]; !exists {
					index[key] = cardIndex
				}
			}
		}
	}
	for i := range world.Characters {
		register(i)
	}
	find := func(name string, aliases []string) int {
		if key := normalizeEntityName(name); key != "" {
			if cardIndex, ok := index[key]; ok {
				return cardIndex
			}
		}
		for _, alias := range aliases {
			if key := normalizeEntityName(alias); key != "" {
				if cardIndex, ok := index[key]; ok {
					return cardIndex
				}
			}
		}
		return -1
	}
	for _, incoming := range payload.Characters {
		name := strings.TrimSpace(incoming.Name)
		if name == "" {
			continue
		}
		aliases := cleanAliases([]string(incoming.Aliases))
		cardIndex := find(name, aliases)
		if cardIndex < 0 {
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
			register(len(world.Characters) - 1)
			added++
			continue
		}
		card := &world.Characters[cardIndex]
		card.Identity = appendWorldText(card.Identity, string(incoming.Identity))
		card.Personality = appendWorldText(card.Personality, string(incoming.Personality))
		card.Voice = appendWorldText(card.Voice, string(incoming.Voice))
		card.Goals = appendWorldText(card.Goals, string(incoming.Goals))
		card.Boundaries = appendWorldText(card.Boundaries, string(incoming.Boundaries))
		card.PersonalMemory = appendWorldText(card.PersonalMemory, string(incoming.personalMemory()))
		card.RelationshipAttitudes = appendWorldText(card.RelationshipAttitudes, string(incoming.relationshipAttitudes()))
		card.Aliases = mergeAliases(card.Aliases, aliasesExceptName(aliases, card.Name))
		card.UpdatedAt = now
		for _, alias := range card.Aliases {
			if key := normalizeEntityName(alias); key != "" {
				if _, exists := index[key]; !exists {
					index[key] = cardIndex
				}
			}
		}
		updated++
	}
	if notes := strings.TrimSpace(string(payload.StyleNotes)); notes != "" {
		world.StyleNotes = appendWorldText(world.StyleNotes, notes)
	}
	if plot := strings.TrimSpace(string(payload.PlotEvents)); plot != "" {
		world.PlotOutline = appendWorldText(world.PlotOutline, plot)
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
	if len(cards) == 0 {
		return -1
	}
	index := make(map[string]int, len(cards)*2)
	for i := range cards {
		if key := normalizeEntityName(cards[i].Name); key != "" {
			if _, exists := index[key]; !exists {
				index[key] = i
			}
		}
		for _, alias := range cards[i].Aliases {
			if key := normalizeEntityName(alias); key != "" {
				if _, exists := index[key]; !exists {
					index[key] = i
				}
			}
		}
	}
	if key := normalizeEntityName(name); key != "" {
		if cardIndex, ok := index[key]; ok {
			return cardIndex
		}
	}
	for _, alias := range aliases {
		if key := normalizeEntityName(alias); key != "" {
			if cardIndex, ok := index[key]; ok {
				return cardIndex
			}
		}
	}
	return -1
}

func normalizeEntityName(name string) string {
	if name == "" {
		return ""
	}
	hasSpace := false
	for _, r := range name {
		if unicode.IsSpace(r) {
			hasSpace = true
			break
		}
	}
	if !hasSpace {
		lower := strings.ToLower(name)
		if lower == name {
			return name
		}
		return lower
	}
	var builder strings.Builder
	builder.Grow(len(name))
	for _, r := range name {
		if unicode.IsSpace(r) {
			continue
		}
		builder.WriteRune(unicode.ToLower(r))
	}
	return builder.String()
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

// worldRefreshBaseline records the world as it was when a refresh started.
// Merging the finished refresh against this snapshot lets lines added during
// the run land on the live cards without overwriting edits made meanwhile.
type worldRefreshBaseline struct {
	characters    []models.CharacterCard
	styleNotes    string
	plotOutline   string
	styleTemplate string
}

func snapshotWorldRefreshBaseline(world models.WorldBook) worldRefreshBaseline {
	characters := make([]models.CharacterCard, len(world.Characters))
	for i, card := range world.Characters {
		characters[i] = card
		characters[i].Aliases = append([]string(nil), card.Aliases...)
	}
	return worldRefreshBaseline{
		characters:    characters,
		styleNotes:    world.StyleNotes,
		plotOutline:   world.PlotOutline,
		styleTemplate: world.StyleTemplate,
	}
}

func refreshLineDelta(before, after string) string {
	seen := make(map[string]bool)
	for line := range strings.SplitSeq(before, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			seen[line] = true
		}
	}
	added := make([]string, 0)
	for line := range strings.SplitSeq(after, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || seen[line] {
			continue
		}
		seen[line] = true
		added = append(added, line)
	}
	return strings.Join(added, "\n")
}

func aliasDelta(before, after []string) []string {
	seen := make(map[string]bool, len(before))
	for _, alias := range before {
		if key := normalizeEntityName(alias); key != "" {
			seen[key] = true
		}
	}
	out := make([]string, 0)
	for _, alias := range after {
		key := normalizeEntityName(alias)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, alias)
	}
	return out
}

func mergeRefreshProse(dst *string, before, after string) bool {
	delta := refreshLineDelta(before, after)
	if delta == "" {
		return false
	}
	next := appendWorldText(*dst, delta)
	if next == *dst {
		return false
	}
	*dst = next
	return true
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

func appendWorldText(existing, incoming string) string {
	incoming = strings.TrimSpace(incoming)
	if incoming == "" || isNoAdditions(incoming) {
		return existing
	}
	if strings.TrimSpace(existing) == "" && !strings.Contains(incoming, "\n") {
		return incoming
	}
	seen := map[string]bool{}
	for line := range strings.SplitSeq(existing, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			seen[line] = true
		}
	}
	lines := make([]string, 0)
	for line := range strings.SplitSeq(incoming, "\n") {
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
