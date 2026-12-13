package models

import (
	"encoding/json"
	"testing"
)

func TestNormalizePresetURL(t *testing.T) {
	anth := WireAnthropicMessages
	chat := WireChatCompletions
	custom := PresetZai

	s := NewSettings()
	s.Providers = []ProviderSetting{
		{
			ID:           "p1",
			Kind:         ProviderOpenAICompatible,
			Preset:       &custom,
			WireProtocol: &anth,
			BaseURL:      "https://open.bigmodel.cn/api/paas/v4",
		},
		{
			ID:           "p2",
			Kind:         ProviderOpenAICompatible,
			Preset:       &custom,
			WireProtocol: &chat,
			BaseURL:      "https://open.bigmodel.cn/api/anthropic",
		},
		{
			ID:           "p3",
			Kind:         ProviderOpenAICompatible,
			Preset:       &custom,
			WireProtocol: &anth,
			BaseURL:      "https://proxy.example.com/custom",
		},
	}
	s.Normalize()

	if got := s.Providers[0].BaseURL; got != "https://open.bigmodel.cn/api/anthropic" {
		t.Errorf("p1 BaseURL = %q", got)
	}
	if got := s.Providers[1].BaseURL; got != "https://open.bigmodel.cn/api/paas/v4" {
		t.Errorf("p2 BaseURL = %q", got)
	}
	if got := s.Providers[2].BaseURL; got != "https://proxy.example.com/custom" {
		t.Errorf("p3 BaseURL = %q", got)
	}
}

func TestNormalizeRepairsProviderIDAndNestedSlices(t *testing.T) {
	s := AppSettings{
		Providers: []ProviderSetting{{Kind: ProviderOpenRouter}},
		CorpusLibraries: []CorpusLibrary{{
			ID:      "lib1",
			Entries: []CorpusEntry{{ID: "e1"}},
		}},
		CharacterLibrary: []CharacterCard{{ID: "c1"}},
	}
	s.Normalize()

	if s.Providers[0].ID == "" {
		t.Fatal("expected empty provider ID to be repaired")
	}
	if s.ActiveProviderID != s.Providers[0].ID {
		t.Fatalf("ActiveProviderID = %q, want %q", s.ActiveProviderID, s.Providers[0].ID)
	}
	lib := s.CorpusLibraries[0]
	if lib.ProcessedKeys == nil || lib.DeletedTextKeys == nil || lib.ClassifiedKeys == nil || lib.Entries[0].Tags == nil {
		t.Fatalf("expected non-nil nested CorpusLibrary slices: %+v", lib)
	}
	card := s.CharacterLibrary[0]
	if card.Aliases == nil || card.CustomEntries == nil || card.Memories == nil || card.SnapshotConflicts == nil {
		t.Fatalf("expected non-nil nested CharacterCard slices: %+v", card)
	}
}

func TestDateUnmarshalJSONNull(t *testing.T) {
	d := Now()
	if err := json.Unmarshal([]byte("null"), &d); err != nil {
		t.Fatalf("UnmarshalJSON(null) error = %v", err)
	}
	if !d.IsZero() {
		t.Fatalf("expected zero Date after unmarshaling null, got %v", d)
	}
	if err := json.Unmarshal([]byte(`""`), &d); err == nil {
		t.Fatal("expected error for empty string date")
	}
}
