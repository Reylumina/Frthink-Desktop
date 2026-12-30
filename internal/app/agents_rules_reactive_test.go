package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

func TestAgentProfilesAndSwitchesUpdateWithoutPageRebuild(t *testing.T) {
	a := newTestApp(t)
	a.agents.Set([]models.AgentProfile{
		{ID: "agent-a", Name: "Agent 甲", Role: "甲角色", SystemPrompt: "甲提示", ModelRole: "writing", Enabled: true},
		{ID: "agent-b", Name: "Agent 乙", Role: "乙角色", SystemPrompt: "乙提示", ModelRole: "writing", Enabled: true},
	})
	a.skillProfiles.Set(nil)
	a.chatShortcuts.Set(nil)
	a.settingsCtrl.setActiveAgent("agent-a")
	a.settingsCtrl.agentMode = false
	a.settings.RequireAgentApproval = false
	a.settings.RequireWorldApproval = false
	a.router.Replace(settingsRoute(settingsTabWriting))

	builds := 0
	tt := ui.NewTester(func() {
		builds++
		a.View()
	}, 1280, 2400)
	t.Cleanup(tt.Close)
	settlePage(tt)

	if builds != 1 {
		t.Fatalf("initial settings view built %d times, want 1", builds)
	}
	assertReactiveClean(t, tt)
	revBefore := a.rev.Peek()

	field, ok := tt.AccessByRole(ui.RoleTextField, "Agent 名称")
	if !ok || field.Value != "Agent 甲" {
		t.Fatalf("initial agent editor = %+v, %v; texts = %q", field, ok, tt.Texts())
	}

	assertLocal := func(name string) {
		t.Helper()
		if got := a.rev.Peek(); got != revBefore {
			t.Fatalf("%s bumped page rev %d -> %d", name, revBefore, got)
		}
		if builds != 1 {
			t.Fatalf("%s rebuilt the settings view %d times", name, builds)
		}
		assertReactiveClean(t, tt)
	}

	if err := tt.Click("启用写作 Agent 模式"); err != nil {
		t.Fatalf("toggle agent mode: %v", err)
	}
	if !a.settingsCtrl.agentMode {
		t.Fatal("agent mode switch did not update state")
	}
	if sw, ok := tt.AccessByRole(ui.RoleSwitch, "启用写作 Agent 模式"); !ok || !sw.Checked {
		t.Fatalf("agent mode switch did not update: %+v, %v", sw, ok)
	}
	assertLocal("toggling agent mode")

	if err := tt.Click("正文修改需人工确认"); err != nil {
		t.Fatalf("toggle agent approval: %v", err)
	}
	if !a.settings.RequireAgentApproval {
		t.Fatal("agent approval switch did not update state")
	}
	if sw, ok := tt.AccessByRole(ui.RoleSwitch, "正文修改需人工确认"); !ok || !sw.Checked {
		t.Fatalf("agent approval switch did not update: %+v, %v", sw, ok)
	}
	assertLocal("toggling agent approval")

	if err := tt.Click("世界观/人物变更需人工确认"); err != nil {
		t.Fatalf("toggle world approval: %v", err)
	}
	if !a.settings.RequireWorldApproval {
		t.Fatal("world approval switch did not update state")
	}
	if sw, ok := tt.AccessByRole(ui.RoleSwitch, "世界观/人物变更需人工确认"); !ok || !sw.Checked {
		t.Fatalf("world approval switch did not update: %+v, %v", sw, ok)
	}
	assertLocal("toggling world approval")

	if err := tt.Click("新增 Agent"); err != nil {
		t.Fatalf("add agent profile: %v", err)
	}
	if len(a.agents.Peek()) != 3 {
		t.Fatalf("agent count after add = %d, want 3", len(a.agents.Peek()))
	}
	added := a.agents.Peek()[2]
	if active := a.settingsCtrl.activeAgent(); active != added.ID {
		t.Fatalf("active agent after add = %q, want %q", active, added.ID)
	}
	if _, ok := tt.AccessByRole(ui.RoleTab, added.Name); !ok {
		t.Fatalf("added agent tab %q is missing: %q", added.Name, tt.Texts())
	}
	field, ok = tt.AccessByRole(ui.RoleTextField, "Agent 名称")
	if !ok || field.Value != added.Name {
		t.Fatalf("agent editor after add = %+v, %v; want %q", field, ok, added.Name)
	}
	assertLocal("adding an agent profile")

	if err := tt.Click("Agent 乙"); err != nil {
		t.Fatalf("switch agent profile: %v", err)
	}
	if active := a.settingsCtrl.activeAgent(); active != "agent-b" {
		t.Fatalf("active agent after switch = %q, want agent-b", active)
	}
	field, ok = tt.AccessByRole(ui.RoleTextField, "Agent 名称")
	if !ok || field.Value != "Agent 乙" {
		t.Fatalf("agent editor after switch = %+v, %v; texts = %q", field, ok, tt.Texts())
	}
	if cur, ok := tt.AccessByRole(ui.RoleTab, "Agent 乙"); !ok || !cur.Selected {
		t.Fatalf("selected agent tab did not update: %+v, %v", cur, ok)
	}
	assertLocal("switching agent profiles")

	if err := tt.Click("删除"); err != nil {
		t.Fatalf("delete agent profile: %v", err)
	}
	if len(a.agents.Peek()) != 2 {
		t.Fatalf("agent count after delete = %d, want 2", len(a.agents.Peek()))
	}
	if active := a.settingsCtrl.activeAgent(); active != "agent-a" {
		t.Fatalf("active agent after delete = %q, want agent-a", active)
	}
	if _, ok := tt.AccessByRole(ui.RoleTab, "Agent 乙"); ok {
		t.Fatalf("deleted agent tab stayed visible: %q", tt.Texts())
	}
	field, ok = tt.AccessByRole(ui.RoleTextField, "Agent 名称")
	if !ok || field.Value != "Agent 甲" {
		t.Fatalf("agent editor after delete = %+v, %v; texts = %q", field, ok, tt.Texts())
	}
	assertLocal("deleting an agent profile")

	field, ok = tt.AccessByRole(ui.RoleTextField, "Agent 名称")
	if !ok {
		t.Fatalf("agent name field is missing: %q", tt.Texts())
	}
	tt.ClickAt(field.Bounds.Center())
	tt.Frame()
	tt.Type("改")
	if got := a.agents.Peek()[0].Name; got != "Agent 甲改" {
		t.Fatalf("agent name after typing = %q, want Agent 甲改", got)
	}
	if !tt.Focused("Agent 名称") {
		t.Fatal("agent name input lost focus while typing")
	}
	if _, ok := tt.AccessByRole(ui.RoleTab, "Agent 甲改"); !ok {
		t.Fatalf("renamed agent tab did not update: %q", tt.Texts())
	}
	assertLocal("renaming an agent profile")
}

func TestRulesEditAndSaveUpdateWithoutPageRebuild(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("规则响应")
	a.session.Payload.World.LongTermRules = "旧规则：少用副词。"
	a.router.Push("/materials/rules")

	builds := 0
	tt := ui.NewTester(func() {
		builds++
		a.View()
	}, 1280, 900)
	t.Cleanup(tt.Close)
	settlePage(tt)

	if builds != 1 {
		t.Fatalf("initial rules view built %d times, want 1", builds)
	}
	if !tt.HasText("当前摘要") || !tt.HasText("编辑摘要") || !tt.HasText("旧规则：少用副词。") {
		t.Fatalf("initial rules page texts = %q", tt.Texts())
	}
	assertReactiveClean(t, tt)
	revBefore := a.rev.Peek()

	assertLocal := func(name string) {
		t.Helper()
		if got := a.rev.Peek(); got != revBefore {
			t.Fatalf("%s bumped page rev %d -> %d", name, revBefore, got)
		}
		if builds != 1 {
			t.Fatalf("%s rebuilt the settings view %d times", name, builds)
		}
		assertReactiveClean(t, tt)
	}

	if err := tt.Click("编辑摘要"); err != nil {
		t.Fatalf("enter rules edit mode: %v", err)
	}
	if !a.rules.editing {
		t.Fatal("rules edit mode did not turn on")
	}
	if !tt.HasText("保存摘要") || !tt.HasText("取消") {
		t.Fatalf("rules editor is missing: %q", tt.Texts())
	}
	assertLocal("entering rules edit mode")

	var draft ui.AccessInfo
	found := false
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleTextField && info.Multiline && info.Bounds.W > 0 && info.Bounds.H > 0 {
			draft = info
			found = true
			break
		}
	}
	if !found || draft.Value != "旧规则：少用副词。" {
		t.Fatalf("rules draft field = %+v, %v; texts = %q", draft, found, tt.Texts())
	}
	tt.ClickAt(draft.Bounds.Center())
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("新规则：保持短句。")
	if got := a.rules.draft; got != "新规则：保持短句。" {
		t.Fatalf("rules draft = %q, want 新规则：保持短句。", got)
	}
	assertLocal("typing rules draft")

	if err := tt.Click("保存摘要"); err != nil {
		t.Fatalf("save rules: %v", err)
	}
	if a.rules.editing {
		t.Fatal("rules edit mode stayed on after save")
	}
	if got := a.session.Payload.World.LongTermRules; got != "新规则：保持短句。" {
		t.Fatalf("saved rules = %q, want 新规则：保持短句。", got)
	}
	if !tt.HasText("新规则：保持短句。") || !tt.HasText("摘要已保存") {
		t.Fatalf("rules card did not show the saved summary: %q", tt.Texts())
	}
	assertLocal("saving rules")
}
