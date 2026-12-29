package app

import (
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/kit"
	"frthink/internal/textutil"
)

func (a *App) worldSettingSyncCard(s *Session, wide bool) {
	world := &s.Payload.World
	moduleCard(moduleHead{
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
		if wide {
			ui.Row().Style(style.Width(style.Fill), style.Gap(Space4), style.Align(style.Center)).Children(func() {
				ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
					a.worldSettingStatsRow(s, enabledChars, enabledEntries)
				})
				a.worldSettingActionsRow(s)
			})
		} else {
			a.worldSettingStatsRow(s, enabledChars, enabledEntries)
			a.worldSettingActionsRow(s)
		}
	})
}

func (a *App) worldSettingStatsRow(s *Session, enabledChars, enabledEntries int) {
	c := ui.Current()
	ui.Row().Style(style.Gap(Space2), style.Wrap(true), style.Align(style.Center)).Children(func() {
		muted := deskColor(c, func(p palette) style.Color { return p.InkMuted })
		statusPillIn("正文 "+textutil.FormatCount(s.WordCount)+" 字", muted)
		statusPillIn("已启用人物 "+strconv.Itoa(enabledChars)+" 张", muted)
		statusPillIn("已启用世界书 "+strconv.Itoa(enabledEntries)+" 条", muted)
	})
}

func (a *App) worldSettingActionsRow(s *Session) {
	ui.Row().Style(style.Gap(Space2), style.Wrap(true), style.Align(style.Center)).Children(func() {
		if !a.worldTask.active() {
			primaryButton("从正文提取设定").OnClick(func() {
				a.startWorldRefresh(s)
			})
			secondaryButton("重型蒸馏").OnClick(func() {
				a.startHeavyDistillation(s)
			})
		}
		toggleLabel := "展开基础设定与大纲"
		if a.worldOverviewExpanded {
			toggleLabel = "收起基础设定与大纲"
		}
		secondaryButton(toggleLabel).OnClick(func() {
			a.worldOverviewExpanded = !a.worldOverviewExpanded
			a.Invalidate()
		})
	})
}

func (a *App) worldSettingSourcesCard(s *Session) {
	moduleCard(moduleHead{
		Title: "本地参考资料",
		Hint:  "挂载外部 .txt / .md，随世界书注入。",
		Actions: func() {
			textAction("导入本地资料").OnClick(func() {
				a.importLocalSource(s)
			})
			textAction("导入共享资料").OnClick(func() {
				a.importSharedSource(s)
			})
		},
	}, func() {
		if len(s.Payload.LocalSourceDocuments) == 0 && len(a.sharedSources) == 0 {
			emptyState(iconBookPages, "尚未挂载本地参考文档",
				"导入 .txt 或 .md 大纲与设定，勾选后随世界书注入上下文。", "", nil)
			return
		}
		if len(s.Payload.LocalSourceDocuments) > 0 {
			a.worldSettingLocalSources(s)
		}
		a.worldSettingSharedSources(s)
	})
}

func (a *App) worldSettingLocalSources(s *Session) {
	for i := range s.Payload.LocalSourceDocuments {
		doc := &s.Payload.LocalSourceDocuments[i]
		a.worldSettingLocalSourceRow(s, doc, i)
	}
}

func (a *App) worldSettingLocalSourceRow(s *Session, doc *models.LocalSourceDocument, index int) {
	c := ui.Current()
	totalRunes := utf8.RuneCountInString(doc.Content)
	ui.Column().Style(style.Width(style.Fill), style.Gap(Space1)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Center)).Children(func() {
			checkBox(&doc.EnabledForPrompt, doc.Name).OnChange(func() {
				s.scheduleSave(a)
			})
			checkBox(&doc.SendWholeSource, "整篇").OnChange(func() {
				if !doc.SendWholeSource && doc.PromptEndCodePoint <= doc.PromptStartCodePoint {
					doc.PromptStartCodePoint = 0
					end := min(totalRunes, defaultSourceRangeRunes)
					doc.PromptEndCodePoint = end
				}
				s.scheduleSave(a)
				a.Invalidate()
			})
			ui.Spacer().Style(style.Grow(1))
			ui.Text(textutil.FormatCount(totalRunes)+" 字").Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
				style.FontFeatures("tnum"),
			)
			textAction("转为共享").OnClick(func() {
				a.promoteLocalSource(s, index)
				a.Invalidate()
			})
			dangerAction("移除").OnClick(func() {
				delete(a.rangeDrafts, doc.ID)
				s.Payload.LocalSourceDocuments = slices.Delete(s.Payload.LocalSourceDocuments, index, index+1)
				s.scheduleSave(a)
				a.Invalidate()
			})
		})
		if !doc.SendWholeSource {
			if a.rangeDrafts == nil {
				a.rangeDrafts = map[string]rangeDraft{}
			}
			curStart := max(0, doc.PromptStartCodePoint)
			curEnd := max(0, doc.PromptEndCodePoint)
			draft, ok := a.rangeDrafts[doc.ID]
			if !ok {
				draft = rangeDraft{
					start:       strconv.Itoa(curStart),
					end:         strconv.Itoa(curEnd),
					syncedStart: curStart,
					syncedEnd:   curEnd,
				}
			} else {
				if draft.syncedStart != curStart {
					draft.start = strconv.Itoa(curStart)
					draft.syncedStart = curStart
				}
				if draft.syncedEnd != curEnd {
					draft.end = strconv.Itoa(curEnd)
					draft.syncedEnd = curEnd
				}
			}
			a.worldSettingLocalRangeRow(s, doc, &draft)
			a.rangeDrafts[doc.ID] = draft
		}
	})
}

func (a *App) worldSettingLocalRangeRow(s *Session, doc *models.LocalSourceDocument, draft *rangeDraft) {
	c := ui.Current()
	ui.Row().Style(
		style.Width(style.Fill),
		style.Padding(0, 0, Space1, Space5),
		style.Gap(Space2),
		style.Align(style.Center),
	).Children(func() {
		ui.Text("截取字符").Style(
			style.FontSize(TypeCaptionSize),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
		)
		kit.CompactTextInput(&draft.start).Style(style.Width(84)).OnChange(func() {
			if v, err := strconv.Atoi(strings.TrimSpace(draft.start)); err == nil && v >= 0 {
				doc.PromptStartCodePoint = v
				draft.syncedStart = v
				a.rangeDrafts[doc.ID] = *draft
				s.scheduleSave(a)
			}
		})
		ui.Text("—").Style(
			style.FontSize(TypeCaptionSize),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
		)
		kit.CompactTextInput(&draft.end).Style(style.Width(84)).OnChange(func() {
			if v, err := strconv.Atoi(strings.TrimSpace(draft.end)); err == nil && v >= 0 {
				doc.PromptEndCodePoint = v
				draft.syncedEnd = v
				a.rangeDrafts[doc.ID] = *draft
				s.scheduleSave(a)
			}
		})
	})
}

func (a *App) worldSettingSharedSources(s *Session) {
	if len(a.sharedSources) == 0 {
		return
	}
	c := ui.Current()
	divider()
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
		ui.Text("共享资料").Style(
			style.FontSize(TypeSmallSize),
			style.FontWeight(600),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
		)
		ui.Spacer().Style(style.Grow(1))
		textAction("管理").OnClick(func() {
			a.switchPage("/universe")
			a.Invalidate()
		})
	})
	ui.For(a.sharedSources, func(doc models.LocalSourceDocument) string { return doc.ID }, func(doc models.LocalSourceDocument) {
		a.worldSettingSharedSourceRow(s, doc)
	})
}

func (a *App) worldSettingSharedSourceRow(s *Session, doc models.LocalSourceDocument) {
	c := ui.Current()
	linked := slices.Contains(s.Payload.SharedSourceIDs, doc.ID)
	total := a.sharedSourceRuneCount(&doc)
	ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Center)).Children(func() {
		checkBox(&linked, doc.Name).OnChange(func() {
			a.linkSharedSource(s, doc.ID, linked)
			a.Invalidate()
		})
		ui.Spacer().Style(style.Grow(1))
		ui.Text(textutil.FormatCount(total)+" 字").Style(
			style.FontSize(TypeCaptionSize),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
			style.FontFeatures("tnum"),
		)
		textAction("编辑").OnClick(func() {
			a.openSharedSourceModal(a.sharedSourceByID(doc.ID))
		})
	})
}

func (a *App) worldSettingOverview(s *Session, world *models.WorldBook, wide bool) {
	if wide {
		ui.Row().Style(style.Width(style.Fill), style.Gap(Space4), style.Align(style.Stretch)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				a.worldAreaCard(s, moduleHead{Title: "世界设定", Hint: "世界的规则、年代与常识。"}, &world.Setting, 160)
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				a.worldAreaCard(s, moduleHead{Title: "当前局势", Hint: "故事开场时，各方处在什么位置。"}, &world.CurrentState, 160)
			})
		})
		ui.Row().Style(style.Width(style.Fill), style.Gap(Space4), style.Align(style.Stretch)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				a.worldAreaCard(s, moduleHead{Title: "剧情大纲", Hint: "整本书的主线脉络与阶段目标。"}, &world.PlotOutline, 180)
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				a.worldAreaCard(s, moduleHead{Title: "本书补充指令", Hint: "只对这一本书生效，优先于全局规则。"}, &s.Payload.AssistantSupplement, 180)
			})
		})
		return
	}
	a.worldAreaCard(s, moduleHead{Title: "世界设定", Hint: "世界的规则、年代与常识。"}, &world.Setting, 140)
	a.worldAreaCard(s, moduleHead{Title: "当前局势", Hint: "故事开场时，各方处在什么位置。"}, &world.CurrentState, 100)
	a.worldAreaCard(s, moduleHead{Title: "剧情大纲", Hint: "整本书的主线脉络与阶段目标。"}, &world.PlotOutline, 160)
	a.worldAreaCard(s, moduleHead{Title: "本书补充指令", Hint: "只对这一本书生效，优先于全局规则。"}, &s.Payload.AssistantSupplement, 100)
}
