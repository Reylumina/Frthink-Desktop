package roleplay_test

import (
	"slices"
	"testing"

	"frthink/internal/core/models"
	"frthink/internal/core/roleplay"
)

func TestBaselineFilterRoleplayWorldbook(t *testing.T) {
	world := roleplay.World{
		PlayerLocationID: "loc-1",
		Locations: []roleplay.Location{
			{ID: "loc-1", Name: "Old Harbor"},
			{ID: "loc-2", Name: "Back Alley"},
		},
	}
	entries := []models.WorldbookEntry{
		{ID: "disabled-entry", Enabled: false},
		{ID: "always-default", Enabled: true},
		{ID: "always-explicit", Enabled: true, RoleplayMountMode: " always "},
		{ID: "off", Enabled: true, RoleplayMountMode: "OFF"},
		{ID: "disabled-mode", Enabled: true, RoleplayMountMode: " disabled "},
		{ID: "unknown-mode", Enabled: true, RoleplayMountMode: "SEARCH"},
		{
			ID:                  "triggered-location",
			Enabled:             true,
			RoleplayMountMode:   "TRIGGERED",
			RoleplayLocationIDs: []string{"loc-1"},
		},
		{
			ID:                   "triggered-character",
			Enabled:              true,
			RoleplayMountMode:    "triggered",
			RoleplayCharacterIDs: []string{"missing", "c2"},
		},
		{
			ID:                "triggered-input-keyword",
			Enabled:           true,
			RoleplayMountMode: "TRIGGERED",
			RoleplayKeywords:  []string{"STORM"},
		},
		{
			ID:                "triggered-location-keyword",
			Enabled:           true,
			RoleplayMountMode: "PROGRESSIVE",
			RoleplayKeywords:  []string{" harbor "},
		},
		{
			ID:                   "progressive-character",
			Enabled:              true,
			RoleplayMountMode:    "PROGRESSIVE",
			RoleplayCharacterIDs: []string{"c1"},
		},
		{
			ID:                   "no-match",
			Enabled:              true,
			RoleplayMountMode:    "TRIGGERED",
			RoleplayLocationIDs:  []string{"loc-2"},
			RoleplayCharacterIDs: []string{"c9"},
			RoleplayKeywords:     []string{" \t", "never"},
		},
	}
	got := roleplay.FilterRoleplayWorldbook(world, entries, []string{"", "c1", "c2"}, "a storm approaches")
	want := []string{
		"always-default",
		"always-explicit",
		"triggered-location",
		"triggered-character",
		"triggered-input-keyword",
		"triggered-location-keyword",
		"progressive-character",
	}
	gotIDs := make([]string, len(got))
	for i, entry := range got {
		gotIDs[i] = entry.ID
	}
	if !slices.Equal(gotIDs, want) {
		t.Fatalf("FilterRoleplayWorldbook() = %v, want %v", gotIDs, want)
	}
}

func TestBaselineFilterRoleplayWorldbookEmptyInputs(t *testing.T) {
	if got := roleplay.FilterRoleplayWorldbook(roleplay.World{}, nil, nil, ""); len(got) != 0 {
		t.Fatalf("nil inputs returned %d entries", len(got))
	}
	entries := []models.WorldbookEntry{
		{ID: "no-match", Enabled: true, RoleplayMountMode: "TRIGGERED", RoleplayKeywords: []string{"x"}},
	}
	if got := roleplay.FilterRoleplayWorldbook(roleplay.World{}, entries, nil, ""); len(got) != 0 {
		t.Fatalf("unmatched entry returned %+v", got)
	}
}
