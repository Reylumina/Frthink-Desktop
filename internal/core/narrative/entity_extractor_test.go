package narrative

import (
	"strings"
	"testing"

	"frthink/internal/core/models"
)

func TestParseEntitiesMergesAndCreates(t *testing.T) {
	existing := NewEntityPage("c1", EntityCharacter, "某人")
	existing.Aliases = []string{"小昭"}
	existing.Summary = "守夜人"
	raw := `{
		"entities":[
			{"id":"c1","kind":"character","name":"某人","aliases":["阿昭"],"summary":"配角甲","voice_profile":"低沉","hard_boundaries":["不杀人"]},
			{"kind":"location","name":"某门","aliases":"城楼、栈桥","summary":"雨夜城门","hard_boundaries":"不得放行"}
		]
	}`
	result, err := ParseEntities(raw, []EntityPage{existing}, nil, models.DateFromMillis(1000))
	if err != nil {
		t.Fatal(err)
	}
	if result.Added != 1 || result.Updated != 1 || len(result.Upserts) != 2 {
		t.Fatalf("result = %+v", result)
	}
	updated := result.Upserts[0]
	// A second pass appends. The identity the archive already had is kept, which is what
	// NarrativeEntityResolver does on iOS, so a later reply cannot overwrite history.
	if !strings.Contains(updated.Summary, "守夜人") || !strings.Contains(updated.Summary, "配角甲") {
		t.Fatalf("summary = %q", updated.Summary)
	}
	if updated.VoiceProfile != "低沉" || len(updated.Aliases) != 2 {
		t.Fatalf("updated = %+v", updated)
	}
	if len(updated.HardBoundaries) != 1 || updated.HardBoundaries[0] != "不杀人" {
		t.Fatalf("boundaries = %+v", updated.HardBoundaries)
	}
	created := result.Upserts[1]
	if created.Kind != EntityLocation || created.Name != "某门" || len(created.Aliases) != 2 {
		t.Fatalf("created = %+v", created)
	}
	if created.ID == "" || !strings.HasPrefix(created.ID, "location_") {
		t.Fatalf("id = %q", created.ID)
	}
}

func TestParseEntitiesTargetKindAndErrors(t *testing.T) {
	kind := EntityArtifact
	result, err := ParseEntities(`{"items":[{"name":"锈锚","kind":"ignored","summary":"旧锚"}]}`, nil, &kind, models.Now())
	if err != nil || result.Added != 1 || result.Upserts[0].Kind != EntityArtifact {
		t.Fatalf("result = %+v err=%v", result, err)
	}
	if _, err := ParseEntities(`no json`, nil, nil, models.Now()); err == nil {
		t.Fatal("accepted a reply without JSON")
	}
	if _, err := ParseEntities(`{"nope":[]}`, nil, nil, models.Now()); err == nil {
		t.Fatal("accepted a reply without entities")
	}
	messages := BuildEntityExtractionMessages("正文", nil, &kind)
	if len(messages) != 2 || !strings.Contains(messages[0].Content, "artifact") ||
		!strings.Contains(messages[1].Content, "正文") {
		t.Fatalf("messages = %+v", messages)
	}
}
