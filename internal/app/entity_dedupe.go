package app

import (
	"context"
	"fmt"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/core/narrative"
)

// dedupeDelta turns merge suggestions into the delta that carries them. The surviving
// page gets the merged record, the page that lost arrives as a removal, and the facts and
// beliefs of the loser are re-emitted against the survivor so the reducer keeps the copy
// with the higher authority when both sides knew something.
func dedupeDelta(state narrative.MaterializedNarrativeState, suggestions []narrative.EntityDedupeSuggestion, now models.Date) (narrative.PlotNodeDelta, int) {
	delta := narrative.PlotNodeDelta{
		EntityPageUpserts:  make([]narrative.EntityPage, 0, len(suggestions)),
		EntityPageRemovals: make([]string, 0, len(suggestions)),
		FactEvents:         make([]narrative.WorldFactEvent, 0, 4),
		EpistemicBeliefs:   make([]narrative.EpistemicBelief, 0, 2),
	}
	gone := make(map[string]bool, len(suggestions))
	merged := 0
	for _, suggestion := range suggestions {
		if gone[suggestion.SourceID] {
			continue
		}
		source, okSource := state.EntityPages[suggestion.SourceID]
		target, okTarget := state.EntityPages[suggestion.TargetID]
		if !okSource || !okTarget || source.Kind != target.Kind || suggestion.SourceID == suggestion.TargetID {
			continue
		}
		page := narrative.MergeEntityPage(target, source, suggestion.CanonicalName, now)
		page.Aliases = narrative.SanitizedAliases(
			append(append([]string(nil), page.Aliases...), suggestion.ExtraAliases...), page.Name,
		)
		delta.EntityPageUpserts = append(delta.EntityPageUpserts, page)
		delta.EntityPageRemovals = append(delta.EntityPageRemovals, suggestion.SourceID)
		gone[suggestion.SourceID] = true
		merged++

		for _, fact := range state.ActiveFacts {
			if fact.EntityID != suggestion.SourceID || fact.IsRetracted {
				continue
			}
			migrated := fact
			migrated.EntityID = suggestion.TargetID
			migrated.NodeID = "dedupe"
			delta.FactEvents = append(delta.FactEvents, migrated)
		}
		for _, belief := range state.EpistemicBeliefs {
			if belief.CharacterID != suggestion.SourceID {
				continue
			}
			migrated := belief
			migrated.CharacterID = suggestion.TargetID
			migrated.UpdatedAtNodeID = "dedupe"
			delta.EpistemicBeliefs = append(delta.EpistemicBeliefs, migrated)
		}
	}
	return delta, merged
}

// dedupeEntitiesAfterSync runs the merge round the extraction round is owed: for each
// kind it asks the model which of this sync's new pages name something the archive
// already holds, then commits the merges as one node per kind so the workspace can be
// replayed and undone. A failed request skips its kind instead of failing the sync,
// because the extraction that just ran is already safe on disk.
func (a *App) dedupeEntitiesAfterSync(ctx context.Context, client llm.Client, provider *models.ProviderSetting, s *Session, run int, candidateIDs []string) int {
	if ctx.Err() != nil || len(candidateIDs) == 0 {
		return 0
	}
	candidates := make(map[string]bool, len(candidateIDs))
	for _, id := range candidateIDs {
		candidates[id] = true
	}
	removedTotal := 0
	for _, kind := range narrative.DedupeKindOrder {
		if ctx.Err() != nil || !a.syncStillCurrent(s, run) {
			return removedTotal
		}
		var payload *narrative.DedupePayload
		a.runOnUI(func() {
			candidatePages := make([]narrative.EntityPage, 0, 8)
			existingPages := make([]narrative.EntityPage, 0, 32)
			for _, page := range sortedEntityPages(s.NarrativeState) {
				if page.Kind != kind {
					continue
				}
				if candidates[page.ID] {
					candidatePages = append(candidatePages, page)
					continue
				}
				existingPages = append(existingPages, page)
			}
			payload = narrative.BuildDedupeMessages(kind, candidatePages, existingPages)
			if payload != nil {
				a.narrativeSyncStatus = "正在核对重复档案：" + narrative.EntityKindLabel(kind)
			}
		})
		if payload == nil {
			continue
		}
		request := llmRequest(provider, payload.Messages)
		raw, err := client.Complete(ctx, request)
		if err != nil {
			continue
		}
		suggestions, err := narrative.ParseDedupeResponse(raw, payload.CandidateIDs, payload.ExistingIDs)
		if err != nil || len(suggestions) == 0 {
			continue
		}
		var merged int
		a.runOnUI(func() {
			if !a.syncStillCurrent(s, run) {
				return
			}
			delta, count := dedupeDelta(s.NarrativeState, suggestions, models.Now())
			if count == 0 {
				return
			}
			parent := s.NarrativeGraph.HeadNodeID
			s.ApplyNarrativeNode(a, narrative.PlotNode{
				ID: models.NewID(), ParentID: &parent, BranchLabel: "合并档案",
				Summary:                  fmt.Sprintf("合并重复档案：%d 条", count),
				SecondaryCausalParentIDs: []string{}, Delta: delta, CreatedAt: models.Now(),
			})
			merged = count
		})
		removedTotal += merged
	}
	return removedTotal
}

// syncStillCurrent reports whether the run that asked for this pass is still the one
// showing, so a stopped or switched sync does not write into another book.
func (a *App) syncStillCurrent(s *Session, run int) bool {
	return a.session == s && a.narrativeSyncRun == run
}
