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

func (c *worldController) worldSettingSyncCard(s *Session, wide bool) {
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
					c.worldSettingStatsRow(s, enabledChars, enabledEntries)
				})
				c.worldSettingActionsRow(s)
			})
		} else {
			c.worldSettingStatsRow(s, enabledChars, enabledEntries)
			c.worldSettingActionsRow(s)
		}
	})
}

func (c *worldController) worldSettingStatsRow(s *Session, enabledChars, enabledEntries int) {
	ctx := ui.Current()
	ui.Row().Style(style.Gap(Space2), style.Wrap(true), style.Align(style.Center)).Children(func() {
		muted := deskColor(ctx, func(p palette) style.Color { return p.InkMuted })
		statusPillIn("正文 "+textutil.FormatCount(s.WordCount)+" 字", muted)
		statusPillIn("已启用人物 "+strconv.Itoa(enabledChars)+" 张", muted)
		statusPillIn("已启用世界书 "+strconv.Itoa(enabledEntries)+" 条", muted)
	})
}

func (c *worldController) worldSettingActionsRow(s *Session) {
	ui.Row().Style(style.Gap(Space2), style.Wrap(true), style.Align(style.Center)).Children(func() {
		ui.Show(func() bool {
			return !c.worldTaskActiveSig.Get()
		}, func() {
			primaryButton("从正文提取设定").OnClick(func() {
				c.startWorldRefresh(s)
			})
			secondaryButton("重型蒸馏").OnClick(func() {
				c.app.pcCoreCtrl.startHeavyDistillation(s)
			})
		})
		toggleLabel := "展开基础设定与大纲"
		if c.worldOverviewExpanded {
			toggleLabel = "收起基础设定与大纲"
		}
		secondaryButton(toggleLabel).OnClick(func() {
			c.worldOverviewExpanded = !c.worldOverviewExpanded
			c.invalidateWorld()
		})
	})
}

func (c *worldController) worldSettingSourcesCard(s *Session) {
	shared := c.app.sharedSources
	moduleCard(moduleHead{
		Title: "本地参考资料",
		Hint:  "挂载外部 .txt / .md，随世界书注入。",
		Actions: func() {
			textAction("导入本地资料").OnClick(func() {
				c.importLocalSource(s)
			})
			textAction("导入共享资料").OnClick(func() {
				shared.importFile(s)
			})
		},
	}, func() {
		if len(s.Payload.LocalSourceDocuments) == 0 && len(shared.docs) == 0 {
			emptyState(iconBookPages, "尚未挂载本地参考文档",
				"导入 .txt 或 .md 大纲与设定，勾选后随世界书注入上下文。", "", nil)
			return
		}
		if len(s.Payload.LocalSourceDocuments) > 0 {
			c.worldSettingLocalSources(s)
		}
		c.worldSettingSharedSources(s)
	})
}

func (c *worldController) worldSettingLocalSources(s *Session) {
	for i := range s.Payload.LocalSourceDocuments {
		doc := &s.Payload.LocalSourceDocuments[i]
		c.worldSettingLocalSourceRow(s, doc, i)
	}
}

func (c *worldController) worldSettingLocalSourceRow(s *Session, doc *models.LocalSourceDocument, index int) {
	ctx := ui.Current()
	totalRunes := utf8.RuneCountInString(doc.Content)
	ui.Column().Style(style.Width(style.Fill), style.Gap(Space1)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Center)).Children(func() {
			checkBox(&doc.EnabledForPrompt, doc.Name).OnChange(func() {
				s.scheduleSave(c.app)
			})
			checkBox(&doc.SendWholeSource, "整篇").OnChange(func() {
				if !doc.SendWholeSource && doc.PromptEndCodePoint <= doc.PromptStartCodePoint {
					doc.PromptStartCodePoint = 0
					end := min(totalRunes, defaultSourceRangeRunes)
					doc.PromptEndCodePoint = end
				}
				s.scheduleSave(c.app)
				c.invalidateWorld()
			})
			ui.Spacer().Style(style.Grow(1))
			ui.Text(textutil.FormatCount(totalRunes)+" 字").Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.InkTertiary })),
				style.FontFeatures("tnum"),
			)
			textAction("转为共享").OnClick(func() {
				c.app.sharedSources.promoteLocal(s, index)
				c.invalidateWorld()
			})
			dangerAction("移除").OnClick(func() {
				delete(c.app.rangeDrafts, doc.ID)
				s.Payload.LocalSourceDocuments = slices.Delete(s.Payload.LocalSourceDocuments, index, index+1)
				s.scheduleSave(c.app)
				c.invalidateWorld()
			})
		})
		if !doc.SendWholeSource {
			if c.app.rangeDrafts == nil {
				c.app.rangeDrafts = map[string]rangeDraft{}
			}
			curStart := max(0, doc.PromptStartCodePoint)
			curEnd := max(0, doc.PromptEndCodePoint)
			draft, ok := c.app.rangeDrafts[doc.ID]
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
			c.worldSettingLocalRangeRow(s, doc, &draft)
			c.app.rangeDrafts[doc.ID] = draft
		}
	})
}

func (c *worldController) worldSettingLocalRangeRow(s *Session, doc *models.LocalSourceDocument, draft *rangeDraft) {
	ctx := ui.Current()
	ui.Row().Style(
		style.Width(style.Fill),
		style.Padding(0, 0, Space1, Space5),
		style.Gap(Space2),
		style.Align(style.Center),
	).Children(func() {
		ui.Text("截取字符").Style(
			style.FontSize(TypeCaptionSize),
			style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
		)
		kit.CompactTextInput(&draft.start).Style(style.Width(84)).OnChange(func() {
			if v, err := strconv.Atoi(strings.TrimSpace(draft.start)); err == nil && v >= 0 {
				doc.PromptStartCodePoint = v
				draft.syncedStart = v
				if c.app.rangeDrafts == nil {
					c.app.rangeDrafts = map[string]rangeDraft{}
				}
				c.app.rangeDrafts[doc.ID] = *draft
				s.scheduleSave(c.app)
			}
		})
		ui.Text("—").Style(
			style.FontSize(TypeCaptionSize),
			style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.InkTertiary })),
		)
		kit.CompactTextInput(&draft.end).Style(style.Width(84)).OnChange(func() {
			if v, err := strconv.Atoi(strings.TrimSpace(draft.end)); err == nil && v >= 0 {
				doc.PromptEndCodePoint = v
				draft.syncedEnd = v
				if c.app.rangeDrafts == nil {
					c.app.rangeDrafts = map[string]rangeDraft{}
				}
				c.app.rangeDrafts[doc.ID] = *draft
				s.scheduleSave(c.app)
			}
		})
	})
}

func (c *worldController) worldSettingSharedSources(s *Session) {
	shared := c.app.sharedSources
	if len(shared.docs) == 0 {
		return
	}
	ctx := ui.Current()
	divider()
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
		ui.Text("共享资料").Style(
			style.FontSize(TypeSmallSize),
			style.FontWeight(600),
			style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.Ink })),
		)
		ui.Spacer().Style(style.Grow(1))
		textAction("管理").OnClick(func() {
			c.app.switchPage("/universe")
		})
	})
	ui.For(shared.docs, func(doc models.LocalSourceDocument) string { return doc.ID }, func(doc models.LocalSourceDocument) {
		c.worldSettingSharedSourceRow(s, doc)
	})
}

func (c *worldController) worldSettingSharedSourceRow(s *Session, doc models.LocalSourceDocument) {
	ctx := ui.Current()
	shared := c.app.sharedSources
	linked := slices.Contains(s.Payload.SharedSourceIDs, doc.ID)
	total := shared.runeCount(&doc)
	ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Center)).Children(func() {
		checkBox(&linked, doc.Name).OnChange(func() {
			shared.link(s, doc.ID, linked)
			c.invalidateWorld()
		})
		ui.Spacer().Style(style.Grow(1))
		ui.Text(textutil.FormatCount(total)+" 字").Style(
			style.FontSize(TypeCaptionSize),
			style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.InkTertiary })),
			style.FontFeatures("tnum"),
		)
		textAction("编辑").OnClick(func() {
			shared.openModal(shared.byID(doc.ID))
		})
	})
}

func (c *worldController) worldSettingOverview(s *Session, world *models.WorldBook, wide bool) {
	if wide {
		ui.Row().Style(style.Width(style.Fill), style.Gap(Space4), style.Align(style.Stretch)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				c.worldAreaCard(s, moduleHead{Title: "世界设定", Hint: "世界的规则、年代与常识。"}, &world.Setting, 160)
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				c.worldAreaCard(s, moduleHead{Title: "当前局势", Hint: "故事开场时，各方处在什么位置。"}, &world.CurrentState, 160)
			})
		})
		ui.Row().Style(style.Width(style.Fill), style.Gap(Space4), style.Align(style.Stretch)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				c.worldAreaCard(s, moduleHead{Title: "剧情大纲", Hint: "整本书的主线脉络与阶段目标。"}, &world.PlotOutline, 180)
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				c.worldAreaCard(s, moduleHead{Title: "本书补充指令", Hint: "只对这一本书生效，优先于全局规则。"}, &s.Payload.AssistantSupplement, 180)
			})
		})
		return
	}
	c.worldAreaCard(s, moduleHead{Title: "世界设定", Hint: "世界的规则、年代与常识。"}, &world.Setting, 140)
	c.worldAreaCard(s, moduleHead{Title: "当前局势", Hint: "故事开场时，各方处在什么位置。"}, &world.CurrentState, 100)
	c.worldAreaCard(s, moduleHead{Title: "剧情大纲", Hint: "整本书的主线脉络与阶段目标。"}, &world.PlotOutline, 160)
	c.worldAreaCard(s, moduleHead{Title: "本书补充指令", Hint: "只对这一本书生效，优先于全局规则。"}, &s.Payload.AssistantSupplement, 100)
}
