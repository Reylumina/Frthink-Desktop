package worldview

import (
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
	"frthink/internal/textutil"
)

// RangeDraft holds the editable start/end strings for a sliced local source.
type RangeDraft struct {
	Start       string
	End         string
	SyncedStart int
	SyncedEnd   int
}

// SharedSourceRow describes one shared reference document in the overview card.
type SharedSourceRow struct {
	ID        string
	Name      string
	Linked    bool
	RuneCount int
}

// SettingProps configures the world overview tab.
type SettingProps struct {
	World               *models.WorldBook
	AssistantSupplement *string
	WordCount           int
	Wide                bool
	ContentWidth        float32
	OverviewExpanded    bool
	TaskActive          *ui.Signal[bool]

	LocalDocs         []models.LocalSourceDocument
	SharedRows        []SharedSourceRow
	DefaultRangeRunes int
	Actions           SettingActions
	LocalActions      LocalSourceActions
	SharedActions     SharedSourceActions

	DistillV2 *DistillV2Props

	HeavyPresetKey     string
	HeavyMaxCharacters int
	HeavyJobID         string
	HeavyJobState      string
	HeavyActions       HeavyJobActions
}

// SettingSection renders the world overview tab: sync summary, local/shared
// reference sources, and the optional expanded overview cards.
func SettingSection(p SettingProps) {
	ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(kit.FillScrollStyle).Children(func() {
		ui.Column().Style(
			style.Padding(design.Space4, 0, design.Space6, 0),
			style.Gap(design.Space4),
			style.Width(p.ContentWidth),
			style.AlignSelf(style.Center),
		).Children(func() {
			settingSyncCard(p)
			if p.DistillV2 != nil {
				RenderDistillV2Panel(*p.DistillV2)
			}
			settingSourcesCard(p)
			if p.OverviewExpanded {
				settingOverview(p)
			}
			settingNarrativeCards(p)
		})
	})
}

func settingSyncCard(p SettingProps) {
	world := p.World
	ModuleCard(ModuleHead{
		Title: "本书资料与同步",
		Hint:  "从正文提取人物、文风与事件。",
	}, func() {
		enabledChars := 0
		for _, card := range world.Characters {
			if card.IsEnabled() {
				enabledChars++
			}
		}
		enabledEntries := 0
		for _, entry := range world.WorldbookEntries {
			if entry.Enabled {
				enabledEntries++
			}
		}
		if p.Wide {
			ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space4), style.Align(style.Center)).Children(func() {
				ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
					settingStatsRow(p.WordCount, enabledChars, enabledEntries)
				})
				settingActionsRow(p)
			})
		} else {
			settingStatsRow(p.WordCount, enabledChars, enabledEntries)
			settingActionsRow(p)
		}
		settingHeavyDistillBar(p)
	})
}

func settingHeavyDistillBar(p SettingProps) {
	ctx := ui.Current()
	muted := kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkMuted })
	accent := kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.Accent })
	activePreset := HeavyPresetByKey(p.HeavyPresetKey).Key
	ui.Row().Style(
		style.Width(style.Fill),
		style.Gap(design.Space3),
		style.Wrap(true),
		style.Align(style.Center),
	).Children(func() {
		ui.Row().Style(style.Gap(design.Space1), style.Align(style.Center), style.Wrap(true)).Children(func() {
			ui.Text("蒸馏预设").Style(style.FontSize(design.TypeCaptionSize), style.TextColor(muted))
			for _, preset := range HeavyPresets {
				key := preset.Key
				optionChip(preset.Label, activePreset == key, accent).OnClick(func() {
					p.HeavyActions.SelectHeavyPreset(key)
				})
			}
		})
		ui.Row().Style(style.Gap(design.Space1), style.Align(style.Center), style.Wrap(true)).Children(func() {
			ui.Text("人物上限").Style(style.FontSize(design.TypeCaptionSize), style.TextColor(muted))
			for _, choice := range MaxCharacterChoices {
				limit := choice.Limit
				optionChip(choice.Label, p.HeavyMaxCharacters == limit, accent).OnClick(func() {
					p.HeavyActions.SelectHeavyMaxChars(limit)
				})
			}
		})
	})
}

func settingStatsRow(wordCount, enabledChars, enabledEntries int) {
	ctx := ui.Current()
	ui.Row().Style(style.Gap(design.Space2), style.Wrap(true), style.Align(style.Center)).Children(func() {
		muted := kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkMuted })
		kit.StatusPill("正文 "+textutil.FormatCount(wordCount)+" 字", muted)
		kit.StatusPill("已启用人物 "+strconv.Itoa(enabledChars)+" 张", muted)
		kit.StatusPill("已启用世界书 "+strconv.Itoa(enabledEntries)+" 条", muted)
	})
}

func settingActionsRow(p SettingProps) {
	ui.Row().Style(style.Gap(design.Space2), style.Wrap(true), style.Align(style.Center)).Children(func() {
		settingPrimaryActions(p)
		settingHeavyJobActions(p)
		settingRoleplayActions(p)
	})
}

func settingPrimaryActions(p SettingProps) {
	ui.Show(func() bool {
		return p.TaskActive == nil || !p.TaskActive.Get()
	}, func() {
		kit.PrimaryButton("从正文提取设定").OnClick(p.Actions.RefreshWorld)
		kit.SecondaryButton("重型蒸馏").OnClick(p.Actions.StartHeavyDistill)
	})
}

func settingHeavyJobActions(p SettingProps) {
	if p.HeavyJobID == "" {
		return
	}
	switch p.HeavyJobState {
	case "running":
		kit.SecondaryButton("暂停").OnClick(p.HeavyActions.PauseHeavyJob)
	case "paused", "paused_safe_point":
		kit.SecondaryButton("继续").OnClick(p.HeavyActions.ResumeHeavyJob)
	}
	kit.DangerAction("删除任务").OnClick(p.HeavyActions.DeleteHeavyJob)
}

func settingRoleplayActions(p SettingProps) {
	kit.SecondaryButton("开始演绎").OnClick(p.Actions.OpenRoleplay)
	toggleLabel := "展开基础设定与大纲"
	if p.OverviewExpanded {
		toggleLabel = "收起基础设定与大纲"
	}
	kit.SecondaryButton(toggleLabel).OnClick(p.Actions.ToggleOverview)
}

func settingSourcesCard(p SettingProps) {
	ModuleCard(ModuleHead{
		Title: "本地参考资料",
		Hint:  "挂载外部 .txt / .md，随世界书注入。",
		Actions: func() {
			kit.TextAction("导入本地资料").OnClick(p.LocalActions.ImportLocal)
			kit.TextAction("导入共享资料").OnClick(p.SharedActions.ImportShared)
		},
	}, func() {
		if len(p.LocalDocs) == 0 && len(p.SharedRows) == 0 {
			kit.EmptyState(kit.IconBookPages, "尚未挂载本地参考文档",
				"导入 .txt 或 .md 大纲与设定，勾选后随世界书注入上下文。", "", nil)
			return
		}
		for i := range p.LocalDocs {
			settingLocalSourceRow(p, &p.LocalDocs[i], i)
		}
		settingSharedSources(p)
	})
}

func settingLocalSourceRow(p SettingProps, doc *models.LocalSourceDocument, index int) {
	ctx := ui.Current()
	totalRunes := utf8.RuneCountInString(doc.Content)
	ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space1)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
			kit.Checkbox(&doc.EnabledForPrompt, doc.Name).OnChange(func() {
				p.LocalActions.Change()
			})
			kit.Checkbox(&doc.SendWholeSource, "整篇").OnChange(func() {
				if !doc.SendWholeSource && doc.PromptEndCodePoint <= doc.PromptStartCodePoint {
					doc.PromptStartCodePoint = 0
					doc.PromptEndCodePoint = min(totalRunes, p.DefaultRangeRunes)
				}
				p.LocalActions.Changed()
			})
			ui.Spacer().Style(style.Grow(1))
			ui.Text(textutil.FormatCount(totalRunes)+" 字").Style(
				style.FontSize(design.TypeCaptionSize),
				style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkTertiary })),
				style.FontFeatures("tnum"),
			)
			kit.TextAction("转为共享").OnClick(func() {
				p.LocalActions.PromoteLocal(index)
			})
			kit.DangerAction("移除").OnClick(func() {
				p.LocalActions.RemoveLocal(index, doc.ID)
			})
		})
		if !doc.SendWholeSource {
			draft := p.LocalActions.LoadRangeDraft(doc)
			settingLocalRangeRow(p, doc, &draft)
			p.LocalActions.SaveRangeDraft(doc.ID, draft)
		}
	})
}

func settingLocalRangeRow(p SettingProps, doc *models.LocalSourceDocument, draft *RangeDraft) {
	ctx := ui.Current()
	ui.Row().Style(
		style.Width(style.Fill),
		style.Padding(0, 0, design.Space1, design.Space5),
		style.Gap(design.Space2),
		style.Align(style.Center),
	).Children(func() {
		ui.Text("截取字符").Style(
			style.FontSize(design.TypeCaptionSize),
			style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkMuted })),
		)
		kit.CompactTextInput(&draft.Start).Style(style.Width(84)).OnChange(func() {
			if v, err := strconv.Atoi(strings.TrimSpace(draft.Start)); err == nil && v >= 0 {
				doc.PromptStartCodePoint = v
				draft.SyncedStart = v
				p.LocalActions.SaveRangeDraft(doc.ID, *draft)
				p.LocalActions.Change()
			}
		})
		ui.Text("—").Style(
			style.FontSize(design.TypeCaptionSize),
			style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkTertiary })),
		)
		kit.CompactTextInput(&draft.End).Style(style.Width(84)).OnChange(func() {
			if v, err := strconv.Atoi(strings.TrimSpace(draft.End)); err == nil && v >= 0 {
				doc.PromptEndCodePoint = v
				draft.SyncedEnd = v
				p.LocalActions.SaveRangeDraft(doc.ID, *draft)
				p.LocalActions.Change()
			}
		})
	})
}

func settingSharedSources(p SettingProps) {
	if len(p.SharedRows) == 0 {
		return
	}
	ctx := ui.Current()
	kit.HairlineRule()
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
		ui.Text("共享资料").Style(
			style.FontSize(design.TypeSmallSize),
			style.FontWeight(600),
			style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.Ink })),
		)
		ui.Spacer().Style(style.Grow(1))
		kit.TextAction("管理").OnClick(p.SharedActions.ManageShared)
	})
	ui.For(p.SharedRows, func(row SharedSourceRow) string { return row.ID }, func(row SharedSourceRow) {
		linked := row.Linked
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
			kit.Checkbox(&linked, row.Name).OnChange(func() {
				p.SharedActions.ToggleSharedLink(row.ID, linked)
			})
			ui.Spacer().Style(style.Grow(1))
			ui.Text(textutil.FormatCount(row.RuneCount)+" 字").Style(
				style.FontSize(design.TypeCaptionSize),
				style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkTertiary })),
				style.FontFeatures("tnum"),
			)
			kit.TextAction("编辑").OnClick(func() {
				p.SharedActions.EditShared(row.ID)
			})
		})
	})
}

func settingNarrativeCards(p SettingProps) {
	world := p.World
	relDraft := strings.Join(world.Relationships, "\n")
	if p.Wide {
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space4), style.Align(style.Stretch)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				AreaCard(ModuleHead{Title: "人物关系", Hint: "每行一条关系描述。"}, &relDraft, 120, func() {
					world.Relationships = splitNonEmptyLines(relDraft)
					p.Actions.Change()
				})
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				settingOpenThreadsCard(p)
			})
		})
		return
	}
	AreaCard(ModuleHead{Title: "人物关系", Hint: "每行一条关系描述。"}, &relDraft, 110, func() {
		world.Relationships = splitNonEmptyLines(relDraft)
		p.Actions.Change()
	})
	settingOpenThreadsCard(p)
}

func settingOpenThreadsCard(p SettingProps) {
	ctx := ui.Current()
	world := p.World
	ModuleCard(ModuleHead{Title: "主线 / 未解线索", Hint: "记录尚未回收的伏笔与主线义务。", Actions: func() {
		kit.TextAction("添加线索").OnClick(func() {
			world.OpenThreads = append(world.OpenThreads, models.PlotThread{
				ID:        models.NewID(),
				Status:    models.PlotThreadOpen,
				UpdatedAt: models.Now(),
			})
			p.Actions.Changed()
		})
	}}, func() {
		if len(world.OpenThreads) == 0 {
			ui.Text("暂未记录未解线索。").Style(
				style.FontSize(design.TypeCaptionSize),
				style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkMuted })),
			)
			return
		}
		threads := make([]*models.PlotThread, len(world.OpenThreads))
		for i := range world.OpenThreads {
			threads[i] = &world.OpenThreads[i]
		}
		ui.For(threads, func(thread *models.PlotThread) string { return thread.ID }, func(thread *models.PlotThread) {
			openThreadRow(p, world, thread)
		})
	})
}

func openThreadRow(p SettingProps, world *models.WorldBook, thread *models.PlotThread) {
	resolved := thread.Status == models.PlotThreadResolved
	ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space1)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
			kit.CompactTextInput(&thread.Title).Label("线索标题").Placeholder("线索标题").Style(style.Grow(1)).OnChange(p.Actions.Change)
			kit.Checkbox(&resolved, "已回收").OnChange(func() {
				if resolved {
					thread.Status = models.PlotThreadResolved
				} else {
					thread.Status = models.PlotThreadOpen
				}
				thread.UpdatedAt = models.Now()
				p.Actions.Change()
			})
			openThreadDeleteAction(p, world, thread.ID)
		})
		AreaField("线索说明", &thread.Obligation, 56, false, p.Actions.Change)
	})
}

func openThreadDeleteAction(p SettingProps, world *models.WorldBook, threadID string) {
	kit.DangerAction("删除").Label("删除线索").OnClick(func() {
		world.OpenThreads = slices.DeleteFunc(world.OpenThreads, func(t models.PlotThread) bool {
			return t.ID == threadID
		})
		p.Actions.Changed()
	})
}

func settingOverview(p SettingProps) {
	world := p.World
	if p.Wide {
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space4), style.Align(style.Stretch)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				AreaCard(ModuleHead{Title: "世界设定", Hint: "世界的规则、年代与常识。"}, &world.Setting, 160, p.Actions.Change)
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				AreaCard(ModuleHead{Title: "当前局势", Hint: "故事开场时，各方处在什么位置。"}, &world.CurrentState, 160, p.Actions.Change)
			})
		})
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space4), style.Align(style.Stretch)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				AreaCard(ModuleHead{Title: "剧情大纲", Hint: "整本书的主线脉络与阶段目标。"}, &world.PlotOutline, 180, p.Actions.Change)
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				AreaCard(ModuleHead{Title: "本书补充指令", Hint: "只对这一本书生效，优先于全局规则。"}, p.AssistantSupplement, 180, p.Actions.Change)
			})
		})
		return
	}
	AreaCard(ModuleHead{Title: "世界设定", Hint: "世界的规则、年代与常识。"}, &world.Setting, 140, p.Actions.Change)
	AreaCard(ModuleHead{Title: "当前局势", Hint: "故事开场时，各方处在什么位置。"}, &world.CurrentState, 100, p.Actions.Change)
	AreaCard(ModuleHead{Title: "剧情大纲", Hint: "整本书的主线脉络与阶段目标。"}, &world.PlotOutline, 160, p.Actions.Change)
	AreaCard(ModuleHead{Title: "本书补充指令", Hint: "只对这一本书生效，优先于全局规则。"}, p.AssistantSupplement, 100, p.Actions.Change)
}
