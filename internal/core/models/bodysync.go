package models

// BodyLockSnapshot marks a locked range of the authoritative manuscript.
type BodyLockSnapshot struct {
	ID    string `json:"id"`
	Start int    `json:"start"`
	End   int    `json:"end"`
}

// OfflineBodyLock records a device-owned range lock created while offline.
type OfflineBodyLock struct {
	ID          string `json:"id"`
	Start       int    `json:"start"`
	End         int    `json:"end"`
	DeviceID    string `json:"deviceId"`
	OperationID string `json:"operationId"`
}

// BodySyncOperation represents one text replacement operation against a base version.
type BodySyncOperation struct {
	ID          string `json:"id"`
	DeviceID    string `json:"deviceId"`
	BaseVersion int    `json:"baseVersion"`
	Start       int    `json:"start"`
	End         int    `json:"end"`
	Replacement string `json:"replacement"`
}

// BodyConflictBranch preserves a conflicting version without overwriting either side.
type BodyConflictBranch struct {
	Version int    `json:"version"`
	Text    string `json:"text"`
}

// BodyRecoveryPoint captures base, local, and remote text when a sync conflict occurs.
type BodyRecoveryPoint struct {
	BaseVersion int                 `json:"baseVersion"`
	BaseText    string              `json:"baseText"`
	LocalText   string              `json:"localText"`
	Remote      *BodyConflictBranch `json:"remote,omitempty"`
}

// BodySyncSession tracks the synchronization state between a client and PC Core.
type BodySyncSession struct {
	CoreIdentity   string              `json:"coreIdentity"`
	ProjectID      string              `json:"projectId"`
	DocumentID     string              `json:"documentId"`
	BaseVersion    int                 `json:"baseVersion"`
	BaseText       string              `json:"baseText"`
	LocalText      string              `json:"localText"`
	Pending        []BodySyncOperation `json:"pending,omitempty"`
	Conflict       bool                `json:"conflict"`
	Deleted        bool                `json:"deleted"`
	RemoteConflict *BodyConflictBranch `json:"remoteConflict,omitempty"`
	Recovery       *BodyRecoveryPoint  `json:"recovery,omitempty"`
	Creation       int64               `json:"creation"`
	PendingLocks   []OfflineBodyLock   `json:"pendingLocks,omitempty"`
	LockSyncError  string              `json:"lockSyncError,omitempty"`
}

// IncrementalDraftDelta records a single local editor change before full payload save.
type IncrementalDraftDelta struct {
	ID        string `json:"id"`
	Seq       int64  `json:"seq"`
	Start     int    `json:"start"`
	End       int    `json:"end"`
	Text      string `json:"text"`
	Timestamp int64  `json:"timestamp"`
}

// IncrementalDraftJournal persists unmerged editor deltas for crash/conflict recovery.
type IncrementalDraftJournal struct {
	ProjectID   string                  `json:"projectId"`
	BaseVersion int                     `json:"baseVersion"`
	BaseHash    string                  `json:"baseHash"`
	Deltas      []IncrementalDraftDelta `json:"deltas,omitempty"`
	UpdatedAt   int64                   `json:"updatedAt"`
}
