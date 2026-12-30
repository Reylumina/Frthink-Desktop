package models

// CurrentChatRefSchemaVersion is the sharded chat metadata schema version
// aligned with Android v0.8.405.
const CurrentChatRefSchemaVersion = 1

// DefaultChatShardSize is the number of chat messages stored in one shard.
const DefaultChatShardSize = 200

// ChatInlineThreshold is the maximum number of messages kept inline inside
// payload.json; books exceeding this threshold shard messages under chat/.
const ChatInlineThreshold = 200

// ProjectChatRef tracks encrypted chat shard metadata stored alongside a
// project's payload.json (aligned with Android v0.8.405 ProjectChatRef).
type ProjectChatRef struct {
	SchemaVersion   int    `json:"schemaVersion"`
	Migrated        bool   `json:"migrated"`
	PageSize        int    `json:"pageSize"`
	TotalMessages   int    `json:"totalMessages"`
	VisibleMessages int    `json:"visibleMessages"`
	TotalVersions   int    `json:"totalVersions"`
	DeletedMessages int    `json:"deletedMessages"`
	ShardCount      int    `json:"shardCount"`
	LatestMessageID string `json:"latestMessageId,omitzero"`
	LatestVersionID string `json:"latestVersionId,omitzero"`
	DraftHash       string `json:"draftHash,omitzero"`
}

// Normalize fills default schema version and page size on a ProjectChatRef.
func (r *ProjectChatRef) Normalize() {
	if r.SchemaVersion <= 0 {
		r.SchemaVersion = CurrentChatRefSchemaVersion
	}
	if r.PageSize <= 0 {
		r.PageSize = DefaultChatShardSize
	}
}
