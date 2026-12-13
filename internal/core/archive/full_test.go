package archive

import (
	"encoding/json"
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
		settings.Providers[0].ThinkingLevel = &level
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
	envBytes := wrapTestEnvelope(t, FullFormat, data)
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
