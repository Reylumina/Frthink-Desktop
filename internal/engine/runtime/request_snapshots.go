package runtime

import "frthink/internal/core/models"

// SnapshotLimit is the request-snapshot count cap, and SnapshotTokenBudget is
// the size cap that keeps thirty large prompts from making the payload
// expensive to encrypt on every save.
const (
	SnapshotLimit       = 30
	SnapshotTokenBudget = 200_000
)

// RecordRequestSnapshot appends snapshot to payload and trims older records to
// stay within the snapshot count and token caps.
func RecordRequestSnapshot(payload *models.ProjectPayload, snapshot models.RequestSnapshot) {
	if payload == nil {
		return
	}
	payload.RequestSnapshots = append(payload.RequestSnapshots, snapshot)
	TrimRequestSnapshots(payload)
}

// TrimRequestSnapshots keeps the newest snapshots within both caps and always
// keeps one.
func TrimRequestSnapshots(payload *models.ProjectPayload) {
	if payload == nil {
		return
	}
	total := 0
	for _, snapshot := range payload.RequestSnapshots {
		total += snapshot.EstimatedInputTokens
	}
	drop := 0
	for len(payload.RequestSnapshots)-drop > SnapshotLimit ||
		(total > SnapshotTokenBudget && len(payload.RequestSnapshots)-drop > 1) {
		total -= payload.RequestSnapshots[drop].EstimatedInputTokens
		drop++
	}
	if drop == 0 {
		return
	}
	// Reslicing past the dropped entries would leave their prompt strings
	// reachable through the backing array. Shift and clear them so the trimmed
	// history is actually collectable before the next save.
	oldLen := len(payload.RequestSnapshots)
	newLen := oldLen - drop
	copy(payload.RequestSnapshots, payload.RequestSnapshots[drop:])
	clear(payload.RequestSnapshots[newLen:oldLen])
	payload.RequestSnapshots = payload.RequestSnapshots[:newLen]
}

// DeleteRequestSnapshots drops the records matching ids and reports whether any
// record was removed.
func DeleteRequestSnapshots(payload *models.ProjectPayload, ids []string) bool {
	if payload == nil || len(ids) == 0 || len(payload.RequestSnapshots) == 0 {
		return false
	}
	drop := make(map[string]bool, len(ids))
	for _, id := range ids {
		drop[id] = true
	}
	kept := make([]models.RequestSnapshot, 0, len(payload.RequestSnapshots))
	removed := false
	for _, snapshot := range payload.RequestSnapshots {
		if drop[snapshot.ID] {
			removed = true
			continue
		}
		kept = append(kept, snapshot)
	}
	if !removed {
		return false
	}
	payload.RequestSnapshots = kept
	return true
}

// ClearRequestSnapshots drops the whole audit log and reports whether any
// record existed.
func ClearRequestSnapshots(payload *models.ProjectPayload) bool {
	if payload == nil || len(payload.RequestSnapshots) == 0 {
		return false
	}
	payload.RequestSnapshots = []models.RequestSnapshot{}
	return true
}
