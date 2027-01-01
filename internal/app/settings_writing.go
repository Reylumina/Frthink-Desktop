package app

import (
	"encoding/json"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/app/settingsview"
	"frthink/internal/app/stylelibview"
	"frthink/internal/core/models"
	"frthink/internal/core/taskrun"
	"frthink/internal/engine/runtime"
)

// Writing settings tab: prompt integration, global writing behavior, conversation
// summary, chat shortcuts, and writing agent configuration. Secondary managers
// open as routed sub-pages.

var summaryThresholds = []int{80, 90, 95}

func (c *settingsController) settingsWritingBody() {
	a := c.app
	path := ui.Untrack(a.routePath)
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
	if runtime.WritingInstructionsCustomized(a.settings) {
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
		Actions:           c,
	})
}

func (c *settingsController) Navigate(path string) {
	c.app.pushPage(path)
}

func (c *settingsController) OpenPromptReview() {
	if c.app.session != nil {
		c.app.pushPage(routePrompts(c.app.session.Project.ID))
	}
}

func (c *settingsController) settingsWritingOverview() {
	a := c.app
	settingsview.WritingOverviewSection(settingsview.WritingOverviewProps{
		WritingRev:                  &c.writingRev,
		SkillCount:                  len(a.settings.Skills),
		CorpusCount:                 len(a.settings.CorpusLibraries),
		CorpusEnabled:               &a.settings.CorpusEnabled,
		ExcludeAssistantChatHistory: &a.settings.ExcludeAssistantChatHistory,
		Actions:                     c,
	})
}

func (c *settingsController) OpenPrompts() {
	c.app.pushPage("/materials/prompts")
}

func (c *settingsController) ToggleCorpus() {
	a := c.app
	a.scheduleSettingsSave()
	writeSignal(a, &c.writingRev, c.writingRev.Peek()+1)
}

func (c *settingsController) ToggleAssistantHistory() {
	c.app.scheduleSettingsSave()
}

func (c *settingsController) RenderStreamSwitch() {
	a := c.app
	on := a.settings.StreamByDefault
	settingsview.Switch(&on, "默认流式输出", func() {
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

func (c *settingsController) RenderSummaryCard() {
	a := c.app
	settingsview.ConversationSummaryCard(settingsview.ConversationSummaryProps{
		WritingRev: &c.writingRev,
		Enabled:    &a.settings.AutoConversationSummary,
		Threshold:  &a.settings.ConversationSummaryThresholdPercent,
		Thresholds: summaryThresholds,
		Actions:    c,
	})
}

func (c *settingsController) SummaryChanged() {
	a := c.app
	a.scheduleSettingsSave()
	writeSignal(a, &c.writingRev, c.writingRev.Peek()+1)
}

func (c *settingsController) RenderChatShortcutsCard() {
	a := c.app
	settingsview.ChatShortcutsCard(settingsview.ChatShortcutsProps{
		Shortcuts: a.chatShortcuts,
		NewName:   &c.newShortcutName,
		NewText:   &c.newShortcutText,
		Actions:   c,
	})
}

func (c *settingsController) RenderAgentCard() {
	c.agentSettingsCard()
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
		Actions:                c,
	})
}

func (c *settingsController) BackToWriting() {
	c.app.goBack(settingsRoute(settingsTabWriting))
}

func (c *settingsController) ResetAllWritingInstructions() {
	a := c.app
	runtime.ResetWritingInstructions(&a.settings, runtime.ResetAllWritingInstructions)
	a.scheduleSettingsSave()
	a.Toast("已恢复全部提取指令默认值")
}

func (c *settingsController) ResetPlotOutlineInstruction() {
	a := c.app
	runtime.ResetWritingInstructions(&a.settings, runtime.ResetPlotOutlineInstruction)
	a.scheduleSettingsSave()
	a.Toast("已恢复剧情事件提取默认指令")
}

func (c *settingsController) ResetImitationInstruction() {
	a := c.app
	runtime.ResetWritingInstructions(&a.settings, runtime.ResetImitationInstruction)
	a.scheduleSettingsSave()
	a.Toast("已恢复仿写模板提取默认指令")
}

func (c *settingsController) WritingInstructionsChanged() {
	c.app.scheduleSettingsSave()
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

func (c *settingsController) SaveChatShortcuts() {
	c.app.scheduleSettingsSave()
}

func (c *settingsController) settingsSubHeader(action string, run func()) {
	settingsview.SubHeader(action, func() { c.app.goBack(settingsRoute(settingsTabWriting)) }, run)
}

func (c *skillsController) resumeStyleLearningSource(source string, cpStore *runtime.CheckpointStore[models.StyleCheckpoint]) string {
	if strings.TrimSpace(source) != "" || cpStore == nil {
		return source
	}
	cp, ok, err := cpStore.Load(styleLearningCheckpointID)
	if err != nil || !ok {
		return source
	}
	raw, exists := cp.Parts["source_text"]
	if !exists {
		return source
	}
	var savedSource string
	if json.Unmarshal(raw, &savedSource) != nil || strings.TrimSpace(savedSource) == "" {
		return source
	}
	c.learnSource.Set(savedSource)
	return savedSource
}

type styleLearningProgress struct {
	run         uint64
	stage       string
	done, total int
}

func (c *skillsController) reportStyleLearningProgress(progress styleLearningProgress) {
	c.host.Update(func() {
		if !c.learnTask.Current(progress.run) {
			return
		}
		c.host.taskRegistry().Progress(taskrun.KindStyleLearning, progress.run, progress.done, progress.total, progress.stage, progress.stage)
		c.learnStage.Set("已完成阶段：" + progress.stage)
		c.hasCheckpoint.Set(progress.done < progress.total)
	})
}

func (c *skillsController) finishStyleLearning(res slotTaskResult[models.StyleSkill]) {
	if !res.Current {
		return
	}
	c.learnBusy.Set(false)
	if res.Canceled {
		c.host.taskRegistry().Cancel(taskrun.KindStyleLearning, res.Run)
		return
	}
	if res.Err != nil {
		c.failStyleLearning(res)
		return
	}
	c.completeStyleLearning(res.Value, res.Run)
}

func (c *skillsController) failStyleLearning(res slotTaskResult[models.StyleSkill]) {
	c.learnStage.Set("提炼失败：" + res.Err.Error())
	c.host.taskRegistry().Fail(taskrun.KindStyleLearning, res.Run, res.Err.Error())
	c.host.Toast("文风学习失败：" + res.Err.Error())
	c.hasCheckpoint.Set(runtime.HasStyleCheckpoint(c.host.Workspace(), styleLearningCheckpointID))
}

func (c *skillsController) completeStyleLearning(value models.StyleSkill, run uint64) {
	skill := value.Clone()
	skill.Normalize()
	next := c.stylePersisted.Clone()
	next.Skills = append(next.Skills, skill)
	c.styleStore.Update(func(list *[]stylelibview.SkillView) { *list = append(*list, styleViewFromSkill(skill)) })
	c.styleSelected.Set(skill.ID)
	c.hasCheckpoint.Set(false)
	c.learnStage.Set("提炼完成：" + skill.Name)
	c.writeStyleLibrary(next)
	c.host.taskRegistry().Complete(taskrun.KindStyleLearning, run, "已生成文风："+skill.Name)
	c.host.Toast("已生成文风：" + skill.Name)
}
