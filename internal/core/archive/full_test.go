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
	data, err := ExportFull(settings, projects, project.ID, map[string]any{"enabled": true, "collections": []any{}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), FullFormat) {
		t.Fatalf("envelope does not use %s", FullFormat)
	}
	if _, err := Parse(data); err == nil {
		t.Fatal("full backup was accepted by the project-only parser")
	}
	full, err := ParseFull(data)
	if err != nil {
		t.Fatal(err)
	}
	if full.ActiveProjectID != project.ID || len(full.Projects) != 2 {
		t.Fatalf("full = %+v", full)
	}
	if !strings.Contains(string(full.CorpusLibrary), `"enabled":true`) {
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

func TestParseFullRejectsProjectArchive(t *testing.T) {
	project, payload, universe := sampleProject(t)
	data, err := Export(project, payload, universe, "", nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseFull(data); err == nil {
		t.Fatal("project archive was accepted as a full backup")
	}
}
