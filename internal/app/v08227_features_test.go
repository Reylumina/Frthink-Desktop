package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

func TestV08227SettingsPanelsRenderHeadless(t *testing.T) {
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
	if !tester.HasText("PC Core 连接与重型蒸馏") {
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
	app.router.Replace("/materials")
	tester.Frame()
	if !tester.HasText("写作 Agent 与技能") {
		t.Fatalf("expected Writing Agent card on /materials")
	}
	beforeAgents := len(app.settings.Agents)
	if err := tester.Click("新增 Agent"); err != nil {
		t.Fatalf("expected 新增 Agent action on /materials: %v", err)
	}
	tester.Frame()
	if len(app.settings.Agents) != beforeAgents+1 {
		t.Fatalf("expected Agents count %d -> %d, got %d", beforeAgents, beforeAgents+1, len(app.settings.Agents))
	}
	beforeSkills := len(app.settings.SkillProfiles)
	if err := tester.Click("新增 Skill"); err != nil {
		t.Fatalf("expected 新增 Skill action on /materials: %v", err)
	}
	tester.Frame()
	if len(app.settings.SkillProfiles) != beforeSkills+1 {
		t.Fatalf("expected SkillProfiles count %d -> %d, got %d", beforeSkills, beforeSkills+1, len(app.settings.SkillProfiles))
	}

	// 3. Task Diagnostics & KV Cache usage on /storage
	app.settings.GlobalPromptCacheHitTokens = 1200
	app.settings.GlobalPromptCacheMissTokens = 300
	app.router.Replace("/storage")
	tester.Frame()
	if !tester.HasText("任务诊断") || !tester.HasText("1 条") {
		t.Fatalf("expected 任务诊断 card with 1 条 event on /storage")
	}
	if !tester.HasText("KV Cache 命中 / 未命中") {
		t.Fatalf("expected KV Cache 命中 / 未命中 row on /storage")
	}

	// 4. Reader font & MotionFrameRate picker on /appearance
	app.router.Replace("/appearance")
	tester.Frame()
	if !tester.HasText("阅读字体") || !tester.HasText("界面动画帧率") {
		t.Fatalf("expected 阅读字体 and 界面动画帧率 rows on /appearance")
	}
}
