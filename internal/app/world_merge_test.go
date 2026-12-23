package app

import (
	"strings"
	"testing"

	"frthink/internal/core/models"
)

// A refresh runs in the background while the author can still edit world
// cards. Approving it must add only the lines the model produced, not replace
// the fields the author changed in the meantime.
func TestMergeWorldRefreshSnapshotPreservesLiveCardEdits(t *testing.T) {
	card := models.NewCharacterCard("林渊")
	card.Identity = "少年"
	card.Aliases = []string{"阿渊"}
	world := models.WorldBook{
		Characters:  []models.CharacterCard{card},
		PlotOutline: "旧主线",
		StyleNotes:  "旧文风",
	}
	baseline := models.SnapshotWorldRefreshBaseline(world)

	// Working copy the background refresh mutates.
	refreshed := world
	refreshed.Characters = append([]models.CharacterCard(nil), world.Characters...)
	models.MergeWorldRefresh(&refreshed, models.WorldRefreshPayload{Characters: []models.WorldRefreshCharacter{{
		Name:     "林渊",
		Aliases:  []string{"玄衣"},
		Identity: "剑客",
	}}})

	// Live world changed while the request was in flight.
	live := world
	live.Characters = append([]models.CharacterCard(nil), world.Characters...)
	live.Characters[0].Identity = "少年\n作者新设定"
	live.Characters[0].Aliases = append([]string(nil), world.Characters[0].Aliases...)
	live.PlotOutline = "旧主线\n作者新线索"

	models.MergeWorldRefreshSnapshot(&live, refreshed, baseline)

	liveCard := live.Characters[0]
	if !strings.Contains(liveCard.Identity, "作者新设定") || !strings.Contains(liveCard.Identity, "剑客") {
		t.Fatalf("identity lost an edit or the refresh line: %q", liveCard.Identity)
	}
	if !strings.Contains(strings.Join(liveCard.Aliases, ","), "玄衣") || !strings.Contains(strings.Join(liveCard.Aliases, ","), "阿渊") {
		t.Fatalf("aliases = %#v", liveCard.Aliases)
	}
	if !strings.Contains(live.PlotOutline, "作者新线索") {
		t.Fatalf("plot outline lost the author's line: %q", live.PlotOutline)
	}
	if strings.Count(liveCard.Identity, "少年") != 1 {
		t.Fatalf("baseline text was duplicated: %q", liveCard.Identity)
	}
}

// Deleting a card while a refresh is in flight must not let the approval
// resurrect it, and cards the refresh creates are still appended.
func TestMergeWorldRefreshSnapshotRespectsDeletesAndAddsNewCards(t *testing.T) {
	card := models.NewCharacterCard("林渊")
	world := models.WorldBook{Characters: []models.CharacterCard{card}}
	baseline := models.SnapshotWorldRefreshBaseline(world)
	refreshed := world
	refreshed.Characters = append([]models.CharacterCard(nil), world.Characters...)
	models.MergeWorldRefresh(&refreshed, models.WorldRefreshPayload{Characters: []models.WorldRefreshCharacter{
		{Name: "林渊", Identity: "剑客"},
		{Name: "苏晚", Identity: "医师"},
	}})

	live := models.WorldBook{}
	models.MergeWorldRefreshSnapshot(&live, refreshed, baseline)

	if len(live.Characters) != 1 || live.Characters[0].Name != "苏晚" {
		t.Fatalf("characters = %#v, want only the new card", live.Characters)
	}
}
