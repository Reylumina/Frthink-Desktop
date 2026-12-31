package worldview

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

func TestEntryRoleplayTriggerCharacterAndLocationSelection(t *testing.T) {
	mode := models.WorldbookKeyword
	entry := &models.WorldbookEntry{
		ID:                "w1",
		Title:             "青云诀",
		Body:              "青云门心法。",
		ActivationMode:    &mode,
		Enabled:           true,
		RoleplayMountMode: "TRIGGERED",
		RoleplayCharacterIDs: []string{
			"c-stale",
		},
	}
	keysDraft := ""
	changes := 0
	tt := ui.NewTester(func() {
		EntryDetail(EntryDetailProps{
			Entry:     entry,
			KeysDraft: &keysDraft,
			Characters: []models.CharacterCard{
				{ID: "c1", Name: "林渊"},
				{ID: "c2", Name: "苏晚"},
			},
			Locations: []RoleplayTriggerOption{
				{ID: "loc-hall", Name: "正厅"},
				{ID: "loc-market", Name: "集市"},
			},
			OnChange: func() { changes++ },
		})
	}, 900, 1500)
	t.Cleanup(tt.Close)
	tt.Frame()

	if err := tt.Click("演绎触发设置"); err != nil {
		t.Fatalf("expand roleplay triggers: %v", err)
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	for _, want := range []string{"触发人物", "触发地点", "林渊", "苏晚", "正厅", "集市", "c-stale"} {
		if !tt.HasText(want) {
			t.Fatalf("trigger editor missing %q; texts=%q", want, tt.Texts())
		}
	}

	if err := tt.Click("林渊"); err != nil {
		t.Fatalf("select 林渊: %v", err)
	}
	tt.Frame()
	if err := tt.Click("苏晚"); err != nil {
		t.Fatalf("select 苏晚: %v", err)
	}
	tt.Frame()
	if !slices.Contains(entry.RoleplayCharacterIDs, "c1") || !slices.Contains(entry.RoleplayCharacterIDs, "c2") {
		t.Fatalf("character IDs = %v, want c1 and c2", entry.RoleplayCharacterIDs)
	}
	if err := tt.Click("正厅"); err != nil {
		t.Fatalf("select 正厅: %v", err)
	}
	tt.Frame()
	if !slices.Contains(entry.RoleplayLocationIDs, "loc-hall") {
		t.Fatalf("location IDs = %v, want loc-hall", entry.RoleplayLocationIDs)
	}
	if err := tt.Click("林渊"); err != nil {
		t.Fatalf("deselect 林渊: %v", err)
	}
	tt.Frame()
	if slices.Contains(entry.RoleplayCharacterIDs, "c1") || !slices.Contains(entry.RoleplayCharacterIDs, "c2") {
		t.Fatalf("character IDs after deselect = %v", entry.RoleplayCharacterIDs)
	}
	if changes == 0 {
		t.Fatal("expected OnChange after trigger selections")
	}
}
