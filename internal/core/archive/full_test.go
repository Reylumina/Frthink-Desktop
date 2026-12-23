package archive

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"frthink/internal/core/models"
)

func TestFullBackupRoundTrip(t *testing.T) {
	project, payload, universe := sampleProject(t)
	settings := map[string]any{
		"ownerID":           "owner-1",
		"globalPreset":      "冷峻",
		"inputBudgetTokens": 32000,
	}
	projects := []ExportProject{
		{Project: project, Payload: payload, Universe: universe, Source: "Hello.", Translations: []models.TranslationSegment{
			models.NewTranslationSegment("owner", project.ID, models.ContentHash("Hello."), 0, "你好。"),
		}},
		{Project: models.NewProject("第二本"), Payload: models.NewProjectPayload()},
	}
	data, err := ExportFullJSON(settings, projects, project.ID, map[string]any{"enabled": true, "collections": []any{}}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Parse(data); err == nil {
		t.Fatal("full backup was accepted by the project-only parser")
	}
	full, err := ParseFull(data)
	if err != nil {
		t.Fatal(err)
	}
	if full.ActiveProjectID == project.ID || len(full.Projects) != 2 || full.ActiveProjectID != full.Projects[0].Project.ID {
		t.Fatalf("full.ActiveProjectID = %q, projects[0].ID = %q", full.ActiveProjectID, full.Projects[0].Project.ID)
	}
	if !strings.Contains(string(full.CorpusLibrary), `"enabled": true`) {
		t.Fatalf("corpus = %s", full.CorpusLibrary)
	}
	var got map[string]any
	if err := json.Unmarshal(full.Settings, &got); err != nil {
		t.Fatal(err)
	}
	if got["globalPreset"] != "冷峻" {
		t.Fatalf("settings = %#v", got)
	}
	if full.Projects[0].SourceText != "Hello." || len(full.Projects[0].Translations) != 1 {
		t.Fatalf("first book = %+v", full.Projects[0])
	}
	if full.Projects[1].Payload.Manuscript != "" {
		t.Fatalf("second book has a manuscript: %q", full.Projects[1].Payload.Manuscript)
	}
}

func TestFullBackupCarriesDeletionTombstones(t *testing.T) {
	project, payload, universe := sampleProject(t)
	tombstones := []models.ProjectDeletionTombstone{{
		ProjectID: project.ID,
		MarkedAt:  1700000000000,
	}}
	data, err := ExportFullJSON(
		map[string]any{"ownerID": "owner-1"},
		[]ExportProject{{Project: project, Payload: payload, Universe: universe}},
		project.ID,
		map[string]any{},
		tombstones,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	full, err := ParseFull(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(full.DeletionTombstones) != 1 ||
		full.DeletionTombstones[0].ProjectID != project.ID ||
		full.DeletionTombstones[0].MarkedAt != 1700000000000 {
		t.Fatalf("tombstones = %+v", full.DeletionTombstones)
	}
	if len(full.Projects) != 0 {
		t.Fatalf("tombstoned project was restored: %d books", len(full.Projects))
	}
}

func TestFullBackupCarriesSharedSources(t *testing.T) {
	project, payload, universe := sampleProject(t)
	payload.SharedSourceIDs = []string{"shared-1"}
	docs := []models.LocalSourceDocument{{
		ID:                   "shared-1",
		Name:                 "共享设定",
		MediaType:            "text/plain",
		Content:              "这是一份跨书共享的设定。",
		EnabledForPrompt:     true,
		SendWholeSource:      true,
		PromptStartCodePoint: -1,
		PromptEndCodePoint:   -1,
		ImportedAt:           1700000000000,
	}}
	data, err := ExportFullJSON(
		map[string]any{"ownerID": "owner-1"},
		[]ExportProject{{Project: project, Payload: payload, Universe: universe}},
		project.ID,
		map[string]any{},
		nil,
		docs,
	)
	if err != nil {
		t.Fatal(err)
	}
	full, err := ParseFull(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(full.SharedSources) != 1 || full.SharedSources[0].ID != "shared-1" ||
		full.SharedSources[0].Content != docs[0].Content {
		t.Fatalf("shared sources = %+v", full.SharedSources)
	}
	if len(full.Projects) != 1 || len(full.Projects[0].Payload.SharedSourceIDs) != 1 ||
		full.Projects[0].Payload.SharedSourceIDs[0] != "shared-1" {
		t.Fatalf("project shared source ids = %+v", full.Projects)
	}
}

// The new thinking levels travel as their wire names, and the desktop decodes
// them back unchanged.
func TestFullBackupCarriesTheNewThinkingLevels(t *testing.T) {
	settings := models.NewSettings()
	settings.Providers = []models.ProviderSetting{models.NewProviderSetting(models.ProviderOpenRouter)}
	for _, level := range []models.ThinkingLevel{models.ThinkingMinimal, models.ThinkingMedium, models.ThinkingXHigh} {
		settings.Providers[0].ThinkingLevel = new(level)
		data, err := ExportFullJSON(settings, nil, "", map[string]any{}, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		full, err := ParseFull(data)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(full.Settings), `"thinkingLevel"`) {
			t.Fatalf("settings carry no thinkingLevel: %s", full.Settings)
		}
		var decoded models.AppSettings
		if err := json.Unmarshal(full.Settings, &decoded); err != nil {
			t.Fatal(err)
		}
		if len(decoded.Providers) != 1 || decoded.Providers[0].ThinkingLevel == nil ||
			*decoded.Providers[0].ThinkingLevel != level {
			t.Fatalf("decoded level = %+v", decoded.Providers)
		}
	}
}

func TestParseFullRejectsProjectArchive(t *testing.T) {
	project, payload, universe := sampleProject(t)
	data, err := ExportProjectJSON(project, payload, universe, "", nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseFull(data); err == nil {
		t.Fatal("project archive was accepted as a full backup")
	}
}

func TestFullBackupEnvelopeAndBranchRemapping(t *testing.T) {
	root := models.NewProject("主线")
	branch := models.NewProject("分支")
	branch.BranchRootID = root.ID
	branch.BranchOrder = 1

	data, err := ExportFullJSON(
		map[string]any{"ownerID": "owner-1"},
		[]ExportProject{
			{Project: branch, Payload: models.NewProjectPayload()},
			{Project: root, Payload: models.NewProjectPayload()},
		},
		branch.ID,
		map[string]any{},
		nil,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := unwrapEnvelope(data)
	if err != nil {
		t.Fatal(err)
	}
	envBytes := wrapTestEnvelope(t, "chapleap-full-backup", plain)
	full, err := ParseFull(envBytes)
	if err != nil {
		t.Fatal(err)
	}
	if len(full.Projects) != 2 {
		t.Fatalf("projects = %d", len(full.Projects))
	}
	gotBranch := full.Projects[0].Project
	gotRoot := full.Projects[1].Project
	if gotBranch.ID == branch.ID || gotRoot.ID == root.ID {
		t.Fatalf("expected regenerated IDs, got branch=%q root=%q", gotBranch.ID, gotRoot.ID)
	}
	if gotBranch.BranchRootID != gotRoot.ID {
		t.Fatalf("branch root = %q, want %q", gotBranch.BranchRootID, gotRoot.ID)
	}
	if full.ActiveProjectID != gotBranch.ID {
		t.Fatalf("activeProjectID = %q, want %q", full.ActiveProjectID, gotBranch.ID)
	}
}

func TestExportFiltersDanglingUniverseEntryIDs(t *testing.T) {
	project, payload, universe := sampleProject(t)
	payload.EnabledUniverseEntryIDs = append(payload.EnabledUniverseEntryIDs, "missing-universe-id")
	backup := buildProjectBackup(ExportProject{Project: project, Payload: payload, Universe: universe}, models.Now().UnixMilli())
	for _, id := range backup.Snapshot.EnabledUniverseEntryIDs {
		if id == "missing-universe-id" {
			t.Fatalf("dangling universe id leaked into snapshot: %+v", backup.Snapshot.EnabledUniverseEntryIDs)
		}
	}
}

func TestPlanFullImportStreamsBooksWithRemappingAndMetadata(t *testing.T) {
	root := models.NewProject("主线")
	branch := models.NewProject("分支")
	branch.BranchRootID = root.ID
	branch.BranchOrder = 1
	removed := models.NewProject("已删除")
	payload := models.NewProjectPayload()
	payload.Manuscript = "正文内容"
	payload.SharedSourceIDs = []string{"shared-1"}
	docs := []models.LocalSourceDocument{{
		ID: "shared-1", Name: "共享设定", Content: "海雾。",
		EnabledForPrompt: true, SendWholeSource: true,
		PromptStartCodePoint: -1, PromptEndCodePoint: -1, ImportedAt: 10,
	}}
	data, err := ExportFullJSON(
		map[string]any{"ownerID": "owner-1", "globalPreset": "冷峻"},
		[]ExportProject{
			{Project: branch, Payload: payload, Source: "source"},
			{Project: root, Payload: models.NewProjectPayload()},
			{Project: removed, Payload: models.NewProjectPayload()},
		},
		branch.ID,
		map[string]any{"enabled": true},
		[]models.ProjectDeletionTombstone{{ProjectID: removed.ID, MarkedAt: 1700000000000}},
		docs,
	)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "full.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	plan, err := PlanFullImport(path)
	if err != nil {
		t.Fatal(err)
	}
	if plan.KeptProjects() != 2 || len(plan.ProjectIDs()) != 2 {
		t.Fatalf("plan kept=%d ids=%d, want 2", plan.KeptProjects(), len(plan.ProjectIDs()))
	}
	if len(plan.Header.DeletionTombstones) != 1 || plan.Header.DeletionTombstones[0].ProjectID != removed.ID {
		t.Fatalf("header tombstones = %+v", plan.Header.DeletionTombstones)
	}
	if plan.Header.SharedSourceCount != 1 {
		t.Fatalf("header shared source count = %d, want 1", plan.Header.SharedSourceCount)
	}
	var streamedShared []models.LocalSourceDocument
	if err := plan.EachSharedSource(func(doc models.LocalSourceDocument) error {
		streamedShared = append(streamedShared, doc)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(streamedShared) != 1 || streamedShared[0].Content != "海雾。" {
		t.Fatalf("streamed shared sources = %+v", streamedShared)
	}
	var got []Backup
	if err := plan.EachProject(func(backup Backup) error {
		got = append(got, backup)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("imported %d projects, want 2", len(got))
	}
	gotBranch, gotRoot := got[0].Project, got[1].Project
	if gotBranch.Title != "分支" || gotRoot.Title != "主线" {
		t.Fatalf("titles = %q / %q", gotBranch.Title, gotRoot.Title)
	}
	if gotBranch.ID == branch.ID || gotRoot.ID == root.ID {
		t.Fatalf("ids were not regenerated: branch=%q root=%q", gotBranch.ID, gotRoot.ID)
	}
	if gotBranch.BranchRootID != gotRoot.ID {
		t.Fatalf("branch root = %q, want %q", gotBranch.BranchRootID, gotRoot.ID)
	}
	if plan.Header.ActiveProjectID != gotBranch.ID {
		t.Fatalf("activeProjectID = %q, want %q", plan.Header.ActiveProjectID, gotBranch.ID)
	}
	if got[0].Payload.Manuscript != "正文内容" || got[0].SourceText != "source" {
		t.Fatalf("branch payload/source = %q / %q", got[0].Payload.Manuscript, got[0].SourceText)
	}
}

func TestPlanFullImportFallsBackToEnvelope(t *testing.T) {
	root := models.NewProject("主线")
	data, err := ExportFullJSON(
		map[string]any{"ownerID": "owner-1"},
		[]ExportProject{{Project: root, Payload: models.NewProjectPayload()}},
		root.ID,
		map[string]any{},
		nil,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "full.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	plan, err := PlanFullImport(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = plan.Close() }()
	var got []Backup
	if err := plan.EachProject(func(backup Backup) error {
		got = append(got, backup)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Project.Title != "主线" || plan.Header.ActiveProjectID != got[0].Project.ID {
		t.Fatalf("envelope plan = %+v / %+v", plan.Header, got)
	}
}
