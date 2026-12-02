package app

import (
	"frthink/internal/core/models"
)

// requestSnapshotLimit is the count cap iOS uses, and requestSnapshotTokenBudget the
// size cap it added after observing that thirty large prompts alone made the payload
// expensive to encrypt on every save.
const (
	requestSnapshotLimit       = 30
	requestSnapshotTokenBudget = 200_000
)

// trimRequestSnapshots keeps the newest snapshots within both caps and always keeps one,
// which is the rule iOS applies in trimRequestSnapshots.
func trimRequestSnapshots(payload *models.ProjectPayload) {
	total := 0
	for _, snapshot := range payload.RequestSnapshots {
		total += snapshot.EstimatedInputTokens
	}
	for len(payload.RequestSnapshots) > requestSnapshotLimit ||
		(total > requestSnapshotTokenBudget && len(payload.RequestSnapshots) > 1) {
		total -= payload.RequestSnapshots[0].EstimatedInputTokens
		payload.RequestSnapshots = payload.RequestSnapshots[1:]
	}
}

// deleteRequestSnapshots drops the records the author selected. Only the audit log
// changes; later requests are not affected.
func (s *Session) deleteRequestSnapshots(a *App, ids []string) {
	if len(ids) == 0 {
		return
	}
	drop := make(map[string]bool, len(ids))
	for _, id := range ids {
		drop[id] = true
	}
	kept := make([]models.RequestSnapshot, 0, len(s.Payload.RequestSnapshots))
	for _, snapshot := range s.Payload.RequestSnapshots {
		if !drop[snapshot.ID] {
			kept = append(kept, snapshot)
		}
	}
	s.Payload.RequestSnapshots = kept
	s.scheduleSave(a)
}

// clearRequestSnapshots drops the whole audit log, which iOS offers as 清空记录.
func (s *Session) clearRequestSnapshots(a *App) {
	if len(s.Payload.RequestSnapshots) == 0 {
		return
	}
	s.Payload.RequestSnapshots = []models.RequestSnapshot{}
	s.scheduleSave(a)
}
