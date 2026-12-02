package narrative

import (
	"slices"
	"strings"
)

// applyEntityPageRemovals drops merged pages. A page that disappears must not leave
// facts, beliefs or participations pointing at an id nobody can open, so the state is
// cleaned in one pass: the facts and beliefs of the page are dropped here, and the
// caller migrates what should survive to the surviving page in the same delta.
func applyEntityPageRemovals(ids []string, state *MaterializedNarrativeState) {
	if len(ids) == 0 {
		return
	}
	removed := make(map[string]bool, len(ids))
	for _, id := range ids {
		if trimmed := strings.TrimSpace(id); trimmed != "" {
			removed[trimmed] = true
		}
	}
	for id := range removed {
		delete(state.EntityPages, id)
	}
	for slot, fact := range state.ActiveFacts {
		if removed[fact.EntityID] {
			delete(state.ActiveFacts, slot)
		}
	}
	for slot, belief := range state.EpistemicBeliefs {
		if removed[belief.CharacterID] {
			delete(state.EpistemicBeliefs, slot)
		}
	}
	for id, thread := range state.Threads {
		if related := withoutIDs(thread.RelatedEntityIDs, removed); len(related) != len(thread.RelatedEntityIDs) {
			thread.RelatedEntityIDs = related
			state.Threads[id] = thread
		}
	}
	for id, event := range state.EpisodicEvents {
		if participants := withoutIDs(event.ParticipantEntityIDs, removed); len(participants) != len(event.ParticipantEntityIDs) {
			event.ParticipantEntityIDs = participants
			state.EpisodicEvents[id] = event
		}
	}
	if state.ActivePOVCharacterID != nil && removed[*state.ActivePOVCharacterID] {
		state.ActivePOVCharacterID = nil
	}
	warnings := state.ConflictWarnings[:0]
	for _, warning := range state.ConflictWarnings {
		if !removed[warning.EntityID] {
			warnings = append(warnings, warning)
		}
	}
	state.ConflictWarnings = warnings
}

// withoutIDs returns the values that were not removed, keeping the original order. It
// clones first because DeleteFunc compacts in place and the caller's slice belongs to the
// state it came from.
func withoutIDs(values []string, removed map[string]bool) []string {
	return slices.DeleteFunc(slices.Clone(values), func(value string) bool { return removed[value] })
}
