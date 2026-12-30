package app

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

func TestSettingsTabsUpdateBodyWithoutPageRebuild(t *testing.T) {
	a := newTestApp(t)
	tt := openHygieneRoute(t, a, "/settings")

	if !tt.HasText("上下文预算") {
		t.Fatalf("initial settings body missing: %q", tt.Texts())
	}
	clickWithoutPageRebuild(t, tt, a, "外观与交互")
	if a.settingsCtrl.currentSettingsTab() != settingsTabAppearance {
		t.Fatalf("appearance tab state = %d", a.settingsCtrl.currentSettingsTab())
	}
	if !tt.HasText("明暗外观") || tt.HasText("上下文预算") {
		t.Fatalf("appearance body did not replace the provider body: %q", tt.Texts())
	}

	clickWithoutPageRebuild(t, tt, a, "关于")
	if a.settingsCtrl.currentSettingsTab() != settingsTabAbout || !tt.HasText("Power by Fr33") {
		t.Fatalf("about body missing: state=%d texts=%q", a.settingsCtrl.currentSettingsTab(), tt.Texts())
	}
	assertReactiveClean(t, tt)
}

func TestWorldTabsUpdateSectionWithoutPageRebuild(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("世界页签切换")
	tt := openHygieneRoute(t, a, "/world/"+a.session.Project.ID)

	if !tt.HasText("从正文提取设定") {
		t.Fatalf("overview section missing: %q", tt.Texts())
	}
	clickWithoutPageRebuild(t, tt, a, "人物卡")
	if a.world.worldSectionSignal().Peek() != "人物卡" {
		t.Fatalf("character section = %q", a.world.worldSectionSignal().Peek())
	}
	if !tt.HasText("只带上勾选的人物。") {
		t.Fatalf("character section body missing: %q", tt.Texts())
	}

	clickWithoutPageRebuild(t, tt, a, "世界书")
	if a.world.worldSectionSignal().Peek() != "世界书" || !tt.HasText("常驻条目每轮带上，关键词条目在正文出现时触发。") {
		t.Fatalf("worldbook section missing: state=%q texts=%q", a.world.worldSectionSignal().Peek(), tt.Texts())
	}
	assertReactiveClean(t, tt)
}

func TestSkillSelectionUpdatesEditorWithoutPageRebuild(t *testing.T) {
	a := newTestApp(t)
	a.settings.Skills = []models.Skill{
		{ID: "skill-a", Name: "技能甲", Content: "甲内容", Enabled: true},
		{ID: "skill-b", Name: "技能乙", Content: "乙内容", Enabled: true},
	}
	a.skills.setSelected("skill-a")
	tt := openHygieneRoute(t, a, "/materials/skills")

	assertTextFieldValue(t, tt, "技能名", "技能甲")
	clickWithoutPageRebuild(t, tt, a, "技能乙")
	if a.skills.selectedSignal().Peek() != "skill-b" {
		t.Fatalf("skillsSelected = %q", a.skills.selectedSignal().Peek())
	}
	assertTextFieldValue(t, tt, "技能名", "技能乙")
	assertReactiveClean(t, tt)
}

func TestUniverseSelectionUpdatesEditorWithoutPageRebuild(t *testing.T) {
	a := newTestApp(t)
	a.settings.UniverseEntries = []models.UniverseEntry{
		{ID: "universe-a", Title: "资料甲", Body: "甲内容", Kind: models.UniversePreset, Enabled: true, UpdatedAt: models.Now()},
		{ID: "universe-b", Title: "资料乙", Body: "乙内容", Kind: models.UniverseWorldbook, Enabled: true, UpdatedAt: models.Now()},
	}
	a.universe.setSelected("universe-a")
	tt := openHygieneRoute(t, a, "/universe")

	assertTextFieldValue(t, tt, "标题", "资料甲")
	clickWithoutPageRebuild(t, tt, a, "资料乙")
	if a.universe.selectedSignal().Peek() != "universe-b" {
		t.Fatalf("universeSelected = %q", a.universe.selectedSignal().Peek())
	}
	assertTextFieldValue(t, tt, "标题", "资料乙")
	assertReactiveClean(t, tt)
}

func TestCorpusSelectionUpdatesEditorWithoutPageRebuild(t *testing.T) {
	a := newTestApp(t)
	a.settings.CorpusLibraries = []models.CorpusLibrary{{
		ID:      "corpus-lib",
		Name:    "描写库",
		Enabled: true,
		Entries: []models.CorpusEntry{
			{ID: "corpus-a", Title: "语料甲", Category: "环境", Text: "甲句", Tags: []string{}},
			{ID: "corpus-b", Title: "语料乙", Category: "动作", Text: "乙句", Tags: []string{}},
		},
	}}
	a.corpus.setSelected("corpus-a")
	tt := ui.NewTester(a.View, 1280, 1400)
	t.Cleanup(tt.Close)
	a.router.Push("/materials/corpus")
	settlePage(tt)

	findField := func(value string) (ui.AccessInfo, bool) {
		for _, info := range tt.AccessAll() {
			if info.Role == ui.RoleTextField && info.Value == value && info.Bounds.W > 0 && info.Bounds.H > 0 {
				return info, true
			}
		}
		return ui.AccessInfo{}, false
	}
	if _, ok := findField("语料甲"); !ok {
		t.Fatalf("initial corpus editor is missing: %q", tt.Texts())
	}
	clickWithoutPageRebuild(t, tt, a, "语料乙")
	if a.corpus.selectedSignal().Peek() != "corpus-b" {
		t.Fatalf("corpusSelected = %q", a.corpus.selectedSignal().Peek())
	}
	if _, ok := findField("语料乙"); !ok {
		t.Fatalf("corpus editor did not follow selection: %q", tt.Texts())
	}
	assertReactiveClean(t, tt)
}

func assertWorldIndexNotRemade(t *testing.T, tt *ui.Tester, from int) {
	t.Helper()
	for _, r := range remakesSince(tt, from) {
		if strings.Contains(r.At, "worldview/index.go:") {
			t.Fatalf("entity selection remade the world index list at %s", r.At)
		}
	}
}

func TestWorldEntitySelectionUpdatesDetailWithoutPageRebuild(t *testing.T) {
	cases := []struct {
		name         string
		projectTitle string
		kind         string
		section      worldSection
		fieldLabel   string
		firstName    string
		secondName   string
		signalName   string
		seed         func(a *App)
		selectFirst  func(a *App)
		selected     func(a *App) int
	}{
		{
			name:         "character",
			projectTitle: "人物选择",
			kind:         "character",
			section:      "人物卡",
			fieldLabel:   "姓名",
			firstName:    "人物甲",
			secondName:   "人物乙",
			signalName:   "worldCharacter",
			seed: func(a *App) {
				a.session.Payload.World.Characters = []models.CharacterCard{
					models.NewCharacterCard("人物甲"),
					models.NewCharacterCard("人物乙"),
				}
			},
			selectFirst: func(a *App) { a.world.setWorldCharacter(0) },
			selected:    func(a *App) int { return a.world.worldCharacterSignal().Peek() },
		},
		{
			name:         "event",
			projectTitle: "事件选择",
			kind:         "event",
			section:      "事件卡",
			fieldLabel:   "标题",
			firstName:    "事件甲",
			secondName:   "事件乙",
			signalName:   "worldEvent",
			seed: func(a *App) {
				a.session.Payload.World.Events = []models.EventCard{
					models.NewEventCard("事件甲"),
					models.NewEventCard("事件乙"),
				}
			},
			selectFirst: func(a *App) { a.world.setWorldEvent(0) },
			selected:    func(a *App) int { return a.world.worldEventSignal().Peek() },
		},
		{
			name:         "worldbook entry",
			projectTitle: "世界书选择",
			kind:         "worldbook entry",
			section:      "世界书",
			fieldLabel:   "标题",
			firstName:    "条目甲",
			secondName:   "条目乙",
			signalName:   "worldWorldbook",
			seed: func(a *App) {
				a.session.Payload.World.WorldbookEntries = []models.WorldbookEntry{
					{ID: "worldbook-a", Title: "条目甲", Body: "甲内容", Enabled: true, UpdatedAt: models.Now()},
					{ID: "worldbook-b", Title: "条目乙", Body: "乙内容", Enabled: true, UpdatedAt: models.Now()},
				}
			},
			selectFirst: func(a *App) { a.world.setWorldWorldbook(0) },
			selected:    func(a *App) int { return a.world.worldWorldbookSignal().Peek() },
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestApp(t)
			a.NewProject(tc.projectTitle)
			tc.seed(a)
			a.world.setWorldSection(tc.section)
			tc.selectFirst(a)
			tt := openHygieneRoute(t, a, "/world/"+a.session.Project.ID)

			assertTextFieldValue(t, tt, tc.fieldLabel, tc.firstName)
			from := len(tt.Remakes())
			clickWithoutPageRebuild(t, tt, a, tc.secondName)
			if got := tc.selected(a); got != 1 {
				t.Fatalf("%s = %d, want 1", tc.signalName, got)
			}
			assertTextFieldValue(t, tt, tc.fieldLabel, tc.secondName)
			if old, ok := tt.AccessByRole(ui.RoleButton, tc.firstName); !ok || old.Selected {
				t.Fatalf("previous %s row stayed selected: %+v, %v", tc.kind, old, ok)
			}
			if cur, ok := tt.AccessByRole(ui.RoleButton, tc.secondName); !ok || !cur.Selected {
				t.Fatalf("selected %s row did not highlight: %+v, %v", tc.kind, cur, ok)
			}
			assertWorldIndexNotRemade(t, tt, from)
			assertReactiveClean(t, tt)
		})
	}
}

func TestPromptReviewSelectionUpdatesDetailWithoutPageRebuild(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("回看切换")
	s := a.session
	first := models.RequestSnapshot{
		ID: "snap-a", CreatedAt: models.Now(), ModelID: "model-a",
		Messages:             []models.LLMMessage{{Role: "user", Content: "第一条提示"}},
		EstimatedInputTokens: 100, InputBudgetTokens: 30000,
	}
	second := models.RequestSnapshot{
		ID: "snap-b", CreatedAt: models.Now(), ModelID: "model-b",
		Messages:             []models.LLMMessage{{Role: "user", Content: "第二条提示"}},
		EstimatedInputTokens: 200, InputBudgetTokens: 30000,
	}
	s.Payload.RequestSnapshots = []models.RequestSnapshot{first, second}
	tt := openHygieneRoute(t, a, "/prompts/"+s.Project.ID)

	if !tt.HasText("第一条提示") || tt.HasText("第二条提示") {
		t.Fatalf("initial prompt detail = %q", tt.Texts())
	}
	firstLabel := first.CreatedAt.Format("01-02 15:04") + " " + first.ModelID
	secondLabel := second.CreatedAt.Format("01-02 15:04") + " " + second.ModelID
	clickWithoutPageRebuild(t, tt, a, secondLabel)
	if a.promptReview.selectedSignal().Peek() != 1 {
		t.Fatalf("selectedPrompt = %d", a.promptReview.selectedSignal().Peek())
	}
	if !tt.HasText("第二条提示") || tt.HasText("第一条提示") {
		t.Fatalf("prompt detail did not follow selection: %q", tt.Texts())
	}
	if old, ok := tt.AccessByRole(ui.RoleButton, firstLabel); !ok || old.Selected {
		t.Fatalf("previous snapshot row stayed selected: %+v, %v", old, ok)
	}
	if cur, ok := tt.AccessByRole(ui.RoleButton, secondLabel); !ok || !cur.Selected {
		t.Fatalf("selected snapshot row did not highlight: %+v, %v", cur, ok)
	}
	assertReactiveClean(t, tt)
}

func TestAgentSelectionUpdatesEditorAndBindingsWithoutPageRebuild(t *testing.T) {
	a := newTestApp(t)
	a.agents.Set([]models.AgentProfile{
		{ID: "agent-a", Name: "Agent 甲", Role: "甲角色", SystemPrompt: "甲提示", ModelRole: "writing", Enabled: true},
		{ID: "agent-b", Name: "Agent 乙", Role: "乙角色", SystemPrompt: "乙提示", ModelRole: "writing", Enabled: true},
	})
	a.skillProfiles.Set([]models.SkillProfile{{
		ID: "skill-a", Name: "共享技能", Prompt: "共享提示", Enabled: true, BoundAgentIDs: []string{"agent-a"},
	}})
	a.settingsCtrl.setActiveAgent("agent-a")
	a.router.Replace(settingsRoute(settingsTabWriting))
	tt := ui.NewTester(a.View, 1280, 2200)
	t.Cleanup(tt.Close)
	settlePage(tt)

	assertTextFieldValue(t, tt, "Agent 名称", "Agent 甲")
	if !tt.HasExactText("已绑定当前") {
		t.Fatalf("initial skill binding state missing: %q", tt.Texts())
	}
	clickWithoutPageRebuild(t, tt, a, "Agent 乙")
	if a.settingsCtrl.activeAgentSignal().Peek() != "agent-b" {
		t.Fatalf("activeAgentID = %q", a.settingsCtrl.activeAgentSignal().Peek())
	}
	assertTextFieldValue(t, tt, "Agent 名称", "Agent 乙")
	assertTextFieldValue(t, tt, "角色定位", "乙角色")
	if tt.HasExactText("已绑定当前") || !tt.HasExactText("绑定当前") {
		t.Fatalf("skill bindings did not follow selection: %q", tt.Texts())
	}
	if old, ok := tt.AccessByRole(ui.RoleTab, "Agent 甲"); !ok || old.Selected {
		t.Fatalf("previous agent tab stayed selected: %+v, %v", old, ok)
	}
	if cur, ok := tt.AccessByRole(ui.RoleTab, "Agent 乙"); !ok || !cur.Selected {
		t.Fatalf("selected agent tab did not highlight: %+v, %v", cur, ok)
	}
	assertReactiveClean(t, tt)
}

func TestArchiveProjectSelectionUpdatesTargetWithoutPageRebuild(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("归档书")
	firstID := a.session.Project.ID
	a.NewProject("归档书")
	secondID := a.session.Project.ID
	a.router.Replace(settingsRoute(settingsTabArchive))
	tt := ui.NewTester(a.View, 1280, 900)
	t.Cleanup(tt.Close)
	settlePage(tt)

	projects := a.shelf.visibleProjects(false)
	if len(projects) != 2 {
		t.Fatalf("archive projects = %d, want 2", len(projects))
	}
	labels := make(map[string]string, len(projects))
	for i, project := range projects {
		labels[project.ID] = fmt.Sprintf("归档书（%d）", i+1)
	}
	initialID := a.archive.archiveProjectSignal().Peek()
	initialTitle, targetTitle, targetID := "", "", ""
	for _, project := range projects {
		if project.ID == initialID {
			initialTitle = labels[project.ID]
		} else {
			targetTitle = labels[project.ID]
			targetID = project.ID
		}
	}
	if initialTitle == "" || targetTitle == "" {
		t.Fatalf("initialID = %q, projects = %+v", initialID, projects)
	}
	if targetID != firstID && targetID != secondID {
		t.Fatalf("targetID = %q, want one of %q / %q", targetID, firstID, secondID)
	}
	clickWithoutPageRebuild(t, tt, a, initialTitle)
	settlePage(tt)
	clickWithoutPageRebuild(t, tt, a, targetTitle)
	settlePage(tt)

	got, ok := a.archive.archiveProject(projects)
	if !ok || got.ID != targetID {
		t.Fatalf("active archive target = %+v, %v; want %q", got, ok, targetID)
	}
	if a.archive.archiveProjectSignal().Peek() != targetID {
		t.Fatalf("archiveProjectID = %q, want %q", a.archive.archiveProjectSignal().Peek(), targetID)
	}
	if !tt.HasText(targetTitle) {
		t.Fatalf("archive selector did not update: %q", tt.Texts())
	}
	assertReactiveClean(t, tt)
}
