package workspace

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"frthink/internal/core/archive"
	"frthink/internal/core/models"
	"frthink/internal/core/store"
)

func TestOpenBookMissingPayload(t *testing.T) {
	ws, st := newTestService(t)
	project, err := st.CreateProject("Missing")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	if err := os.Remove(filepath.Join(st.ProjectDir(project.ID), "payload.json")); err != nil {
		t.Fatalf("Remove payload: %v", err)
	}

	res := ws.OpenBook(project)
	if res.Failed == nil || !strings.Contains(res.Failed.Error(), "payload.json 不存在") {
		t.Fatalf("Failed = %v, want payload.json 不存在", res.Failed)
	}
}

func TestOpenBookInlineAndDraftRecovery(t *testing.T) {
	ws, st := newTestService(t)
	project, err := st.CreateProject("Inline")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	payload, err := st.LoadPayload(project.ID)
	if err != nil {
		t.Fatalf("LoadPayload: %v", err)
	}
	payload.Manuscript = "灯亮着，风从窗缝里进来。"
	if err := st.SavePayload(project.ID, payload); err != nil {
		t.Fatalf("SavePayload: %v", err)
	}
	if err := st.SaveSource(project.ID, "The lamp was on."); err != nil {
		t.Fatalf("SaveSource: %v", err)
	}

	res := ws.OpenBook(project)
	if res.Failed != nil {
		t.Fatalf("Failed = %v", res.Failed)
	}
	if res.Window != nil {
		t.Fatalf("expected inline book (Window == nil), got %+v", res.Window)
	}
	if res.Payload.Manuscript != "灯亮着，风从窗缝里进来。" {
		t.Fatalf("Manuscript = %q", res.Payload.Manuscript)
	}
	if res.Source != "The lamp was on." || res.SourceErr != nil {
		t.Fatalf("Source = %q, err = %v", res.Source, res.SourceErr)
	}

	journal := models.IncrementalDraftJournal{
		ProjectID:   project.ID,
		BaseVersion: project.Revision,
		Deltas:      []models.IncrementalDraftDelta{{Start: 0, Text: "恢复的正文"}},
	}
	if err := st.SaveDraftJournal(journal); err != nil {
		t.Fatalf("SaveDraftJournal: %v", err)
	}
	res = ws.OpenBook(project)
	if !res.DraftRecovered || res.Payload.Manuscript != "恢复的正文" {
		t.Fatalf("DraftRecovered=%v Manuscript=%q", res.DraftRecovered, res.Payload.Manuscript)
	}
}

func TestOpenBookPagedAndTailMismatch(t *testing.T) {
	ws, st := newTestService(t)
	project, err := st.CreateProject("Paged")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	longText := "第一章 开始\n" + strings.Repeat("甲", BodyPageSize*2+120) + "\n第二章 结束\n尾声。"
	chapters := models.ScanChapters(longText)
	if err := st.SaveBody(project.ID, longText, chapters); err != nil {
		t.Fatalf("SaveBody: %v", err)
	}
	payload := models.NewProjectPayload()
	payload.Chapters = chapters
	if err := st.SavePayload(project.ID, payload); err != nil {
		t.Fatalf("SavePayload: %v", err)
	}

	res := ws.OpenBook(project)
	if res.Failed != nil || res.BodyError != "" {
		t.Fatalf("Failed=%v BodyError=%q", res.Failed, res.BodyError)
	}
	if res.Window == nil {
		t.Fatal("expected paged Window, got nil")
	}
	if res.Window.TotalCharacterCount != utf8.RuneCountInString(longText) {
		t.Fatalf("TotalCharacterCount = %d, want %d", res.Window.TotalCharacterCount, utf8.RuneCountInString(longText))
	}
	if !strings.HasSuffix(res.Payload.Manuscript, "尾声。") {
		t.Fatalf("tail missing ending: %q", res.Payload.Manuscript[max(len(res.Payload.Manuscript)-20, 0):])
	}

	// Corrupt UTF16Length in body_meta.json and verify validation catches it.
	metaPath := filepath.Join(st.ProjectDir(project.ID), "body.meta.json")
	raw, err := os.ReadFile(metaPath)
	if err != nil {
		t.Fatalf("ReadFile body_meta: %v", err)
	}
	var meta BodyMeta
	if err := json.Unmarshal(raw, &meta); err != nil {
		t.Fatalf("Unmarshal body_meta: %v", err)
	}
	meta.UTF16Length += 7
	updated, err := json.Marshal(&meta)
	if err != nil {
		t.Fatalf("Marshal body_meta: %v", err)
	}
	if err := os.WriteFile(metaPath, updated, 0o600); err != nil {
		t.Fatalf("WriteFile body_meta: %v", err)
	}

	res = ws.OpenBook(project)
	if res.BodyError != "正文尾页长度与元信息不一致" {
		t.Fatalf("BodyError = %q, want 正文尾页长度与元信息不一致", res.BodyError)
	}
}

func TestOpenBookLegacyPagedMigration(t *testing.T) {
	ws, st := newTestService(t)
	project, err := st.CreateProject("Legacy")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	legacy := "第一章 开始\n\n" + strings.Repeat("甲", BodyPageSize*2) + "\n\n第二章 结束\n\n尾段。\n"
	chapters := models.ScanChapters(legacy)
	if err := st.SaveBody(project.ID, legacy, chapters); err != nil {
		t.Fatalf("SaveBody: %v", err)
	}
	payload := models.NewProjectPayload()
	payload.Chapters = chapters
	if err := st.SavePayload(project.ID, payload); err != nil {
		t.Fatalf("SavePayload: %v", err)
	}

	metaPath := filepath.Join(st.ProjectDir(project.ID), "body.meta.json")
	raw, err := os.ReadFile(metaPath)
	if err != nil {
		t.Fatalf("ReadFile body_meta: %v", err)
	}
	var meta store.BodyMeta
	if err := json.Unmarshal(raw, &meta); err != nil {
		t.Fatalf("Unmarshal body_meta: %v", err)
	}
	meta.ParagraphFormat = 0
	updated, err := json.Marshal(&meta)
	if err != nil {
		t.Fatalf("Marshal body_meta: %v", err)
	}
	if err := os.WriteFile(metaPath, updated, 0o600); err != nil {
		t.Fatalf("WriteFile body_meta: %v", err)
	}

	res := ws.OpenBook(project)
	if res.Failed != nil || res.BodyError != "" {
		t.Fatalf("Failed=%v BodyError=%q", res.Failed, res.BodyError)
	}
	if res.Window == nil {
		t.Fatal("expected migrated paged Window")
	}
	after, err := ws.LoadBodyMeta(project.ID)
	if err != nil || after == nil {
		t.Fatalf("LoadBodyMeta after migration: %v %+v", err, after)
	}
	if after.ParagraphFormat < models.BodyParagraphFormat {
		t.Fatalf("ParagraphFormat = %d, want >= %d", after.ParagraphFormat, models.BodyParagraphFormat)
	}
}

func TestSaveBookInlinePagedSourceAndTouch(t *testing.T) {
	ws, st := newTestService(t)
	project, err := st.CreateProject("SaveBook")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	inlineText := "第一章 初遇\n雨落在屋檐。"
	payload := models.NewProjectPayload()
	res := ws.SaveBook(BookSaveInput{
		Project:       project,
		ProjectID:     project.ID,
		Payload:       payload,
		BodyText:      inlineText,
		BodyDirty:     true,
		SourceText:    "Chapter 1",
		HasSource:     true,
		BodyVersion:   2,
		SourceVersion: 3,
	})
	if res.BodyErr != nil || res.PayloadErr != nil || res.SourceErr != nil || res.TouchErr != nil {
		t.Fatalf("unexpected errors: body=%v payload=%v source=%v touch=%v", res.BodyErr, res.PayloadErr, res.SourceErr, res.TouchErr)
	}
	if !res.BodySaved || res.Paged || !res.WroteSource || !res.Touched {
		t.Fatalf("unexpected flags: %+v", res)
	}
	if res.Project.BodyCharacterCount == nil || *res.Project.BodyCharacterCount != utf8.RuneCountInString(inlineText) {
		t.Fatalf("BodyCharacterCount = %v, want %d", res.Project.BodyCharacterCount, utf8.RuneCountInString(inlineText))
	}
	if res.Project.BodyUTF16Length == nil || *res.Project.BodyUTF16Length != models.UTF16Length(inlineText) {
		t.Fatalf("BodyUTF16Length = %v, want %d", res.Project.BodyUTF16Length, models.UTF16Length(inlineText))
	}
	if src, err := ws.LoadSource(project.ID); err != nil || src != "Chapter 1" {
		t.Fatalf("LoadSource = %q, %v", src, err)
	}

	// Now save a paged book (> InlineBodyPageLimit pages).
	longText := "第一章 长篇\n" + strings.Repeat("乙", BodyPageSize*2+200)
	pagedRes := ws.SaveBook(BookSaveInput{
		Project:     res.Project,
		ProjectID:   project.ID,
		Payload:     payload,
		BodyText:    longText,
		BodyDirty:   true,
		BodyVersion: 4,
	})
	if pagedRes.BodyErr != nil || pagedRes.PayloadErr != nil || pagedRes.TouchErr != nil {
		t.Fatalf("paged save errors: body=%v payload=%v touch=%v", pagedRes.BodyErr, pagedRes.PayloadErr, pagedRes.TouchErr)
	}
	if !pagedRes.Paged || !pagedRes.BodySaved || !pagedRes.Touched {
		t.Fatalf("expected paged save flags, got %+v", pagedRes)
	}
	if pagedRes.Project.BodyCharacterCount == nil || *pagedRes.Project.BodyCharacterCount != utf8.RuneCountInString(longText) {
		t.Fatalf("paged BodyCharacterCount = %v, want %d", pagedRes.Project.BodyCharacterCount, utf8.RuneCountInString(longText))
	}

	// Verify tail window update save (Window != nil).
	opened := ws.OpenBook(pagedRes.Project)
	if opened.Window == nil {
		t.Fatal("expected Window on reopened paged book")
	}
	editedTail := opened.Payload.Manuscript + "\n新增一行。"
	windowRes := ws.SaveBook(BookSaveInput{
		Project:     pagedRes.Project,
		ProjectID:   project.ID,
		Payload:     opened.Payload,
		BodyText:    editedTail,
		Window:      opened.Window,
		BodyDirty:   true,
		BodyVersion: 5,
	})
	if windowRes.BodyErr != nil || windowRes.PayloadErr != nil || windowRes.TouchErr != nil {
		t.Fatalf("window save errors: body=%v payload=%v touch=%v", windowRes.BodyErr, windowRes.PayloadErr, windowRes.TouchErr)
	}
	if !windowRes.Paged || !windowRes.BodySaved {
		t.Fatalf("expected paged window save, got %+v", windowRes)
	}
	wantChars := opened.Window.PrefixCharacterCount + utf8.RuneCountInString(editedTail)
	if windowRes.Characters != wantChars {
		t.Fatalf("windowRes.Characters = %d, want %d", windowRes.Characters, wantChars)
	}
}

func TestSaveOpenAndExportShardedChat(t *testing.T) {
	ws, st := newTestService(t)
	project, err := st.CreateProject("ShardedChat")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	makeMessages := func(n int) []models.ChatMessage {
		msgs := make([]models.ChatMessage, n)
		for i := range n {
			role := models.RoleUser
			if i%2 == 1 {
				role = models.RoleAssistant
			}
			msgs[i] = models.ChatMessage{
				ID:              fmt.Sprintf("m-%04d", i),
				Role:            role,
				Variants:        []string{fmt.Sprintf("正文对话-%04d", i)},
				SelectedVariant: 0,
				CreatedAt:       models.Now(),
				ContextMode:     models.MessageContextNormal,
			}
		}
		return msgs
	}

	// 1. Inline book (<= ChatInlineThreshold) stays inline with zero shard files.
	inlinePayload := models.NewProjectPayload()
	inlinePayload.Messages = makeMessages(models.ChatInlineThreshold)
	res := ws.SaveBook(BookSaveInput{
		Project:   project,
		ProjectID: project.ID,
		Payload:   inlinePayload,
	})
	if res.PayloadErr != nil || res.TouchErr != nil {
		t.Fatalf("inline SaveBook errors: payload=%v touch=%v", res.PayloadErr, res.TouchErr)
	}
	if st.HasChatShards(project.ID) {
		t.Fatal("inline book must not create chat shards")
	}
	rawInline, err := st.LoadPayload(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if rawInline.ChatRef != nil || len(rawInline.Messages) != models.ChatInlineThreshold {
		t.Fatalf("inline payload chatRef=%v messages=%d", rawInline.ChatRef, len(rawInline.Messages))
	}

	// 2. Sharded book (> ChatInlineThreshold) writes shards and strips inline messages.
	shardedMsgs := makeMessages(models.ChatInlineThreshold + 5)
	shardedPayload := models.NewProjectPayload()
	shardedPayload.Messages = shardedMsgs
	shardedPayload.ComposerDraft = "草稿内容"
	shardedRes := ws.SaveBook(BookSaveInput{
		Project:   res.Project,
		ProjectID: project.ID,
		Payload:   shardedPayload,
	})
	if shardedRes.PayloadErr != nil || shardedRes.TouchErr != nil {
		t.Fatalf("sharded SaveBook errors: payload=%v touch=%v", shardedRes.PayloadErr, shardedRes.TouchErr)
	}
	// Caller's in-memory slice must not be mutated.
	if len(shardedPayload.Messages) != models.ChatInlineThreshold+5 {
		t.Fatalf("caller Messages mutated: len=%d", len(shardedPayload.Messages))
	}
	if !st.HasChatShards(project.ID) {
		t.Fatal("expected chat shards to exist for sharded book")
	}
	diskPayload, err := st.LoadPayload(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if diskPayload.ChatRef == nil || !diskPayload.ChatRef.Migrated {
		t.Fatalf("expected ChatRef on disk payload, got %+v", diskPayload.ChatRef)
	}
	if diskPayload.ChatRef.TotalMessages != len(shardedMsgs) || diskPayload.ChatRef.ShardCount != 2 {
		t.Fatalf("unexpected ChatRef: %+v", diskPayload.ChatRef)
	}
	if diskPayload.ChatRef.DraftHash == "" {
		t.Fatal("expected DraftHash to be set when ComposerDraft is non-empty")
	}
	if len(diskPayload.Messages) != 0 {
		t.Fatalf("expected empty inline messages in payload.json, got %d", len(diskPayload.Messages))
	}

	// 3. OpenBook transparently hydrates sharded messages.
	opened := ws.OpenBook(shardedRes.Project)
	if opened.Failed != nil {
		t.Fatalf("OpenBook failed: %v", opened.Failed)
	}
	if len(opened.Payload.Messages) != len(shardedMsgs) {
		t.Fatalf("OpenBook hydrated %d messages, want %d", len(opened.Payload.Messages), len(shardedMsgs))
	}
	if opened.Payload.Messages[len(shardedMsgs)-1].Content() != shardedMsgs[len(shardedMsgs)-1].Content() {
		t.Fatalf("last hydrated message mismatch")
	}

	// 4. Archive export hydrates sharded messages (both closed and open unhydrated).
	settings := models.NewSettings()
	storedExport, err := ws.ExportStoredBook(settings, shardedRes.Project)
	if err != nil {
		t.Fatalf("ExportStoredBook: %v", err)
	}
	storedBackups, err := archive.Parse(storedExport)
	if err != nil || len(storedBackups) != 1 {
		t.Fatalf("Parse storedExport: len=%d err=%v", len(storedBackups), err)
	}
	if len(storedBackups[0].Payload.Messages) != len(shardedMsgs) || storedBackups[0].Payload.ChatRef != nil {
		t.Fatalf("stored export messages=%d chatRef=%v", len(storedBackups[0].Payload.Messages), storedBackups[0].Payload.ChatRef)
	}

	openExport, err := ws.ExportBook(ExportBookInput{
		Project:  shardedRes.Project,
		Payload:  diskPayload,
		Settings: settings,
	})
	if err != nil {
		t.Fatalf("ExportBook: %v", err)
	}
	openBackups, err := archive.Parse(openExport)
	if err != nil || len(openBackups) != 1 {
		t.Fatalf("Parse openExport: len=%d err=%v", len(openBackups), err)
	}
	if len(openBackups[0].Payload.Messages) != len(shardedMsgs) || openBackups[0].Payload.ChatRef != nil {
		t.Fatalf("open export messages=%d chatRef=%v", len(openBackups[0].Payload.Messages), openBackups[0].Payload.ChatRef)
	}

	// 5. Shrinking back to inline clears shards and ChatRef.
	shrunkPayload := opened.Payload
	shrunkPayload.Messages = shrunkPayload.Messages[:50]
	shrunkRes := ws.SaveBook(BookSaveInput{
		Project:   shardedRes.Project,
		ProjectID: project.ID,
		Payload:   shrunkPayload,
	})
	if shrunkRes.PayloadErr != nil || shrunkRes.TouchErr != nil {
		t.Fatalf("shrunk SaveBook errors: payload=%v touch=%v", shrunkRes.PayloadErr, shrunkRes.TouchErr)
	}
	if st.HasChatShards(project.ID) {
		t.Fatal("expected shards to be cleared after shrinking back to inline")
	}
	afterShrink, err := st.LoadPayload(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if afterShrink.ChatRef != nil || len(afterShrink.Messages) != 50 {
		t.Fatalf("after shrink chatRef=%v messages=%d", afterShrink.ChatRef, len(afterShrink.Messages))
	}
}
