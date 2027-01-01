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
	Relations   WorldStringList         `json:"relations,omitempty"`
	Events      WorldStringList         `json:"events,omitempty"`
	Techniques  WorldStringList         `json:"techniques,omitempty"`
	Promises    WorldStringList         `json:"promises,omitempty"`
	Unresolved  WorldStringList         `json:"unresolved,omitempty"`
	StyleNotes  WorldProse              `json:"style_notes"`
	StyleNotes2 WorldProse              `json:"styleNotes"`
	PlotEvents  WorldProse              `json:"plot_events"`
	PlotEvents2 WorldProse              `json:"plotEvents"`
	// NoAdditions is kept for legacy whole-response callers. Field-level
	// markers are cleared by the caller and never suppress sibling fields.
	NoAdditions bool `json:"-"`
}

// WorldStringList accepts a JSON array of strings, a single string, or an array
// of structured event/item objects, normalizing each entry into a trimmed string.
type WorldStringList []string

// UnmarshalJSON decodes flexible list outputs from multi-product distillation.
func (l *WorldStringList) UnmarshalJSON(data []byte) error {
	var single string
	if err := json.Unmarshal(data, &single); err == nil {
		*l = cleanStringEntries([]string{single})
		return nil
	}
	var rawItems []json.RawMessage
	if err := json.Unmarshal(data, &rawItems); err == nil {
		*l = decodeWorldItems(rawItems)
	}
	return nil
}

func decodeWorldItems(rawItems []json.RawMessage) WorldStringList {
	out := make([]string, 0, len(rawItems))
	for _, raw := range rawItems {
		var s string
		if err := json.Unmarshal(raw, &s); err == nil {
			s = strings.TrimSpace(s)
			if s != "" && !isNoAdditions(s) {
				out = append(out, s)
			}
			continue
		}
		var obj map[string]any
		if err := json.Unmarshal(raw, &obj); err == nil {
			if formatted := formatStructuredEntry(obj); formatted != "" && !isNoAdditions(formatted) {
				out = append(out, formatted)
			}
		}
	}
	return out
}

func cleanStringEntries(in []string) []string {
	var out []string
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" || isNoAdditions(s) {
			continue
		}
		out = append(out, s)
	}
	return out
}

func formatStructuredEntry(obj map[string]any) string {
	for _, key := range []string{"summary", "development", "description", "detail", "event", "text", "content"} {
		if v, ok := obj[key].(string); ok && strings.TrimSpace(v) != "" {
			if title, ok2 := obj["title"].(string); ok2 && strings.TrimSpace(title) != "" && strings.TrimSpace(title) != strings.TrimSpace(v) {
				return strings.TrimSpace(title) + "：" + strings.TrimSpace(v)
			}
			return strings.TrimSpace(v)
		}
	}
	if title, ok := obj["title"].(string); ok && strings.TrimSpace(title) != "" {
		return strings.TrimSpace(title)
	}
	if name, ok := obj["name"].(string); ok && strings.TrimSpace(name) != "" {
		return strings.TrimSpace(name)
	}
	return ""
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

// characterIndex maps normalized names and aliases to the first card that
// claims them.
type characterIndex map[string]int

func newCharacterIndex(cards []CharacterCard) characterIndex {
	index := make(characterIndex, len(cards)*2)
	for i := range cards {
		index.register(i, cards[i].Name, cards[i].Aliases)
	}
	return index
}

func (idx characterIndex) register(cardIndex int, name string, aliases []string) {
	if key := NormalizeEntityName(name); key != "" {
		if _, exists := idx[key]; !exists {
			idx[key] = cardIndex
		}
	}
	for _, alias := range aliases {
		if key := NormalizeEntityName(alias); key != "" {
			if _, exists := idx[key]; !exists {
				idx[key] = cardIndex
			}
		}
	}
}

func (idx characterIndex) lookup(name string, aliases []string) int {
	if key := NormalizeEntityName(name); key != "" {
		if cardIndex, ok := idx[key]; ok {
			return cardIndex
		}
	}
	for _, alias := range aliases {
		if key := NormalizeEntityName(alias); key != "" {
			if cardIndex, ok := idx[key]; ok {
				return cardIndex
			}
		}
	}
	return -1
}

// MergeWorldRefresh matches a card by its canonical name or any alias, appends
// only unseen lines to prose fields and never deletes an existing field.
func MergeWorldRefresh(world *WorldBook, payload WorldRefreshPayload) (added, updated int) {
	now := Now()
	index := newCharacterIndex(world.Characters)
	for _, incoming := range payload.Characters {
		name := strings.TrimSpace(incoming.Name)
		if name == "" {
			continue
		}
		aliases := CleanAliases(incoming.Aliases)
		cardIndex := index.lookup(name, aliases)
		if cardIndex < 0 {
			card := NewCharacterCard(name)
			card.Aliases = AliasesExceptName(aliases, name)
			refreshProse(incoming).each(&card, setTrimmedProse)
			card.UpdatedAt = now
			world.Characters = append(world.Characters, card)
			index.register(len(world.Characters)-1, card.Name, card.Aliases)
			added++
			continue
		}
		card := &world.Characters[cardIndex]
		refreshProse(incoming).each(card, appendWorldTextField)
		card.Aliases = MergeAliases(card.Aliases, AliasesExceptName(aliases, card.Name))
		card.UpdatedAt = now
		index.register(cardIndex, card.Name, card.Aliases)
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
	return newCharacterIndex(cards).lookup(name, aliases)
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
	delta := RefreshLineDelta(existing, incoming)
	if delta == "" {
		return existing
	}
	if strings.TrimSpace(existing) == "" {
		return delta
	}
	return strings.TrimRight(existing, "\n") + "\n" + delta
}

// characterProse holds the seven prose fields shared by refresh payloads,
// character cards and refresh snapshots so each merge strategy is written
// once instead of once per field.
type characterProse struct {
	identity              string
	personality           string
	voice                 string
	goals                 string
	boundaries            string
	personalMemory        string
	relationshipAttitudes string
}

func refreshProse(c WorldRefreshCharacter) characterProse {
	return characterProse{
		identity:              string(c.Identity),
		personality:           string(c.Personality),
		voice:                 string(c.Voice),
		goals:                 string(c.Goals),
		boundaries:            string(c.Boundaries),
		personalMemory:        string(c.personalMemory()),
		relationshipAttitudes: string(c.relationshipAttitudes()),
	}
}

func cardProse(c CharacterCard) characterProse {
	return characterProse{
		identity:              c.Identity,
		personality:           c.Personality,
		voice:                 c.Voice,
		goals:                 c.Goals,
		boundaries:            c.Boundaries,
		personalMemory:        c.PersonalMemory,
		relationshipAttitudes: c.RelationshipAttitudes,
	}
}

type proseField struct {
	dst   *string
	value string
}

func (p characterProse) fields(card *CharacterCard) [7]proseField {
	return [7]proseField{
		{&card.Identity, p.identity},
		{&card.Personality, p.personality},
		{&card.Voice, p.voice},
		{&card.Goals, p.goals},
		{&card.Boundaries, p.boundaries},
		{&card.PersonalMemory, p.personalMemory},
		{&card.RelationshipAttitudes, p.relationshipAttitudes},
	}
}

// each applies merge to every prose field and reports whether any changed.
func (p characterProse) each(card *CharacterCard, merge func(*string, string) bool) bool {
	changed := false
	for _, field := range p.fields(card) {
		if merge(field.dst, field.value) {
			changed = true
		}
	}
	return changed
}

// eachDelta applies merge with the baseline and refreshed values and reports
// whether any field changed.
func (p characterProse) eachDelta(base characterProse, card *CharacterCard, merge func(*string, string, string) bool) bool {
	changed := false
	before := base.fields(card)
	for i, field := range p.fields(card) {
		if merge(field.dst, before[i].value, field.value) {
			changed = true
		}
	}
	return changed
}

func setTrimmedProse(dst *string, incoming string) bool {
	*dst = strings.TrimSpace(incoming)
	return true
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
			changed = cardProse(card).each(live, appendWorldTextField) || changed
			live.Aliases = MergeAliases(live.Aliases, AliasesExceptName(CleanAliases(card.Aliases), live.Name))
		} else {
			base := baseline.characters[baseIdx]
			changed = cardProse(card).eachDelta(cardProse(base), live, MergeRefreshProse) || changed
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

// MergeConnectedCharacters merges cards whose normalized Name or Aliases form
// transitive overlaps (e.g. {A}, {B}, {A,B}) into a single card using
// union-find, preserving primary order and unioning aliases, traits, memories,
// voice samples, and custom entries.
func MergeConnectedCharacters(cards []CharacterCard) []CharacterCard {
	n := len(cards)
	if n < 2 {
		return slices.Clone(cards)
	}
	parent := make([]int, n)
	for i := range parent {
		parent[i] = i
	}
	find := func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	union := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra == rb {
			return
		}
		if ra < rb {
			parent[rb] = ra
		} else {
			parent[ra] = rb
		}
	}

	owner := make(map[string]int, n*2)
	claim := func(key string, idx int) {
		key = NormalizeEntityName(key)
		if key == "" {
			return
		}
		if first, exists := owner[key]; exists {
			union(first, idx)
		} else {
			owner[key] = idx
		}
	}
	for i, c := range cards {
		claim(c.Name, i)
		for _, a := range c.Aliases {
			claim(a, i)
		}
	}

	out := make([]CharacterCard, 0, n)
	rootToOut := make(map[int]int, n)
	for i, src := range cards {
		root := find(i)
		outIdx, exists := rootToOut[root]
		if !exists {
			copied := src
			copied.Aliases = CleanAliases(AliasesExceptName(src.Aliases, src.Name))
			copied.VoiceSamples = slices.Clone(src.VoiceSamples)
			copied.Memories = slices.Clone(src.Memories)
			copied.CustomEntries = slices.Clone(src.CustomEntries)
			rootToOut[root] = len(out)
			out = append(out, copied)
			continue
		}
		dst := &out[outIdx]
		if src.Name != "" && NormalizeEntityName(src.Name) != NormalizeEntityName(dst.Name) {
			dst.Aliases = MergeAliases(dst.Aliases, []string{src.Name})
		}
		dst.Aliases = MergeAliases(dst.Aliases, AliasesExceptName(CleanAliases(src.Aliases), dst.Name))
		cardProse(src).each(dst, appendWorldTextField)
		for _, sample := range src.VoiceSamples {
			s := strings.TrimSpace(sample)
			if s != "" && !slices.Contains(dst.VoiceSamples, s) {
				dst.VoiceSamples = append(dst.VoiceSamples, s)
			}
		}
		for _, mem := range src.Memories {
			if !slices.ContainsFunc(dst.Memories, func(m CharacterMemory) bool {
				return strings.TrimSpace(m.Content) == strings.TrimSpace(mem.Content)
			}) {
				dst.Memories = append(dst.Memories, mem)
			}
		}
		for _, entry := range src.CustomEntries {
			if !slices.ContainsFunc(dst.CustomEntries, func(e CharacterCardCustomEntry) bool {
				return strings.TrimSpace(e.Title) == strings.TrimSpace(entry.Title) &&
					strings.TrimSpace(e.Body) == strings.TrimSpace(entry.Body)
			}) {
				dst.CustomEntries = append(dst.CustomEntries, entry)
			}
		}
	}
	return out
}
