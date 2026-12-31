package archive

import (
	"testing"

	"frthink/internal/core/models"
)

func TestWorldVersionsAndTranslationOptionsRoundTrip(t *testing.T) {
	project, payload, universe := sampleProject(t)
	payload.WorldVersions = []models.WorldVersionSnapshot{
		{
			ID:        "wv1",
			Label:     "重型蒸馏前",
			CreatedAt: models.Now(),
			World: models.WorldBook{
				Setting: "旧世界",
				Characters: []models.CharacterCard{
					{ID: "c-old", Name: "旧人物", Identity: "旧身份"},
				},
			},
		},
		{
			ID:        "wv2",
			Label:     "世界刷新前",
			CreatedAt: models.Now(),
			World: models.WorldBook{
				Events: []models.EventCard{
					{ID: "e-old", Title: "旧事件"},
				},
			},
		},
	}
	payload.TranslationManualMode = true
	payload.TranslationTypeset = new(false)
	payload.TranslationChineseQuotes = true
	payload.TranslationBookmarkRow = new(7)

	data, err := ExportProjectJSON(project, payload, universe, "", nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	backups, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(backups) != 1 {
		t.Fatalf("backups = %d, want 1", len(backups))
	}
	got := backups[0].Payload
	if len(got.WorldVersions) != 2 {
		t.Fatalf("world versions = %+v", got.WorldVersions)
	}
	if got.WorldVersions[0].ID != "wv1" || got.WorldVersions[0].Label != "重型蒸馏前" ||
		len(got.WorldVersions[0].World.Characters) != 1 ||
		got.WorldVersions[0].World.Characters[0].Name != "旧人物" ||
		got.WorldVersions[0].World.Characters[0].Identity != "旧身份" {
		t.Fatalf("first snapshot = %+v", got.WorldVersions[0])
	}
	if got.WorldVersions[1].ID != "wv2" || len(got.WorldVersions[1].World.Events) != 1 ||
		got.WorldVersions[1].World.Events[0].Title != "旧事件" {
		t.Fatalf("second snapshot = %+v", got.WorldVersions[1])
	}
	if !got.TranslationManualMode || !got.TranslationChineseQuotes {
		t.Fatalf("translation toggles = manual:%v quotes:%v", got.TranslationManualMode, got.TranslationChineseQuotes)
	}
	if got.TranslationTypeset == nil || *got.TranslationTypeset {
		t.Fatalf("translation typeset = %v, want false", got.TranslationTypeset)
	}
	if got.TranslationBookmarkRow == nil || *got.TranslationBookmarkRow != 7 {
		t.Fatalf("translation bookmark row = %v, want 7", got.TranslationBookmarkRow)
	}
}
