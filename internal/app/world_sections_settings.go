package app

import (
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/kit"
)

func (a *App) worldSettingSyncCard(c *ui.Context, s *Session, p palette, wide bool) {
	world := &s.Payload.World
	moduleCard(c, moduleHead{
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
			ui.Row(c).FillWidth().Gap(Space4).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Children(func() {
					a.worldSettingStatsRow(c, s, p, enabledChars, enabledEntries)
				})
				a.worldSettingActionsRow(c, s)
			})
		} else {
			a.worldSettingStatsRow(c, s, p, enabledChars, enabledEntries)
			a.worldSettingActionsRow(c, s)
		}
	})
}

func (a *App) worldSettingStatsRow(c *ui.Context, s *Session, p palette, enabledChars, enabledEntries int) {
	ui.Row(c).Gap(Space2).Wrap().AlignItems(ui.Center).Children(func() {
		statusPillIn(c, "正文 "+formatCount(s.WordCount)+" 字", p.InkMuted)
		statusPillIn(c, "已启用人物 "+strconv.Itoa(enabledChars)+" 张", p.InkMuted)
		statusPillIn(c, "已启用世界书 "+strconv.Itoa(enabledEntries)+" 条", p.InkMuted)
	})
}

func (a *App) worldSettingActionsRow(c *ui.Context, s *Session) {
	ui.Row(c).Gap(Space2).Wrap().AlignItems(ui.Center).Children(func() {
		if !a.worldTask.active() {
			if primaryButton(c, "从正文提取设定").Clicked() {
				a.startWorldRefresh(s)
			}
			if secondaryButton(c, "重型蒸馏").Clicked() {
				a.startHeavyDistillation(s)
			}
		}
		toggleLabel := "展开基础设定与大纲"
		if a.worldOverviewExpanded {
			toggleLabel = "收起基础设定与大纲"
		}
		if secondaryButton(c, toggleLabel).Clicked() {
			a.worldOverviewExpanded = !a.worldOverviewExpanded
		}
	})
}

func (a *App) worldSettingSourcesCard(c *ui.Context, s *Session, p palette) {
	moduleCard(c, moduleHead{
		Title: "本地参考资料",
		Hint:  "挂载外部 .txt / .md，随世界书注入。",
		Actions: func() {
			if textAction(c, "导入本地资料").Clicked() {
				a.importLocalSourceDocument(s)
			}
			if textAction(c, "导入共享资料").Clicked() {
				a.importSharedSource(s)
			}
		},
	}, func() {
		if len(s.Payload.LocalSourceDocuments) == 0 && len(a.sharedSources) == 0 {
			emptyState(c, iconBookPages, "尚未挂载本地参考文档",
				"导入 .txt 或 .md 大纲与设定，勾选后随世界书注入上下文。", "", nil)
			return
		}
		if len(s.Payload.LocalSourceDocuments) > 0 {
			a.worldSettingLocalSources(c, s, p)
		}
		a.worldSettingSharedSources(c, s, p)
	})
}

func (a *App) worldSettingLocalSources(c *ui.Context, s *Session, p palette) {
	for i := 0; i < len(s.Payload.LocalSourceDocuments); i++ {
		doc := &s.Payload.LocalSourceDocuments[i]
		if a.worldSettingLocalSourceRow(c, s, p, doc, i) {
			break
		}
	}
}

func (a *App) worldSettingLocalSourceRow(c *ui.Context, s *Session, p palette, doc *models.LocalSourceDocument, index int) bool {
	removed := false
	totalRunes := utf8.RuneCountInString(doc.Content)
	ui.Column(c).FillWidth().Gap(Space1).Children(func() {
		ui.Row(c).FillWidth().Gap(Space2).AlignItems(ui.Center).Children(func() {
			if checkBox(c, &doc.EnabledForPrompt, doc.Name).Changed() {
				s.scheduleSave(a)
			}
			if checkBox(c, &doc.SendWholeSource, "整篇").Changed() {
				if !doc.SendWholeSource && doc.PromptEndCodePoint <= doc.PromptStartCodePoint {
					doc.PromptStartCodePoint = 0
					end := min(totalRunes, defaultSourceRangeRunes)
					doc.PromptEndCodePoint = end
				}
				s.scheduleSave(a)
			}
			ui.Spacer(c).Grow(1)
			ui.Text(c, formatCount(totalRunes)+" 字").
				FontSize(TypeCaptionSize).TextColor(p.InkTertiary).FontFeatures("tnum")
			if textAction(c, "转为共享").Clicked() {
				a.promoteLocalSourceToShared(s, index)
				removed = true
			}
			if dangerAction(c, "移除").Clicked() {
				delete(a.rangeDrafts, doc.ID)
				s.Payload.LocalSourceDocuments = append(s.Payload.LocalSourceDocuments[:index], s.Payload.LocalSourceDocuments[index+1:]...)
				s.scheduleSave(a)
				removed = true
			}
		})
		if !removed && !doc.SendWholeSource {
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
			a.worldSettingLocalRangeRow(c, s, p, doc, &draft)
			a.rangeDrafts[doc.ID] = draft
		}
	})
	return removed
}

func (a *App) worldSettingLocalRangeRow(c *ui.Context, s *Session, p palette, doc *models.LocalSourceDocument, draft *rangeDraft) {
	ui.Row(c).FillWidth().Padding(0, 0, Space1, Space5).Gap(Space2).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "截取字符").FontSize(TypeCaptionSize).TextColor(p.InkMuted)
		if kit.CompactTextInput(c, &draft.start).Width(84).Changed() {
			if v, err := strconv.Atoi(strings.TrimSpace(draft.start)); err == nil && v >= 0 {
				doc.PromptStartCodePoint = v
				draft.syncedStart = v
				s.scheduleSave(a)
			}
		}
		ui.Text(c, "—").FontSize(TypeCaptionSize).TextColor(p.InkTertiary)
		if kit.CompactTextInput(c, &draft.end).Width(84).Changed() {
			if v, err := strconv.Atoi(strings.TrimSpace(draft.end)); err == nil && v >= 0 {
				doc.PromptEndCodePoint = v
				draft.syncedEnd = v
				s.scheduleSave(a)
			}
		}
	})
}

func (a *App) worldSettingSharedSources(c *ui.Context, s *Session, p palette) {
	if len(a.sharedSources) == 0 {
		return
	}
	divider(c)
	ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
		ui.Text(c, "共享资料").FontSize(TypeSmallSize).FontWeight(600).TextColor(p.Ink)
		ui.Spacer(c).Grow(1)
		if textAction(c, "管理").Clicked() {
			a.switchPage("/universe")
			a.Invalidate()
		}
	})
	for i := range a.sharedSources {
		doc := a.sharedSources[i]
		a.worldSettingSharedSourceRow(c, s, p, doc)
	}
}

func (a *App) worldSettingSharedSourceRow(c *ui.Context, s *Session, p palette, doc models.LocalSourceDocument) {
	linked := slices.Contains(s.Payload.SharedSourceIDs, doc.ID)
	total := a.sharedSourceRuneCount(&doc)
	ui.Row(c).FillWidth().Gap(Space2).AlignItems(ui.Center).Children(func() {
		if checkBox(c, &linked, doc.Name).Changed() {
			a.linkSharedSource(s, doc.ID, linked)
		}
		ui.Spacer(c).Grow(1)
		ui.Text(c, formatCount(total)+" 字").
			FontSize(TypeCaptionSize).TextColor(p.InkTertiary).FontFeatures("tnum")
		if textAction(c, "编辑").Clicked() {
			a.openSharedSourceModal(a.sharedSourceByID(doc.ID))
		}
	})
}

func (a *App) worldSettingOverview(c *ui.Context, s *Session, world *models.WorldBook, wide bool) {
	if wide {
		ui.Row(c).FillWidth().Gap(Space4).AlignItems(ui.Stretch).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				a.worldAreaCard(c, s, moduleHead{Title: "世界设定", Hint: "世界的规则、年代与常识。"}, &world.Setting, 160)
			})
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				a.worldAreaCard(c, s, moduleHead{Title: "当前局势", Hint: "故事开场时，各方处在什么位置。"}, &world.CurrentState, 160)
			})
		})
		ui.Row(c).FillWidth().Gap(Space4).AlignItems(ui.Stretch).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				a.worldAreaCard(c, s, moduleHead{Title: "剧情大纲", Hint: "整本书的主线脉络与阶段目标。"}, &world.PlotOutline, 180)
			})
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				a.worldAreaCard(c, s, moduleHead{Title: "本书补充指令", Hint: "只对这一本书生效，优先于全局规则。"}, &s.Payload.AssistantSupplement, 180)
			})
		})
		return
	}
	a.worldAreaCard(c, s, moduleHead{Title: "世界设定", Hint: "世界的规则、年代与常识。"}, &world.Setting, 140)
	a.worldAreaCard(c, s, moduleHead{Title: "当前局势", Hint: "故事开场时，各方处在什么位置。"}, &world.CurrentState, 100)
	a.worldAreaCard(c, s, moduleHead{Title: "剧情大纲", Hint: "整本书的主线脉络与阶段目标。"}, &world.PlotOutline, 160)
	a.worldAreaCard(c, s, moduleHead{Title: "本书补充指令", Hint: "只对这一本书生效，优先于全局规则。"}, &s.Payload.AssistantSupplement, 100)
}
