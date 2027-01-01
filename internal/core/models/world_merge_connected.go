package models

import (
	"slices"
	"strings"
)

// characterDSU is the union-find over card positions used to collapse
// transitive name and alias overlaps while keeping the smallest index root.
type characterDSU struct {
	parent []int
}

func newCharacterDSU(size int) *characterDSU {
	parent := make([]int, size)
	for i := range parent {
		parent[i] = i
	}
	return &characterDSU{parent: parent}
}

func (d *characterDSU) find(x int) int {
	for d.parent[x] != x {
		d.parent[x] = d.parent[d.parent[x]]
		x = d.parent[x]
	}
	return x
}

func (d *characterDSU) union(a, b int) {
	ra, rb := d.find(a), d.find(b)
	if ra == rb {
		return
	}
	if ra < rb {
		d.parent[rb] = ra
	} else {
		d.parent[ra] = rb
	}
}

// characterOwnerIndex maps normalized names and aliases to their first owner
// and unions later cards that claim the same key.
type characterOwnerIndex struct {
	owner map[string]int
	dsu   *characterDSU
}

func newCharacterOwnerIndex(cardCount int, dsu *characterDSU) *characterOwnerIndex {
	return &characterOwnerIndex{owner: make(map[string]int, cardCount*2), dsu: dsu}
}

func (idx *characterOwnerIndex) claim(name string, cardIndex int) {
	key := NormalizeEntityName(name)
	if key == "" {
		return
	}
	if first, exists := idx.owner[key]; exists {
		idx.dsu.union(first, cardIndex)
		return
	}
	idx.owner[key] = cardIndex
}

// MergeConnectedCharacters merges cards whose normalized Name or Aliases form
// transitive overlaps (e.g. {A}, {B}, {A,B}) into a single card using
// union-find, preserving primary order and unioning aliases, traits, memories,
// voice samples, and custom entries.
func MergeConnectedCharacters(cards []CharacterCard) []CharacterCard {
	if len(cards) < 2 {
		return slices.Clone(cards)
	}
	dsu := newCharacterDSU(len(cards))
	owners := newCharacterOwnerIndex(len(cards), dsu)
	for i, card := range cards {
		owners.claim(card.Name, i)
		for _, alias := range card.Aliases {
			owners.claim(alias, i)
		}
	}
	out := make([]CharacterCard, 0, len(cards))
	rootToOut := make(map[int]int, len(cards))
	for i, src := range cards {
		root := dsu.find(i)
		if outIdx, exists := rootToOut[root]; exists {
			mergeConnectedCharacter(&out[outIdx], src)
			continue
		}
		rootToOut[root] = len(out)
		out = append(out, cloneConnectedCharacter(src))
	}
	return out
}

func cloneConnectedCharacter(src CharacterCard) CharacterCard {
	copied := src
	copied.Aliases = CleanAliases(AliasesExceptName(src.Aliases, src.Name))
	copied.VoiceSamples = slices.Clone(src.VoiceSamples)
	copied.Memories = slices.Clone(src.Memories)
	copied.CustomEntries = slices.Clone(src.CustomEntries)
	return copied
}

func mergeConnectedCharacter(dst *CharacterCard, src CharacterCard) {
	mergeConnectedIdentity(dst, src)
	cardProse(src).each(dst, appendWorldTextField)
	mergeConnectedVoiceSamples(dst, src.VoiceSamples)
	mergeConnectedMemories(dst, src.Memories)
	mergeConnectedCustomEntries(dst, src.CustomEntries)
}

func mergeConnectedIdentity(dst *CharacterCard, src CharacterCard) {
	if src.Name != "" && NormalizeEntityName(src.Name) != NormalizeEntityName(dst.Name) {
		dst.Aliases = MergeAliases(dst.Aliases, []string{src.Name})
	}
	dst.Aliases = MergeAliases(dst.Aliases, AliasesExceptName(CleanAliases(src.Aliases), dst.Name))
}

func mergeConnectedVoiceSamples(dst *CharacterCard, samples []string) {
	for _, sample := range samples {
		s := strings.TrimSpace(sample)
		if s != "" && !slices.Contains(dst.VoiceSamples, s) {
			dst.VoiceSamples = append(dst.VoiceSamples, s)
		}
	}
}

func mergeConnectedMemories(dst *CharacterCard, memories []CharacterMemory) {
	for _, mem := range memories {
		if !slices.ContainsFunc(dst.Memories, func(existing CharacterMemory) bool {
			return strings.TrimSpace(existing.Content) == strings.TrimSpace(mem.Content)
		}) {
			dst.Memories = append(dst.Memories, mem)
		}
	}
}

func mergeConnectedCustomEntries(dst *CharacterCard, entries []CharacterCardCustomEntry) {
	for _, entry := range entries {
		if !slices.ContainsFunc(dst.CustomEntries, func(existing CharacterCardCustomEntry) bool {
			return strings.TrimSpace(existing.Title) == strings.TrimSpace(entry.Title) &&
				strings.TrimSpace(existing.Body) == strings.TrimSpace(entry.Body)
		}) {
			dst.CustomEntries = append(dst.CustomEntries, entry)
		}
	}
}
