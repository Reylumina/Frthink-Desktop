package store

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"frthink/internal/core/models"
)

func makeTestChatMessages(count int) []models.ChatMessage {
	msgs := make([]models.ChatMessage, count)
	for i := range count {
		role := models.RoleUser
		if i%2 == 1 {
			role = models.RoleAssistant
		}
		msgs[i] = models.ChatMessage{
			ID:              fmt.Sprintf("msg-%04d", i),
			Role:            role,
			Variants:        []string{fmt.Sprintf("消息内容-%04d-夜风穿过空街", i)},
			SelectedVariant: 0,
			CreatedAt:       models.Now(),
			ContextMode:     models.MessageContextNormal,
		}
	}
	msgs[count-1].AddVariant("备用版本")
	return msgs
}

func TestChatShardsRoundTripEncrypted(t *testing.T) {
	st, err := New(t.TempDir(), testCipher(t))
	if err != nil {
		t.Fatal(err)
	}
	project, err := st.CreateProject("聊天分片")
	if err != nil {
		t.Fatal(err)
	}
	messages := makeTestChatMessages(7)
	ref, err := st.SaveChatShards(project.ID, messages, 3)
	if err != nil {
		t.Fatalf("SaveChatShards: %v", err)
	}
	if !ref.Migrated || ref.SchemaVersion != models.CurrentChatRefSchemaVersion {
		t.Fatalf("unexpected ref header: %+v", ref)
	}
	if ref.PageSize != 3 || ref.ShardCount != 3 || ref.TotalMessages != 7 || ref.VisibleMessages != 7 {
		t.Fatalf("unexpected ref counts: %+v", ref)
	}
	if ref.TotalVersions != 8 {
		t.Fatalf("TotalVersions = %d, want 8", ref.TotalVersions)
	}
	if ref.LatestMessageID != messages[6].ID || ref.LatestVersionID != "msg-0006:1" {
		t.Fatalf("unexpected latest IDs: %+v", ref)
	}

	shard0Path, err := st.chatShardPath(project.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(shard0Path)
	if err != nil {
		t.Fatal(err)
	}
	if !IsEncrypted(raw) || bytes.Contains(raw, []byte("夜风穿过空街")) {
		t.Fatal("chat shard is not properly encrypted")
	}

	loaded, err := st.LoadChatShards(project.ID, ref)
	if err != nil {
		t.Fatalf("LoadChatShards: %v", err)
	}
	if len(loaded) != len(messages) {
		t.Fatalf("loaded len = %d, want %d", len(loaded), len(messages))
	}
	for i := range messages {
		if loaded[i].ID != messages[i].ID || loaded[i].Content() != messages[i].Content() {
			t.Fatalf("msg[%d] mismatch: got (%s, %q), want (%s, %q)", i, loaded[i].ID, loaded[i].Content(), messages[i].ID, messages[i].Content())
		}
	}
}

func TestChatShardsIncrementalTailOnlyWrite(t *testing.T) {
	st, err := New(t.TempDir(), testCipher(t))
	if err != nil {
		t.Fatal(err)
	}
	project, err := st.CreateProject("增量分片")
	if err != nil {
		t.Fatal(err)
	}
	messages := makeTestChatMessages(5)
	if _, err := st.SaveChatShards(project.ID, messages, 3); err != nil {
		t.Fatal(err)
	}
	shard0Path, err := st.chatShardPath(project.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	shard1Path, err := st.chatShardPath(project.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	before0, err := os.ReadFile(shard0Path)
	if err != nil {
		t.Fatal(err)
	}
	before1, err := os.ReadFile(shard1Path)
	if err != nil {
		t.Fatal(err)
	}

	messages = append(messages, models.NewChatMessage(models.RoleUser, "新追加的消息"))
	ref, err := st.SaveChatShards(project.ID, messages, 3)
	if err != nil {
		t.Fatal(err)
	}
	after0, err := os.ReadFile(shard0Path)
	if err != nil {
		t.Fatal(err)
	}
	after1, err := os.ReadFile(shard1Path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before0, after0) {
		t.Fatal("unchanged earlier shard was rewritten")
	}
	if bytes.Equal(before1, after1) {
		t.Fatal("modified tail shard kept old ciphertext")
	}

	loaded, err := st.LoadChatShards(project.ID, ref)
	if err != nil || len(loaded) != 6 || loaded[5].Content() != "新追加的消息" {
		t.Fatalf("loaded len=%d err=%v", len(loaded), err)
	}
}

func TestChatShardsShrinkAndClear(t *testing.T) {
	st, err := New(t.TempDir(), testCipher(t))
	if err != nil {
		t.Fatal(err)
	}
	project, err := st.CreateProject("缩减清理")
	if err != nil {
		t.Fatal(err)
	}
	messages := makeTestChatMessages(10)
	if _, err := st.SaveChatShards(project.ID, messages, 3); err != nil {
		t.Fatal(err)
	}
	ref, err := st.SaveChatShards(project.ID, messages[:3], 3)
	if err != nil {
		t.Fatal(err)
	}
	if ref.ShardCount != 1 {
		t.Fatalf("ShardCount = %d, want 1", ref.ShardCount)
	}
	for _, idx := range []int{1, 2, 3} {
		path, _ := st.chatShardPath(project.ID, idx)
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("stale shard %d was not removed", idx)
		}
	}
	if !st.HasChatShards(project.ID) {
		t.Fatal("expected HasChatShards to report true")
	}
	if err := st.ClearChatShards(project.ID); err != nil {
		t.Fatal(err)
	}
	if st.HasChatShards(project.ID) {
		t.Fatal("expected HasChatShards to report false after ClearChatShards")
	}
	// Idempotent when already missing.
	if err := st.ClearChatShards(project.ID); err != nil {
		t.Fatalf("second ClearChatShards failed: %v", err)
	}
}

func TestChatShardsCorruptionAndMismatch(t *testing.T) {
	st, err := New(t.TempDir(), testCipher(t))
	if err != nil {
		t.Fatal(err)
	}
	project, err := st.CreateProject("分片校验")
	if err != nil {
		t.Fatal(err)
	}
	messages := makeTestChatMessages(6)
	ref, err := st.SaveChatShards(project.ID, messages, 3)
	if err != nil {
		t.Fatal(err)
	}

	// Count mismatch.
	badCount := ref
	badCount.TotalMessages = 99
	if _, err := st.LoadChatShards(project.ID, badCount); !errors.Is(err, ErrCorrupted) || !strings.Contains(err.Error(), chatMismatchErrMsg) {
		t.Fatalf("count mismatch err = %v, want ErrCorrupted mismatch", err)
	}

	// Latest message ID mismatch.
	badLatest := ref
	badLatest.LatestMessageID = "msg-wrong"
	if _, err := st.LoadChatShards(project.ID, badLatest); !errors.Is(err, ErrCorrupted) || !strings.Contains(err.Error(), chatMismatchErrMsg) {
		t.Fatalf("latest mismatch err = %v, want ErrCorrupted mismatch", err)
	}

	// Corrupt shard bytes must return ErrCorrupted without deleting the shard.
	shard1Path, err := st.chatShardPath(project.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	origBytes, err := os.ReadFile(shard1Path)
	if err != nil {
		t.Fatal(err)
	}
	corrupted := append([]byte(nil), origBytes...)
	corrupted[len(corrupted)-1] ^= 0xFF
	if err := os.WriteFile(shard1Path, corrupted, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := st.LoadChatShards(project.ID, ref); !errors.Is(err, ErrCorrupted) || !strings.Contains(err.Error(), chatMismatchErrMsg) {
		t.Fatalf("corrupt shard err = %v, want ErrCorrupted mismatch", err)
	}
	if _, err := os.Stat(shard1Path); err != nil {
		t.Fatalf("corrupt shard file should be preserved, stat err = %v", err)
	}

	// Missing shard returns ErrCorrupted without removing remaining shards.
	if err := os.Remove(shard1Path); err != nil {
		t.Fatal(err)
	}
	if _, err := st.LoadChatShards(project.ID, ref); !errors.Is(err, ErrCorrupted) || !strings.Contains(err.Error(), chatMismatchErrMsg) {
		t.Fatalf("missing shard err = %v, want ErrCorrupted mismatch", err)
	}
	shard0Path := filepath.Join(st.ProjectDir(project.ID), "chat", "page-0000.json")
	if _, err := os.Stat(shard0Path); err != nil {
		t.Fatalf("intact shard 0 should be preserved, stat err = %v", err)
	}
}
