package narrative

import (
	"strings"
	"testing"

	"frthink/internal/core/models"
)

func TestSeedLegacyWorld(t *testing.T) {
	enabled := true
	world := models.NewWorldBook()
	world.LongTermRules = "全书禁止现代热兵器。"
	world.StyleTemplate = "短句白描"
	world.StyleNotes = "少用形容词"
	world.Characters = []models.CharacterCard{{
		ID: "c1", Name: "某人", Identity: "旧书店店主", Voice: "低声",
		Goals: "找回密信", Personality: "克制", RelationshipAttitudes: "信任阿岚",
		Aliases: []string{"昭哥"}, Boundaries: "不伤无辜；不撒谎",
		PersonalMemory: "亲眼见过某门大火。", UpdatedAt: models.Now(),
		DynamicSnapshot: &models.CharacterDynamicSnapshot{
			Location: "旧码头", Condition: "左手受伤", Possessions: []string{"铜钥匙"},
			UpdatedAt: models.Now(),
		},
		Enabled: &enabled,
	}}
	world.WorldbookEntries = []models.WorldbookEntry{{
		ID: "lore1", Title: "雾港", Body: "常年浓雾。", Enabled: true, Keys: []string{"雾港"},
		UpdatedAt: models.Now(),
	}}
	world.OpenThreads = []models.PlotThread{{
		ID: "t1", Title: "密信", Obligation: "交到某门", PlantedContext: "某人在井边捡到密信。",
		RelatedCharacters: []string{"某人"}, Status: models.PlotThreadResolved, UpdatedAt: models.Now(),
	}}
	world.Corpus = []models.CorpusEntry{{
		ID: "sample1", Title: "原著节选", Category: "仿写样本",
		Text: "雨落在某城的铁皮屋顶上，声音短促。他握紧刀柄，没有回头。门后有人轻轻呼吸。",
	}}

	delta, style, report := SeedLegacyWorld(world, "保持冷峻", "root", models.Now())
	if report.EntityCount != 2 || report.DirectiveCount != 2 || report.ThreadCount != 1 {
		t.Fatalf("report = %+v", report)
	}
	if len(delta.FactEvents) != 6 {
		t.Fatalf("facts = %d: %+v", len(delta.FactEvents), delta.FactEvents)
	}
	if len(delta.EpistemicBeliefs) != 1 || delta.EpistemicBeliefs[0].KnowsSecret != true {
		t.Fatalf("beliefs = %+v", delta.EpistemicBeliefs)
	}
	if len(delta.ThreadEvents) != 2 {
		t.Fatalf("thread events = %+v", delta.ThreadEvents)
	}
	if delta.ThreadEvents[0].Kind != ThreadPlant || delta.ThreadEvents[1].Kind != ThreadMarkSatisfied {
		t.Fatalf("thread events = %+v", delta.ThreadEvents)
	}
	if delta.ThreadEvents[0].Goal == nil || *delta.ThreadEvents[0].Goal != "密信：交到某门" {
		t.Fatalf("goal = %+v", delta.ThreadEvents[0].Goal)
	}
	if style.StyleTemplate != "短句白描" || style.CentroidExemplar == nil || style.CentroidExemplar.ID != "sample1" {
		t.Fatalf("style = %+v", style)
	}
	page := EntityPage{}
	for _, item := range delta.EntityPageUpserts {
		if item.ID == "c1" {
			page = item
		}
	}
	if page.Name != "某人" || !page.Enabled || len(page.HardBoundaries) != 2 {
		t.Fatalf("page = %+v", page)
	}
	if !strings.Contains(delta.DirectiveAdds[0].VerbatimRule, "现代热兵器") {
		t.Fatalf("directives = %+v", delta.DirectiveAdds)
	}
}

func TestSeedLegacyWorldRegeneratesDuplicateIDs(t *testing.T) {
	world := models.NewWorldBook()
	world.Characters = []models.CharacterCard{
		{ID: "same", Name: "甲", UpdatedAt: models.Now()},
		{ID: "same", Name: "乙", UpdatedAt: models.Now()},
	}
	delta, _, report := SeedLegacyWorld(world, "", "root", models.Now())
	if report.EntityCount != 2 {
		t.Fatalf("report = %+v", report)
	}
	if delta.EntityPageUpserts[0].ID == delta.EntityPageUpserts[1].ID {
		t.Fatalf("duplicate ids: %+v", delta.EntityPageUpserts)
	}
}
