package app

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/kit"
)

// The world pages are forms, so their problem is the opposite of the narrative page: a
// column of labeled boxes with hairline rules between them reads as one wall. Each group
// of fields that answers one question gets its own card, and the card carries the heading
// worldSectionHead renders a world section header.

func (a *App) worldSetting(c *ui.Context, s *Session) {
	p := deskPalette(c.Theme())
	world := &s.Payload.World
	wide := !isNarrow(c) && a.pageWidth(c) >= 820
	ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).Fill().MinHeight(0).Children(func() {
		ui.Column(c).Padding(Space4, 0, Space6, 0).Gap(Space4).Width(a.contentWidth(c)).AlignSelf(ui.Center).Children(func() {
			moduleCard(c, moduleHead{
				Title: "本书资料与同步",
				Hint:  "从正文增量提取人物卡、文风笔记与事件；基础设定与补充指令按需展开。",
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
				renderStats := func() {
					ui.Row(c).Gap(Space2).Wrap().AlignItems(ui.Center).Children(func() {
						statusPillIn(c, "正文 "+formatCount(s.WordCount)+" 字", p.InkMuted)
						statusPillIn(c, "已启用人物 "+strconv.Itoa(enabledChars)+" 张", p.InkMuted)
						statusPillIn(c, "已启用世界书 "+strconv.Itoa(enabledEntries)+" 条", p.InkMuted)
					})
				}
				renderActions := func() {
					ui.Row(c).Gap(Space2).Wrap().AlignItems(ui.Center).Children(func() {
						if !a.worldRefreshing {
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
				if wide {
					ui.Row(c).FillWidth().Gap(Space4).AlignItems(ui.Center).Children(func() {
						ui.Column(c).Grow(1).MinWidth(0).Children(renderStats)
						renderActions()
					})
				} else {
					renderStats()
					renderActions()
				}
			})

			moduleCard(c, moduleHead{
				Title: "本地参考资料",
				Hint:  "挂载外部大纲或设定 .txt / .md 文件，勾选后随世界书稳定前缀注入上下文。",
				Actions: func() {
					if textAction(c, "导入本地资料").Clicked() {
						a.importLocalSourceDocument(s)
					}
					if textAction(c, "导入共享资料").Clicked() {
						a.importSharedSource(s)
					}
				},
			}, func() {
				if len(s.Payload.LocalSourceDocuments) == 0 {
					ui.Text(c, "尚未挂载本地参考文档。").FontSize(TypeSmallSize).TextColor(p.InkMuted)
					return
				}
				for i := 0; i < len(s.Payload.LocalSourceDocuments); i++ {
					doc := &s.Payload.LocalSourceDocuments[i]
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
									end := totalRunes
									if end > defaultSourceRangeRunes {
										end = defaultSourceRangeRunes
									}
									doc.PromptEndCodePoint = end
								}
								s.scheduleSave(a)
							}
							ui.Spacer(c).Grow(1)
							ui.Text(c, formatCount(totalRunes)+" 字").
								FontSize(TypeCaptionSize).TextColor(p.InkTertiary).FontFeatures("tnum")
							if textAction(c, "转为共享").Clicked() {
								a.promoteLocalSourceToShared(s, i)
								removed = true
							}
							if dangerAction(c, "移除").Clicked() {
								delete(a.rangeDrafts, doc.ID)
								s.Payload.LocalSourceDocuments = append(s.Payload.LocalSourceDocuments[:i], s.Payload.LocalSourceDocuments[i+1:]...)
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
							a.rangeDrafts[doc.ID] = draft
						}
					})
					if removed {
						break
					}
				}
				if len(a.sharedSources) > 0 {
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
						linked := slices.Contains(s.Payload.SharedSourceIDs, doc.ID)
						total := utf8.RuneCountInString(doc.Content)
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
				}
			})

			if !a.worldOverviewExpanded {
				return
			}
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
		})
	})
}

func (a *App) worldStyle(c *ui.Context, s *Session) {
	world := &s.Payload.World
	wide := !isNarrow(c) && a.pageWidth(c) >= 820
	ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).Fill().MinHeight(0).Children(func() {
		ui.Column(c).Padding(Space4, 0, Space6, 0).Gap(Space4).Width(a.contentWidth(c)).AlignSelf(ui.Center).Children(func() {
			moduleCard(c, moduleHead{Title: "长期规则", Hint: "写作中需长期遵守的规范，可由近期对话归纳更新。", Actions: func() {
				if a.rulesUpdating {
					if textAction(c, "停止").Clicked() {
						a.stopLongTermRulesUpdate()
					}
				} else if textAction(c, "从最近对话归纳规则").Clicked() {
					a.startLongTermRulesUpdate(s, nil, false)
				}
			}}, func() {
				a.worldAreaField(c, s, "长期规则", &world.LongTermRules, 180, false)
				if a.rulesStatus != "" {
					ui.Text(c, a.rulesStatus).FontSize(TypeCaptionSize).
						TextColor(deskPalette(c.Theme()).InkMuted).MaxLines(2)
				}
			})
			if wide {
				ui.Row(c).FillWidth().Gap(Space4).AlignItems(ui.Stretch).Children(func() {
					ui.Column(c).Grow(1).MinWidth(0).Children(func() {
						a.worldAreaCard(c, s, moduleHead{Title: "仿写模板", Hint: "贴一段范文，让文风贴近它。"}, &world.StyleTemplate, 180)
					})
					ui.Column(c).Grow(1).MinWidth(0).Children(func() {
						a.worldAreaCard(c, s, moduleHead{Title: "文风笔记", Hint: "记录叙事节奏与用词特征，可从正文提炼更新。", Actions: func() {
							if !a.worldRefreshing && textAction(c, "从正文提炼").Clicked() {
								a.startWorldRefresh(s)
							}
						}}, &world.StyleNotes, 180)
					})
				})
				return
			}
			a.worldAreaCard(c, s, moduleHead{Title: "仿写模板", Hint: "贴一段范文，让文风贴近它。"}, &world.StyleTemplate, 180)
			a.worldAreaCard(c, s, moduleHead{Title: "文风笔记", Hint: "记录叙事节奏与用词特征，可从正文提炼更新。", Actions: func() {
				if !a.worldRefreshing && textAction(c, "从正文提炼").Clicked() {
					a.startWorldRefresh(s)
				}
			}}, &world.StyleNotes, 140)
		})
	})
}

// worldAreaCard renders a single text field inside its own card.
// above the box is the card's title, so the box needs no second copy of the same words;
// the field keeps the title as its accessible name.
func (a *App) worldAreaCard(c *ui.Context, s *Session, head moduleHead, value *string, height float32) {
	moduleCard(c, head, func() {
		a.worldAreaField(c, s, head.Title, value, height, false)
	})
}

// worldIndexRow is one line of a world index: a bold name, one muted summary, and the
// selected or hovered fill that marks where the detail pane is pointing. It is a button
// rather than a clickable Column, so the row takes keyboard focus and Enter selects it
// as the pointer does; inside MyGo's List a plain Row is only a list item and the arrow
// keys have no selection to move.
func worldIndexRow(c *ui.Context, p palette, name, detail string, selected bool) ui.Element {
	row := clickableBase(c).Label(name).FillWidth().Padding(Space2, Space3).Radius(RadiusControl).
		Border(1, ui.Transparent).FocusRing(false).Transition(motionPress).AccessSelected(selected)
	if row.Pressed() {
		row.Scale(0.985, 0.985)
	}
	if selected {
		row.Background(p.Accent.Alpha(0.10)).BorderColor(p.Accent.Alpha(0.28))
	} else if row.Hovered() {
		row.Background(p.Hover)
	}
	row.Children(func() {
		ui.Row(c).FillWidth().Gap(Space2).AlignItems(ui.Center).Children(func() {
			if selected {
				ui.Box(c).Width(3).Height(22).Radius(RadiusPill).Background(p.Accent)
			}
			ui.Column(c).Grow(1).MinWidth(0).Gap(Space1).Children(func() {
				weight := 500
				if selected {
					weight = 600
				}
				ui.Text(c, name).FontSize(TypeUISize).FontWeight(weight).TextColor(p.Ink)
				ui.Text(c, detail).TextColor(p.InkMuted).FontSize(TypeCaptionSize).MaxLines(1)
			})
		})
	})
	return row
}

// worldIndexPane is the index column every world page shares: one card, one virtualized
// list, and the create control pinned under it.
func (a *App) worldIndexPane(c *ui.Context, head moduleHead, query *string, searchPlaceholder string, list *ui.ListState, count int, row func(i int), create func()) {
	// The actions move to their own row under the hint: beside the title they
	// squeeze it into a vertical stack of single characters.
	actions := head.Actions
	head.Actions = nil
	pane := modulePane(c, head, func() {
		if actions != nil {
			ui.Row(c).FillWidth().Gap(Space3).AlignItems(ui.Center).Children(actions)
		}
		if query != nil {
			kit.SearchField(c, query, searchPlaceholder).FillWidth()
		}
		create()
		divider(c)
		list.Selected = nil
		ui.List(c, list, count, row).Scrollbars(false).Padding(Space1, 0, Space2, 0).Grow(1).MinHeight(0)
	})
	if isNarrow(c) || a.pageWidth(c) < 760 {
		pane.FillWidth().Height(260)
	} else {
		pane.Width(a.indexWidth(c)).FillHeight().MinHeight(0)
	}
}

// worldCreateRow ends an index pane with a name input and create button.
func (a *App) worldCreateRow(c *ui.Context, draft *string, placeholder, action, fallback string, create func(name string)) {
	ui.Row(c).FillWidth().Gap(Space2).AlignItems(ui.Center).Children(func() {
		kit.CompactTextInput(c, draft).Placeholder(placeholder).Grow(1)
		if quietButton(c, action).Clicked() {
			name := strings.TrimSpace(*draft)
			if name == "" {
				name = fallback
			}
			create(name)
			*draft = ""
		}
	})
}

func (a *App) worldArea(c *ui.Context, s *Session, label string, value *string, height float32) {
	a.worldAreaField(c, s, label, value, height, true)
}

// worldAreaField is the textarea with an optional visible label. A field whose card
// already states the same words shows only the well; the label still names the control
// for assistive technology.
func (a *App) worldAreaField(c *ui.Context, s *Session, label string, value *string, height float32, showLabel bool) {
	p := deskPalette(c.Theme())
	ui.Column(c).FillWidth().Gap(Space1).Children(func() {
		if showLabel {
			ui.Text(c, label).FontSize(TypeSmallSize).LineHeight(TypeSmallLine).FontWeight(500).
				TextColor(p.InkMuted)
		}
		field := kit.TextArea(c, value).Label(label).Height(height).Clip().
			Placeholder("输入" + label + "…")
		if field.Changed() {
			s.scheduleSave(a)
		}
	})
}

func (a *App) importLocalSourceDocument(s *Session) {
	a.showOpenFile("导入本地参考资料", []string{"txt", "md", "markdown"}, func(path string) {
		data, err := readFileWithin(path, maxImportTextBytes, "本地资料")
		if err != nil {
			a.Error(err.Error())
			return
		}
		decoded, err := models.DecodeTextFile(data)
		if err != nil {
			a.Error("解码本地资料失败：" + err.Error())
			return
		}
		text := strings.TrimSpace(decoded)
		if text == "" {
			a.Toast("所选文件为空")
			return
		}
		name := filepath.Base(path)
		doc := models.LocalSourceDocument{
			ID:                   models.NewID(),
			Name:                 name,
			MediaType:            "text/plain",
			Content:              text,
			EnabledForPrompt:     true,
			SendWholeSource:      true,
			PromptStartCodePoint: -1,
			PromptEndCodePoint:   -1,
			ImportedAt:           models.Now().UnixMilli(),
		}
		s.Payload.LocalSourceDocuments = append(s.Payload.LocalSourceDocuments, doc)
		s.scheduleSave(a)
		a.Toast("已挂载本地资料：" + name)
		a.Invalidate()
	})
}

func (a *App) worldEmptyState(c *ui.Context, glyph *ui.SVG, title, subtitle, actionLabel string, onAction func()) {
	p := deskPalette(c.Theme())
	cardMaterial(c).FillWidth().Padding(Space6).Gap(Space3).AlignItems(ui.Start).Children(func() {
		ui.Icon(c, glyph).Size(24, 24).TextColor(p.InkTertiary)
		ui.Column(c).Gap(Space1).Children(func() {
			ui.Text(c, title).FontSize(TypeHeadingSize).FontWeight(600).TextColor(p.Ink)
			ui.Text(c, subtitle).FontSize(TypeSmallSize).TextColor(p.InkMuted)
		})
		if actionLabel != "" && onAction != nil {
			if secondaryButton(c, actionLabel).Clicked() {
				onAction()
			}
		}
	})
}
