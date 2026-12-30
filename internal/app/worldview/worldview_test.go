package worldview

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

func TestCharacterDetailAndActions(t *testing.T) {
	card := &models.CharacterCard{
		ID:       "c1",
		Name:     "林渊",
		Identity: "剑修",
		Aliases:  []string{"阿渊"},
		Memories: []models.CharacterMemory{{Content: "初遇"}},
	}
	var savedToLib, deleted bool
	tt := ui.NewTester(func() {
		CharacterDetail(CharacterDetailProps{
			Card:            card,
			Groups:          []models.CharacterGroup{{ID: "g1", Name: "主角团"}},
			OnSaveToLibrary: func() { savedToLib = true },
			OnDelete:        func() { deleted = true },
		})
	}, 900, 900)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{"林渊", "动机与边界", "记忆与关系", "别名：阿渊", "已记录 1 条经历", "存入人物卡库", "删除人物"} {
		if !tt.HasText(want) {
			t.Fatalf("CharacterDetail missing %q; texts=%q", want, tt.Texts())
		}
	}
	if err := tt.Click("存入人物卡库"); err != nil {
		t.Fatalf("click save to library: %v", err)
	}
	if err := tt.Click("删除人物"); err != nil {
		t.Fatalf("click delete: %v", err)
	}
	if !savedToLib || !deleted {
		t.Fatalf("savedToLib=%v deleted=%v", savedToLib, deleted)
	}
}

func TestEventAndEntryDetail(t *testing.T) {
	ev := &models.EventCard{
		ID:         "e1",
		Title:      "雨夜截杀",
		Scene:      "城南石桥",
		Characters: []string{"林渊", "苏晚"},
	}
	var deletedEvent, deletedEntry bool
	tt := ui.NewTester(func() {
		EventDetail(EventDetailProps{
			Event:    ev,
			OnDelete: func() { deletedEvent = true },
		})
	}, 800, 700)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{"雨夜截杀", "前因后果", "涉及人物：林渊、苏晚", "删除事件"} {
		if !tt.HasText(want) {
			t.Fatalf("EventDetail missing %q; texts=%q", want, tt.Texts())
		}
	}
	if err := tt.Click("删除事件"); err != nil {
		t.Fatalf("click delete event: %v", err)
	}
	if !deletedEvent {
		t.Fatal("expected OnDelete for event")
	}

	mode := models.WorldbookKeyword
	keysDraft := "青霜, 古剑"
	entry := &models.WorldbookEntry{
		ID:             "w1",
		Title:          "青霜剑",
		Body:           "上古名剑。",
		ActivationMode: &mode,
		Keys:           []string{"青霜", "古剑"},
		Enabled:        true,
	}
	tt2 := ui.NewTester(func() {
		EntryDetail(EntryDetailProps{
			Entry:     entry,
			KeysDraft: &keysDraft,
			OnDelete:  func() { deletedEntry = true },
		})
	}, 800, 700)
	t.Cleanup(tt2.Close)
	tt2.Frame()

	for _, want := range []string{"青霜剑", "触发", "触发方式", "删除条目"} {
		if !tt2.HasText(want) {
			t.Fatalf("EntryDetail missing %q; texts=%q", want, tt2.Texts())
		}
	}
	if _, ok := tt2.AccessByRole(ui.RoleTextField, "关键词（逗号分隔）"); !ok {
		t.Fatalf("expected keyword input for keyword-mode worldbook entry; texts=%q", tt2.Texts())
	}
	if err := tt2.Click("删除条目"); err != nil {
		t.Fatalf("click delete entry: %v", err)
	}
	if !deletedEntry {
		t.Fatal("expected OnDelete for entry")
	}
}

func TestStyleSectionActions(t *testing.T) {
	world := models.WorldBook{
		LongTermRules: "保持冷峻克制。",
		StyleTemplate: "示例段落。",
		StyleNotes:    "短句为主。",
	}
	rulesRev := ui.NewSignal[uint64](0)
	rulesActive := false
	var stopped, updated, refreshed bool
	tt := ui.NewTester(func() {
		StyleSection(StyleProps{
			World:            &world,
			Wide:             true,
			ContentWidth:     960,
			RulesRev:         rulesRev,
			RulesActive:      func() bool { return rulesActive },
			RulesStatus:      func() string { return "上次归纳：刚刚" },
			OnStopRules:      func() { stopped = true },
			OnUpdateRules:    func() { updated = true },
			OnRefreshFromDoc: func() { refreshed = true },
		})
	}, 1024, 720)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{"长期规则", "仿写模板", "文风笔记", "上次归纳：刚刚", "从最近对话归纳规则", "从正文提炼"} {
		if !tt.HasText(want) {
			t.Fatalf("StyleSection missing %q; texts=%q", want, tt.Texts())
		}
	}
	if err := tt.Click("从最近对话归纳规则"); err != nil {
		t.Fatalf("click update rules: %v", err)
	}
	if err := tt.Click("从正文提炼"); err != nil {
		t.Fatalf("click refresh style: %v", err)
	}
	if !updated || !refreshed {
		t.Fatalf("updated=%v refreshed=%v", updated, refreshed)
	}

	rulesActive = true
	rulesRev.Set(1)
	tt.Frame()
	if err := tt.Click("停止"); err != nil {
		t.Fatalf("click stop rules: %v", err)
	}
	if !stopped {
		t.Fatal("expected OnStopRules")
	}
}
