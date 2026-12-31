package app

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/app/settingsview"
	"frthink/internal/core/prompts"
)

// Writing settings tab: prompt integration, global writing behavior, conversation
// summary, chat shortcuts, and writing agent configuration. Secondary managers
// open as routed sub-pages.

var summaryThresholds = []int{80, 90, 95}

func (c *settingsController) settingsWritingBody() {
	a := c.app
	path := ui.Untrack(a.router.Path)
	switch {
	case strings.HasPrefix(path, "/materials/skills"):
		c.settingsSkillsPage()
	case strings.HasPrefix(path, "/materials/corpus"):
		c.settingsCorpusPage()
	case strings.HasPrefix(path, "/materials/rules"):
		a.rules.settingsPage()
	case strings.HasPrefix(path, "/materials/worldbuild"):
		c.settingsWorldBuildPage()
	case strings.HasPrefix(path, "/materials/prompts"):
		c.settingsPromptPage()
	default:
		c.settingsWritingOverview()
	}
}

// settingsPromptPage is the unified 提示词集成 manager aggregating
// global preset, skills, AI flavor rules, corpus, long-term rules and prompt review.
func (c *settingsController) settingsPromptPage() {
	a := c.app
	snap := a.snapshot()
	presetState := "未填写"
	if strings.TrimSpace(snap.EffectiveGlobalPreset()) != "" {
		presetState = "已配置"
	}
	flavorState := "未填写"
	if strings.TrimSpace(snap.EffectiveAIFlavorRules()) != "" {
		flavorState = "已配置"
	}
	wbState := "出厂默认"
	if (strings.TrimSpace(a.settings.WorldBuildInstruction) != "" &&
		a.settings.WorldBuildInstruction != prompts.WorldBuildInstructionDefault) ||
		(strings.TrimSpace(a.settings.PlotOutlineInstruction) != "" &&
			a.settings.PlotOutlineInstruction != prompts.PlotOutlineInstructionDefault) ||
		(strings.TrimSpace(a.settings.ImitationInstruction) != "" &&
			a.settings.ImitationInstruction != prompts.ImitationInstructionDefault) {
		wbState = "已自定义"
	}
	hasSession := a.session != nil
	sessionTitle := ""
	if hasSession {
		sessionTitle = a.session.Project.Title
	}
	settingsview.PromptOverviewSection(settingsview.PromptOverviewProps{
		PresetState:       presetState,
		FlavorState:       flavorState,
		SkillCount:        len(a.settings.Skills),
		CorpusCount:       len(a.settings.CorpusLibraries),
		RulesProjectLabel: c.rulesProjectLabel(),
		WorldBuildState:   wbState,
		SessionTitle:      sessionTitle,
		HasSession:        hasSession,
		OnNavigate:        a.pushPage,
		OnOpenPrompts: func() {
			if a.session != nil {
				a.pushPage(routePrompts(a.session.Project.ID))
			}
		},
	})
}

func (c *settingsController) settingsWritingOverview() {
	a := c.app
	settingsview.WritingOverviewSection(settingsview.WritingOverviewProps{
		WritingRev:                  &c.writingRev,
		SkillCount:                  len(a.settings.Skills),
		CorpusCount:                 len(a.settings.CorpusLibraries),
		CorpusEnabled:               &a.settings.CorpusEnabled,
		ExcludeAssistantChatHistory: &a.settings.ExcludeAssistantChatHistory,
		OnOpenPrompts:               func() { a.pushPage("/materials/prompts") },
		OnCorpusToggle: func() {
			a.scheduleSettingsSave()
			writeSignal(a, &c.writingRev, c.writingRev.Peek()+1)
		},
		OnExcludeHistoryToggle: a.scheduleSettingsSave,
		StreamSwitch:           func() { c.streamSettingSwitch() },
		SummaryCard:            c.conversationSummaryCard,
		ChatShortcutsCard:      c.chatShortcutsCard,
		AgentCard:              c.agentSettingsCard,
	})
}

func (c *settingsController) conversationSummaryCard() {
	a := c.app
	bump := func() {
		a.scheduleSettingsSave()
		writeSignal(a, &c.writingRev, c.writingRev.Peek()+1)
	}
	settingsview.ConversationSummaryCard(settingsview.ConversationSummaryProps{
		WritingRev: &c.writingRev,
		Enabled:    &a.settings.AutoConversationSummary,
		Threshold:  &a.settings.ConversationSummaryThresholdPercent,
		Thresholds: summaryThresholds,
		OnToggle:   bump,
		OnChange:   bump,
	})
}

func (c *settingsController) rulesProjectLabel() string {
	if s := c.app.session; s != nil {
		return s.Project.Title
	}
	return "先打开一本书"
}

func (c *settingsController) settingsWorldBuildPage() {
	a := c.app
	settingsview.WorldBuildSection(settingsview.WorldBuildProps{
		Instruction:            &a.settings.WorldBuildInstruction,
		PlotOutlineInstruction: &a.settings.PlotOutlineInstruction,
		ImitationInstruction:   &a.settings.ImitationInstruction,
		OnBack:                 func() { a.goBack(settingsRoute(settingsTabWriting)) },
		OnReset: func() {
			a.settings.WorldBuildInstruction = prompts.WorldBuildInstructionDefault
			a.settings.PlotOutlineInstruction = prompts.PlotOutlineInstructionDefault
			a.settings.ImitationInstruction = prompts.ImitationInstructionDefault
			a.scheduleSettingsSave()
			a.Toast("已恢复全部提取指令默认值")
		},
		OnResetPlotOutline: func() {
			a.settings.PlotOutlineInstruction = prompts.PlotOutlineInstructionDefault
			a.scheduleSettingsSave()
			a.Toast("已恢复剧情事件提取默认指令")
		},
		OnResetImitation: func() {
			a.settings.ImitationInstruction = prompts.ImitationInstructionDefault
			a.scheduleSettingsSave()
			a.Toast("已恢复仿写模板提取默认指令")
		},
		OnChange: a.scheduleSettingsSave,
	})
}

// streamSettingSwitch updates the global streaming default and propagates it to
// all configured providers so none silently ignore the setting.
func (c *settingsController) streamSettingSwitch() ui.Element {
	a := c.app
	on := a.settings.StreamByDefault
	return settingsview.Switch(&on, "默认流式输出", func() {
		if on == a.settings.StreamByDefault {
			return
		}
		a.settings.StreamByDefault = on
		for i := range a.settings.Providers {
			a.settings.Providers[i].Stream = on
		}
		a.syncProvidersFromSettings()
		a.scheduleSettingsSave()
		writeSignal(a, &c.writingRev, c.writingRev.Peek()+1)
	})
}

func (c *settingsController) settingsSkillsPage() {
	a := c.app
	ui.Column().Style(style.Grow(1), style.MinHeight(0)).Children(func() {
		c.settingsSubHeader("新建技能", a.skills.CreateSkill)
		a.skills.workspace()
	})
}

func (c *settingsController) settingsCorpusPage() {
	a := c.app
	ui.Column().Style(style.Grow(1), style.MinHeight(0)).Children(func() {
		c.settingsSubHeader("", nil)
		ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(style.Grow(1)).Children(func() {
			ui.Column().Style(
				style.Width(style.Fill),
				style.Padding(Space2, 0, Space6, 0),
				style.Gap(Space5),
			).Children(func() {
				a.corpus.settingsView()
			})
		})
	})
}

func (c *settingsController) chatShortcutsCard() {
	a := c.app
	settingsview.ChatShortcutsCard(settingsview.ChatShortcutsProps{
		Shortcuts: a.chatShortcuts,
		NewName:   &c.newShortcutName,
		NewText:   &c.newShortcutText,
		OnAdd:     c.addShortcut,
		OnToggle:  a.scheduleSettingsSave,
		OnRemove:  c.removeShortcut,
	})
}

func (c *settingsController) settingsSubHeader(action string, run func()) {
	settingsview.SubHeader(action, func() { c.app.goBack(settingsRoute(settingsTabWriting)) }, run)
}
