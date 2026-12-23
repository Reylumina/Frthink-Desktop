package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/core/prompts"
	"frthink/internal/kit"
)

// Writing settings tab: prompt integration, global writing behavior, conversation
// summary, chat shortcuts, and writing agent configuration. Secondary managers
// open as routed sub-pages.

func (a *App) settingsWritingBody() {
	path := ui.Untrack(a.router.Path)
	switch {
	case strings.HasPrefix(path, "/materials/skills"), strings.HasPrefix(path, "/skills"):
		a.settingsSkillsPage()
	case strings.HasPrefix(path, "/materials/corpus"):
		a.settingsCorpusPage()
	case strings.HasPrefix(path, "/materials/rules"):
		a.settingsRulesPage()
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
	c := ui.Current()
	settingsScroll(func() {
		moduleCard(moduleHead{Title: "提示词集成"}, func() {
			presetState := "未填写"
			if strings.TrimSpace(a.settings.GlobalPreset) != "" {
				presetState = "已配置"
			}
			flavorState := "未填写"
			if strings.TrimSpace(a.settings.AIFlavorRules) != "" {
				flavorState = "已配置"
			}
			ui.Column().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
				a.drillRow("全局预设", presetState, "/materials/skills")
				a.drillRow("去 AI 味规则", flavorState, "/materials/skills")
				a.drillRow("可开关技能", fmt.Sprintf("%d 个技能", len(a.settings.Skills)), "/materials/skills")
				a.drillRow("语料收集库", fmt.Sprintf("%d 个库", len(a.settings.CorpusLibraries)), "/materials/corpus")
				a.drillRow("长期规则摘要", a.rulesProjectLabel(), "/materials/rules")
				wbState := "出厂默认"
				if strings.TrimSpace(a.settings.WorldBuildInstruction) != "" &&
					a.settings.WorldBuildInstruction != prompts.WorldBuildInstructionDefault {
					wbState = "已自定义"
				}
				a.drillRow("世界建立要求", wbState, "/materials/worldbuild")
			})
		})
		moduleCard(moduleHead{Title: "当前书上下文与回看"}, func() {
			if a.session == nil {
				ui.Text("打开书项目后查看最近一次请求提示词。").Style(
					style.FontSize(TypeSmallSize),
					style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
				)
				return
			}
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(Space2)).Children(func() {
				ui.Text("当前书："+a.session.Project.Title).Style(
					style.FontSize(TypeSmallSize),
					style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
					style.Grow(1),
				)
				secondaryButton("打开提示词回看").OnClick(func() {
					a.pushPage(routePrompts(a.session.Project.ID))
				})
			})
		})
	})
}

func (a *App) settingsWritingOverview() {
	settingsScroll(func() {
		moduleCard(moduleHead{Title: "提示词与资料"}, func() {
			a.drillRow("提示词集成", fmt.Sprintf("%d 个技能 · %d 个语料库", len(a.settings.Skills), len(a.settings.CorpusLibraries)), "/materials/prompts")
		})
		moduleCard(moduleHead{Title: "写作行为"}, func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
				settingSwitch(&a.settings.CorpusEnabled, "启用语料收集库", func() {
					a.scheduleSettingsSave()
					a.Invalidate()
				})
				settingSwitch(&a.settings.ExcludeAssistantChatHistory, "发送上下文时隐藏历史 AI 回复", func() {
					a.scheduleSettingsSave()
				})
				a.streamSettingSwitch()
			})
		})
		a.conversationSummaryCard()
		a.chatShortcutsCard()
		a.agentSettingsCard()
	})
}

// conversationSummaryCard configures automatic conversation summarization.
func (a *App) conversationSummaryCard() {
	c := ui.Current()
	moduleCard(moduleHead{Title: "对话总结", Hint: "上下文接近上限时，把最近的写作要求并入长期规则。"}, func() {
		settingSwitch(&a.settings.AutoConversationSummary, "自动总结", func() {
			a.scheduleSettingsSave()
			a.Invalidate()
		})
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
		ui.Row().Style(
			style.Width(style.Fill),
			style.MinHeight(ControlHeightRow),
			style.Padding(0, Space2),
			style.Gap(Space3),
			style.Align(style.Center),
		).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(1)).Children(func() {
				ui.Text("触发阈值").Style(
					style.FontSize(TypeUISize),
					style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
				)
				ui.Text("达到输入预算比例时自动归纳。").Style(
					style.FontSize(TypeCaptionSize),
					style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
					style.MaxLines(1),
				)
			})
			ui.Column().Style(style.Width(120)).Children(func() {
				settingSelect(&choice, labels, func() {
					for i, label := range labels {
						if label == choice && summaryThresholds[i] != a.settings.ConversationSummaryThresholdPercent {
							a.settings.ConversationSummaryThresholdPercent = summaryThresholds[i]
							a.scheduleSettingsSave()
							a.Invalidate()
						}
					}
				})
			})
		})
	})
}

var summaryThresholds = []int{80, 90, 95}

func (a *App) rulesProjectLabel() string {
	if s := a.session; s != nil {
		return s.Project.Title
	}
	return "先打开一本书"
}

func (a *App) settingsWorldBuildPage() {
	ui.Column().Style(style.Grow(1), style.MinHeight(0)).Children(func() {
		a.settingsSubHeader("恢复出厂值", func() {
			a.settings.WorldBuildInstruction = prompts.WorldBuildInstructionDefault
			a.scheduleSettingsSave()
			a.Toast("已恢复世界建立默认要求")
		})
		ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(style.Grow(1)).Children(func() {
			ui.Column().Style(
				style.Width(style.Fill),
				style.Padding(Space2, 0, Space6, 0),
				style.Gap(Space4),
			).Children(func() {
				moduleCard(moduleHead{Title: "世界建立要求"}, func() {
					kit.TextArea(&a.settings.WorldBuildInstruction).
						Label("世界建立要求").
						Placeholder("世界建立时的额外要求").Style(style.Height(220)).OnChange(func() {
						a.scheduleSettingsSave()
					})
				})
			})
		})
	})
}

// drillRow is a navigation row with a title, trailing detail, and chevron.
func (a *App) drillRow(title, detail, path string) {
	c := ui.Current()
	row := clickableBase().Label(title).Style(
		style.Width(style.Fill),
		style.Height(ControlHeightRow),
		style.Padding(0, Space2),
		style.Gap(Space2),
		style.Justify(style.Start),
		style.Align(style.Center),
		style.Radius(RadiusTight),
		style.Pressed(style.Scale(0.985)),
		motionPress,
		deskStyle(c, func(p palette) style.Attr {
			return style.Hover(style.Background(p.Hover))
		}),
	)
	row.Children(func() {
		ui.Text(title).Style(
			style.FontSize(TypeUISize),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
			style.Grow(1),
		)
		if detail != "" {
			ui.Text(detail).Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
				style.FontFeatures("tnum"),
			)
		}
		ui.Icon(iconChevronRight).Style(
			style.Width(14),
			style.Height(14),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
		)
	})
	row.OnClick(func() {
		a.pushPage(path)
	})
}

// streamSettingSwitch updates the global streaming default and propagates it to
// all configured providers so none silently ignore the setting.
func (a *App) streamSettingSwitch() ui.Element {
	on := a.settings.StreamByDefault
	return settingSwitch(&on, "默认流式输出", func() {
		if on == a.settings.StreamByDefault {
			return
		}
		a.settings.StreamByDefault = on
		for i := range a.settings.Providers {
			a.settings.Providers[i].Stream = on
		}
		a.scheduleSettingsSave()
		a.Invalidate()
	})
}

func (a *App) settingsSkillsPage() {
	ui.Column().Style(style.Grow(1), style.MinHeight(0)).Children(func() {
		a.settingsSubHeader("新建技能", a.newSkill)
		a.skillsWorkspace()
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
				a.corpusSettings()
			})
		})
	})
}

func (a *App) chatShortcutsRevSignal() *ui.Signal[uint64] {
	if a.chatShortcutsRev == nil {
		a.chatShortcutsRev = ui.NewSignal[uint64](0)
	}
	return a.chatShortcutsRev
}

func (a *App) invalidateChatShortcuts() {
	sig := a.chatShortcutsRevSignal()
	writeSignal(a, sig, sig.Peek()+1)
}

func (a *App) chatShortcutsCard() {
	c := ui.Current()
	moduleCard(moduleHead{Title: "聊天快捷指令", Hint: "在创作输入框上方一键填入常用写作指令。"}, func() {
		ui.Dynamic(func() {
			a.chatShortcutsRevSignal().Get()
			ui.Row().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
				kit.CompactTextInput(&a.newShortcutName).Placeholder("名称（如：续写冲突）").Style(style.Width(150))
				kit.CompactTextInput(&a.newShortcutText).Placeholder("点击后填入的指令内容").Style(style.Grow(1))
				quietButton("添加").OnClick(func() {
					name := strings.TrimSpace(a.newShortcutName)
					text := strings.TrimSpace(a.newShortcutText)
					if text == "" {
						return
					}
					if name == "" {
						name = preview(text, 10)
					}
					a.settings.ChatShortcuts = append(a.settings.ChatShortcuts, models.ChatShortcut{
						ID: models.NewID(), Name: name, Text: text, Enabled: true,
					})
					a.newShortcutName = ""
					a.newShortcutText = ""
					a.settings.Normalize()
					a.scheduleSettingsSave()
					a.invalidateChatShortcuts()
				})
			})
			for i := range a.settings.ChatShortcuts {
				sc := &a.settings.ChatShortcuts[i]
				ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Center)).Children(func() {
					checkBox(&sc.Enabled, sc.Name).OnChange(func() {
						a.scheduleSettingsSave()
					})
					ui.Text(preview(sc.Text, 36)).Style(
						style.FontSize(TypeCaptionSize),
						style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
						style.MaxLines(1),
						style.Grow(1),
					)
					dangerAction("删除").OnClick(func() {
						a.settings.ChatShortcuts = slices.Delete(a.settings.ChatShortcuts, i, i+1)
						a.scheduleSettingsSave()
						a.invalidateChatShortcuts()
					})
				})
			}
		})
	})
}

// settingsSubHeader is the back row of a secondary settings page. The page
// title already names the page, so this row only carries the way back and the
// page's own action.
func (a *App) settingsSubHeader(action string, run func()) {
	c := ui.Current()
	ui.Row().Style(
		style.Width(style.Fill),
		style.Height(ControlHeightRow),
		style.Gap(Space2),
		style.Align(style.Center),
	).Children(func() {
		back := clickableBase().Label("返回提示词与资料").Style(
			style.Height(ControlHeight),
			style.Padding(0, Space2),
			style.Gap(Space1),
			style.Radius(RadiusTight),
			style.Background(style.Transparent),
			style.BorderWidth(0),
			style.BorderColor(style.Transparent),
			deskStyle(c, func(p palette) style.Attr {
				return style.Hover(style.Background(p.Hover))
			}),
			motionHover,
		)
		back.Children(func() {
			ui.Icon(iconArrow).Style(
				style.Width(14),
				style.Height(14),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			)
			ui.Text("提示词与资料").Style(
				style.FontSize(TypeSmallSize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			)
		})
		back.OnClick(func() {
			a.goBack("/materials")
		})
		ui.Spacer().Style(style.Grow(1))
		if action != "" {
			secondaryButton(action).OnClick(func() {
				if run != nil {
					run()
				}
			})
		}
	})
}

// corpusSettings is the library manager. The global enable switch belongs to the
// writing behavior card above, so this page does not repeat it.
