package models

import "strings"

// characterCardLookup indexes live or baseline cards by ID and normalized name
// so snapshot merges can resolve a refresh card in one lookup stage.
type characterCardLookup struct {
	byID   map[string]int
	byName map[string]int
}

func newCharacterCardLookup(cards []CharacterCard) characterCardLookup {
	lookup := characterCardLookup{
		byID:   make(map[string]int, len(cards)),
		byName: make(map[string]int, len(cards)),
	}
	for i, card := range cards {
		if card.ID != "" {
			lookup.byID[card.ID] = i
		}
		if key := normalizedCardNameKey(card.Name); key != "" {
			lookup.byName[key] = i
		}
	}
	return lookup
}

func (l characterCardLookup) find(card CharacterCard) int {
	if card.ID != "" {
		if found, ok := l.byID[card.ID]; ok {
			return found
		}
	}
	if key := normalizedCardNameKey(card.Name); key != "" {
		if found, ok := l.byName[key]; ok {
			return found
		}
	}
	return -1
}

func (l characterCardLookup) add(index int, card CharacterCard) {
	if card.ID != "" {
		l.byID[card.ID] = index
	}
	if key := normalizedCardNameKey(card.Name); key != "" {
		l.byName[key] = index
	}
}

func normalizedCardNameKey(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

type worldSnapshotMerge struct {
	dst      *WorldBook
	live     characterCardLookup
	baseline WorldRefreshBaseline
	base     characterCardLookup
}

// MergeWorldRefreshSnapshot applies extracted world-refresh outputs onto the
// live WorldBook without clobbering concurrent edits to rules, outline, events,
// or newly added characters. Text fields receive only the lines the refresh
// added since baseline, so a card edited while the refresh ran keeps both edits.
func MergeWorldRefreshSnapshot(dst *WorldBook, src WorldBook, baseline WorldRefreshBaseline) {
	if dst == nil {
		return
	}
	merge := worldSnapshotMerge{
		dst:      dst,
		live:     newCharacterCardLookup(dst.Characters),
		baseline: baseline,
		base:     newCharacterCardLookup(baseline.characters),
	}
	for _, card := range src.Characters {
		merge.mergeCharacter(card)
	}
	merge.mergeWorldMetadata(src)
}

func (m *worldSnapshotMerge) mergeCharacter(card CharacterCard) {
	dstIdx := m.live.find(card)
	if dstIdx < 0 {
		// A card the author deleted while the refresh ran stays deleted.
		if m.base.find(card) >= 0 {
			return
		}
		m.dst.Characters = append(m.dst.Characters, card)
		m.live.add(len(m.dst.Characters)-1, card)
		return
	}
	baseIdx := m.base.find(card)
	live := &m.dst.Characters[dstIdx]
	changed := false
	if baseIdx < 0 {
		// A card created by an earlier refresh chunk; merge every line so
		// a same-named card added by the author keeps both sets of facts.
		changed = cardProse(card).each(live, appendWorldTextField) || changed
		live.Aliases = MergeAliases(live.Aliases, AliasesExceptName(CleanAliases(card.Aliases), live.Name))
	} else {
		base := m.baseline.characters[baseIdx]
		changed = cardProse(card).eachDelta(cardProse(base), live, MergeRefreshProse) || changed
		if extra := AliasDelta(base.Aliases, card.Aliases); len(extra) > 0 {
			live.Aliases = MergeAliases(live.Aliases, AliasesExceptName(extra, live.Name))
		}
	}
	if changed {
		live.UpdatedAt = card.UpdatedAt
	}
}

func (m *worldSnapshotMerge) mergeWorldMetadata(src WorldBook) {
	dst := m.dst
	MergeRefreshProse(&dst.StyleNotes, m.baseline.styleNotes, src.StyleNotes)
	MergeRefreshProse(&dst.PlotOutline, m.baseline.plotOutline, src.PlotOutline)
	if strings.TrimSpace(src.StyleTemplate) != "" && dst.StyleTemplate != src.StyleTemplate &&
		dst.StyleTemplate == m.baseline.styleTemplate &&
		strings.HasPrefix(src.StyleTemplate, m.baseline.styleTemplate) {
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
