package settingsview

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

func TestRulesPagePlainProps(t *testing.T) {
	projects := []models.Project{{ID: "p1", Title: "长夜"}}
	world := models.WorldBook{
		LongTermRules:            "保持第三人称限知视角。",
		SummaryUpdatedAt:         1700000000000,
		SummaryPreviousRevisions: []models.SummaryRevision{{Content: "旧版本"}},
	}
	draft := world.LongTermRules
	var started, restored bool

	tt := ui.NewTester(func() {
		RulesPage(RulesPageProps{
			Projects:         projects,
			SelectedID:       "p1",
			World:            world,
			WorldFromSession: true,
			Draft:            &draft,
			Notice:           "摘要已保存",
			TaskActive:       true,
			UpdatedLabel:     func(int64) string { return "2026-12-30 22:00" },
			OnStartEdit:      func(models.WorldBook) { started = true },
			OnRestorePrev:    func(string) { restored = true },
		})
	}, 960, 640)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{"保持第三人称限知视角。", "正在归纳长期规则…", "摘要已保存", "上次更新 2026-12-30 22:00"} {
		if !tt.HasText(want) {
			t.Fatalf("RulesPage missing %q; texts=%q", want, tt.Texts())
		}
	}
	if err := tt.Click("编辑摘要"); err != nil {
		t.Fatalf("click edit: %v", err)
	}
	if err := tt.Click("恢复上一版"); err != nil {
		t.Fatalf("click restore: %v", err)
	}
	if !started || !restored {
		t.Fatalf("started=%v restored=%v", started, restored)
	}
}
