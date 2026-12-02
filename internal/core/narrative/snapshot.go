package narrative

import (
	"sort"

	"frthink/internal/core/models"
)

// SnapshotDelta turns a materialized state into one delta that reconstructs
// it from an empty root. It is used to seed a story graph when a workspace
// predates graph persistence.
func SnapshotDelta(state MaterializedNarrativeState) PlotNodeDelta {
	delta := PlotNodeDelta{
		DirectiveAdds:          append([]AuthorDirective(nil), state.DirectiveLedger.Directives...),
		EntityPageReplacements: make([]EntityPage, 0, len(state.EntityPages)),
		EpistemicBeliefs:       make([]EpistemicBelief, 0, len(state.EpistemicBeliefs)),
	}
	for _, page := range state.EntityPages {
		delta.EntityPageReplacements = append(delta.EntityPageReplacements, page)
	}
	facts := make([]WorldFactEvent, 0, len(state.ActiveFacts))
	for _, fact := range state.ActiveFacts {
		facts = append(facts, fact)
	}
	sort.SliceStable(facts, func(i, j int) bool {
		if facts[i].EntityID != facts[j].EntityID {
			return facts[i].EntityID < facts[j].EntityID
		}
		if facts[i].Attribute != facts[j].Attribute {
			return facts[i].Attribute < facts[j].Attribute
		}
		return facts[i].ID < facts[j].ID
	})
	delta.FactEvents = facts
	for _, belief := range state.EpistemicBeliefs {
		delta.EpistemicBeliefs = append(delta.EpistemicBeliefs, belief)
	}

	threads := make([]ProspectiveThread, 0, len(state.Threads))
	for _, thread := range state.Threads {
		threads = append(threads, thread)
	}
	sort.SliceStable(threads, func(i, j int) bool { return threads[i].ID < threads[j].ID })
	for _, thread := range threads {
		goal := thread.Goal
		cue := thread.ActivationCue
		recurrence := thread.Recurrence
		related := append([]string(nil), thread.RelatedEntityIDs...)
		plant := ProspectiveThreadEvent{
			ID: models.NewID(), ThreadID: thread.ID, Kind: ThreadPlant,
			Goal: &goal, ActivationCue: &cue, Recurrence: &recurrence,
			RelatedEntityIDs: related, IntendedHorizonNodeOffset: thread.IntendedHorizonNodeOffset,
			Authority: AuthorityAuthor, NodeID: thread.PlantedAtNodeID, CreatedAt: thread.UpdatedAt,
		}
		if len(thread.EvidenceAnchors) > 0 {
			anchor := thread.EvidenceAnchors[0]
			plant.EvidenceAnchor = &anchor
		}
		delta.ThreadEvents = append(delta.ThreadEvents, plant)
		var kind ThreadEventKind
		switch thread.State {
		case ThreadReady:
			kind = ThreadPromoteReady
		case ThreadEnacted:
			kind = ThreadMarkEnacted
		case ThreadSatisfied:
			kind = ThreadMarkSatisfied
		case ThreadInvalidated:
			kind = ThreadInvalidate
		}
		if kind != "" {
			delta.ThreadEvents = append(delta.ThreadEvents, ProspectiveThreadEvent{
				ID: models.NewID(), ThreadID: thread.ID, Kind: kind,
				Authority: AuthorityAuthor, NodeID: thread.UpdatedAtNodeID, CreatedAt: thread.UpdatedAt,
			})
		}
	}

	version := state.Pyramid.AnchorIndexVersion
	delta.PyramidPatch = &NarrativePyramidPatch{
		AddedVolumeOneLiners:  append([]string(nil), state.Pyramid.VolumeOneLiners...),
		AddedClosedPlotlines:  append([]string(nil), state.Pyramid.ClosedPlotlines...),
		AddedRecentSceneCards: append([]string(nil), state.Pyramid.RecentSceneCards...),
		AnchorIndexVersion:    &version,
	}
	return delta
}

// Clone returns a value copy with independent maps and slices.
func (s MaterializedNarrativeState) Clone() MaterializedNarrativeState {
	out := s
	out.PathNodeIDs = append([]string(nil), s.PathNodeIDs...)
	out.FactHistory = append([]WorldFactEvent(nil), s.FactHistory...)
	out.ConflictWarnings = append([]StateConflictWarning(nil), s.ConflictWarnings...)
	out.DirectiveLedger.Directives = append([]AuthorDirective(nil), s.DirectiveLedger.Directives...)
	out.EntityPages = make(map[string]EntityPage, len(s.EntityPages))
	for key, page := range s.EntityPages {
		out.EntityPages[key] = page
	}
	out.ActiveFacts = make(map[string]WorldFactEvent, len(s.ActiveFacts))
	for key, fact := range s.ActiveFacts {
		out.ActiveFacts[key] = fact
	}
	out.EpistemicBeliefs = make(map[string]EpistemicBelief, len(s.EpistemicBeliefs))
	for key, belief := range s.EpistemicBeliefs {
		out.EpistemicBeliefs[key] = belief
	}
	out.Threads = make(map[string]ProspectiveThread, len(s.Threads))
	for key, thread := range s.Threads {
		out.Threads[key] = thread
	}
	return out
}
