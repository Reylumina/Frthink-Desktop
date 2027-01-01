package archive_test

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"frthink/internal/core/archive"
	"frthink/internal/core/models"
	"frthink/internal/core/roleplay"
)

func TestExportProjectWithRoleplayJSONRoundTrip(t *testing.T) {
	fixture := newExportFixture(t)
	encoded, err := archive.ExportProjectWithRoleplayJSON(
		fixture.project,
		fixture.payload,
		fixture.universe,
		"source text",
		fixture.translations,
		fixture.narrative,
		fixture.storyGraph,
		fixture.rawRoleplay,
	)
	if err != nil {
		t.Fatalf("export project: %v", err)
	}
	assertExportEnvelope(t, encoded, fixture.project.Title)
	assertExportBackup(t, readExportBackup(t, encoded), fixture)
}

type exportFixture struct {
	project      models.Project
	payload      models.ProjectPayload
	universe     []models.UniverseEntry
	translations []models.TranslationSegment
	narrative    json.RawMessage
	storyGraph   json.RawMessage
	rawRoleplay  []byte
	cover        string
	trashedAt    models.Date
}

func newExportFixture(t *testing.T) exportFixture {
	t.Helper()
	cover := "covr"
	trashedAt := models.Date{Time: time.Date(2025, 2, 4, 5, 6, 7, 0, time.UTC)}
	project := models.Project{
		ID:                "project-1",
		Title:             "Root project",
		Synopsis:          "Archive synopsis",
		BranchRootID:      "project-1",
		BranchOrder:       2,
		CoverImagePayload: &cover,
		TrashedAt:         &trashedAt,
	}
	payload := models.NewProjectPayload()
	payload.Manuscript = "First paragraph.\n\nSecond paragraph."
	payload.World.Setting = "World setting"
	payload.TranslationGlossary = []models.TranslationGlossaryEntry{{ID: "term-1", Source: "sword", Target: "剑"}}
	payload.EnabledUniverseEntryIDs = []string{"universe-1"}
	universe := []models.UniverseEntry{{ID: "universe-1", Title: "Preset", Body: "Body", Kind: models.UniversePreset, Enabled: true}}
	translations := []models.TranslationSegment{{
		ID: "translation-1", Owner: "owner-1", Project: "project-1",
		Target: models.DefaultTranslationTarget, SourceHash: "hash-1",
		Payload: "译文", UpdatedAt: models.Date{Time: time.Date(2025, 2, 3, 4, 5, 6, 0, time.UTC)},
	}}
	narrative := json.RawMessage(`{"nodes":[]}`)
	storyGraph := json.RawMessage(`{"edges":[]}`)
	rawRoleplay, err := roleplay.EncodeArchiveAndroidV1(roleplay.Archive{
		FormatVersion: roleplay.ArchiveFormatV1,
		ActiveID:      "session-1",
		World:         roleplay.World{PlayerLocationID: "loc:main", Locations: []roleplay.Location{{ID: "loc:main", Name: "Main"}}},
		Sessions: []roleplay.Session{{
			ID:    "session-1",
			Title: "Session",
			World: roleplay.World{PlayerLocationID: "loc:main", Locations: []roleplay.Location{{ID: "loc:main", Name: "Main"}}},
		}},
	})
	if err != nil {
		t.Fatalf("encode roleplay archive: %v", err)
	}
	return exportFixture{
		project:      project,
		payload:      payload,
		universe:     universe,
		translations: translations,
		narrative:    narrative,
		storyGraph:   storyGraph,
		rawRoleplay:  rawRoleplay,
		cover:        cover,
		trashedAt:    trashedAt,
	}
}

func assertExportEnvelope(t *testing.T, encoded []byte, wantTitle string) {
	t.Helper()
	envelope := decodeArchiveEnvelope(t, encoded)
	assertEnvelopeMetadata(t, envelope)
	inner := decodeEnvelopePayload(t, envelope.Payload)
	document := decodeExportDocument(t, inner)
	assertExportDocument(t, document, wantTitle)
}

func decodeArchiveEnvelope(t *testing.T, encoded []byte) archive.Envelope {
	t.Helper()
	var envelope archive.Envelope
	if err := json.Unmarshal(encoded, &envelope); err != nil {
		t.Fatalf("decode envelope: %v", err)
	}
	return envelope
}

func assertEnvelopeMetadata(t *testing.T, envelope archive.Envelope) {
	t.Helper()
	if envelope.Format != archive.ProjectFormat || envelope.Version != archive.EnvelopeVersion || envelope.Compression != archive.CompressionName || envelope.CreatedAt <= 0 {
		t.Fatalf("envelope metadata = %+v", envelope)
	}
}

func decodeEnvelopePayload(t *testing.T, payload string) []byte {
	t.Helper()
	compressed, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		t.Fatalf("decode envelope payload: %v", err)
	}
	reader, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		t.Fatalf("open gzip payload: %v", err)
	}
	inner, readErr := io.ReadAll(reader)
	closeErr := reader.Close()
	if readErr != nil || closeErr != nil {
		t.Fatalf("read gzip payload: read=%v close=%v", readErr, closeErr)
	}
	return inner
}

type exportProjectDocument struct {
	Title           string          `json:"title"`
	RoleplayArchive json.RawMessage `json:"roleplayArchive"`
	Snapshot        struct {
		SchemaVersion int `json:"schemaVersion"`
	} `json:"snapshot"`
}

type exportDocument struct {
	FormatVersion int                     `json:"formatVersion"`
	Projects      []exportProjectDocument `json:"projects"`
}

func decodeExportDocument(t *testing.T, inner []byte) exportDocument {
	t.Helper()
	var document exportDocument
	if err := json.Unmarshal(inner, &document); err != nil {
		t.Fatalf("decode inner document: %v", err)
	}
	return document
}

func assertExportDocument(t *testing.T, document exportDocument, wantTitle string) {
	t.Helper()
	if document.FormatVersion != archive.PayloadVersion || len(document.Projects) != 1 {
		t.Fatalf("inner document = version %d, projects %d", document.FormatVersion, len(document.Projects))
	}
	exported := document.Projects[0]
	if exported.Title != wantTitle || exported.Snapshot.SchemaVersion != archive.SnapshotSchemaVersion || len(exported.RoleplayArchive) == 0 || string(exported.RoleplayArchive) == "null" {
		t.Fatalf("exported project = %+v", exported)
	}
}

func readExportBackup(t *testing.T, encoded []byte) archive.Backup {
	t.Helper()
	path := filepath.Join(t.TempDir(), "project.frthink")
	if err := os.WriteFile(path, encoded, 0o600); err != nil {
		t.Fatalf("write archive: %v", err)
	}
	backups, err := archive.ReadFile(path)
	if err != nil {
		t.Fatalf("read archive: %v", err)
	}
	if len(backups) != 1 {
		t.Fatalf("backups = %d, want 1", len(backups))
	}
	return backups[0]
}

func assertExportBackup(t *testing.T, backup archive.Backup, fixture exportFixture) {
	t.Helper()
	assertExportProject(t, backup.Project, fixture)
	assertExportPayload(t, backup, fixture)
	compactNarrative := compactRawJSON(t, backup.Narrative, "narrative")
	compactStoryGraph := compactRawJSON(t, backup.StoryGraph, "story graph")
	if backup.SourceText != "source text" || compactNarrative != string(fixture.narrative) || compactStoryGraph != string(fixture.storyGraph) {
		t.Fatalf("raw fields round trip = source %q narrative %s storyGraph %s", backup.SourceText, backup.Narrative, backup.StoryGraph)
	}
	decodedRoleplay, err := roleplay.DecodeArchive(backup.RoleplayArchive)
	if err != nil || len(decodedRoleplay.Sessions) != 1 || decodedRoleplay.Sessions[0].ID != "session-1" || decodedRoleplay.Sessions[0].Title != "Session" {
		t.Fatalf("roleplay round trip = archive %+v error %v", decodedRoleplay, err)
	}
}

func assertExportProject(t *testing.T, project models.Project, fixture exportFixture) {
	t.Helper()
	if project.Title != fixture.project.Title || project.Synopsis != fixture.project.Synopsis ||
		project.BranchOrder != fixture.project.BranchOrder || project.CoverImagePayload == nil ||
		*project.CoverImagePayload != fixture.cover || project.TrashedAt == nil ||
		project.TrashedAt.Millis() != fixture.trashedAt.Millis() {
		t.Fatalf("project round trip = %+v", project)
	}
}

func assertExportPayload(t *testing.T, backup archive.Backup, fixture exportFixture) {
	t.Helper()
	if backup.Payload.Manuscript != fixture.payload.Manuscript || backup.Payload.World.Setting != fixture.payload.World.Setting ||
		len(backup.Payload.TranslationGlossary) != 1 || backup.Payload.TranslationGlossary[0].Target != "剑" ||
		len(backup.UniverseEntries) != 1 || len(backup.Translations) != 1 || backup.Translations[0].Payload != "译文" {
		t.Fatalf("payload round trip = %+v", backup)
	}
}

func compactRawJSON(t *testing.T, raw []byte, name string) string {
	t.Helper()
	var compact bytes.Buffer
	if err := json.Compact(&compact, raw); err != nil {
		t.Fatalf("compact %s: %v", name, err)
	}
	return compact.String()
}

type fullImportCase struct {
	name              string
	projectCount      int
	sharedSourceCount int
	tombstoned        bool
	wantKept          int
	wantShared        int
}

func TestWriteFullJSONAndPlanFullImport(t *testing.T) {
	project := archive.ExportProject{
		Project: models.Project{ID: "original-project", Title: "Book", BranchRootID: "original-project"},
		Payload: func() models.ProjectPayload {
			payload := models.NewProjectPayload()
			payload.Manuscript = "Body"
			return payload
		}(),
	}
	sharedSource := models.LocalSourceDocument{ID: "source-1", Name: "Notes", Content: "Reference"}
	tests := []fullImportCase{
		{name: "empty", wantKept: 0, wantShared: 0},
		{name: "project and source", projectCount: 1, sharedSourceCount: 1, wantKept: 1, wantShared: 1},
		{name: "tombstoned", projectCount: 1, tombstoned: true, wantKept: 0, wantShared: 0},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			stream := buildFullBackupStream(testCase, project, sharedSource)
			plan := writeAndPlanFullBackup(t, stream)
			assertFullPlanProjects(t, plan, testCase)
			assertFullPlanSources(t, plan, testCase.wantShared, sharedSource)
		})
	}
}

func buildFullBackupStream(testCase fullImportCase, project archive.ExportProject, sharedSource models.LocalSourceDocument) archive.FullBackupStream {
	stream := archive.FullBackupStream{
		Settings:          models.AppSettings{},
		Corpus:            map[string]any{},
		ActiveProjectID:   project.Project.ID,
		ProjectCount:      testCase.projectCount,
		SharedSourceCount: testCase.sharedSourceCount,
	}
	if testCase.projectCount > 0 {
		stream.ProjectAt = func(int) (archive.ExportProject, error) { return project, nil }
	}
	if testCase.sharedSourceCount > 0 {
		stream.SharedSourceAt = func(int) (models.LocalSourceDocument, error) { return sharedSource, nil }
	}
	if testCase.tombstoned {
		stream.Tombstones = []models.ProjectDeletionTombstone{{ProjectID: project.Project.ID, MarkedAt: 1}}
	}
	return stream
}

func writeAndPlanFullBackup(t *testing.T, stream archive.FullBackupStream) *archive.FullBackupPlan {
	t.Helper()
	var output bytes.Buffer
	if err := archive.WriteFullJSON(&output, stream); err != nil {
		t.Fatalf("write full backup: %v", err)
	}
	path := filepath.Join(t.TempDir(), "full.frthink")
	if err := os.WriteFile(path, output.Bytes(), 0o600); err != nil {
		t.Fatalf("write full backup file: %v", err)
	}
	plan, err := archive.PlanFullImport(path)
	if err != nil {
		t.Fatalf("plan full import: %v", err)
	}
	t.Cleanup(func() {
		if err := plan.Close(); err != nil {
			t.Errorf("close plan: %v", err)
		}
	})
	return plan
}

func assertFullPlanProjects(t *testing.T, plan *archive.FullBackupPlan, testCase fullImportCase) {
	t.Helper()
	ids := plan.ProjectIDs()
	if plan.KeptProjects() != testCase.wantKept || len(ids) != testCase.wantKept {
		t.Fatalf("kept = %d ids = %v, want %d", plan.KeptProjects(), ids, testCase.wantKept)
	}
	imported := 0
	if err := plan.EachProject(func(backup archive.Backup) error {
		imported++
		if backup.Project.ID != ids[0] || backup.Project.Title != "Book" || backup.Payload.Manuscript != "Body" {
			return errors.New("unexpected imported project")
		}
		return nil
	}); err != nil {
		t.Fatalf("each project: %v", err)
	}
	if imported != testCase.wantKept {
		t.Fatalf("imported = %d, want %d", imported, testCase.wantKept)
	}
	if testCase.wantKept == 1 && plan.Header.ActiveProjectID != ids[0] {
		t.Fatalf("active project ID = %q, want %q", plan.Header.ActiveProjectID, ids[0])
	}
}

func assertFullPlanSources(t *testing.T, plan *archive.FullBackupPlan, wantShared int, sharedSource models.LocalSourceDocument) {
	t.Helper()
	var sources []models.LocalSourceDocument
	if err := plan.EachSharedSource(func(document models.LocalSourceDocument) error {
		sources = append(sources, document)
		return nil
	}); err != nil {
		t.Fatalf("each shared source: %v", err)
	}
	if len(sources) != wantShared || wantShared == 1 && (sources[0].ID != sharedSource.ID || sources[0].Content != sharedSource.Content) {
		t.Fatalf("shared sources = %+v, want %d", sources, wantShared)
	}
}

func TestWriteFullJSONErrors(t *testing.T) {
	callbackErr := errors.New("callback failed")
	tests := []struct {
		name   string
		stream archive.FullBackupStream
		want   error
	}{
		{name: "missing project reader", stream: archive.FullBackupStream{Settings: models.AppSettings{}, ProjectCount: 1}},
		{
			name: "project reader error",
			stream: archive.FullBackupStream{
				Settings: models.AppSettings{}, ProjectCount: 1,
				ProjectAt: func(int) (archive.ExportProject, error) { return archive.ExportProject{}, callbackErr },
			},
			want: callbackErr,
		},
		{name: "missing source reader", stream: archive.FullBackupStream{Settings: models.AppSettings{}, SharedSourceCount: 1}},
		{
			name: "source reader error",
			stream: archive.FullBackupStream{
				Settings: models.AppSettings{}, SharedSourceCount: 1,
				SharedSourceAt: func(int) (models.LocalSourceDocument, error) { return models.LocalSourceDocument{}, callbackErr },
			},
			want: callbackErr,
		},
		{name: "unencodable settings", stream: archive.FullBackupStream{Settings: make(chan int)}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			err := archive.WriteFullJSON(io.Discard, testCase.stream)
			if err == nil || testCase.want != nil && !errors.Is(err, testCase.want) {
				t.Fatalf("error = %v, want %v", err, testCase.want)
			}
		})
	}
}

func TestReadFileErrors(t *testing.T) {
	tests := []readFileErrorCase{
		{name: "missing file", missing: true, wantNotExist: true},
		{name: "empty file", content: "", wantContains: "存档内容无法解析"},
		{name: "malformed json", content: "{", wantContains: "存档内容无法解析"},
		{name: "no projects", content: `{"formatVersion":1,"projects":[]}`, wantContains: "存档里没有书项目"},
		{name: "full backup", content: `{"formatVersion":1,"settings":{},"projects":[]}`, wantContains: "这是全量备份"},
		{name: "unsupported envelope", content: `{"format":"writing-workspace-backup","version":2,"compression":"gzip+base64","payload":""}`, wantContains: "不支持的存档版本"},
		{name: "invalid envelope payload", content: `{"format":"writing-workspace-backup","version":1,"compression":"gzip+base64","payload":"AAAA"}`, wantContains: "存档载荷"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			runReadFileErrorCase(t, testCase)
		})
	}
}

type readFileErrorCase struct {
	name         string
	content      string
	missing      bool
	wantNotExist bool
	wantContains string
}

func runReadFileErrorCase(t *testing.T, testCase readFileErrorCase) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "archive.frthink")
	if !testCase.missing {
		if err := os.WriteFile(path, []byte(testCase.content), 0o600); err != nil {
			t.Fatalf("write archive: %v", err)
		}
	}
	_, err := archive.ReadFile(path)
	assertReadFileError(t, err, testCase)
}

func assertReadFileError(t *testing.T, err error, testCase readFileErrorCase) {
	t.Helper()
	if err == nil {
		t.Fatal("expected an error")
	}
	if testCase.wantNotExist && !os.IsNotExist(err) {
		t.Fatalf("error = %v, want os.ErrNotExist", err)
	}
	if testCase.wantContains != "" && !bytes.Contains([]byte(err.Error()), []byte(testCase.wantContains)) {
		t.Fatalf("error = %q, want substring %q", err, testCase.wantContains)
	}
}
