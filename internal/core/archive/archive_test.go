package archive

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"

	"frthink/internal/core/models"
)

func sampleProject(t *testing.T) (models.Project, models.ProjectPayload, []models.UniverseEntry) {
	t.Helper()
	project := models.NewProject("测试书")
	project.Synopsis = "一句话简介"
	payload := models.NewProjectPayload()
	payload.Manuscript = "第一章\n正文。"
	payload.Messages = []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "写一段"),
		models.NewChatMessage(models.RoleAssistant, "第一版"),
	}
	payload.Messages[1].AddVariant("第二版")
	payload.World.LongTermRules = "保持第一人称。"
	payload.World.SummarySourceMessageKeys = []string{"user:m1:abc"}
	payload.World.SummarySourceHash = (models.SummaryKey{}).SourceHash(payload.World.SummarySourceMessageKeys)
	payload.World.SummaryEnabled = true
	card := models.NewCharacterCard("林见")
	card.Identity = "守夜人"
	payload.World.Characters = []models.CharacterCard{card}
	payload.World.WorldbookEntries = []models.WorldbookEntry{{
		ID: "w1", Title: "某城", Body: "城墙很高", Enabled: true, UpdatedAt: models.Now(),
	}}
	payload.World.Events = []models.EventCard{models.NewEventCard("开场")}
	payload.World.StyleTemplate = "短句。"
	payload.BodyAppendReceipts = []models.BodyAppendReceipt{{
		ID: "r1", Location: 0, Text: "插入", CreatedAt: models.Now(),
	}}
	payload.RequestSnapshots = []models.RequestSnapshot{{
		ID: "s1", CreatedAt: models.Now(), ModelID: "test-model", SourceIDs: []string{"body:authoritative"},
		Messages: []models.LLMMessage{models.UserMessage("hi")},
	}}
	universe := []models.UniverseEntry{{
		ID: "u1", Title: "共享", Body: "共享设定", Kind: models.UniverseWorldbook, Enabled: true, UpdatedAt: models.Now(),
	}}
	payload.EnabledUniverseEntryIDs = []string{"u1"}
	return project, payload, universe
}

func TestExportEnvelope(t *testing.T) {
	project, payload, universe := sampleProject(t)
	data, err := Export(project, payload, universe, "Hello.", []models.TranslationSegment{models.NewTranslationSegment("owner", project.ID, models.ContentHash("Hello."), 0, "你好。")}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var envelope Envelope
	if err := json.Unmarshal(data, &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.Format != ProjectFormat || envelope.Version != EnvelopeVersion {
		t.Fatalf("envelope = %+v", envelope)
	}
	compressed, err := base64.StdEncoding.DecodeString(envelope.Payload)
	if err != nil {
		t.Fatal(err)
	}
	reader, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		t.Fatal(err)
	}
	plain, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(plain), "authoritativeBody") {
		t.Fatalf("inner payload = %s", plain)
	}
	if !strings.Contains(string(plain), `"content":"共享设定"`) {
		t.Fatalf("universe entry lost the Android content key: %s", plain)
	}
	if !strings.Contains(string(plain), `"index":0`) || !strings.Contains(string(plain), `"text":"你好。"`) {
		t.Fatalf("translation lost the Android index/text keys: %s", plain)
	}
}

func TestRoundTrip(t *testing.T) {
	project, payload, universe := sampleProject(t)
	translation := models.NewTranslationSegment("owner", project.ID, models.ContentHash("Hello."), 0, "你好。")
	data, err := Export(project, payload, universe, "Hello.", []models.TranslationSegment{translation}, json.RawMessage(`{"atNodeID":"n1"}`), json.RawMessage(`{"rootNodeID":"root"}`))
	if err != nil {
		t.Fatal(err)
	}
	backups, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(backups) != 1 {
		t.Fatalf("backups = %d", len(backups))
	}
	got := backups[0]
	if got.Project.Title != "测试书" || got.Project.Synopsis != "一句话简介" {
		t.Fatalf("project = %+v", got.Project)
	}
	if got.Payload.Manuscript != payload.Manuscript {
		t.Fatalf("manuscript = %q", got.Payload.Manuscript)
	}
	if len(got.Payload.Messages) != 2 {
		t.Fatalf("messages = %d", len(got.Payload.Messages))
	}
	if got.Payload.Messages[1].SelectedVariant != 1 || got.Payload.Messages[1].Content() != "第二版" {
		t.Fatalf("assistant message = %+v", got.Payload.Messages[1])
	}
	if got.Payload.World.LongTermRules != "保持第一人称。" {
		t.Fatalf("rules = %q", got.Payload.World.LongTermRules)
	}
	if len(got.Payload.World.Characters) != 1 || got.Payload.World.Characters[0].Identity != "守夜人" {
		t.Fatalf("characters = %+v", got.Payload.World.Characters)
	}
	if len(got.Payload.World.WorldbookEntries) != 1 || got.Payload.World.WorldbookEntries[0].Body != "城墙很高" {
		t.Fatalf("worldbooks = %+v", got.Payload.World.WorldbookEntries)
	}
	if len(got.Payload.World.Events) != 1 || got.Payload.World.Events[0].Title != "开场" {
		t.Fatalf("events = %+v", got.Payload.World.Events)
	}
	if len(got.UniverseEntries) != 1 || got.UniverseEntries[0].Body != "共享设定" {
		t.Fatalf("universe = %+v", got.UniverseEntries)
	}
	if len(got.Payload.RequestSnapshots) != 1 || got.Payload.RequestSnapshots[0].ModelID != "test-model" {
		t.Fatalf("snapshots = %+v", got.Payload.RequestSnapshots)
	}
	if got.SourceText != "Hello." || len(got.Translations) != 1 || got.Translations[0].Payload != "你好。" {
		t.Fatalf("translation workspace = %q, %+v", got.SourceText, got.Translations)
	}
	if !strings.Contains(string(got.Narrative), `"atNodeID":"n1"`) {
		t.Fatalf("narrative = %s", got.Narrative)
	}
	if !strings.Contains(string(got.StoryGraph), `"rootNodeID":"root"`) {
		t.Fatalf("story graph = %s", got.StoryGraph)
	}
}

func TestParseRejectsUnknownVersion(t *testing.T) {
	data := []byte(`{"format":"writing-workspace-backup","version":9,"compression":"gzip+base64","payload":""}`)
	if _, err := Parse(data); err == nil {
		t.Fatal("expected an error")
	}
}

func TestParseRejectsBadCompression(t *testing.T) {
	data := []byte(`{"format":"writing-workspace-backup","version":1,"compression":"zip","payload":""}`)
	if _, err := Parse(data); err == nil {
		t.Fatal("expected an error")
	}
}

// TestRealFixture reads an export produced by the iOS client when the path
// is provided. It stays skipped in normal runs because the fixture is too
// large to check in.
func TestRealFixture(t *testing.T) {
	path := os.Getenv("FRTHINK_ARCHIVE_FIXTURE")
	if path == "" {
		t.Skip("set FRTHINK_ARCHIVE_FIXTURE to an iOS .frthink export")
	}
	backups, err := ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(backups) == 0 {
		t.Fatal("no books in fixture")
	}
	for _, backup := range backups {
		if backup.Project.Title == "" {
			t.Errorf("book %s has no title", backup.Project.ID)
		}
		if backup.Payload.World.Characters == nil || backup.Payload.World.WorldbookEntries == nil {
			t.Errorf("book %s has nil world collections", backup.Project.ID)
		}
	}
	t.Logf("imported %d books", len(backups))
}
