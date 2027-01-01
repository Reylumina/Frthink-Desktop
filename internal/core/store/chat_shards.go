package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"frthink/internal/core/models"
)

const (
	chatShardsDirName  = "chat"
	chatManifestName   = "manifest.json"
	chatShardPrefix    = "page-"
	chatShardSuffix    = ".json"
	chatMismatchErrMsg = "聊天记录引用与消息分片不一致"
)

// chatShardManifest records per-shard content hashes so incremental appends
// only re-encrypt and rewrite the modified tail shard.
type chatShardManifest struct {
	PageSize    int      `json:"pageSize"`
	ShardCount  int      `json:"shardCount"`
	ShardHashes []string `json:"shardHashes,omitzero"`
}

func (s *Store) chatShardsDir(projectID string) (string, error) {
	dir, err := s.projectDir(projectID)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, chatShardsDirName), nil
}

func (s *Store) chatShardPath(projectID string, index int) (string, error) {
	dir, err := s.chatShardsDir(projectID)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, fmt.Sprintf("%s%04d%s", chatShardPrefix, index, chatShardSuffix)), nil
}

func (s *Store) chatManifestPath(projectID string) (string, error) {
	dir, err := s.chatShardsDir(projectID)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, chatManifestName), nil
}

// HasChatShards reports whether any chat shard file exists for projectID.
func (s *Store) HasChatShards(projectID string) bool {
	dir, err := s.chatShardsDir(projectID)
	if err != nil {
		return false
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasPrefix(entry.Name(), chatShardPrefix) && strings.HasSuffix(entry.Name(), chatShardSuffix) {
			return true
		}
	}
	return false
}

func (s *Store) loadChatManifest(projectID string) (*chatShardManifest, error) {
	path, err := s.chatManifestPath(projectID)
	if err != nil {
		return nil, err
	}
	data, exists, err := s.readEncryptedFile(path)
	if err != nil {
		return nil, fmt.Errorf("%w: 聊天 manifest 读取失败: %v", ErrCorrupted, err)
	}
	if !exists {
		return nil, nil
	}
	var manifest chatShardManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("%w: 聊天 manifest 损坏: %v", ErrCorrupted, err)
	}
	if manifest.PageSize <= 0 || manifest.ShardCount < 0 || len(manifest.ShardHashes) != manifest.ShardCount {
		return nil, fmt.Errorf("%w: 聊天 manifest 元信息不一致", ErrCorrupted)
	}
	return &manifest, nil
}

// SaveChatShards splits messages into encrypted page-NNNN.json shards under
// <projectDir>/chat/. Unchanged shards (matched by content hash and pageSize
// in manifest.json) are skipped so appending a message only rewrites the tail
// shard. Stale trailing shards left from a larger previous save are removed.
func (s *Store) SaveChatShards(projectID string, messages []models.ChatMessage, pageSize int) (models.ProjectChatRef, error) {
	dir, err := s.chatShardsDir(projectID)
	if err != nil {
		return models.ProjectChatRef{}, err
	}
	pageSize = normalizeChatPageSize(pageSize)

	if len(messages) == 0 {
		if err := s.ClearChatShards(projectID); err != nil {
			return models.ProjectChatRef{}, err
		}
		return models.ProjectChatRef{
			SchemaVersion: models.CurrentChatRefSchemaVersion,
			Migrated:      true,
			PageSize:      pageSize,
		}, nil
	}

	oldManifest, err := s.loadChatManifest(projectID)
	if err != nil {
		return models.ProjectChatRef{}, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return models.ProjectChatRef{}, err
	}

	shardHashes, totalVersions, err := s.writeChatShards(projectID, messages, pageSize, oldManifest)
	if err != nil {
		return models.ProjectChatRef{}, err
	}
	if err := s.writeChatShardManifest(projectID, pageSize, shardHashes); err != nil {
		return models.ProjectChatRef{}, err
	}
	if err := removeStaleChatShards(dir, len(shardHashes)); err != nil {
		return models.ProjectChatRef{}, err
	}

	last := messages[len(messages)-1]
	return models.ProjectChatRef{
		SchemaVersion:   models.CurrentChatRefSchemaVersion,
		Migrated:        true,
		PageSize:        pageSize,
		TotalMessages:   len(messages),
		VisibleMessages: len(messages),
		TotalVersions:   totalVersions,
		ShardCount:      len(shardHashes),
		LatestMessageID: last.ID,
		LatestVersionID: chatLatestVersionID(last),
	}, nil
}

func normalizeChatPageSize(pageSize int) int {
	if pageSize <= 0 {
		return models.DefaultChatShardSize
	}
	return pageSize
}

func (s *Store) writeChatShards(
	projectID string,
	messages []models.ChatMessage,
	pageSize int,
	oldManifest *chatShardManifest,
) ([]string, int, error) {
	shardHashes := make([]string, 0, (len(messages)+pageSize-1)/pageSize)
	totalVersions := 0
	for chunk := range slices.Chunk(messages, pageSize) {
		index := len(shardHashes)
		totalVersions += countChatVersions(chunk)
		data, err := json.Marshal(chunk)
		if err != nil {
			return nil, 0, err
		}
		hash := chatChunkHash(data)
		shardHashes = append(shardHashes, hash)
		if err := s.writeChatShardIfChanged(projectID, index, data, hash, pageSize, oldManifest); err != nil {
			return nil, 0, err
		}
	}
	return shardHashes, totalVersions, nil
}

func countChatVersions(chunk []models.ChatMessage) int {
	total := 0
	for i := range chunk {
		total += len(chunk[i].Variants)
	}
	return total
}

func (s *Store) writeChatShardIfChanged(
	projectID string,
	index int,
	data []byte,
	hash string,
	pageSize int,
	oldManifest *chatShardManifest,
) error {
	shardPath, err := s.chatShardPath(projectID, index)
	if err != nil {
		return err
	}
	unchanged := oldManifest != nil &&
		oldManifest.PageSize == pageSize &&
		index < len(oldManifest.ShardHashes) &&
		oldManifest.ShardHashes[index] == hash
	if unchanged {
		if _, statErr := os.Stat(shardPath); statErr == nil {
			return nil
		}
	}
	return s.writeEncryptedFile(shardPath, data)
}

func (s *Store) writeChatShardManifest(projectID string, pageSize int, shardHashes []string) error {
	manifest := chatShardManifest{
		PageSize:    pageSize,
		ShardCount:  len(shardHashes),
		ShardHashes: shardHashes,
	}
	manifestData, err := json.Marshal(manifest)
	if err != nil {
		return err
	}
	manifestPath, err := s.chatManifestPath(projectID)
	if err != nil {
		return err
	}
	return s.writeEncryptedFile(manifestPath, manifestData)
}

// LoadChatShards reads and decrypts all chat shards referenced by ref in order.
// Any missing, corrupted, or inconsistent shard returns a wrapped ErrCorrupted
// without modifying or deleting the original files on disk.
func (s *Store) LoadChatShards(projectID string, ref models.ProjectChatRef) ([]models.ChatMessage, error) {
	ref.Normalize()
	if err := validateChatRef(ref); err != nil {
		return nil, err
	}
	manifest, err := s.loadCheckedChatManifest(projectID, ref)
	if err != nil {
		return nil, err
	}
	// Legacy chat shards written before manifest support stay readable, but
	// they are deliberately left unverified rather than treated as verified.
	legacyUnverified := manifest == nil
	messages := make([]models.ChatMessage, 0, ref.TotalMessages)
	for index := range ref.ShardCount {
		chunk, err := s.loadChatShardMessages(projectID, index, legacyUnverified, manifest)
		if err != nil {
			return nil, err
		}
		messages = append(messages, chunk...)
	}
	if err := validateLoadedChatShards(ref, messages); err != nil {
		return nil, err
	}
	return messages, nil
}

func validateChatRef(ref models.ProjectChatRef) error {
	if ref.ShardCount < 0 || ref.TotalMessages < 0 {
		return fmt.Errorf("%w: %s", ErrCorrupted, chatMismatchErrMsg)
	}
	if ref.TotalMessages > 0 && ref.ShardCount == 0 {
		return fmt.Errorf("%w: %s: 缺少分片", ErrCorrupted, chatMismatchErrMsg)
	}
	return nil
}

func (s *Store) loadCheckedChatManifest(projectID string, ref models.ProjectChatRef) (*chatShardManifest, error) {
	manifest, err := s.loadChatManifest(projectID)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %v", ErrCorrupted, chatMismatchErrMsg, err)
	}
	if manifest == nil {
		return nil, nil
	}
	if manifest.PageSize != ref.PageSize {
		return nil, fmt.Errorf("%w: %s: manifest PageSize %d 与引用 %d 不一致", ErrCorrupted, chatMismatchErrMsg, manifest.PageSize, ref.PageSize)
	}
	if manifest.ShardCount != ref.ShardCount {
		return nil, fmt.Errorf("%w: %s: manifest ShardCount %d 与引用 %d 不一致", ErrCorrupted, chatMismatchErrMsg, manifest.ShardCount, ref.ShardCount)
	}
	return manifest, nil
}

func (s *Store) loadChatShardMessages(
	projectID string,
	index int,
	legacyUnverified bool,
	manifest *chatShardManifest,
) ([]models.ChatMessage, error) {
	shardPath, err := s.chatShardPath(projectID, index)
	if err != nil {
		return nil, err
	}
	data, exists, err := s.readEncryptedFile(shardPath)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: 分片 %d 读取失败: %v", ErrCorrupted, chatMismatchErrMsg, index, err)
	}
	if !exists {
		return nil, fmt.Errorf("%w: %s: 分片 %d 缺失", ErrCorrupted, chatMismatchErrMsg, index)
	}
	if !legacyUnverified && chatChunkHash(data) != manifest.ShardHashes[index] {
		return nil, fmt.Errorf("%w: %s: 分片 %d 内容哈希不匹配", ErrCorrupted, chatMismatchErrMsg, index)
	}
	var chunk []models.ChatMessage
	if err := json.Unmarshal(data, &chunk); err != nil {
		return nil, fmt.Errorf("%w: %s: 分片 %d 格式损坏: %v", ErrCorrupted, chatMismatchErrMsg, index, err)
	}
	for i := range chunk {
		if chunk[i].ContextMode == "" {
			chunk[i].ContextMode = models.MessageContextNormal
		}
	}
	return chunk, nil
}

func validateLoadedChatShards(ref models.ProjectChatRef, messages []models.ChatMessage) error {
	if len(messages) != ref.TotalMessages {
		return fmt.Errorf("%w: %s: 期望 %d 条，实际 %d 条", ErrCorrupted, chatMismatchErrMsg, ref.TotalMessages, len(messages))
	}
	if ref.LatestMessageID != "" {
		if len(messages) == 0 || messages[len(messages)-1].ID != ref.LatestMessageID {
			return fmt.Errorf("%w: %s: 最新消息 ID 不匹配", ErrCorrupted, chatMismatchErrMsg)
		}
	}
	if ref.LatestVersionID != "" {
		if len(messages) == 0 || chatLatestVersionID(messages[len(messages)-1]) != ref.LatestVersionID {
			return fmt.Errorf("%w: %s: 最新版本 ID 不匹配", ErrCorrupted, chatMismatchErrMsg)
		}
	}
	return nil
}

// ClearChatShards removes all chat shard files and the shard manifest for
// projectID. A missing chat directory is not an error.
func (s *Store) ClearChatShards(projectID string) error {
	dir, err := s.chatShardsDir(projectID)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(dir); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func removeStaleChatShards(dir string, keepCount int) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasPrefix(name, chatShardPrefix) || !strings.HasSuffix(name, chatShardSuffix) {
			continue
		}
		num := strings.TrimSuffix(strings.TrimPrefix(name, chatShardPrefix), chatShardSuffix)
		idx, err := strconv.Atoi(num)
		if err != nil || idx < keepCount {
			continue
		}
		if err := os.Remove(filepath.Join(dir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func chatChunkHash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func chatLatestVersionID(last models.ChatMessage) string {
	if len(last.Variants) == 0 {
		return last.ID
	}
	return fmt.Sprintf("%s:%d", last.ID, last.SelectedVariant)
}
