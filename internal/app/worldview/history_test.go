package worldview

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

func TestHistorySectionRestore(t *testing.T) {
	versions := []models.WorldVersionSnapshot{
		{
			ID:        "v1",
			Label:     "重型蒸馏前",
			CreatedAt: models.Now(),
			World: models.WorldBook{
				Setting: "旧世界设定",
				Characters: []models.CharacterCard{
					{ID: "c1", Name: "林渊"},
				},
				Events: []models.EventCard{
					{ID: "e1", Title: "旧事件"},
				},
				WorldbookEntries: []models.WorldbookEntry{
					{ID: "w1", Title: "旧条目"},
				},
			},
		},
	}
	var restored string
	tt := ui.NewTester(func() {
		HistorySection(HistoryProps{
			Versions:     versions,
			ContentWidth: 900,
			OnRestore:    func(id string) { restored = id },
		})
	}, 1000, 700)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{"重型蒸馏前", "人物 1", "事件 1", "世界书 1", "旧世界设定", "回滚到此版本"} {
		if !tt.HasText(want) {
			t.Fatalf("history missing %q; texts=%q", want, tt.Texts())
		}
	}
	if err := tt.Click("回滚到此版本"); err != nil {
		t.Fatalf("click restore: %v", err)
	}
	if restored != "v1" {
		t.Fatalf("restored=%q, want v1", restored)
	}
}

func TestHistorySectionEmpty(t *testing.T) {
	tt := ui.NewTester(func() {
		HistorySection(HistoryProps{ContentWidth: 900})
	}, 900, 500)
	t.Cleanup(tt.Close)
	tt.Frame()
	for _, want := range []string{"历史版本", "暂无历史版本"} {
		if !tt.HasText(want) {
			t.Fatalf("empty history missing %q; texts=%q", want, tt.Texts())
		}
	}
}
