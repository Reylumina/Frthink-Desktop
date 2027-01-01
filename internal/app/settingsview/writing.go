package settingsview

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
	"frthink/internal/textutil"
)

// PromptOverviewProps configures the prompt integration hub page.
type PromptOverviewProps struct {
	PresetState       string
	FlavorState       string
	SkillCount        int
	CorpusCount       int
	RulesProjectLabel string
	WorldBuildState   string
	SessionTitle      string
	HasSession        bool
	Actions           PromptOverviewActions
}

// PromptOverviewSection renders the unified prompt integration manager.
func PromptOverviewSection(p PromptOverviewProps) {
	nav := func(path string) func() {
		return func() {
			if p.Actions != nil {
				p.Actions.Navigate(path)
			}
		}
	}
	SectionShell(func() {
		ModuleCard(ModuleHead{Title: "提示词集成"}, func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
				DrillRow("全局预设", p.PresetState, nav("/materials/skills"))
				DrillRow("去 AI 味规则", p.FlavorState, nav("/materials/skills"))
				DrillRow("可开关技能", fmt.Sprintf("%d 个技能", p.SkillCount), nav("/materials/skills"))
				DrillRow("语料收集库", fmt.Sprintf("%d 个库", p.CorpusCount), nav("/materials/corpus"))
				DrillRow("长期规则摘要", p.RulesProjectLabel, nav("/materials/rules"))
				DrillRow("世界建立要求", p.WorldBuildState, nav("/materials/worldbuild"))
			})
		})
		ModuleCard(ModuleHead{Title: "当前书上下文与回看"}, func() {
			if !p.HasSession {
				ui.Text("打开书项目后查看最近一次请求提示词。").Style(
					style.FontSize(design.TypeSmallSize),
					kit.TextMuted(),
				)
				return
			}
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
				ui.Text("当前书："+p.SessionTitle).Style(
					style.FontSize(design.TypeSmallSize),
					kit.TextInk(),
					style.Grow(1),
				)
				kit.SecondaryButton("打开提示词回看").OnClick(func() {
					if p.Actions != nil {
						p.Actions.OpenPromptReview()
					}
				})
			})
		})
	})
}

// WritingOverviewProps configures the main writing settings tab.
type WritingOverviewProps struct {
	WritingRev                  *ui.Signal[uint64]
	SkillCount                  int
	CorpusCount                 int
	CorpusEnabled               *bool
	ExcludeAssistantChatHistory *bool
	Actions                     WritingOverviewActions
}

// WritingOverviewSection renders the top-level writing settings tab.
func WritingOverviewSection(p WritingOverviewProps) {
	SectionShell(func() {
		writingPromptOverviewCard(p)
		writingBehaviorCard(p)
		if p.Actions != nil {
			p.Actions.RenderSummaryCard()
			p.Actions.RenderChatShortcutsCard()
			p.Actions.RenderAgentCard()
		}
	})
}

func writingPromptOverviewCard(p WritingOverviewProps) {
	ModuleCard(ModuleHead{Title: "提示词与资料"}, func() {
		var openPrompts func()
		if p.Actions != nil {
			openPrompts = p.Actions.OpenPrompts
		}
		DrillRow("提示词集成", fmt.Sprintf("%d 个技能，%d 个语料库", p.SkillCount, p.CorpusCount), openPrompts)
	})
}

func writingBehaviorCard(p WritingOverviewProps) {
	ModuleCard(ModuleHead{Title: "写作行为"}, func() {
		ui.Dynamic(func() {
			if p.WritingRev != nil {
				p.WritingRev.Get()
			}
			ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
				writingBehaviorControls(p)
			})
		})
	})
}

func writingBehaviorControls(p WritingOverviewProps) {
	Switch(p.CorpusEnabled, "启用语料收集库", func() {
		if p.Actions != nil {
			p.Actions.ToggleCorpus()
		}
	})
	Switch(p.ExcludeAssistantChatHistory, "发送上下文时隐藏历史 AI 回复", func() {
		if p.Actions != nil {
			p.Actions.ToggleAssistantHistory()
		}
	})
	if p.Actions != nil {
		p.Actions.RenderStreamSwitch()
	}
}

// ConversationSummaryProps configures the automatic conversation summary card.
type ConversationSummaryProps struct {
	WritingRev *ui.Signal[uint64]
	Enabled    *bool
	Threshold  *int
	Thresholds []int
	Actions    ConversationSummaryActions
}

// ConversationSummaryCard renders the automatic summarization toggle and
// threshold selector.
func ConversationSummaryCard(p ConversationSummaryProps) {
	ModuleCard(ModuleHead{Title: "对话总结", Hint: "上下文接近上限时，把最近的写作要求并入长期规则。"}, func() {
		ui.Dynamic(func() {
			if p.WritingRev != nil {
				p.WritingRev.Get()
			}
			Switch(p.Enabled, "自动总结", func() {
				if p.Actions != nil {
					p.Actions.SummaryChanged()
				}
			})
			if p.Enabled == nil || !*p.Enabled {
				return
			}
			labels, choice := conversationSummaryChoices(p.Thresholds, p.Threshold)
			conversationSummaryThresholdRow(p, labels, choice)
		})
	})
}

func conversationSummaryChoices(thresholds []int, current *int) ([]string, string) {
	labels := make([]string, 0, len(thresholds))
	choice := ""
	for _, value := range thresholds {
		label := fmt.Sprintf("%d%%", value)
		labels = append(labels, label)
		if current != nil && value == *current {
			choice = label
		}
	}
	if choice == "" && len(labels) > 0 {
		choice = labels[len(labels)-1]
	}
	return labels, choice
}

func conversationSummaryThresholdRow(p ConversationSummaryProps, labels []string, choice string) {
	ui.Row().Style(
		style.Width(style.Fill),
		style.MinHeight(design.ControlHeightRow),
		style.Padding(0, design.Space2),
		style.Gap(design.Space3),
		style.Align(style.Center),
	).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(1)).Children(func() {
			ui.Text("触发阈值").Style(
				style.FontSize(design.TypeUISize),
				kit.TextInk(),
			)
			ui.Text("达到输入预算比例时自动归纳。").Style(
				style.FontSize(design.TypeCaptionSize),
				kit.TextMuted(),
				style.MaxLines(1),
			)
		})
		ui.Column().Style(style.Width(120)).Children(func() {
			Select(&choice, labels, func() {
				applyConversationSummaryThreshold(p, labels, choice)
			})
		})
	})
}

func applyConversationSummaryThreshold(p ConversationSummaryProps, labels []string, choice string) {
	index := slices.Index(labels, choice)
	if index < 0 || p.Threshold == nil || p.Thresholds[index] == *p.Threshold {
		return
	}
	*p.Threshold = p.Thresholds[index]
	if p.Actions != nil {
		p.Actions.SummaryChanged()
	}
}

// WorldBuildProps configures the world-building instruction sub-page.
type WorldBuildProps struct {
	Instruction            *string
	PlotOutlineInstruction *string
	ImitationInstruction   *string
	Actions                WorldBuildActions
}

// WorldBuildSection renders the editable extraction instruction pages.
func WorldBuildSection(p WorldBuildProps) {
	onBack, onReset, onChange := worldBuildCallbacks(p.Actions)
	ui.Column().Style(style.Grow(1), style.MinHeight(0)).Children(func() {
		SubHeader("恢复出厂值", onBack, onReset)
		ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(style.Grow(1)).Children(func() {
			ui.Column().Style(
				style.Width(style.Fill),
				style.Padding(design.Space2, 0, design.Space6, 0),
				style.Gap(design.Space4),
			).Children(func() {
				worldBuildInstructionCards(p, onChange)
			})
		})
	})
}

func worldBuildCallbacks(actions WorldBuildActions) (onBack, onReset, onChange func()) {
	onBack = func() {
		if actions != nil {
			actions.BackToWriting()
		}
	}
	onReset = func() {
		if actions != nil {
			actions.ResetAllWritingInstructions()
		}
	}
	onChange = func() {
		if actions != nil {
			actions.WritingInstructionsChanged()
		}
	}
	return onBack, onReset, onChange
}

func worldBuildInstructionCards(p WorldBuildProps, onChange func()) {
	ModuleCard(ModuleHead{Title: "世界设定提取指令"}, func() {
		kit.TextArea(p.Instruction).
			Label("世界设定提取指令").
			Placeholder("世界建立时的额外要求").Style(style.Height(200)).OnChange(onChange)
	})
	ModuleCard(ModuleHead{Title: "剧情事件提取指令"}, func() {
		kit.TextArea(p.PlotOutlineInstruction).
			Label("剧情事件提取指令").
			Placeholder("概括剧情事件与因果脉络时的自定义指令").Style(style.Height(160)).OnChange(onChange)
		worldBuildResetAction(p.Actions, "恢复剧情默认", true)
	})
	ModuleCard(ModuleHead{Title: "仿写模板提取指令"}, func() {
		kit.TextArea(p.ImitationInstruction).
			Label("仿写模板提取指令").
			Placeholder("分析文风节奏、视角与写作方法时的自定义指令").Style(style.Height(160)).OnChange(onChange)
		worldBuildResetAction(p.Actions, "恢复仿写默认", false)
	})
}

func worldBuildResetAction(actions WorldBuildActions, label string, plotOutline bool) {
	if actions == nil {
		return
	}
	onClick := actions.ResetPlotOutlineInstruction
	if !plotOutline {
		onClick = actions.ResetImitationInstruction
	}
	ui.Row().Style(style.Width(style.Fill), style.Justify(style.End)).Children(func() {
		kit.TextAction(label).OnClick(onClick)
	})
}

// ChatShortcutsProps configures the chat shortcuts card.
type ChatShortcutsProps struct {
	Shortcuts *ui.Store[[]models.ChatShortcut]
	NewName   *string
	NewText   *string
	Actions   ChatShortcutsActions
}

// ChatShortcutsCard renders the shortcut adder and reactive shortcut list.
func ChatShortcutsCard(p ChatShortcutsProps) {
	ModuleCard(ModuleHead{Title: "聊天快捷指令", Hint: "在创作输入框上方一键填入常用写作指令。"}, func() {
		renderChatShortcutAdder(p)
		ui.ForStore(p.Shortcuts, func(sc models.ChatShortcut) string { return sc.ID }, func(sc *ui.Store[models.ChatShortcut]) {
			renderChatShortcutRow(p, sc)
		})
	})
}

func renderChatShortcutAdder(p ChatShortcutsProps) {
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
		kit.CompactTextInput(p.NewName).Placeholder("名称（如：续写冲突）").Style(style.Width(150))
		kit.CompactTextInput(p.NewText).Placeholder("点击后填入的指令内容").Style(style.Grow(1))
		kit.QuietButton("添加").OnClick(func() {
			addChatShortcut(p)
		})
	})
}

func addChatShortcut(p ChatShortcutsProps) {
	name := strings.TrimSpace(*p.NewName)
	text := strings.TrimSpace(*p.NewText)
	if text == "" {
		return
	}
	if name == "" {
		name = textutil.Preview(text, 10)
	}
	if p.Actions != nil {
		p.Actions.AddChatShortcut(name, text)
	}
	*p.NewName = ""
	*p.NewText = ""
}

func renderChatShortcutRow(p ChatShortcutsProps, sc *ui.Store[models.ChatShortcut]) {
	current := sc.Peek()
	enabled := sc.Field(func(s *models.ChatShortcut) *bool { return &s.Enabled })
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
		kit.Checkbox(enabled, current.Name).OnChange(func() {
			if p.Actions != nil {
				p.Actions.SaveChatShortcuts()
			}
		})
		ui.Text(sc.Select(func(s *models.ChatShortcut) string { return textutil.Preview(s.Text, 36) })).Style(
			style.FontSize(design.TypeCaptionSize),
			kit.TextMuted(),
			style.MaxLines(1),
			style.Grow(1),
		)
		kit.DangerAction("删除").OnClick(func() {
			if p.Actions != nil {
				p.Actions.RemoveChatShortcut(current.ID)
			}
		})
	})
}

// RulesPageProps configures the long-term rules summary sub-page.
type RulesPageProps struct {
	Projects         []models.Project
	SelectedID       string
	World            models.WorldBook
	WorldFromSession bool
	Loading          bool
	Editing          bool
	Draft            *string
	Notice           string
	TaskActive       bool
	Actions          RulesPageActions
}

// RulesPage renders the long-term rules summary editor sub-page.
func RulesPage(p RulesPageProps) {
	ctx := ui.Current()
	var onBack func()
	if p.Actions != nil {
		onBack = p.Actions.Back
	}
	SubHeader("", onBack, nil)
	if len(p.Projects) == 0 {
		rulesEmptyState(ctx)
		return
	}
	ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(style.Grow(1)).Children(func() {
		ui.Column().Style(
			style.Width(style.Fill),
			style.Padding(design.Space2, 0, design.Space6, 0),
			style.Gap(design.Space5),
		).Children(func() {
			ModuleCard(ModuleHead{Title: "当前摘要", Hint: "会写进每一轮提示词。"}, func() {
				rulesCardBody(ctx, p)
			})
		})
	})
}

func rulesEmptyState(ctx *ui.Context) {
	ui.Column().Style(
		style.Grow(1),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.Gap(design.Space2),
	).Children(func() {
		ui.Text("书架里还没有书项目").Style(style.FontSize(design.TypeUISize), style.FontWeight(600))
		ui.Text("打开一本书后可以查看和编辑它的长期规则。").Style(
			style.FontSize(design.TypeCaptionSize),
			style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkMuted })),
		)
	})
}

func rulesCardBody(ctx *ui.Context, p RulesPageProps) {
	rulesProjectRow(p)
	kit.HairlineRule()
	rulesCurrentSummary(ctx, p)
	if p.Notice != "" {
		ui.Text(p.Notice).Style(
			style.FontSize(design.TypeCaptionSize),
			style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkMuted })),
		)
	}
}

func rulesCurrentSummary(ctx *ui.Context, p RulesPageProps) {
	switch {
	case !p.WorldFromSession && p.Loading:
		ui.Text("正在读取长期规则…").Style(
			style.FontSize(design.TypeCaptionSize),
			style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkMuted })),
		)
	case p.Editing:
		rulesEditor(p, p.SelectedID)
	default:
		rulesSummary(p.World, p.WorldFromSession, p.TaskActive)
		rulesSummaryActions(ctx, p)
	}
}

func rulesSummaryActions(ctx *ui.Context, p RulesPageProps) {
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
		kit.SecondaryButton("编辑摘要").OnClick(func() {
			if p.Actions != nil {
				p.Actions.StartEdit(p.World)
			}
		})
		kit.TextAction("恢复上一版").Disabled(len(p.World.SummaryPreviousRevisions) == 0).OnClick(func() {
			if p.Actions != nil {
				p.Actions.RestorePrevious(p.SelectedID)
			}
		})
		ui.Spacer().Style(style.Grow(1))
		if label, ok := rulesUpdatedLabel(p); ok {
			ui.Text(label).Style(
				style.FontSize(design.TypeCaptionSize),
				style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkMuted })),
			)
		}
	})
}

func rulesUpdatedLabel(p RulesPageProps) (string, bool) {
	if p.World.SummaryUpdatedAt <= 0 || p.Actions == nil {
		return "", false
	}
	return "上次更新 " + p.Actions.UpdatedLabel(p.World.SummaryUpdatedAt), true
}

func rulesProjectRow(p RulesPageProps) {
	ids := make([]string, 0, len(p.Projects))
	titles := make(map[string]string, len(p.Projects))
	for _, project := range p.Projects {
		title := project.Title
		if title == "" {
			title = models.UntitledTitle
		}
		ids = append(ids, project.ID)
		titles[project.ID] = title
	}
	selected := new(p.SelectedID)
	if _, ok := titles[*selected]; !ok {
		*selected = ids[0]
	}
	Label("当前书")
	kit.SelectField(selected, ids, func(id string) string {
		return titles[id]
	}, 0, design.ControlHeightComfort, func() {
		if p.Actions != nil {
			p.Actions.SelectProject(*selected)
		}
	})
}

func rulesSummary(world models.WorldBook, fromSession, taskActive bool) {
	ctx := ui.Current()
	text := strings.TrimSpace(world.LongTermRules)
	if text == "" {
		ui.Column().Style(style.Width(style.Fill), style.Padding(design.Space4, 0), style.Gap(design.Space1)).Children(func() {
			ui.Text("还没有长期规则").Style(style.FontSize(design.TypeUISize), style.FontWeight(600))
			ui.Text("可在世界「长期规则」中从对话归纳。").Style(
				style.FontSize(design.TypeCaptionSize),
				style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkMuted })),
			)
		})
	} else {
		ui.Text(text).Style(
			style.FontSize(design.TypeUISize),
			style.LineHeight(design.TypeBodyLine),
			style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.Ink })),
		)
	}
	if fromSession && taskActive {
		ui.Text("正在归纳长期规则…").Style(
			style.FontSize(design.TypeCaptionSize),
			style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkMuted })),
		)
	}
}

func rulesEditor(p RulesPageProps, projectID string) {
	ctx := ui.Current()
	kit.TextArea(p.Draft).Style(style.Height(240)).Placeholder("长期规则")
	if p.TaskActive {
		ui.Text("正在归纳长期规则…").Style(
			style.FontSize(design.TypeCaptionSize),
			style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkMuted })),
		)
	}
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
		kit.PrimaryButton("保存摘要").OnClick(func() {
			if p.Actions != nil {
				p.Actions.SaveEdit(projectID)
			}
		})
		kit.TextAction("取消").OnClick(func() {
			if p.Actions != nil {
				p.Actions.CancelEdit()
			}
		})
	})
}
