package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

func TestSettingsPanelsRenderHeadless(t *testing.T) {
	app := newTestApp(t)
	defer app.Close()

	app.recordDiagnostic(models.DiagnosticEvent{
		TaskRef:   "diag-test-1",
		Operation: "chat_stream",
		Stage:     "complete",
		Result:    "ok",
		ElapsedMs: 42,
	})

	tester := ui.NewTester(app.View, 1280, 2200)

	// 1. PC Core card & FetchProviderModels button on /settings
	app.router.Replace("/settings")
	tester.Frame()
	if !tester.HasText("获取模型") {
		t.Fatalf("expected 获取模型 button on /settings")
	}
	if !tester.HasText("PC Core 联动") {
		t.Fatalf("expected PC Core card on /settings")
	}
	if err := tester.Click("生成新令牌"); err != nil {
		t.Fatalf("expected 生成新令牌 button on /settings: %v", err)
	}
	tester.Frame()
	if len(app.settings.CoreDeviceToken) < 32 {
		t.Fatalf("expected generated CoreDeviceToken >= 32 chars, got %d", len(app.settings.CoreDeviceToken))
	}

	// 2. Writing Agent & SkillProfile card on /materials
	app.router.Replace(settingsRoute(settingsTabWriting))
	tester.Frame()
	if !tester.HasText("写作 Agent 与技能") {
		t.Fatalf("expected Writing Agent card on /materials")
	}
	beforeAgents := len(app.agents.Peek())
	if err := tester.Click("新增 Agent"); err != nil {
		t.Fatalf("expected 新增 Agent action on /materials: %v", err)
	}
	tester.Frame()
	if len(app.agents.Peek()) != beforeAgents+1 {
		t.Fatalf("expected Agents count %d -> %d, got %d", beforeAgents, beforeAgents+1, len(app.agents.Peek()))
	}
	beforeSkills := len(app.skillProfiles.Peek())
	if err := tester.Click("新增 Skill"); err != nil {
		t.Fatalf("expected 新增 Skill action on /materials: %v", err)
	}
	tester.Frame()
	if len(app.skillProfiles.Peek()) != beforeSkills+1 {
		t.Fatalf("expected SkillProfiles count %d -> %d, got %d", beforeSkills, beforeSkills+1, len(app.skillProfiles.Peek()))
	}

	// 3. Task Diagnostics & KV Cache usage on /storage
	app.settings.GlobalPromptCacheHitTokens = 1200
	app.settings.GlobalPromptCacheMissTokens = 300
	app.router.Replace(settingsRoute(settingsTabStorage))
	tester.Frame()
	if !tester.HasText("任务诊断") || !tester.HasText("1 条") {
		t.Fatalf("expected 任务诊断 card with 1 条 event on /storage")
	}
	if !tester.HasText("KV Cache 命中 / 未命中") {
		t.Fatalf("expected KV Cache 命中 / 未命中 row on /storage")
	}

	// 4. Reader font on /appearance
	app.router.Replace(settingsRoute(settingsTabAppearance))
	tester.Frame()
	if !tester.HasText("阅读字体") {
		t.Fatalf("expected 阅读字体 row on /appearance")
	}
}

func TestWorldApprovalAndBodyConflictPrompt(t *testing.T) {
	app := newTestApp(t)
	defer app.Close()

	tester := ui.NewTester(app.View, 1280, 900)
	newBook(t, tester)
	tester.Frame()

	// 1. RequireWorldApproval gates world mutations behind confirm modal when agentMode is on.
	app.settingsCtrl.agentMode = true
	app.settings.RequireWorldApproval = true
	approved := false
	app.settingsCtrl.requestAgentApproval("world", "测试世界观变更审批", func() {
		approved = true
	})
	tester.Frame()
	if approved {
		t.Fatalf("expected world mutation to wait for confirmation when RequireWorldApproval is true")
	}
	if !tester.HasText("Agent 操作审批") {
		t.Fatalf("expected Agent 操作审批 dialog")
	}
	if err := tester.Click("确定"); err != nil {
		t.Fatalf("expected 确定 button on approval dialog: %v", err)
	}
	tester.Frame()
	if !approved {
		t.Fatalf("expected world mutation callback to run after approval")
	}

	// 2. confirmBodyConflict adopts remote text on confirmation.
	app.pcCoreCtrl.confirmBodyConflict(app.session.Project.ID, models.BodyRecoveryPoint{
		BaseVersion: 1,
		LocalText:   "本地正文",
		Remote: &models.BodyConflictBranch{
			Version: 2,
			Text:    "远端同步正文",
		},
	})
	tester.Frame()
	if !tester.HasText("正文同步冲突") {
		t.Fatalf("expected 正文同步冲突 dialog")
	}
	if err := tester.Click("确定"); err != nil {
		t.Fatalf("expected 确定 button on conflict dialog: %v", err)
	}
	tester.Frame()
	if app.session.Payload.Manuscript != "远端同步正文" {
		t.Fatalf("expected manuscript to adopt remote text, got %q", app.session.Payload.Manuscript)
	}

	// 3. CharacterLibrary: save current character to library and import into another book.
	app.session.Payload.World.Characters = []models.CharacterCard{models.NewCharacterCard("沈清晏")}
	app.world.setWorldSection("人物卡")
	app.world.setWorldCharacter(0)
	app.router.Replace("/world/" + app.session.Project.ID)
	settlePage(tester)
	if err := tester.Click("存入人物卡库"); err != nil {
		t.Fatalf("expected 存入人物卡库 action: %v", err)
	}
	tester.Frame()
	if len(app.settings.CharacterLibrary) != 1 || app.settings.CharacterLibrary[0].Name != "沈清晏" {
		t.Fatalf("expected CharacterLibrary to contain 沈清晏, got %+v", app.settings.CharacterLibrary)
	}
	if err := tester.Click("人物卡库"); err != nil {
		t.Fatalf("expected 人物卡库 button: %v", err)
	}
	tester.Frame()
	if err := tester.Click("导入本书"); err != nil {
		t.Fatalf("expected 导入本书 button in 人物卡库 modal: %v", err)
	}
	tester.Frame()
	if len(app.session.Payload.World.Characters) != 2 {
		t.Fatalf("expected 2 characters after import, got %d", len(app.session.Payload.World.Characters))
	}

	// 4. Prompt integration manager (/materials/prompts).
	app.router.Replace("/materials/prompts")
	settlePage(tester)
	if !tester.HasText("提示词集成") || !tester.HasText("去 AI 味规则") || !tester.HasText("打开提示词回看") {
		t.Fatalf("expected unified prompt integration manager on /materials/prompts, got %q", tester.Texts())
	}
}

func TestNarrowSkillsAndRules(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 760, 820)
	newBook(t, tt)
	tt.Frame()

	a.router.Push("/materials/skills")
	settlePage(tt)
	for _, want := range []string{"全局预设与技能", "全局预设", "去 AI 味规则"} {
		if !tt.HasText(want) {
			t.Fatalf("/skills at 760x820 missing %q: %q", want, tt.Texts())
		}
	}

	a.router.Push("/materials/rules")
	settlePage(tt)
	for _, want := range []string{"长期规则摘要", "当前摘要", "编辑摘要"} {
		if !tt.HasText(want) {
			t.Fatalf("/materials/rules at 760x820 missing %q: %q", want, tt.Texts())
		}
	}
}
