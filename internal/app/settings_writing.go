package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/prompts"
	"frthink/internal/kit"
)

// Writing settings tab: prompt integration, global writing behavior, conversation
// summary, chat shortcuts, and writing agent configuration. Secondary managers
// open as routed sub-pages.

func (a *App) settingsWritingBody(c *ui.Context) {
	switch {
	case strings.HasPrefix(a.router.Path(), "/materials/skills"), strings.HasPrefix(a.router.Path(), "/skills"):
		a.settingsSkillsPage(c)
	case strings.HasPrefix(a.router.Path(), "/materials/corpus"):
		a.settingsCorpusPage(c)
	case strings.HasPrefix(a.router.Path(), "/materials/rules"):
		a.settingsRulesPage(c)
	case strings.HasPrefix(a.router.Path(), "/materials/worldbuild"):
		a.settingsWorldBuildPage(c)
	case strings.HasPrefix(a.router.Path(), "/materials/prompts"):
		a.settingsPromptIntegrationPage(c)
	default:
		a.settingsWritingOverview(c)
	}
}

// settingsPromptIntegrationPage is the unified 提示词集成 manager aggregating
// global preset, skills, AI flavor rules, corpus, long-term rules and prompt review.
func (a *App) settingsPromptIntegrationPage(c *ui.Context) {
	p := deskPalette(c.Theme())
	settingsScroll(c, func() {
		moduleCard(c, moduleHead{Title: "提示词集成", Hint: "按固定 14 段稳定前缀顺序组装写作上下文。"}, func() {
			presetState := "未填写"
			if strings.TrimSpace(a.settings.GlobalPreset) != "" {
				presetState = "已配置"
			}
			flavorState := "未填写"
			if strings.TrimSpace(a.settings.AIFlavorRules) != "" {
				flavorState = "已配置"
			}
			ui.Column(c).FillWidth().Gap(Space2).Children(func() {
				a.drillRow(c, "全局预设", presetState, "/materials/skills")
				a.drillRow(c, "去 AI 味规则", flavorState, "/materials/skills")
				a.drillRow(c, "可开关技能", fmt.Sprintf("%d 个技能", len(a.settings.Skills)), "/materials/skills")
				a.drillRow(c, "语料收集库", fmt.Sprintf("%d 个库", len(a.settings.CorpusLibraries)), "/materials/corpus")
				a.drillRow(c, "长期规则摘要", a.rulesProjectLabel(), "/materials/rules")
				wbState := "出厂默认"
				if strings.TrimSpace(a.settings.WorldBuildInstruction) != "" &&
					a.settings.WorldBuildInstruction != prompts.WorldBuildInstructionDefault {
					wbState = "已自定义"
				}
				a.drillRow(c, "世界建立要求", wbState, "/materials/worldbuild")
			})
		})
		moduleCard(c, moduleHead{Title: "当前书上下文与回看"}, func() {
			if a.session == nil {
				ui.Text(c, "打开一本书后，可直接查看最近一次请求发出的完整提示词。").
					FontSize(TypeSmallSize).TextColor(p.InkMuted)
				return
			}
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
				ui.Text(c, "当前书："+a.session.Project.Title).FontSize(TypeSmallSize).TextColor(p.Ink).Grow(1)
				if secondaryButton(c, "打开提示词回看").Clicked() {
					a.pushPage("/prompts/" + a.session.Project.ID)
				}
			})
		})
	})
}

func (a *App) settingsWritingOverview(c *ui.Context) {
	settingsScroll(c, func() {
		moduleCard(c, moduleHead{Title: "提示词与资料", Hint: "预设、技能、规则与语料都在提示词集成里管理。"}, func() {
			a.drillRow(c, "提示词集成", fmt.Sprintf("%d 个技能 · %d 个语料库", len(a.settings.Skills), len(a.settings.CorpusLibraries)), "/materials/prompts")
		})
		moduleCard(c, moduleHead{Title: "写作行为", Hint: "对每一本书生效。"}, func() {
			ui.Column(c).FillWidth().Gap(Space2).Children(func() {
				prevCorpus, prevExclude := a.settings.CorpusEnabled, a.settings.ExcludeAssistantChatHistory
				settingSwitch(c, &a.settings.CorpusEnabled, "启用语料收集库")
				settingSwitch(c, &a.settings.ExcludeAssistantChatHistory, "发送上下文时隐藏历史 AI 回复")
				if a.settings.CorpusEnabled != prevCorpus || a.settings.ExcludeAssistantChatHistory != prevExclude {
					a.scheduleSettingsSave()
				}
				a.streamSettingSwitch(c)
			})
		})
		a.conversationSummaryCard(c)
		a.chatShortcutsCard(c)
		a.agentSettingsCard(c)
	})
}

// conversationSummaryCard configures automatic conversation summarization.
func (a *App) conversationSummaryCard(c *ui.Context) {
	moduleCard(c, moduleHead{Title: "对话总结", Hint: "上下文接近上限时，把最近的写作要求并入长期规则。"}, func() {
		prev := a.settings.AutoConversationSummary
		settingSwitch(c, &a.settings.AutoConversationSummary, "自动总结")
		if a.settings.AutoConversationSummary != prev {
			a.scheduleSettingsSave()
		}
		if !a.settings.AutoConversationSummary {
			return
		}
		labels := make([]string, 0, len(summaryThresholds))
		choice := ""
		for _, value := range summaryThresholds {
			label := fmt.Sprintf("%d%%", value)
			labels = append(labels, label)
			if value == a.settings.ConversationSummaryThresholdPercent {
				choice = label
			}
		}
		if choice == "" {
			choice = labels[len(labels)-1]
		}
		p := deskPalette(c.Theme())
		ui.Row(c).FillWidth().MinHeight(ControlHeightRow).Padding(0, Space2).Gap(Space3).
			AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
				ui.Text(c, "触发阈值").FontSize(TypeUISize).TextColor(p.Ink)
				ui.Text(c, "会话估算达到输入预算的这个比例时自动整理。").FontSize(TypeCaptionSize).
					TextColor(p.InkMuted).MaxLines(1)
			})
			ui.Column(c).Width(120).Children(func() {
				settingSelect(c, &choice, labels)
			})
		})
		for i, label := range labels {
			if label == choice && summaryThresholds[i] != a.settings.ConversationSummaryThresholdPercent {
				a.settings.ConversationSummaryThresholdPercent = summaryThresholds[i]
				a.scheduleSettingsSave()
			}
		}
	})
}

var summaryThresholds = []int{80, 90, 95}

func (a *App) rulesProjectLabel() string {
	if s := a.session; s != nil {
		return s.Project.Title
	}
	return "先打开一本书"
}

func (a *App) settingsWorldBuildPage(c *ui.Context) {
	ui.Column(c).Grow(1).MinHeight(0).Children(func() {
		a.settingsSubHeader(c, "恢复出厂值", func() {
			a.settings.WorldBuildInstruction = prompts.WorldBuildInstructionDefault
			a.scheduleSettingsSave()
			a.Toast("已恢复世界建立默认要求")
		})
		ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).Grow(1).Children(func() {
			ui.Column(c).FillWidth().Padding(Space2, 0, Space6, 0).Gap(Space4).Children(func() {
				moduleCard(c, moduleHead{Title: "世界建立要求", Hint: "刷新人物卡、提取世界设定时的额外全局要求。"}, func() {
					field := kit.TextArea(c, &a.settings.WorldBuildInstruction).
						Label("世界建立要求").Placeholder("世界建立时的额外要求").
						Height(220)
					if field.Changed() {
						a.scheduleSettingsSave()
					}
				})
			})
		})
	})
}

// drillRow is a navigation row with a title, trailing detail, and chevron.
func (a *App) drillRow(c *ui.Context, title, detail, path string) {
	p := deskPalette(c.Theme())
	row := clickableBase(c).Label(title).FillWidth().Height(ControlHeightRow).
		Padding(0, Space2).Gap(Space2).Justify(ui.Start).AlignItems(ui.Center).
		Radius(RadiusTight).Transition(motionPress)
	if row.Pressed() {
		row.Scale(0.985, 0.985)
	}
	if row.Hovered() {
		row.Background(p.Hover)
	}
	row.Children(func() {
		ui.Text(c, title).FontSize(TypeUISize).TextColor(p.Ink).Grow(1)
		if detail != "" {
			ui.Text(c, detail).FontSize(TypeCaptionSize).TextColor(p.InkMuted).FontFeatures("tnum")
		}
		ui.Icon(c, iconChevronRight).Size(14, 14).TextColor(p.InkTertiary)
	})
	if row.Clicked() {
		a.pushPage(path)
	}
}

// streamSettingSwitch updates the global streaming default and propagates it to
// all configured providers so none silently ignore the setting.
func (a *App) streamSettingSwitch(c *ui.Context) ui.Element {
	on := a.settings.StreamByDefault
	row := settingSwitch(c, &on, "默认流式输出")
	if on != a.settings.StreamByDefault {
		a.settings.StreamByDefault = on
		for i := range a.settings.Providers {
			a.settings.Providers[i].Stream = on
		}
		a.scheduleSettingsSave()
	}
	return row
}

func (a *App) settingsSkillsPage(c *ui.Context) {
	ui.Column(c).Grow(1).MinHeight(0).Children(func() {
		a.settingsSubHeader(c, "新建技能", a.newSkill)
		a.skillsWorkspace(c)
	})
}

func (a *App) settingsCorpusPage(c *ui.Context) {
	ui.Column(c).Grow(1).MinHeight(0).Children(func() {
		a.settingsSubHeader(c, "", nil)
		ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).Grow(1).Children(func() {
			ui.Column(c).FillWidth().Padding(Space2, 0, Space6, 0).Gap(Space5).Children(func() {
				a.corpusSettings(c)
			})
		})
	})
}

// settingsSubHeader is the back row of a secondary settings page. The page
// title already names the page, so this row only carries the way back and the
// page's own action.
func (a *App) settingsSubHeader(c *ui.Context, action string, run func()) {
	p := deskPalette(c.Theme())
	ui.Row(c).FillWidth().Height(ControlHeightRow).Gap(Space2).AlignItems(ui.Center).Children(func() {
		back := clickableBase(c).Label("返回提示词与资料").Height(ControlHeight).Padding(0, Space2).
			Gap(Space1).Radius(RadiusTight).Background(ui.Transparent).Border(0, ui.Transparent).
			Transition(motionHover)
		if back.Hovered() {
			back.Background(p.Hover)
		}
		back.Children(func() {
			ui.Icon(c, iconArrow).Size(14, 14).TextColor(p.InkMuted)
			ui.Text(c, "提示词与资料").FontSize(TypeSmallSize).TextColor(p.InkMuted)
		})
		if back.Clicked() {
			a.goBack("/materials")
		}
		ui.Spacer(c).Grow(1)
		if action != "" && secondaryButton(c, action).Clicked() {
			run()
		}
	})
}

// corpusSettings is the library manager. The global enable switch belongs to the
// writing behavior card above, so this page does not repeat it.
