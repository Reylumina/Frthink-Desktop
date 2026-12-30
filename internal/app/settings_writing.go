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

func (a *App) settingsWritingBody() {
	path := ui.Untrack(a.router.Path)
	switch {
	case strings.HasPrefix(path, "/materials/skills"), strings.HasPrefix(path, "/skills"):
		a.settingsSkillsPage()
	case strings.HasPrefix(path, "/materials/corpus"):
		a.settingsCorpusPage()
	case strings.HasPrefix(path, "/materials/rules"):
		a.rules.settingsPage()
	case strings.HasPrefix(path, "/materials/worldbuild"):
		a.settingsWorldBuildPage()
	case strings.HasPrefix(path, "/materials/prompts"):
		a.settingsPromptPage()
	default:
		a.settingsWritingOverview()
	}
}

// settingsPromptPage is the unified 提示词集成 manager aggregating
// global preset, skills, AI flavor rules, corpus, long-term rules and prompt review.
func (a *App) settingsPromptPage() {
	presetState := "未填写"
	if strings.TrimSpace(a.settings.GlobalPreset) != "" {
		presetState = "已配置"
	}
	flavorState := "未填写"
	if strings.TrimSpace(a.settings.AIFlavorRules) != "" {
		flavorState = "已配置"
	}
	wbState := "出厂默认"
	if strings.TrimSpace(a.settings.WorldBuildInstruction) != "" &&
		a.settings.WorldBuildInstruction != prompts.WorldBuildInstructionDefault {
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
		RulesProjectLabel: a.rulesProjectLabel(),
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

func (a *App) settingsWritingOverview() {
	settingsview.WritingOverviewSection(settingsview.WritingOverviewProps{
		WritingRev:                  &a.writingRev,
		SkillCount:                  len(a.settings.Skills),
		CorpusCount:                 len(a.settings.CorpusLibraries),
		CorpusEnabled:               &a.settings.CorpusEnabled,
		ExcludeAssistantChatHistory: &a.settings.ExcludeAssistantChatHistory,
		OnOpenPrompts:               func() { a.pushPage("/materials/prompts") },
		OnCorpusToggle: func() {
			a.scheduleSettingsSave()
			writeSignal(a, &a.writingRev, a.writingRev.Peek()+1)
		},
		OnExcludeHistoryToggle: a.scheduleSettingsSave,
		StreamSwitch:           func() { a.streamSettingSwitch() },
		SummaryCard:            a.conversationSummaryCard,
		ChatShortcutsCard:      a.chatShortcutsCard,
		AgentCard:              a.agentSettingsCard,
	})
}

func (a *App) conversationSummaryCard() {
	bump := func() {
		a.scheduleSettingsSave()
		writeSignal(a, &a.writingRev, a.writingRev.Peek()+1)
	}
	settingsview.ConversationSummaryCard(settingsview.ConversationSummaryProps{
		WritingRev: &a.writingRev,
		Enabled:    &a.settings.AutoConversationSummary,
		Threshold:  &a.settings.ConversationSummaryThresholdPercent,
		Thresholds: summaryThresholds,
		OnToggle:   bump,
		OnChange:   bump,
	})
}

func (a *App) rulesProjectLabel() string {
	if s := a.session; s != nil {
		return s.Project.Title
	}
	return "先打开一本书"
}

func (a *App) settingsWorldBuildPage() {
	settingsview.WorldBuildSection(settingsview.WorldBuildProps{
		Instruction: &a.settings.WorldBuildInstruction,
		OnBack:      func() { a.goBack("/materials") },
		OnReset: func() {
			a.settings.WorldBuildInstruction = prompts.WorldBuildInstructionDefault
			a.scheduleSettingsSave()
			a.Toast("已恢复世界建立默认要求")
		},
		OnChange: a.scheduleSettingsSave,
	})
}

// streamSettingSwitch updates the global streaming default and propagates it to
// all configured providers so none silently ignore the setting.
func (a *App) streamSettingSwitch() ui.Element {
	on := a.settings.StreamByDefault
	return settingsview.Switch(&on, "默认流式输出", func() {
		if on == a.settings.StreamByDefault {
			return
		}
		a.settings.StreamByDefault = on
		for i := range a.settings.Providers {
			a.settings.Providers[i].Stream = on
		}
		a.scheduleSettingsSave()
		writeSignal(a, &a.writingRev, a.writingRev.Peek()+1)
	})
}

func (a *App) settingsSkillsPage() {
	ui.Column().Style(style.Grow(1), style.MinHeight(0)).Children(func() {
		a.settingsSubHeader("新建技能", a.skills.newSkill)
		a.skills.workspace()
	})
}

func (a *App) settingsCorpusPage() {
	ui.Column().Style(style.Grow(1), style.MinHeight(0)).Children(func() {
		a.settingsSubHeader("", nil)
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

func (a *App) chatShortcutsCard() {
	settingsview.ChatShortcutsCard(settingsview.ChatShortcutsProps{
		Shortcuts: a.chatShortcuts,
		NewName:   &a.newShortcutName,
		NewText:   &a.newShortcutText,
		OnAdd:     a.addShortcut,
		OnToggle:  a.scheduleSettingsSave,
		OnRemove:  a.removeShortcut,
	})
}

func (a *App) settingsSubHeader(action string, run func()) {
	settingsview.SubHeader(action, func() { a.goBack("/materials") }, run)
}
