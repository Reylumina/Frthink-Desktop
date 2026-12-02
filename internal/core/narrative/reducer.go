package narrative

import (
	"fmt"
	"strings"

	"frthink/internal/core/models"
)

// Apply replays one delta onto a state in place. The order matches the Swift
// reducer: directives, entity pages, facts, beliefs, threads, pyramid.
func Apply(delta PlotNodeDelta, nodeID string, state *MaterializedNarrativeState) {
	applyDirectives(delta, nodeID, state)
	applyEntityPageRemovals(delta.EntityPageRemovals, state)
	affected := mergeEntityPages(delta.EntityPageUpserts, state)
	for _, page := range delta.EntityPageReplacements {
		if page.ID == "" {
			continue
		}
		page.Aliases = dedupe(page.Aliases)
		page.HardBoundaries = dedupe(page.HardBoundaries)
		page.ConflictWarnings = dedupe(page.ConflictWarnings)
		state.EntityPages[page.ID] = page
		affected[page.ID] = true
	}
	applyFacts(delta.FactEvents, nodeID, affected, state)
	recomputeFactIDs(affected, state)
	applyBeliefs(delta.EpistemicBeliefs, nodeID, state)
	applyThreads(delta.ThreadEvents, state)
	applyEpisodicEvents(delta.EpisodicEvents, delta.RemovedEpisodicEventIDs, nodeID, state)
	if delta.PyramidPatch != nil {
		applyPyramid(*delta.PyramidPatch, &state.Pyramid)
	}
	state.AtNodeID = nodeID
	state.PathNodeIDs = append(state.PathNodeIDs, nodeID)
}

func applyDirectives(delta PlotNodeDelta, nodeID string, state *MaterializedNarrativeState) {
	for _, directive := range delta.DirectiveAdds {
		rule := strings.TrimSpace(directive.VerbatimRule)
		if rule == "" {
			continue
		}
		if directive.Status == DirectiveActive {
			source := nodeID
			if directive.SourceNodeID != nil && *directive.SourceNodeID != "" {
				source = *directive.SourceNodeID
			}
			created := directive.CreatedAt
			if created.IsZero() {
				created = models.Now()
			}
			state.DirectiveLedger.AppendVerbatim(rule, directive.Scope, &source, directive.ID, created)
		} else if !hasDirective(state.DirectiveLedger.Directives, directive.ID) {
			clean := directive
			clean.VerbatimRule = rule
			state.DirectiveLedger.Directives = append(state.DirectiveLedger.Directives, clean)
		}
	}
	for _, item := range delta.DirectiveSupersedes {
		state.DirectiveLedger.Supersede(item.TargetID, item.Replacement, models.Now())
	}
}

func mergeEntityPages(pages []EntityPage, state *MaterializedNarrativeState) map[string]bool {
	affected := map[string]bool{}
	for _, incoming := range pages {
		if incoming.ID == "" {
			continue
		}
		affected[incoming.ID] = true
		existing, ok := state.EntityPages[incoming.ID]
		if !ok {
			state.EntityPages[incoming.ID] = incoming
			continue
		}
		if strings.TrimSpace(incoming.Name) != "" {
			existing.Name = incoming.Name
		}
		existing.Kind = incoming.Kind
		existing.Aliases = dedupe(append(existing.Aliases, incoming.Aliases...))
		if strings.TrimSpace(incoming.Summary) != "" {
			existing.Summary = incoming.Summary
		}
		if strings.TrimSpace(incoming.Identity) != "" {
			existing.Identity = incoming.Identity
		}
		if strings.TrimSpace(incoming.VoiceProfile) != "" {
			existing.VoiceProfile = incoming.VoiceProfile
		}
		existing.HardBoundaries = dedupe(append(existing.HardBoundaries, incoming.HardBoundaries...))
		existing.ConflictWarnings = dedupe(append(existing.ConflictWarnings, incoming.ConflictWarnings...))
		existing.Enabled = incoming.Enabled
		if incoming.UpdatedAt.After(existing.UpdatedAt.Time) {
			existing.UpdatedAt = incoming.UpdatedAt
		}
		state.EntityPages[incoming.ID] = existing
	}
	return affected
}

func applyFacts(events []WorldFactEvent, nodeID string, affected map[string]bool, state *MaterializedNarrativeState) {
	for _, event := range events {
		if event.EntityID == "" || event.Attribute == "" {
			continue
		}
		state.FactHistory = append(state.FactHistory, event)
		affected[event.EntityID] = true
		ensureEntityPage(event.EntityID, EntityCharacter, state)

		current, hasCurrent := state.ActiveFacts[event.SlotKey()]
		if hasCurrent && event.Authority < current.Authority {
			if event.IsRetracted || event.Value != current.Value {
				attempted := event.Value
				if event.IsRetracted {
					attempted = "<撤回>"
				}
				warning := StateConflictWarning{
					ID: models.NewID(), EntityID: event.EntityID, Attribute: event.Attribute,
					ExistingEventID: current.ID, ExistingAuthority: current.Authority, ExistingValue: current.Value,
					RejectedEventID: event.ID, RejectedAuthority: event.Authority, RejectedValue: attempted,
					NodeID:  nodeID,
					Message: fmt.Sprintf("「%s」保留高权威设定「%s」，已拦截低权威变更为「%s」", event.Attribute, current.Value, attempted),
				}
				recordWarning(warning, event.EntityID, state)
			}
			continue
		}
		if event.IsRetracted {
			delete(state.ActiveFacts, event.SlotKey())
			continue
		}
		accepted := event
		if accepted.SupersedesEvent == nil && hasCurrent {
			previous := current.ID
			accepted.SupersedesEvent = &previous
		}
		state.ActiveFacts[event.SlotKey()] = accepted
	}
}

func recomputeFactIDs(affected map[string]bool, state *MaterializedNarrativeState) {
	for entityID := range affected {
		page, ok := state.EntityPages[entityID]
		if !ok {
			continue
		}
		facts := state.FactsFor(entityID)
		page.CurrentFactIDs = make([]string, 0, len(facts))
		for _, fact := range facts {
			page.CurrentFactIDs = append(page.CurrentFactIDs, fact.ID)
		}
		state.EntityPages[entityID] = page
	}
}

func applyBeliefs(beliefs []EpistemicBelief, nodeID string, state *MaterializedNarrativeState) {
	for _, belief := range beliefs {
		if belief.CharacterID == "" || belief.Topic == "" {
			continue
		}
		ensureEntityPage(belief.CharacterID, EntityCharacter, state)
		if current, ok := state.EpistemicBeliefs[belief.SlotKey()]; ok && belief.Authority < current.Authority {
			if belief.BelievedTruth != current.BelievedTruth || belief.KnowsSecret != current.KnowsSecret {
				recordWarning(StateConflictWarning{
					ID: models.NewID(), EntityID: belief.CharacterID,
					Attribute:       "belief:" + belief.Topic,
					ExistingEventID: current.ID, ExistingAuthority: current.Authority, ExistingValue: current.BelievedTruth,
					RejectedEventID: belief.ID, RejectedAuthority: belief.Authority, RejectedValue: belief.BelievedTruth,
					NodeID:  nodeID,
					Message: fmt.Sprintf("角色认知「%s」保留高权威记录「%s」，已拦截低权威修改", belief.Topic, current.BelievedTruth),
				}, belief.CharacterID, state)
			}
			continue
		}
		state.EpistemicBeliefs[belief.SlotKey()] = belief
	}
}

func applyThreads(events []ProspectiveThreadEvent, state *MaterializedNarrativeState) {
	for _, event := range events {
		if event.ThreadID == "" {
			continue
		}
		switch event.Kind {
		case ThreadPlant:
			existing, ok := state.Threads[event.ThreadID]
			if !ok {
				goal := event.ThreadID
				if event.Goal != nil && strings.TrimSpace(*event.Goal) != "" {
					goal = *event.Goal
				}
				cue := ""
				if event.ActivationCue != nil {
					cue = *event.ActivationCue
				}
				recurrence := RecurrenceOnce
				if event.Recurrence != nil {
					recurrence = *event.Recurrence
				}
				thread := ProspectiveThread{
					ID: event.ThreadID, Goal: goal, ActivationCue: cue, Recurrence: recurrence,
					RelatedEntityIDs:          dedupe(event.RelatedEntityIDs),
					IntendedHorizonNodeOffset: event.IntendedHorizonNodeOffset,
					EvidenceAnchors:           evidenceAnchors(event.EvidenceAnchor),
					State:                     ThreadPending, Authority: event.Authority,
					PlantedAtNodeID: event.NodeID, UpdatedAtNodeID: event.NodeID, UpdatedAt: event.CreatedAt,
				}
				state.Threads[event.ThreadID] = thread
				continue
			}
			if event.Authority < existing.Authority {
				continue
			}
			mergeThread(event, &existing)
			state.Threads[event.ThreadID] = existing
		case ThreadPromoteReady:
			existing, ok := state.Threads[event.ThreadID]
			if !ok {
				continue
			}
			if existing.State.IsTerminal() && event.Authority < AuthorityAuthor {
				continue
			}
			if existing.State == ThreadEnacted && existing.Recurrence == RecurrenceOnce && event.Authority < AuthorityAuthor {
				recordWarning(StateConflictWarning{
					ID: models.NewID(), EntityID: firstEntity(existing),
					Attribute:       "thread:" + existing.ID,
					ExistingEventID: existing.ID, ExistingAuthority: existing.Authority, ExistingValue: string(existing.State),
					RejectedEventID: event.ID, RejectedAuthority: event.Authority, RejectedValue: string(ThreadReady),
					NodeID:  event.NodeID,
					Message: fmt.Sprintf("一次性伏笔「%s」已处于 enacted 锁定态，已阻止重复激活", existing.Goal),
				}, firstEntity(existing), state)
				continue
			}
			if event.Authority < existing.Authority {
				continue
			}
			existing.State = ThreadReady
			mergeThread(event, &existing)
			state.Threads[event.ThreadID] = existing
		case ThreadMarkEnacted:
			existing, ok := state.Threads[event.ThreadID]
			if !ok {
				continue
			}
			if existing.State.IsTerminal() && event.Authority < AuthorityAuthor {
				continue
			}
			if event.Authority < existing.Authority {
				continue
			}
			existing.State = ThreadEnacted
			mergeThread(event, &existing)
			state.Threads[event.ThreadID] = existing
		case ThreadMarkSatisfied, ThreadInvalidate, ThreadUpdateMetadata:
			existing, ok := state.Threads[event.ThreadID]
			if !ok || event.Authority < existing.Authority {
				continue
			}
			switch event.Kind {
			case ThreadMarkSatisfied:
				existing.State = ThreadSatisfied
			case ThreadInvalidate:
				existing.State = ThreadInvalidated
			}
			mergeThread(event, &existing)
			state.Threads[event.ThreadID] = existing
		}
	}
}

func mergeThread(event ProspectiveThreadEvent, thread *ProspectiveThread) {
	if event.Goal != nil && strings.TrimSpace(*event.Goal) != "" {
		thread.Goal = *event.Goal
	}
	if event.ActivationCue != nil && strings.TrimSpace(*event.ActivationCue) != "" {
		thread.ActivationCue = *event.ActivationCue
	}
	if event.Recurrence != nil {
		thread.Recurrence = *event.Recurrence
	}
	thread.RelatedEntityIDs = dedupe(append(thread.RelatedEntityIDs, event.RelatedEntityIDs...))
	if event.IntendedHorizonNodeOffset != nil {
		thread.IntendedHorizonNodeOffset = event.IntendedHorizonNodeOffset
	}
	if event.EvidenceAnchor != nil && !containsAnchor(thread.EvidenceAnchors, *event.EvidenceAnchor) {
		thread.EvidenceAnchors = append(thread.EvidenceAnchors, *event.EvidenceAnchor)
	}
	if event.Authority > thread.Authority {
		thread.Authority = event.Authority
	}
	thread.UpdatedAtNodeID = event.NodeID
	thread.UpdatedAt = event.CreatedAt
}

func applyPyramid(patch NarrativePyramidPatch, pyramid *NarrativePyramid) {
	if patch.ConsumedRecentSceneCards > 0 {
		count := min(patch.ConsumedRecentSceneCards, len(pyramid.RecentSceneCards))
		pyramid.RecentSceneCards = append([]string(nil), pyramid.RecentSceneCards[count:]...)
	}
	if patch.ConsumedClosedPlotlines > 0 {
		count := min(patch.ConsumedClosedPlotlines, len(pyramid.ClosedPlotlines))
		pyramid.ClosedPlotlines = append([]string(nil), pyramid.ClosedPlotlines[count:]...)
	}
	pyramid.VolumeOneLiners = dedupe(append(pyramid.VolumeOneLiners, patch.AddedVolumeOneLiners...))
	pyramid.ClosedPlotlines = dedupe(append(pyramid.ClosedPlotlines, patch.AddedClosedPlotlines...))
	pyramid.RecentSceneCards = dedupe(append(pyramid.RecentSceneCards, patch.AddedRecentSceneCards...))
	if patch.AnchorIndexVersion != nil && *patch.AnchorIndexVersion > pyramid.AnchorIndexVersion {
		pyramid.AnchorIndexVersion = *patch.AnchorIndexVersion
	}
}

func ensureEntityPage(id string, kind EntityKind, state *MaterializedNarrativeState) {
	if _, ok := state.EntityPages[id]; ok {
		return
	}
	state.EntityPages[id] = NewEntityPage(id, kind, id)
}

func recordWarning(warning StateConflictWarning, entityID string, state *MaterializedNarrativeState) {
	state.ConflictWarnings = append(state.ConflictWarnings, warning)
	page, ok := state.EntityPages[entityID]
	if !ok || containsString(page.ConflictWarnings, warning.Message) {
		return
	}
	page.ConflictWarnings = append(page.ConflictWarnings, warning.Message)
	state.EntityPages[entityID] = page
}

func hasDirective(directives []AuthorDirective, id string) bool {
	for _, directive := range directives {
		if directive.ID == id {
			return true
		}
	}
	return false
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func containsAnchor(values []TextSpanAnchor, target TextSpanAnchor) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func evidenceAnchors(anchor *TextSpanAnchor) []TextSpanAnchor {
	if anchor == nil {
		return []TextSpanAnchor{}
	}
	return []TextSpanAnchor{*anchor}
}

func firstEntity(thread ProspectiveThread) string {
	if len(thread.RelatedEntityIDs) > 0 {
		return thread.RelatedEntityIDs[0]
	}
	return thread.ID
}

func dedupe(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, raw := range values {
		value := strings.TrimSpace(raw)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}
