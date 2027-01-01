package pccore

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"frthink/internal/core/models"
	"frthink/internal/textutil"
)

// BuildVerifiedPatch converts world-refresh payloads into a VerifiedPatch,
// anchoring it to baseline when one is supplied. Character fields that
// disagree with the baseline are reported as high-priority conflicts.
func BuildVerifiedPatch(
	results []models.WorldRefreshPayload,
	baseline *models.DistillationBaseline,
	processedRunes int,
) models.VerifiedPatch {
	builder := newVerifiedPatchBuilder(baseline, processedRunes)
	for _, result := range results {
		builder.addChunk(result)
	}
	return builder.finish(baseline, len(results))
}

type verifiedPatchBuilder struct {
	patch             models.VerifiedPatch
	existingByName    map[string]models.CharacterCard
	charIndex         map[string]int
	styleParts        []string
	plotOverviewParts []string
	relationships     []string
	relSeen           map[string]struct{}
	techSeen          map[string]struct{}
	eventSeen         map[string]struct{}
	validChunks       int
}

func newVerifiedPatchBuilder(baseline *models.DistillationBaseline, processedRunes int) *verifiedPatchBuilder {
	patch := models.VerifiedPatch{
		SchemaVersion: models.DistillationPatchSchemaVersion,
		Cursor: models.DistillationCursor{
			ProcessedUTF16: processedRunes,
		},
	}
	existingByName := make(map[string]models.CharacterCard)
	if baseline != nil {
		patch.SourceID = baseline.SourceID
		patch.BaselineRevision = baseline.BaselineRevision
		patch.BaselineSHA256 = baseline.SourceSHA256
		for _, c := range baseline.Characters {
			existingByName[strings.TrimSpace(c.Name)] = c
		}
	}
	return &verifiedPatchBuilder{
		patch:          patch,
		existingByName: existingByName,
		charIndex:      make(map[string]int),
		relSeen:        make(map[string]struct{}),
		techSeen:       make(map[string]struct{}),
		eventSeen:      make(map[string]struct{}),
	}
}

type verifiedChunk struct {
	characters []models.WorldRefreshCharacter
	style      string
	plotEvents string
	hasExtra   bool
}

func extractVerifiedChunk(res models.WorldRefreshPayload) verifiedChunk {
	chunk := verifiedChunk{
		characters: res.Characters,
		style:      strings.TrimSpace(string(res.StyleNotes)),
		plotEvents: strings.TrimSpace(string(res.PlotEvents)),
		hasExtra: len(res.Relations) > 0 || len(res.Events) > 0 || len(res.Techniques) > 0 ||
			len(res.Promises) > 0 || len(res.Unresolved) > 0,
	}
	if len(chunk.characters) == 0 {
		chunk.characters = res.Characters2
	}
	if chunk.style == "" {
		chunk.style = strings.TrimSpace(string(res.StyleNotes2))
	}
	if chunk.plotEvents == "" {
		chunk.plotEvents = strings.TrimSpace(string(res.PlotEvents2))
	}
	return chunk
}

func (chunk verifiedChunk) empty() bool {
	return len(chunk.characters) == 0 && chunk.style == "" && chunk.plotEvents == "" && !chunk.hasExtra
}

func (builder *verifiedPatchBuilder) addChunk(res models.WorldRefreshPayload) {
	chunk := extractVerifiedChunk(res)
	if chunk.empty() {
		return
	}
	builder.validChunks++
	for _, character := range chunk.characters {
		mergeCharacterIntoPatch(&builder.patch, character, builder.charIndex, builder.existingByName)
	}
	for _, relation := range res.Relations {
		appendUniqueEntry(&builder.relationships, builder.relSeen, strings.TrimSpace(relation))
	}
	builder.addStyle(chunk.style, res.Techniques)
	builder.addPlotContent(chunk.plotEvents, res.Events, res.Promises, res.Unresolved)
}

func (builder *verifiedPatchBuilder) addStyle(style string, techniques models.WorldStringList) {
	if style != "" {
		builder.styleParts = append(builder.styleParts, style)
	}
	for _, technique := range techniques {
		entry := strings.TrimSpace(technique)
		if entry == "" {
			continue
		}
		if _, seen := builder.techSeen[entry]; seen {
			continue
		}
		builder.techSeen[entry] = struct{}{}
		builder.styleParts = append(builder.styleParts, "技法："+entry)
	}
}

func (builder *verifiedPatchBuilder) addPlotContent(
	plotEvents string,
	events, promises, unresolved models.WorldStringList,
) {
	if plotEvents != "" {
		appendEventPatch(&builder.patch, &builder.plotOverviewParts, builder.eventSeen, "", plotEvents)
	}
	for _, item := range events {
		appendEventPatch(&builder.patch, &builder.plotOverviewParts, builder.eventSeen, "", item)
	}
	for _, item := range promises {
		appendEventPatch(&builder.patch, &builder.plotOverviewParts, builder.eventSeen, "[伏笔/承诺] ", item)
	}
	for _, item := range unresolved {
		appendEventPatch(&builder.patch, &builder.plotOverviewParts, builder.eventSeen, "[未解疑点] ", item)
	}
}

func (builder *verifiedPatchBuilder) finish(baseline *models.DistillationBaseline, totalChunks int) models.VerifiedPatch {
	if baseline != nil && baseline.MaxCharacters > 0 && len(builder.patch.Characters) > baseline.MaxCharacters {
		builder.patch.Characters = capCharacterPatches(builder.patch.Characters, builder.existingByName, baseline.MaxCharacters)
	}
	for _, cp := range builder.patch.Characters {
		rel := strings.TrimSpace(cp.RelationshipAttitudes)
		if rel == "" {
			continue
		}
		appendUniqueEntry(&builder.relationships, builder.relSeen, cp.Name+": "+rel)
	}
	if len(builder.plotOverviewParts) > 0 {
		builder.patch.PlotOverview = strings.Join(builder.plotOverviewParts, "；")
	}
	if len(builder.relationships) > 0 {
		builder.patch.Relationships = builder.relationships
	}
	if len(builder.styleParts) > 0 {
		builder.patch.Imitation = &models.ImitationPatch{
			TemplateAppend: strings.Join(builder.styleParts, "\n"),
		}
	}
	builder.patch.Stats = verifiedPatchStats(builder.patch, builder.validChunks, totalChunks)
	return builder.patch
}

func appendUniqueEntry(dest *[]string, seen map[string]struct{}, entry string) {
	if entry == "" {
		return
	}
	if _, exists := seen[entry]; exists {
		return
	}
	seen[entry] = struct{}{}
	*dest = append(*dest, entry)
}

func verifiedPatchStats(patch models.VerifiedPatch, validChunks, totalChunks int) models.PatchStats {
	emptyChunks := max(totalChunks-validChunks, 0)
	effectiveCoverage := 0.0
	if totalChunks > 0 {
		effectiveCoverage = float64(validChunks) / float64(totalChunks)
	}
	return models.PatchStats{
		Rounds:                 1,
		VerifiedAtoms:          len(patch.Characters) + len(patch.PlotEvents),
		NewAtoms:               len(patch.Characters) + len(patch.PlotEvents),
		EvidenceCoverage:       1.0,
		HighOpenConflicts:      len(patch.Conflicts),
		TotalChunkCount:        totalChunks,
		ValidChunkCount:        validChunks,
		EmptyChunkCount:        emptyChunks,
		TruncatedResponseCount: 0,
		InvalidSchemaCount:     0,
		EffectiveChunkCoverage: effectiveCoverage,
		GeneratedAt:            time.Now().UTC().Format(time.RFC3339),
	}
}

func appendEventPatch(patch *models.VerifiedPatch, overview *[]string, seen map[string]struct{}, prefix, raw string) {
	ev := strings.TrimSpace(raw)
	if ev == "" {
		return
	}
	full := prefix + ev
	if _, dup := seen[full]; dup {
		return
	}
	seen[full] = struct{}{}
	title := textutil.HeadRunes(full, 24)
	*overview = append(*overview, title)
	patch.PlotEvents = append(patch.PlotEvents, models.PlotEventPatch{
		ID:          models.NewID(),
		Title:       title,
		Development: full,
		AppendOnly:  true,
	})
}

func capCharacterPatches(chars []models.CharacterPatch, existingByName map[string]models.CharacterCard, limit int) []models.CharacterPatch {
	if limit <= 0 || len(chars) <= limit {
		return chars
	}
	type scored struct {
		idx      int
		existing bool
		score    int
	}
	items := make([]scored, len(chars))
	for i, c := range chars {
		_, exists := existingByName[strings.TrimSpace(c.Name)]
		score := len(c.Aliases)*10 +
			utf8.RuneCountInString(c.Identity) +
			utf8.RuneCountInString(c.Personality) +
			utf8.RuneCountInString(c.Voice) +
			utf8.RuneCountInString(c.Goals) +
			utf8.RuneCountInString(c.Boundaries) +
			utf8.RuneCountInString(c.PersonalMemory) +
			utf8.RuneCountInString(c.RelationshipAttitudes)
		items[i] = scored{idx: i, existing: exists, score: score}
	}
	slices.SortStableFunc(items, func(a, b scored) int {
		if a.existing != b.existing {
			if a.existing {
				return -1
			}
			return 1
		}
		if a.score != b.score {
			return b.score - a.score
		}
		return a.idx - b.idx
	})
	keep := make([]bool, len(chars))
	for _, it := range items[:limit] {
		keep[it.idx] = true
	}
	out := make([]models.CharacterPatch, 0, limit)
	for i, c := range chars {
		if keep[i] {
			out = append(out, c)
		}
	}
	return out
}

func mergeCharacterIntoPatch(
	patch *models.VerifiedPatch,
	ch models.WorldRefreshCharacter,
	charIdx map[string]int,
	existingByName map[string]models.CharacterCard,
) {
	name := strings.TrimSpace(ch.Name)
	if name == "" {
		return
	}
	if idx, ok := charIdx[name]; ok {
		cp := &patch.Characters[idx]
		cp.Aliases = models.MergeAliases(cp.Aliases, ch.Aliases)
		cp.Identity = models.AppendWorldText(cp.Identity, string(ch.Identity))
		cp.Personality = models.AppendWorldText(cp.Personality, string(ch.Personality))
		cp.Voice = models.AppendWorldText(cp.Voice, string(ch.Voice))
		cp.Goals = models.AppendWorldText(cp.Goals, string(ch.Goals))
		cp.Boundaries = models.AppendWorldText(cp.Boundaries, string(ch.Boundaries))
		cp.PersonalMemory = models.AppendWorldText(cp.PersonalMemory, string(ch.PersonalMemory)+string(ch.PersonalMemory2))
		cp.RelationshipAttitudes = models.AppendWorldText(cp.RelationshipAttitudes, string(ch.RelationshipAttitudes)+string(ch.RelationshipAttitudes2))
		return
	}
	cp := models.CharacterPatch{
		ID:                    models.NewID(),
		Name:                  name,
		Aliases:               slices.Clone(ch.Aliases),
		Identity:              strings.TrimSpace(string(ch.Identity)),
		Personality:           strings.TrimSpace(string(ch.Personality)),
		Voice:                 strings.TrimSpace(string(ch.Voice)),
		Goals:                 strings.TrimSpace(string(ch.Goals)),
		Boundaries:            strings.TrimSpace(string(ch.Boundaries)),
		PersonalMemory:        strings.TrimSpace(string(ch.PersonalMemory) + string(ch.PersonalMemory2)),
		RelationshipAttitudes: strings.TrimSpace(string(ch.RelationshipAttitudes) + string(ch.RelationshipAttitudes2)),
		AppendOnly:            true,
	}
	if baseCard, exists := existingByName[name]; exists {
		cp.ID = baseCard.ID
		if cp.Identity != "" && baseCard.Identity != "" && cp.Identity != baseCard.Identity {
			patch.Conflicts = append(patch.Conflicts, models.ConflictCase{
				ConflictID: models.NewID(),
				Kind:       "character_identity",
				Priority:   "high",
				Subject:    name,
				Detail:     fmt.Sprintf("已有设定「%s」与新提炼「%s」存在差异", baseCard.Identity, cp.Identity),
			})
		}
	}
	charIdx[name] = len(patch.Characters)
	patch.Characters = append(patch.Characters, cp)
}

// RuneIndexForUTF16Offset converts a UTF-16 code-unit offset into a rune index.
// Offsets at or past the end return the rune count of text.
func RuneIndexForUTF16Offset(text string, utf16Offset int) int {
	if utf16Offset <= 0 {
		return 0
	}
	units := 0
	index := 0
	for _, r := range text {
		if units >= utf16Offset {
			return index
		}
		units += utf16.RuneLen(r)
		index++
	}
	return index
}

// UTF16OffsetForRuneIndex converts a rune index into a UTF-16 code-unit offset.
// Indexes at or past the end return the UTF-16 length of text.
func UTF16OffsetForRuneIndex(text string, runeIdx int) int {
	if runeIdx <= 0 {
		return 0
	}
	units := 0
	index := 0
	for _, r := range text {
		if index >= runeIdx {
			break
		}
		units += utf16.RuneLen(r)
		index++
	}
	return units
}

// ComputeLocalQuoteRatio computes the fraction of non-whitespace runes inside
// dialogue quotation marks («…», “…”, "…", 「…」, 『…』).
func ComputeLocalQuoteRatio(text string) float64 {
	total := 0
	quoted := 0
	inQuote := false
	var closeCh rune
	for _, r := range text {
		if r == '\n' || r == '\r' {
			inQuote = false
			closeCh = 0
			continue
		}
		if r == ' ' || r == '\t' {
			continue
		}
		total++
		if !inQuote {
			switch r {
			case '“':
				inQuote, closeCh = true, '”'
			case '「':
				inQuote, closeCh = true, '」'
			case '『':
				inQuote, closeCh = true, '』'
			case '«':
				inQuote, closeCh = true, '»'
			case '"':
				inQuote, closeCh = true, '"'
			}
			continue
		}
		if r == closeCh {
			inQuote = false
			closeCh = 0
			continue
		}
		quoted++
	}
	if total == 0 {
		return 0
	}
	return float64(quoted) / float64(total)
}

// ExtractChapterEvidences builds up to 24 local EvidenceRef anchors from
// scanned chapters (or leading paragraphs) with exact rune offsets.
func ExtractChapterEvidences(text string) []models.EvidenceRef {
	if text == "" {
		return nil
	}
	chapters := models.ScanChapters(text)
	var refs []models.EvidenceRef
	if len(chapters) == 0 {
		endByte, units := scanRuneWindow(text, 0, 80)
		quote := strings.TrimSpace(text[:endByte])
		return []models.EvidenceRef{{
			EvidenceID: models.NewID(),
			StartUTF16: 0,
			EndUTF16:   units,
			Quote:      quote,
		}}
	}
	bytePos, utf16Pos := 0, 0
	for i, ch := range chapters {
		if i >= 24 {
			break
		}
		if ch.Location < utf16Pos {
			continue
		}
		for bytePos < len(text) && utf16Pos < ch.Location {
			r, width := utf8.DecodeRuneInString(text[bytePos:])
			bytePos += width
			utf16Pos += utf16.RuneLen(r)
		}
		if utf16Pos != ch.Location || bytePos >= len(text) {
			continue
		}
		endByte, units := scanRuneWindow(text, bytePos, 80)
		refs = append(refs, models.EvidenceRef{
			EvidenceID: models.NewID(),
			StartUTF16: ch.Location,
			EndUTF16:   ch.Location + units,
			Quote:      strings.TrimSpace(text[bytePos:endByte]),
		})
	}
	return refs
}

// scanRuneWindow returns the byte end and UTF-16 length of up to limit runes
// starting at bytePos.
func scanRuneWindow(text string, bytePos, limit int) (int, int) {
	units := 0
	for range limit {
		if bytePos >= len(text) {
			break
		}
		r, width := utf8.DecodeRuneInString(text[bytePos:])
		bytePos += width
		units += utf16.RuneLen(r)
	}
	return bytePos, units
}

// ApplyVerifiedPatch merges a VerifiedPatch into world. When applyConflicts is
// false, characters flagged in patch.Conflicts keep their existing fields.
func ApplyVerifiedPatch(world *models.WorldBook, patch models.VerifiedPatch, applyConflicts bool) (addedChars, addedEvents int) {
	options := verifiedMergeOptions{
		conflicts:      verifiedConflictSubjects(patch.Conflicts),
		applyConflicts: applyConflicts,
	}
	addedChars = applyVerifiedCharacters(world, patch.Characters, options)
	addedEvents = applyVerifiedEvents(world, patch.PlotEvents)
	if patch.Imitation != nil && strings.TrimSpace(patch.Imitation.TemplateAppend) != "" {
		world.StyleTemplate = models.AppendWorldText(world.StyleTemplate, patch.Imitation.TemplateAppend)
	}
	return addedChars, addedEvents
}

type verifiedMergeOptions struct {
	conflicts      map[string]bool
	applyConflicts bool
}

func verifiedConflictSubjects(conflicts []models.ConflictCase) map[string]bool {
	subjects := make(map[string]bool, len(conflicts))
	for _, conflict := range conflicts {
		subjects[strings.TrimSpace(conflict.Subject)] = true
	}
	return subjects
}

func applyVerifiedCharacters(
	world *models.WorldBook,
	patches []models.CharacterPatch,
	options verifiedMergeOptions,
) int {
	added := 0
	for _, cp := range patches {
		name := strings.TrimSpace(cp.Name)
		if name == "" {
			continue
		}
		if idx := models.WorldCharacterIndex(world.Characters, name, cp.Aliases); idx >= 0 {
			options.mergeCharacter(&world.Characters[idx], cp)
			continue
		}
		world.Characters = append(world.Characters, newVerifiedCharacter(name, cp))
		added++
	}
	return added
}

func (o verifiedMergeOptions) mergeCharacter(
	existing *models.CharacterCard,
	patch models.CharacterPatch,
) {
	if !o.applyConflicts &&
		(o.conflicts[strings.TrimSpace(patch.Name)] || o.conflicts[strings.TrimSpace(existing.Name)]) {
		return
	}
	existing.Aliases = models.MergeAliases(existing.Aliases, models.AliasesExceptName(patch.Aliases, existing.Name))
	existing.Identity = models.AppendWorldText(existing.Identity, patch.Identity)
	existing.Personality = models.AppendWorldText(existing.Personality, patch.Personality)
	existing.Voice = models.AppendWorldText(existing.Voice, patch.Voice)
	existing.Goals = models.AppendWorldText(existing.Goals, patch.Goals)
	existing.Boundaries = models.AppendWorldText(existing.Boundaries, patch.Boundaries)
	existing.PersonalMemory = models.AppendWorldText(existing.PersonalMemory, patch.PersonalMemory)
	existing.RelationshipAttitudes = models.AppendWorldText(existing.RelationshipAttitudes, patch.RelationshipAttitudes)
	existing.UpdatedAt = models.Now()
}

func newVerifiedCharacter(name string, patch models.CharacterPatch) models.CharacterCard {
	card := models.NewCharacterCard(name)
	card.Aliases = models.AliasesExceptName(patch.Aliases, name)
	card.Identity = patch.Identity
	card.Personality = patch.Personality
	card.Voice = patch.Voice
	card.Goals = patch.Goals
	card.Boundaries = patch.Boundaries
	card.PersonalMemory = patch.PersonalMemory
	card.RelationshipAttitudes = patch.RelationshipAttitudes
	return card
}

func applyVerifiedEvents(world *models.WorldBook, patches []models.PlotEventPatch) int {
	eventByTitle := make(map[string]bool, len(world.Events))
	for _, ev := range world.Events {
		eventByTitle[strings.TrimSpace(ev.Title)] = true
	}
	added := 0
	for _, ep := range patches {
		title := strings.TrimSpace(ep.Title)
		if title == "" || eventByTitle[title] {
			continue
		}
		eventByTitle[title] = true
		ev := models.NewEventCard(title)
		ev.Scene = ep.Scene
		ev.Characters = slices.Clone(ep.Characters)
		ev.Cause = ep.Cause
		ev.Development = ep.Development
		ev.Consequence = ep.Consequence
		world.Events = append(world.Events, ev)
		added++
	}
	return added
}
