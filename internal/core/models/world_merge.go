package models

import (
	"encoding/json"
	"slices"
	"strings"
	"unicode"
)

// noAdditionsMarker mirrors prompts.NoAdditionsMarker. The models package
// cannot import prompts because prompts depends on models.
const noAdditionsMarker = "[NO_ADDITIONS]"

// WorldRefreshCharacter is one character emitted by a world-refresh chunk.
type WorldRefreshCharacter struct {
	Name                   string       `json:"name"`
	Identity               WorldProse   `json:"identity"`
	Personality            WorldProse   `json:"personality"`
	Voice                  WorldProse   `json:"voice"`
	Goals                  WorldProse   `json:"goals"`
	Boundaries             WorldProse   `json:"boundaries"`
	Aliases                WorldAliases `json:"aliases"`
	PersonalMemory         WorldProse   `json:"personal_memory"`
	PersonalMemory2        WorldProse   `json:"personalMemory"`
	RelationshipAttitudes  WorldProse   `json:"relationship_attitudes"`
	RelationshipAttitudes2 WorldProse   `json:"relationshipAttitudes"`
}

// WorldRefreshPayload is the decoded world-refresh response for one chunk.
type WorldRefreshPayload struct {
	Characters  []WorldRefreshCharacter `json:"characters"`
	Characters2 []WorldRefreshCharacter `json:"characters_list"`
	StyleNotes  WorldProse              `json:"style_notes"`
	StyleNotes2 WorldProse              `json:"styleNotes"`
	PlotEvents  WorldProse              `json:"plot_events"`
	PlotEvents2 WorldProse              `json:"plotEvents"`
	// NoAdditions is kept for legacy whole-response callers. Field-level
	// markers are cleared by the caller and never suppress sibling fields.
	NoAdditions bool `json:"-"`
}

// WorldProse accepts either a JSON string or a string array. Some models wrap
// short prose fields in arrays even though the contract asks for a string.
type WorldProse string

// WorldAliases accepts either a JSON string array or a single JSON string.
type WorldAliases []string

// UnmarshalJSON decodes an alias list or a single alias string. Unrecognized
// shapes leave the slice empty instead of failing the whole refresh.
func (a *WorldAliases) UnmarshalJSON(data []byte) error {
	var list []string
	if err := json.Unmarshal(data, &list); err == nil {
		*a = list
		return nil
	}
	var single string
	if err := json.Unmarshal(data, &single); err == nil {
		if strings.TrimSpace(single) == "" {
			*a = nil
		} else {
			*a = []string{single}
		}
	}
	return nil
}

// UnmarshalJSON decodes a prose string or joins an array with a Chinese
// semicolon. Unrecognized shapes leave the field empty instead of failing the
// whole refresh.
func (p *WorldProse) UnmarshalJSON(data []byte) error {
	var text string
	if err := json.Unmarshal(data, &text); err == nil {
		*p = WorldProse(text)
		return nil
	}
	var list []string
	if err := json.Unmarshal(data, &list); err == nil {
		*p = WorldProse(strings.Join(list, "；"))
		return nil
	}
	return nil
}

func (c WorldRefreshCharacter) personalMemory() WorldProse {
	if c.PersonalMemory != "" {
		return c.PersonalMemory
	}
	return c.PersonalMemory2
}

func (c WorldRefreshCharacter) relationshipAttitudes() WorldProse {
	if c.RelationshipAttitudes != "" {
		return c.RelationshipAttitudes
	}
	return c.RelationshipAttitudes2
}

// MergeWorldRefresh matches a card by its canonical name or any alias, appends
// only unseen lines to prose fields and never deletes an existing field.
func MergeWorldRefresh(world *WorldBook, payload WorldRefreshPayload) (added, updated int) {
	now := Now()
	index := make(map[string]int, len(world.Characters)*2)
	register := func(cardIndex int) {
		card := &world.Characters[cardIndex]
		if key := NormalizeEntityName(card.Name); key != "" {
			if _, exists := index[key]; !exists {
				index[key] = cardIndex
			}
		}
		for _, alias := range card.Aliases {
			if key := NormalizeEntityName(alias); key != "" {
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
		if key := NormalizeEntityName(name); key != "" {
			if cardIndex, ok := index[key]; ok {
				return cardIndex
			}
		}
		for _, alias := range aliases {
			if key := NormalizeEntityName(alias); key != "" {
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
		aliases := CleanAliases(incoming.Aliases)
		cardIndex := find(name, aliases)
		if cardIndex < 0 {
			card := NewCharacterCard(name)
			card.Aliases = AliasesExceptName(aliases, name)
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
		card.Identity = AppendWorldText(card.Identity, string(incoming.Identity))
		card.Personality = AppendWorldText(card.Personality, string(incoming.Personality))
		card.Voice = AppendWorldText(card.Voice, string(incoming.Voice))
		card.Goals = AppendWorldText(card.Goals, string(incoming.Goals))
		card.Boundaries = AppendWorldText(card.Boundaries, string(incoming.Boundaries))
		card.PersonalMemory = AppendWorldText(card.PersonalMemory, string(incoming.personalMemory()))
		card.RelationshipAttitudes = AppendWorldText(card.RelationshipAttitudes, string(incoming.relationshipAttitudes()))
		card.Aliases = MergeAliases(card.Aliases, AliasesExceptName(aliases, card.Name))
		card.UpdatedAt = now
		for _, alias := range card.Aliases {
			if key := NormalizeEntityName(alias); key != "" {
				if _, exists := index[key]; !exists {
					index[key] = cardIndex
				}
			}
		}
		updated++
	}
	if notes := strings.TrimSpace(string(payload.StyleNotes)); notes != "" {
		world.StyleNotes = AppendWorldText(world.StyleNotes, notes)
	}
	if plot := strings.TrimSpace(string(payload.PlotEvents)); plot != "" {
		world.PlotOutline = AppendWorldText(world.PlotOutline, plot)
	}
	return added, updated
}

// WorldCharacterIndex returns the index of the card whose canonical name or
// alias matches name or any alias, or -1 when no card matches.
func WorldCharacterIndex(cards []CharacterCard, name string, aliases []string) int {
	if len(cards) == 0 {
		return -1
	}
	index := make(map[string]int, len(cards)*2)
	for i := range cards {
		if key := NormalizeEntityName(cards[i].Name); key != "" {
			if _, exists := index[key]; !exists {
				index[key] = i
			}
		}
		for _, alias := range cards[i].Aliases {
			if key := NormalizeEntityName(alias); key != "" {
				if _, exists := index[key]; !exists {
					index[key] = i
				}
			}
		}
	}
	if key := NormalizeEntityName(name); key != "" {
		if cardIndex, ok := index[key]; ok {
			return cardIndex
		}
	}
	for _, alias := range aliases {
		if key := NormalizeEntityName(alias); key != "" {
			if cardIndex, ok := index[key]; ok {
				return cardIndex
			}
		}
	}
	return -1
}

// NormalizeEntityName lowercases a name and removes whitespace so spellings of
// one entity match across cards and refresh payloads.
func NormalizeEntityName(name string) string {
	if name == "" {
		return ""
	}
	if !strings.ContainsFunc(name, unicode.IsSpace) {
		return strings.ToLower(name)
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

// CleanAliases trims aliases and drops blanks and canonical duplicates while
// keeping the first spelling of each alias.
func CleanAliases(aliases []string) []string {
	out := make([]string, 0, len(aliases))
	seen := make(map[string]bool, len(aliases))
	for _, alias := range aliases {
		alias = strings.TrimSpace(alias)
		key := NormalizeEntityName(alias)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, alias)
	}
	return out
}

// AliasesExceptName returns aliases without any spelling of the canonical name.
func AliasesExceptName(aliases []string, name string) []string {
	canonical := NormalizeEntityName(name)
	out := make([]string, 0, len(aliases))
	for _, alias := range aliases {
		if NormalizeEntityName(alias) == canonical {
			continue
		}
		out = append(out, alias)
	}
	return out
}

// MergeAliases appends unseen aliases to existing, preserving order.
func MergeAliases(existing, incoming []string) []string {
	return CleanAliases(slices.Concat(existing, incoming))
}

// AppendWorldText appends the non-empty lines of incoming that existing does
// not already contain, ignoring the "no additions" marker.
func AppendWorldText(existing, incoming string) string {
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

// WorldRefreshBaseline records the world as it was when a refresh started.
// Merging the finished refresh against this snapshot lets lines added during
// the run land on the live cards without overwriting edits made meanwhile.
type WorldRefreshBaseline struct {
	characters    []CharacterCard
	styleNotes    string
	plotOutline   string
	styleTemplate string
}

// SnapshotWorldRefreshBaseline copies the world fields a refresh can modify.
func SnapshotWorldRefreshBaseline(world WorldBook) WorldRefreshBaseline {
	characters := slices.Clone(world.Characters)
	for i := range characters {
		characters[i].Aliases = slices.Clone(characters[i].Aliases)
	}
	return WorldRefreshBaseline{
		characters:    characters,
		styleNotes:    world.StyleNotes,
		plotOutline:   world.PlotOutline,
		styleTemplate: world.StyleTemplate,
	}
}

// RefreshLineDelta returns the lines in after that are not in before.
func RefreshLineDelta(before, after string) string {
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

// AliasDelta returns the aliases in after that are not in before.
func AliasDelta(before, after []string) []string {
	seen := make(map[string]bool, len(before))
	for _, alias := range before {
		if key := NormalizeEntityName(alias); key != "" {
			seen[key] = true
		}
	}
	out := make([]string, 0)
	for _, alias := range after {
		key := NormalizeEntityName(alias)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, alias)
	}
	return out
}

// MergeRefreshProse appends the lines the refresh added since before onto dst.
func MergeRefreshProse(dst *string, before, after string) bool {
	delta := RefreshLineDelta(before, after)
	if delta == "" {
		return false
	}
	next := AppendWorldText(*dst, delta)
	if next == *dst {
		return false
	}
	*dst = next
	return true
}

// MergeWorldRefreshSnapshot applies extracted world-refresh outputs onto the
// live WorldBook without clobbering concurrent edits to rules, outline, events,
// or newly added characters. Text fields receive only the lines the refresh
// added since baseline, so a card edited while the refresh ran keeps both edits.
func MergeWorldRefreshSnapshot(dst *WorldBook, src WorldBook, baseline WorldRefreshBaseline) {
	if dst == nil {
		return
	}
	indexCards := func(cards []CharacterCard) (map[string]int, map[string]int) {
		byID := make(map[string]int, len(cards))
		byName := make(map[string]int, len(cards))
		for i, ch := range cards {
			if ch.ID != "" {
				byID[ch.ID] = i
			}
			if key := strings.ToLower(strings.TrimSpace(ch.Name)); key != "" {
				byName[key] = i
			}
		}
		return byID, byName
	}
	findCard := func(byID, byName map[string]int, card CharacterCard) int {
		if card.ID != "" {
			if found, ok := byID[card.ID]; ok {
				return found
			}
		}
		if key := strings.ToLower(strings.TrimSpace(card.Name)); key != "" {
			if found, ok := byName[key]; ok {
				return found
			}
		}
		return -1
	}
	liveByID, liveByName := indexCards(dst.Characters)
	baseByID, baseByName := indexCards(baseline.characters)
	for _, card := range src.Characters {
		dstIdx := findCard(liveByID, liveByName, card)
		if dstIdx < 0 {
			// A card the author deleted while the refresh ran stays deleted.
			if findCard(baseByID, baseByName, card) >= 0 {
				continue
			}
			dst.Characters = append(dst.Characters, card)
			if card.ID != "" {
				liveByID[card.ID] = len(dst.Characters) - 1
			}
			if key := strings.ToLower(strings.TrimSpace(card.Name)); key != "" {
				liveByName[key] = len(dst.Characters) - 1
			}
			continue
		}
		baseIdx := findCard(baseByID, baseByName, card)
		live := &dst.Characters[dstIdx]
		changed := false
		if baseIdx < 0 {
			// A card created by an earlier refresh chunk; merge every line so
			// a same-named card added by the author keeps both sets of facts.
			changed = appendWorldTextField(&live.Identity, card.Identity) || changed
			changed = appendWorldTextField(&live.Personality, card.Personality) || changed
			changed = appendWorldTextField(&live.Voice, card.Voice) || changed
			changed = appendWorldTextField(&live.Goals, card.Goals) || changed
			changed = appendWorldTextField(&live.Boundaries, card.Boundaries) || changed
			changed = appendWorldTextField(&live.PersonalMemory, card.PersonalMemory) || changed
			changed = appendWorldTextField(&live.RelationshipAttitudes, card.RelationshipAttitudes) || changed
			live.Aliases = MergeAliases(live.Aliases, AliasesExceptName(CleanAliases(card.Aliases), live.Name))
		} else {
			base := baseline.characters[baseIdx]
			changed = MergeRefreshProse(&live.Identity, base.Identity, card.Identity) || changed
			changed = MergeRefreshProse(&live.Personality, base.Personality, card.Personality) || changed
			changed = MergeRefreshProse(&live.Voice, base.Voice, card.Voice) || changed
			changed = MergeRefreshProse(&live.Goals, base.Goals, card.Goals) || changed
			changed = MergeRefreshProse(&live.Boundaries, base.Boundaries, card.Boundaries) || changed
			changed = MergeRefreshProse(&live.PersonalMemory, base.PersonalMemory, card.PersonalMemory) || changed
			changed = MergeRefreshProse(&live.RelationshipAttitudes, base.RelationshipAttitudes, card.RelationshipAttitudes) || changed
			if extra := AliasDelta(base.Aliases, card.Aliases); len(extra) > 0 {
				live.Aliases = MergeAliases(live.Aliases, AliasesExceptName(extra, live.Name))
			}
		}
		if changed {
			live.UpdatedAt = card.UpdatedAt
		}
	}
	MergeRefreshProse(&dst.StyleNotes, baseline.styleNotes, src.StyleNotes)
	MergeRefreshProse(&dst.PlotOutline, baseline.plotOutline, src.PlotOutline)
	if strings.TrimSpace(src.StyleTemplate) != "" && dst.StyleTemplate != src.StyleTemplate &&
		dst.StyleTemplate == baseline.styleTemplate &&
		strings.HasPrefix(src.StyleTemplate, baseline.styleTemplate) {
		dst.StyleTemplate = src.StyleTemplate
	}
	dst.AnalysisSegments = src.AnalysisSegments
	dst.CompletedAnalysisSegments = src.CompletedAnalysisSegments
	dst.AnalysisSegmentCount = src.AnalysisSegmentCount
	dst.AnalysisSourceCodePointCount = src.AnalysisSourceCodePointCount
	dst.AnalysisWorldRefreshComplete = src.AnalysisWorldRefreshComplete
	dst.RefreshedUpTo = src.RefreshedUpTo
	dst.AnalysisSourceHash = src.AnalysisSourceHash
	dst.LastRefreshedAt = src.LastRefreshedAt
}

func appendWorldTextField(dst *string, incoming string) bool {
	next := AppendWorldText(*dst, incoming)
	if next == *dst {
		return false
	}
	*dst = next
	return true
}

func isNoAdditions(text string) bool {
	return strings.Contains(strings.ToUpper(text), noAdditionsMarker)
}
