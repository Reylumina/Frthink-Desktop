package worldview

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

func TestCharacterDetailAndActions(t *testing.T) {
	card := &models.CharacterCard{
		ID:           "c1",
		Name:         "林渊",
		Identity:     "剑修",
		Aliases:      []string{"阿渊"},
		VoiceSamples: []string{"剑出无悔。"},
		CustomEntries: []models.CharacterCardCustomEntry{
			{ID: "ce1", Title: "佩剑", Body: "青霜剑。"},
		},
		Memories: []models.CharacterMemory{{Content: "初遇"}},
	}
	var savedToLib, deleted, changed bool
	rev := ui.NewSignal[uint64](0)
	tt := ui.NewTester(func() {
		ui.Dynamic(func() {
			rev.Get()
			CharacterDetail(CharacterDetailProps{
				Card:            card,
				Groups:          []models.CharacterGroup{{ID: "g1", Name: "主角团"}},
				OnSaveToLibrary: func() { savedToLib = true },
				OnDelete:        func() { deleted = true },
				OnChanged: func() {
					changed = true
					rev.Set(rev.Peek() + 1)
				},
			})
		})
	}, 900, 1100)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{"林渊", "动机与边界", "记忆与关系", "自定义词条", "添加词条", "已记录 1 条经历", "存入人物卡库", "删除人物"} {
		if !tt.HasText(want) {
			t.Fatalf("CharacterDetail missing %q; texts=%q", want, tt.Texts())
		}
	}
	if _, ok := tt.AccessByRole(ui.RoleTextField, "别名（逗号分隔）"); !ok {
		t.Fatalf("expected editable aliases field; texts=%q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleTextField, "对白示例（每行一句）"); !ok {
		t.Fatalf("expected editable voice samples field; texts=%q", tt.Texts())
	}
	if err := tt.Click("添加词条"); err != nil {
		t.Fatalf("click add custom entry: %v", err)
	}
	tt.Frame()
	if !changed || len(card.CustomEntries) != 2 {
		t.Fatalf("after add custom entry: changed=%v len=%d", changed, len(card.CustomEntries))
	}
	if err := tt.Click("删除词条"); err != nil {
		t.Fatalf("click delete custom entry: %v", err)
	}
	tt.Frame()
	if len(card.CustomEntries) != 1 {
		t.Fatalf("after delete custom entry: len=%d, want 1", len(card.CustomEntries))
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

func TestSettingNarrativeCards(t *testing.T) {
	world := models.NewWorldBook()
	world.Relationships = []string{"林渊 与 苏晚：师徒"}
	world.OpenThreads = []models.PlotThread{
		{ID: "pt1", Title: "断剑之谜", Obligation: "查明剑身铭文来源", Status: models.PlotThreadOpen},
	}
	rev := ui.NewSignal[uint64](0)
	var changed int
	var openedRoleplay bool
	tt := ui.NewTester(func() {
		ui.Dynamic(func() {
			rev.Get()
			SettingSection(SettingProps{
				World:          &world,
				Wide:           true,
				ContentWidth:   960,
				OnOpenRoleplay: func() { openedRoleplay = true },
				OnChange:       func() { changed++ },
				OnLocalChanged: func() {
					changed++
					rev.Set(rev.Peek() + 1)
				},
			})
		})
	}, 1024, 900)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{"开始演绎", "人物关系", "主线 / 未解线索", "添加线索", "已回收"} {
		if !tt.HasText(want) {
			t.Fatalf("SettingSection missing %q; texts=%q", want, tt.Texts())
		}
	}
	if err := tt.Click("开始演绎"); err != nil {
		t.Fatalf("click open roleplay: %v", err)
	}
	if !openedRoleplay {
		t.Fatal("expected OnOpenRoleplay to be called")
	}
	if err := tt.Click("添加线索"); err != nil {
		t.Fatalf("click add thread: %v", err)
	}
	tt.Frame()
	if len(world.OpenThreads) != 2 {
		t.Fatalf("after add thread: len=%d, want 2", len(world.OpenThreads))
	}
	if err := tt.Click("删除线索"); err != nil {
		t.Fatalf("click delete thread: %v", err)
	}
	tt.Frame()
	if len(world.OpenThreads) != 1 || changed == 0 {
		t.Fatalf("after delete thread: len=%d changed=%d", len(world.OpenThreads), changed)
	}
}

func TestEventAndEntryDetail(t *testing.T) {
	ev := &models.EventCard{
		ID:         "e1",
		Title:      "雨夜截杀",
		Scene:      "城南石桥",
		Characters: []string{"林渊", "苏晚"},
	}
	var deletedEvent, extractedEvent, deletedEntry bool
	tt := ui.NewTester(func() {
		EventDetail(EventDetailProps{
			Event:            ev,
			OnExtractFromDoc: func() { extractedEvent = true },
			OnDelete:         func() { deletedEvent = true },
		})
	}, 800, 700)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{"雨夜截杀", "前因后果", "涉及人物：林渊、苏晚", "从正文归纳", "删除事件"} {
		if !tt.HasText(want) {
			t.Fatalf("EventDetail missing %q; texts=%q", want, tt.Texts())
		}
	}
	if err := tt.Click("从正文归纳"); err != nil {
		t.Fatalf("click extract event: %v", err)
	}
	if !extractedEvent {
		t.Fatal("expected OnExtractFromDoc for event")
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
		ID:                         "w1",
		Title:                      "青霜剑",
		Body:                       "上古名剑。",
		ActivationMode:             &mode,
		Keys:                       []string{"青霜", "古剑"},
		Enabled:                    true,
		RoleplayMountMode:          "TRIGGERED",
		RoleplaySummary:            "主角佩剑",
		RoleplayKeywords:           []string{"拔剑", "青霜"},
		RoleplayStickyTurns:        3,
		RoleplayTriggerProbability: 80,
	}
	var entryChanges int
	tt2 := ui.NewTester(func() {
		EntryDetail(EntryDetailProps{
			Entry:     entry,
			KeysDraft: &keysDraft,
			OnChange:  func() { entryChanges++ },
			OnDelete:  func() { deletedEntry = true },
		})
	}, 800, 900)
	t.Cleanup(tt2.Close)
	tt2.Frame()

	for _, want := range []string{"青霜剑", "触发", "触发方式", "演绎触发设置", "删除条目"} {
		if !tt2.HasText(want) {
			t.Fatalf("EntryDetail missing %q; texts=%q", want, tt2.Texts())
		}
	}
	if _, ok := tt2.AccessByRole(ui.RoleTextField, "关键词（逗号分隔）"); !ok {
		t.Fatalf("expected keyword input for keyword-mode worldbook entry; texts=%q", tt2.Texts())
	}
	if tt2.HasText("挂载模式") {
		t.Fatalf("expected roleplay trigger collapsible to start collapsed; texts=%q", tt2.Texts())
	}
	if err := tt2.Click("演绎触发设置"); err != nil {
		t.Fatalf("click roleplay trigger collapsible: %v", err)
	}
	tt2.Frame()
	for _, want := range []string{"挂载模式", "粘滞回合", "触发概率 %"} {
		if !tt2.HasText(want) {
			t.Fatalf("expanded roleplay trigger collapsible missing %q; texts=%q", want, tt2.Texts())
		}
	}
	for _, label := range []string{"演绎摘要", "触发关键词（逗号分隔）", "粘滞回合", "触发概率 %"} {
		if _, ok := tt2.AccessByRole(ui.RoleTextField, label); !ok {
			t.Fatalf("expected %q field in roleplay trigger collapsible; texts=%q", label, tt2.Texts())
		}
	}
	if entryChanges != 0 {
		t.Fatalf("expanding collapsible should not trigger OnChange; got %d", entryChanges)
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
	var stopped, updated, refreshed bool
	tt := ui.NewTester(func() {
		ui.Dynamic(func() {
			rev := rulesRev.Get()
			StyleSection(StyleProps{
				World:            &world,
				Wide:             true,
				ContentWidth:     960,
				RulesActive:      rev > 0,
				RulesStatus:      "上次归纳：刚刚",
				OnStopRules:      func() { stopped = true },
				OnUpdateRules:    func() { updated = true },
				OnRefreshFromDoc: func() { refreshed = true },
			})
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

	rulesRev.Set(1)
	tt.Frame()
	if err := tt.Click("停止"); err != nil {
		t.Fatalf("click stop rules: %v", err)
	}
	if !stopped {
		t.Fatal("expected OnStopRules")
	}
}

func TestCharacterDetailRoleplayFieldsAndMemories(t *testing.T) {
	card := &models.CharacterCard{
		ID:                "c1",
		Name:              "林晚",
		SocialTendency:    "内敛谨慎",
		Initiative:        "被动回应",
		InitialImpression: "疏离而克制",
		Memories: []models.CharacterMemory{
			{ID: "m1", Content: "曾在雨夜救过主角", Evidence: "第三章"},
		},
	}
	changed := 0
	tt := ui.NewTester(func() {
		CharacterDetail(CharacterDetailProps{
			Card:      card,
			OnChange:  func() { changed++ },
			OnChanged: func() { changed++ },
		})
	}, 900, 1800)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, label := range []string{"社交倾向", "主动性", "初始印象", "新经历内容", "新经历依据"} {
		if _, ok := tt.AccessByRole(ui.RoleTextField, label); !ok {
			t.Fatalf("CharacterDetail missing field %q; texts=%q", label, tt.Texts())
		}
	}
	if !tt.HasText("曾在雨夜救过主角") || !tt.HasText("依据：第三章") {
		t.Fatalf("CharacterDetail missing existing memory; texts=%q", tt.Texts())
	}
	if err := tt.Click("删除经历"); err != nil {
		t.Fatalf("click delete memory: %v", err)
	}
	if len(card.Memories) != 0 || changed == 0 {
		t.Fatalf("after delete memory: len=%d changed=%d", len(card.Memories), changed)
	}
}

func TestSettingHeavyJobControls(t *testing.T) {
	world := models.NewWorldBook()
	var paused, resumed, deleted int
	stateSig := ui.NewSignal("running")
	idSig := ui.NewSignal("job-123")
	tt := ui.NewTester(func() {
		ui.Dynamic(func() {
			SettingSection(SettingProps{
				World:            &world,
				Wide:             true,
				ContentWidth:     960,
				HeavyJobID:       idSig.Get(),
				HeavyJobState:    stateSig.Get(),
				OnPauseHeavy:     func() { paused++ },
				OnResumeHeavy:    func() { resumed++ },
				OnDeleteHeavyJob: func() { deleted++ },
			})
		})
	}, 1024, 900)
	t.Cleanup(tt.Close)
	tt.Frame()

	if !tt.HasText("暂停") || !tt.HasText("删除任务") || tt.HasText("继续") {
		t.Fatalf("running job buttons unexpected; texts=%q", tt.Texts())
	}
	if err := tt.Click("暂停"); err != nil {
		t.Fatalf("click pause: %v", err)
	}
	if err := tt.Click("删除任务"); err != nil {
		t.Fatalf("click delete job: %v", err)
	}
	if paused != 1 || deleted != 1 {
		t.Fatalf("paused=%d deleted=%d", paused, deleted)
	}

	stateSig.Set("paused_safe_point")
	tt.Frame()
	if !tt.HasText("继续") || tt.HasText("暂停") || !tt.HasText("删除任务") {
		t.Fatalf("paused job buttons unexpected; texts=%q", tt.Texts())
	}
	if err := tt.Click("继续"); err != nil {
		t.Fatalf("click resume: %v", err)
	}
	if resumed != 1 {
		t.Fatalf("resumed=%d, want 1", resumed)
	}

	idSig.Set("")
	tt.Frame()
	if tt.HasText("暂停") || tt.HasText("继续") || tt.HasText("删除任务") {
		t.Fatalf("expected no heavy job buttons when HeavyJobID empty; texts=%q", tt.Texts())
	}
}
