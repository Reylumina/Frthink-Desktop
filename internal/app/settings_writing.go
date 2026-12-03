package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/core/prompts"
)

// The writing tab mirrors 设置 > 提示词与资料 in the SwiftUI app: a short page
// with the shared prompt library, the corpus manager and the writing behavior.
// The two managers are secondary pages, as they are on iOS, rather than cards
// expanded into this page or a settings section of their own.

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
	scrollFade(ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).Grow(1)).Children(func() {
		ui.Column(c).FillWidth().Padding(Space4, Space2, Space5, Space2).Gap(Space4).Children(func() {
			moduleCard(c, moduleHead{Title: "提示词集成", Hint: "按固定 14 段稳定前缀顺序组装写作上下文。"}, func() {
				presetState := "未填写"
				if strings.TrimSpace(a.settings.GlobalPreset) != "" {
					presetState = "已配置"
				}
				flavorState := "未填写"
				if strings.TrimSpace(a.settings.AIFlavorRules) != "" {
					flavorState = "已配置"
				}
				a.drillRow(c, "全局预设", presetState, "/materials/skills")
				divider(c)
				a.drillRow(c, "去 AI 味规则", flavorState, "/materials/skills")
				divider(c)
				a.drillRow(c, "可开关技能", fmt.Sprintf("%d 个技能", len(a.settings.Skills)), "/materials/skills")
				divider(c)
				a.drillRow(c, "语料收集库", fmt.Sprintf("%d 个库", len(a.settings.CorpusLibraries)), "/materials/corpus")
				divider(c)
				a.drillRow(c, "长期规则摘要", a.rulesProjectLabel(), "/materials/rules")
				divider(c)
				wbState := "出厂默认"
				if strings.TrimSpace(a.settings.WorldBuildInstruction) != "" &&
					a.settings.WorldBuildInstruction != prompts.WorldBuildInstructionDefault {
					wbState = "已自定义"
				}
				a.drillRow(c, "世界建立要求", wbState, "/materials/worldbuild")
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
						a.router.Push("/prompts/" + a.session.Project.ID)
					}
				})
			})
		})
	})
}

func (a *App) settingsWritingOverview(c *ui.Context) {
	scrollFade(ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).Grow(1)).Children(func() {
		ui.Column(c).FillWidth().Padding(Space4, Space2, Space5, Space2).Gap(Space4).Children(func() {
			moduleCard(c, moduleHead{Title: "全局写作基准", Hint: "技能与语料跨书共用。"}, func() {
				a.drillRow(c, "提示词集成", "统一管理预设、技能、规则与语料", "/materials/prompts")
				divider(c)
				a.drillRow(c, "全局预设与技能", fmt.Sprintf("%d 个技能", len(a.settings.Skills)), "/materials/skills")
				divider(c)
				a.drillRow(c, "语料收集库", fmt.Sprintf("%d 个库", len(a.settings.CorpusLibraries)), "/materials/corpus")
			})
			moduleCard(c, moduleHead{Title: "写作行为", Hint: "对每一本书生效。"}, func() {
				settingSwitch(c, &a.settings.CorpusEnabled, "启用语料收集库")
				divider(c)
				settingSwitch(c, &a.settings.ExcludeAssistantChatHistory, "发送上下文时隐藏历史 AI 回复")
				divider(c)
				a.streamSettingSwitch(c)
			})
			a.conversationSummaryCard(c)
			a.chatShortcutsCard(c)
			a.agentSettingsCard(c)
			moduleCard(c, moduleHead{Title: "高级任务模板", Hint: "跨轮生效，可人工修改。"}, func() {
				a.drillRow(c, "长期规则摘要", a.rulesProjectLabel(), "/materials/rules")
				divider(c)
				wbState := "出厂默认"
				if strings.TrimSpace(a.settings.WorldBuildInstruction) != "" &&
					a.settings.WorldBuildInstruction != prompts.WorldBuildInstructionDefault {
					wbState = "已自定义"
				}
				a.drillRow(c, "世界建立要求", wbState, "/materials/worldbuild")
			})
		})
	})
}

// conversationSummaryCard is the iOS 对话总结 section: the switch and the
// context share that triggers the silent update.
func (a *App) conversationSummaryCard(c *ui.Context) {
	moduleCard(c, moduleHead{Title: "对话总结", Hint: "上下文接近上限时，把最近的写作要求并入长期规则。"}, func() {
		settingSwitch(c, &a.settings.AutoConversationSummary, "自动总结")
		if !a.settings.AutoConversationSummary {
			return
		}
		divider(c)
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
	p := deskPalette(c.Theme())
	ui.Column(c).Grow(1).MinHeight(0).Children(func() {
		a.settingsSubHeader(c, "恢复出厂值", func() {
			a.settings.WorldBuildInstruction = prompts.WorldBuildInstructionDefault
			a.scheduleSettingsSave()
			a.Toast("已恢复世界建立默认要求")
		})
		scrollFade(ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).Grow(1)).Children(func() {
			ui.Column(c).FillWidth().Padding(Space2, 0, Space6, 0).Gap(Space4).Children(func() {
				moduleCard(c, moduleHead{Title: "世界建立要求", Hint: "刷新人物卡、提取世界设定时的额外全局要求。"}, func() {
					field := ui.TextArea(c, &a.settings.WorldBuildInstruction).
						Label("世界建立要求").Placeholder("世界建立时的额外要求").
						Height(220).Radius(RadiusControl).Background(p.Field)
					if field.Changed() {
						a.scheduleSettingsSave()
					}
				})
			})
		})
	})
}

// drillRow is one drill-in row: a title, a detail and a chevron, the shape the
// iOS lists use for every secondary page. Settings and the world rules section
// both open secondary pages through it.
func (a *App) drillRow(c *ui.Context, title, detail, path string) {
	p := deskPalette(c.Theme())
	row := clickableBase(c).Label(title).FillWidth().Height(ControlHeightRow).
		Padding(0, Space2).Gap(Space2).Justify(ui.Start).AlignItems(ui.Center).
		Radius(RadiusTight).Transition(motionHover)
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
		a.router.Push(path)
	}
}

// streamSettingSwitch is the one streaming control, as 默认流式输出 is in the
// iOS writing behavior. The request gate still reads the provider switch, so
// this row writes the choice through to every provider; otherwise a provider
// left off would silently ignore the global default.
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
		scrollFade(ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).Grow(1)).Children(func() {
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
			a.router.Replace("/materials")
		}
		ui.Spacer(c).Grow(1)
		if action != "" && secondaryButton(c, action).Clicked() {
			run()
		}
	})
}

// corpusSettings is the library manager. The global enable switch belongs to the
// writing behavior card above, so this page does not repeat it.
func (a *App) corpusSettings(c *ui.Context) {
	libraries := a.settings.CorpusLibraries
	if a.corpusLibrary < 0 || a.corpusLibrary >= len(libraries) {
		a.corpusLibrary = 0
	}
	p := deskPalette(c.Theme())
	moduleCard(c, moduleHead{Title: "语料收集库", Hint: "可跨书共用的表达参考，按库启用。"}, func() {
		a.corpusLibraries(c, libraries)
	})
	if len(libraries) > 0 {
		moduleCard(c, moduleHead{Title: "语料", Hint: "原句逐字保留，只作为可选表达参考。"}, func() {
			a.corpusEntries(c, libraries, p)
		})
	}
}

// corpusLibraries draws the library picker and the selected library's rules.
func (a *App) corpusLibraries(c *ui.Context, libraries []models.CorpusLibrary) {
	theme := c.Theme()
	p := deskPalette(theme)
	ui.Row(c).Gap(Space2).Children(func() {
		ui.TextInput(c, &a.newCorpusName).Placeholder("新语料库名称").Grow(1)
		if quietButton(c, "新建语料库").Clicked() {
			name := strings.TrimSpace(a.newCorpusName)
			if name == "" {
				name = "新语料库"
			}
			// A library created while a book is open keeps the book scope the world
			// tab used to give it. Settings also works with no book open, where the
			// library belongs to every book.
			var projectID *string
			if s := a.session; s != nil {
				id := s.Project.ID
				projectID = &id
			}
			a.settings.CorpusLibraries = append(a.settings.CorpusLibraries, models.CorpusLibrary{
				ID: models.NewID(), Name: name, Entries: []models.CorpusEntry{},
				Enabled: true, CreatedAt: models.Now(), Rules: "",
				ProcessedKeys: []string{}, DeletedTextKeys: []string{}, ClassifiedKeys: []string{},
				ProjectID: projectID,
			})
			a.corpusLibrary = len(a.settings.CorpusLibraries) - 1
			a.newCorpusName = ""
			a.saveCorpusSettings()
		}
	})
	if len(libraries) == 0 {
		ui.Column(c).FillWidth().Padding(Space5, 0).Gap(Space1).Center().Children(func() {
			ui.Text(c, "还没有语料库").FontSize(TypeUISize).FontWeight(600)
			ui.Text(c, "新建一个，收集可复用的原句。").FontSize(TypeCaptionSize).TextColor(p.InkMuted)
		})
		return
	}
	height := float32(len(libraries)) * 48
	if height < 60 {
		height = 60
	}
	if height > 130 {
		height = 130
	}
	// A short library picker is a column, not a virtualized list: the settings
	// router may build the outgoing and incoming pages in one pass, and one
	// ListState cannot serve both.
	scrollFade(ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).FillWidth().Height(height)).Children(func() {
		ui.Column(c).Gap(1).Children(func() {
			for i := range libraries {
				library := libraries[i]
				scope := "全局"
				if library.ProjectID != nil {
					scope = "本书"
				}
				row := clickableBase(c).Label(library.Name).FillWidth().Padding(Space2, Space3).
					Radius(RadiusControl).FocusRing(false).Transition(motionSurface).AccessSelected(i == a.corpusLibrary)
				if i == a.corpusLibrary {
					row.Background(p.Selected)
				} else if row.Hovered() {
					row.Background(p.Hover)
				}
				row.Children(func() {
					ui.Column(c).FillWidth().MinWidth(0).Gap(Space1).Children(func() {
						ui.Text(c, library.Name).FontSize(TypeSmallSize).FontWeight(600)
						ui.Text(c, fmt.Sprintf("%s · %d 条", scope, len(library.Entries))).
							TextColor(p.InkMuted).FontSize(TypeCaptionSize)
					})
				})
				if row.Clicked() {
					a.corpusLibrary = i
				}
			}
		})
	})
	if a.corpusLibrary < 0 || a.corpusLibrary >= len(libraries) {
		return
	}
	library := &a.settings.CorpusLibraries[a.corpusLibrary]
	divider(c)
	ui.Row(c).Gap(Space2).AlignItems(ui.Center).Children(func() {
		if ui.TextInput(c, &library.Name).Label("名称").Grow(1).Changed() {
			a.saveCorpusSettings()
		}
		if checkBox(c, &library.Enabled, "启用").Changed() {
			a.saveCorpusSettings()
		}
		if dangerAction(c, "删除语料库").Clicked() {
			a.confirmDelete("删除「"+library.Name+"」？", func() {
				a.settings.CorpusLibraries = append(a.settings.CorpusLibraries[:a.corpusLibrary], a.settings.CorpusLibraries[a.corpusLibrary+1:]...)
				a.corpusLibrary = 0
				a.saveCorpusSettings()
			})
		}
	})
	ui.Column(c).Gap(Space1).Children(func() {
		ui.Text(c, "筛选规则").TextColor(p.InkMuted).FontSize(TypeCaptionSize)
		if ui.TextArea(c, &library.Rules).Height(90).Placeholder("给句子分类、筛选或改写…").Changed() {
			a.saveCorpusSettings()
		}
	})
	divider(c)
	ui.Column(c).FillWidth().Gap(Space2).Children(func() {
		ui.Text(c, "AI 语料提取").TextColor(p.InkMuted).FontSize(TypeCaptionSize)
		ui.TextArea(c, &a.corpusExtractDraft).Height(72).
			Placeholder("粘贴小说片段或样章，按上方筛选规则由 AI 自动摘录原句…")
		ui.Row(c).FillWidth().Gap(Space2).Children(func() {
			extractLabel := "AI 提取片段"
			if a.corpusExtracting {
				extractLabel = "提取中…"
			}
			if secondaryButton(c, extractLabel).Disabled(a.corpusExtracting).Clicked() {
				a.startCorpusExtract(library.ID, a.corpusExtractDraft)
			}
			if a.session != nil {
				if quietButton(c, "从当前书对话提取").Disabled(a.corpusExtracting).Clicked() {
					a.startCorpusSessionExtract(library.ID)
				}
			}
		})
	})
}

// corpusEntries draws the search filter, add row and the entries of the selected library. The add row
// and every entry use the same two column widths, so the labels above the first row keep
// pointing at the fields under them.
func (a *App) corpusEntries(c *ui.Context, libraries []models.CorpusLibrary, p palette) {
	if a.corpusLibrary < 0 || a.corpusLibrary >= len(libraries) {
		return
	}
	library := &a.settings.CorpusLibraries[a.corpusLibrary]
	if len(library.Entries) > 0 || strings.TrimSpace(a.corpusSearch) != "" {
		ui.Row(c).FillWidth().Gap(Space2).AlignItems(ui.Center).Children(func() {
			ui.TextInput(c, &a.corpusSearch).Placeholder("搜索标题、分类、原句或标签…").Grow(1)
			if strings.TrimSpace(a.corpusSearch) != "" {
				if quietButton(c, "清除筛选").Clicked() {
					a.corpusSearch = ""
				}
			}
		})
	}
	ui.Row(c).Gap(Space2).Children(func() {
		ui.TextInput(c, &a.newCorpusTitle).Placeholder("标题").Width(160)
		ui.TextInput(c, &a.newCorpusCategory).Placeholder("环境描写").Width(120)
		ui.TextInput(c, &a.newCorpusText).Placeholder("原句").Grow(1)
		if quietButton(c, "添加").Clicked() {
			title := strings.TrimSpace(a.newCorpusTitle)
			text := strings.TrimSpace(a.newCorpusText)
			if text == "" {
				return
			}
			if title == "" {
				title = "新增语料"
			}
			library.Entries = append(library.Entries, models.CorpusEntry{
				ID: models.NewID(), Source: "manual", Title: title, Text: text,
				Category: strings.TrimSpace(a.newCorpusCategory), Tags: []string{}, CreatedAt: models.Now(),
			})
			a.newCorpusTitle = ""
			a.newCorpusCategory = ""
			a.newCorpusText = ""
			a.saveCorpusSettings()
		}
	})
	for i := 0; i < len(library.Entries); i++ {
		entry := &library.Entries[i]
		if !corpusEntryMatchesSearch(*entry, a.corpusSearch) {
			continue
		}
		deleted := false
		// A hairline starts every entry, including the first, so the add row above is not
		// mistaken for one more entry.
		ui.Box(c).FillWidth().Height(1).Background(p.Rule)
		ui.Column(c).FillWidth().Padding(Space2, 0).Gap(Space2).Children(func() {
			row := ui.Row(c).Gap(Space2).AlignItems(ui.Center)
			revealed := row.Hovered()
			row.Children(func() {
				if ui.TextInput(c, &entry.Title).Width(160).Changed() {
					a.saveCorpusSettings()
				}
				if ui.TextInput(c, &entry.Category).Placeholder("分类").Width(120).Changed() {
					a.saveCorpusSettings()
				}
				ui.Spacer(c).Grow(1)
				remove := quietUntilHover(dangerAction(c, "删除"), revealed)
				if remove.Clicked() {
					if key := corpusTextKey(entry.Text); key != "" {
						library.DeletedTextKeys = appendUniqueStrings(library.DeletedTextKeys, key)
					}
					library.Entries = append(library.Entries[:i], library.Entries[i+1:]...)
					a.saveCorpusSettings()
					deleted = true
				}
			})
			if !deleted && ui.TextArea(c, &entry.Text).Height(80).Clip().Changed() {
				a.saveCorpusSettings()
			}
			if !deleted {
				tagsDraft := strings.Join(entry.Tags, "，")
				if ui.TextInput(c, &tagsDraft).Placeholder("标签（逗号分隔，如：夜景，动作）").FillWidth().Changed() {
					entry.Tags = splitKeys(tagsDraft)
					a.saveCorpusSettings()
				}
			}
		})
		if deleted {
			break
		}
	}
}

func (a *App) saveCorpusSettings() {
	a.settings.Normalize()
	a.scheduleSettingsSave()
}

func (a *App) chatShortcutsCard(c *ui.Context) {
	p := deskPalette(c.Theme())
	moduleCard(c, moduleHead{Title: "聊天快捷指令", Hint: "在创作输入框上方一键填入常用写作指令。"}, func() {
		ui.Row(c).FillWidth().Gap(Space2).Children(func() {
			ui.TextInput(c, &a.newShortcutName).Placeholder("名称（如：续写冲突）").Width(150)
			ui.TextInput(c, &a.newShortcutText).Placeholder("点击后填入的指令内容").Grow(1)
			if quietButton(c, "添加").Clicked() {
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
			}
		})
		for i := 0; i < len(a.settings.ChatShortcuts); i++ {
			sc := &a.settings.ChatShortcuts[i]
			removed := false
			ui.Row(c).FillWidth().Gap(Space2).AlignItems(ui.Center).Children(func() {
				if checkBox(c, &sc.Enabled, sc.Name).Changed() {
					a.scheduleSettingsSave()
				}
				ui.Text(c, preview(sc.Text, 36)).FontSize(TypeCaptionSize).TextColor(p.InkMuted).MaxLines(1).Grow(1)
				if dangerAction(c, "删除").Clicked() {
					a.settings.ChatShortcuts = append(a.settings.ChatShortcuts[:i], a.settings.ChatShortcuts[i+1:]...)
					a.scheduleSettingsSave()
					removed = true
				}
			})
			if removed {
				break
			}
		}
	})
}
