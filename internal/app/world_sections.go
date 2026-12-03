package app

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

// The world pages are forms, so their problem is the opposite of the narrative page: a
// column of labeled boxes with hairline rules between them reads as one wall. Each group
// of fields that answers one question gets its own card, and the card carries the heading
// the form used to repeat.

func (a *App) worldSetting(c *ui.Context, s *Session) {
	p := deskPalette(c.Theme())
	world := &s.Payload.World
	wide := !isNarrow(c) && a.pageWidth(c) >= 820
	rulesStatus := "未填写"
	if strings.TrimSpace(world.LongTermRules) != "" || strings.TrimSpace(world.StyleTemplate) != "" {
		rulesStatus = "已配置"
	}
	scrollFade(ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).Fill().MinHeight(0)).Children(func() {
		ui.Column(c).Padding(Space4, 0, Space6, 0).Gap(Space4).Width(a.contentWidth(c)).AlignSelf(ui.Center).Children(func() {
			// Frthink overview dashboard: material counts + quick tab navigation,
			// matching iOS WorldSettingSection without filling the screen with empty forms.
			ui.Row(c).FillWidth().Gap(Space3).Wrap().Children(func() {
				for _, tile := range []struct {
					label, value, tab string
				}{
					{"人物卡", strconv.Itoa(len(world.Characters)) + " 张", "人物卡"},
					{"世界书", strconv.Itoa(len(world.WorldbookEntries)) + " 条", "世界书"},
					{"事件卡", strconv.Itoa(len(world.Events)) + " 张", "事件卡"},
					{"模板与规则", rulesStatus, "模板与规则"},
				} {
					_, _, shadow := elevation(p, 1)
					rim := p.Sheet.Mix(ui.Hex("#FFFFFF"), 0.25)
					btn := clickableBase(c).Label(tile.label).Grow(1).MinWidth(140).Padding(Space3, Space4).
						Gap(Space1).Radius(RadiusSheet).Background(p.Sheet).
						Border(1, p.Rule.Alpha(0.75)).InsetShadow(0, 1, 0, 0, rim).
						Shadow(0, 1, 4, 0, shadow.Alpha(0.55)).Transition(motionPress)
					if btn.Hovered() {
						dy2, blur2, shadow2 := elevation(p, 2)
						btn.Background(p.Hover).BorderColor(p.Accent.Alpha(0.45)).
							Shadow(0, dy2, blur2, 0, shadow2).Translate(0, -2)
					}
					if btn.Pressed() {
						btn.Scale(0.97, 0.97)
					}
					btn.Children(func() {
						ui.Column(c).FillWidth().Gap(Space1).Children(func() {
							ui.Row(c).FillWidth().Gap(Space2).AlignItems(ui.Center).Children(func() {
								ui.Box(c).Size(6, 6).Radius(RadiusPill).Background(p.Accent.Alpha(0.72))
								ui.Text(c, tile.label).FontSize(TypeCaptionSize).TextColor(p.InkMuted).Grow(1).MaxLines(1)
								ui.Icon(c, iconChevronRight).Size(12, 12).TextColor(p.InkTertiary)
							})
							ui.Text(c, tile.value).FontSize(TypeSubtitleSize).FontWeight(600).
								TextColor(p.Ink).FontFeatures("tnum").MaxLines(1)
						})
					})
					if btn.Clicked() {
						if strings.HasPrefix(tile.tab, "/") {
							a.router.Push(tile.tab)
						} else {
							a.worldSection = tile.tab
							a.Invalidate()
						}
					}
				}
			})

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
						shelfStatPill(c, p, "正文 "+formatCount(s.WordCount)+" 字")
						shelfStatPill(c, p, "已启用人物 "+strconv.Itoa(enabledChars)+" 张")
						shelfStatPill(c, p, "已启用世界书 "+strconv.Itoa(enabledEntries)+" 条")
					})
				}
				renderActions := func() {
					ui.Row(c).Gap(Space2).Wrap().AlignItems(ui.Center).Children(func() {
						if !a.worldRefreshing {
							if primaryButton(c, "从正文提取设定").Clicked() {
								a.startWorldRefresh(s)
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
									if end > 5000 {
										end = 5000
									}
									doc.PromptEndCodePoint = end
								}
								s.scheduleSave(a)
							}
							ui.Spacer(c).Grow(1)
							ui.Text(c, formatCount(totalRunes)+" 字").
								FontSize(TypeCaptionSize).TextColor(p.InkTertiary).FontFeatures("tnum")
							if dangerAction(c, "移除").Clicked() {
								s.Payload.LocalSourceDocuments = append(s.Payload.LocalSourceDocuments[:i], s.Payload.LocalSourceDocuments[i+1:]...)
								s.scheduleSave(a)
								removed = true
							}
						})
						if !removed && !doc.SendWholeSource {
							startStr := strconv.Itoa(max(0, doc.PromptStartCodePoint))
							endStr := strconv.Itoa(max(0, doc.PromptEndCodePoint))
							ui.Row(c).FillWidth().Padding(0, 0, Space1, Space5).Gap(Space2).AlignItems(ui.Center).Children(func() {
								ui.Text(c, "截取字符").FontSize(TypeCaptionSize).TextColor(p.InkMuted)
								if ui.TextInput(c, &startStr).Width(84).Changed() {
									if v, err := strconv.Atoi(strings.TrimSpace(startStr)); err == nil && v >= 0 {
										doc.PromptStartCodePoint = v
										s.scheduleSave(a)
									}
								}
								ui.Text(c, "—").FontSize(TypeCaptionSize).TextColor(p.InkTertiary)
								if ui.TextInput(c, &endStr).Width(84).Changed() {
									if v, err := strconv.Atoi(strings.TrimSpace(endStr)); err == nil && v >= 0 {
										doc.PromptEndCodePoint = v
										s.scheduleSave(a)
									}
								}
							})
						}
					})
					if removed {
						break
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
						a.worldAreaCard(c, s, moduleHead{Title: "剧情大纲", Hint: "整本书要走的主线，写到哪儿算哪儿。"}, &world.PlotOutline, 180)
					})
					ui.Column(c).Grow(1).MinWidth(0).Children(func() {
						a.worldAreaCard(c, s, moduleHead{Title: "本书补充指令", Hint: "只对这一本书生效，优先于全局规则。"}, &s.Payload.AssistantSupplement, 180)
					})
				})
				return
			}
			a.worldAreaCard(c, s, moduleHead{Title: "世界设定", Hint: "世界的规则、年代与常识。"}, &world.Setting, 140)
			a.worldAreaCard(c, s, moduleHead{Title: "当前局势", Hint: "故事开场时，各方处在什么位置。"}, &world.CurrentState, 100)
			a.worldAreaCard(c, s, moduleHead{Title: "剧情大纲", Hint: "整本书要走的主线，写到哪儿算哪儿。"}, &world.PlotOutline, 160)
			a.worldAreaCard(c, s, moduleHead{Title: "本书补充指令", Hint: "只对这一本书生效，优先于全局规则。"}, &s.Payload.AssistantSupplement, 100)
		})
	})
}

func (a *App) worldStyle(c *ui.Context, s *Session) {
	world := &s.Payload.World
	wide := !isNarrow(c) && a.pageWidth(c) >= 820
	scrollFade(ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).Fill().MinHeight(0)).Children(func() {
		ui.Column(c).Padding(Space4, 0, Space6, 0).Gap(Space4).Width(a.contentWidth(c)).AlignSelf(ui.Center).Children(func() {
			moduleCard(c, moduleHead{Title: "长期规则", Hint: "作者本人守的规矩，随对话慢慢长出来。", Actions: func() {
				if a.rulesUpdating {
					if textAction(c, "停止").Clicked() {
						a.stopLongTermRulesUpdate()
					}
				} else if textAction(c, "从最近对话归纳规则").Clicked() {
					a.startLongTermRulesUpdate(s, nil, false)
				}
			}}, func() {
				a.worldAreaField(c, s, "长期规则", &world.LongTermRules, 160, false)
				if a.rulesStatus != "" {
					ui.Text(c, a.rulesStatus).FontSize(TypeCaptionSize).
						TextColor(deskPalette(c.Theme()).InkMuted).MaxLines(2)
				}
			})
			if wide {
				ui.Row(c).FillWidth().Gap(Space4).AlignItems(ui.Stretch).Children(func() {
					ui.Column(c).Grow(1).MinWidth(0).Children(func() {
						moduleCard(c, moduleHead{Title: "仿写模板", Hint: "贴一段范文，让文风贴近它。"}, func() {
							a.worldAreaField(c, s, "仿写模板", &world.StyleTemplate, 160, false)
						})
					})
					ui.Column(c).Grow(1).MinWidth(0).Children(func() {
						moduleCard(c, moduleHead{Title: "文风笔记", Hint: "手动改过的版本会留下旧稿。", Actions: func() {
							if !a.worldRefreshing && textAction(c, "从正文提炼").Clicked() {
								a.startWorldRefresh(s)
							}
						}}, func() {
							a.worldAreaField(c, s, "文风笔记", &world.StyleNotes, 160, false)
						})
					})
				})
				return
			}
			moduleCard(c, moduleHead{Title: "仿写模板", Hint: "贴一段范文，让文风贴近它。"}, func() {
				a.worldAreaField(c, s, "仿写模板", &world.StyleTemplate, 160, false)
			})
			a.worldAreaCard(c, s, moduleHead{Title: "文风笔记", Hint: "手动改过的版本会留下旧稿。"}, &world.StyleNotes, 100)
		})
	})
}

type worldEntityPaneSpec struct {
	title, hint, refreshLabel, searchHint string
	createPlaceholder, createAction       string
	createFallback                        string
	query, draft                          *string
	list                                  *ui.ListState
	selected                              *int
	count                                 int
	item                                  func(index int) (id, name, detail string)
	onCreate                              func(name string)
}

func (a *App) renderWorldEntityIndex(c *ui.Context, s *Session, p palette, spec worldEntityPaneSpec, extraAction func()) {
	filtered := make([]int, 0, spec.count)
	q := strings.ToLower(strings.TrimSpace(*spec.query))
	for i := 0; i < spec.count; i++ {
		_, name, detail := spec.item(i)
		if q == "" || strings.Contains(strings.ToLower(name+"\n"+detail), q) {
			filtered = append(filtered, i)
		}
	}
	if a.worldCharSortByNew && spec.title == "人物卡" {
		sort.SliceStable(filtered, func(i, j int) bool {
			return s.Payload.World.Characters[filtered[i]].UpdatedAt.After(s.Payload.World.Characters[filtered[j]].UpdatedAt.Time)
		})
	} else if spec.title == "人物卡" {
		sort.SliceStable(filtered, func(i, j int) bool {
			return s.Payload.World.Characters[filtered[i]].Name < s.Payload.World.Characters[filtered[j]].Name
		})
	}
	spec.list.Key = func(i int) any { id, _, _ := spec.item(filtered[i]); return id }
	spec.list.Label = func(i int) string { _, name, _ := spec.item(filtered[i]); return name }
	a.worldIndexPane(c, moduleHead{Title: spec.title, Hint: spec.hint, Actions: func() {
		if extraAction != nil {
			extraAction()
		}
		if !a.worldRefreshing && textAction(c, spec.refreshLabel).Clicked() {
			a.startWorldRefresh(s)
		}
	}}, spec.query, spec.searchHint, spec.list, len(filtered), func(i int) {
		idx := filtered[i]
		_, name, detail := spec.item(idx)
		row := worldIndexRow(c, p, name, preview(detail, 28), idx == *spec.selected)
		if row.Clicked() {
			*spec.selected = idx
		}
	}, func() {
		a.worldCreateRow(c, spec.draft, spec.createPlaceholder, spec.createAction, spec.createFallback, func(name string) {
			spec.onCreate(name)
			s.scheduleSave(a)
		})
	})
}

func (a *App) worldCharacters(c *ui.Context, s *Session) {
	theme := c.Theme()
	p := deskPalette(theme)
	world := &s.Payload.World
	a.clampIndex(&a.worldCharacter, len(world.Characters))
	narrow := isNarrow(c) || a.pageWidth(c) < 760
	pane := ui.Row(c).Fill().MinHeight(0).Padding(Space3, 0, Space5, 0).Gap(Space4).AlignItems(ui.Stretch)
	if narrow {
		pane = ui.Column(c).Fill().MinHeight(0).Padding(Space3, 0, Space5, 0).Gap(Space4)
	}
	pane.Children(func() {
		a.renderWorldEntityIndex(c, s, p, worldEntityPaneSpec{
			title: "人物卡", hint: "只带上勾选的人物。", refreshLabel: "刷新", searchHint: "搜索姓名或别称",
			createPlaceholder: "新人物姓名", createAction: "新建人物", createFallback: "新人物",
			query: &a.worldCharQuery, draft: &a.newCharacterName, list: &a.worldCharacterList,
			selected: &a.worldCharacter, count: len(world.Characters),
			item: func(i int) (string, string, string) {
				card := world.Characters[i]
				return card.ID, card.Name, card.Identity + "\n" + strings.Join(card.Aliases, " ")
			},
			onCreate: func(name string) {
				world.Characters = append(world.Characters, models.NewCharacterCard(name))
				a.worldCharacter = len(world.Characters) - 1
			},
		}, func() {
			sortLabel := "按姓名"
			if a.worldCharSortByNew {
				sortLabel = "最近更新"
			}
			if textAction(c, sortLabel).Clicked() {
				a.worldCharSortByNew = !a.worldCharSortByNew
			}
			if textAction(c, "分组").Clicked() {
				a.worldGroupOpen = true
			}
			if textAction(c, "人物卡库").Clicked() {
				a.charLibraryOpen = true
			}
		})
		scrollFade(ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).Fill().MinHeight(0)).Children(func() {
			ui.Column(c).Padding(Space2, Space2, Space6, Space2).Gap(Space5).Width(a.detailWidth(c)).Children(func() {
				if a.worldCharacter < 0 || a.worldCharacter >= len(world.Characters) {
					a.worldEmptyState(c, iconUniverse, "尚未选择人物卡", "在左侧输入姓名新建人物，或从正文自动提取。", "从正文提取设定", func() {
						a.startWorldRefresh(s)
					})
					return
				}
				card := &world.Characters[a.worldCharacter]
				moduleCard(c, moduleHead{Title: card.Name, Actions: func() {
					if textAction(c, "存入人物卡库").Clicked() {
						a.saveCharacterToLibrary(*card)
					}
					if dangerAction(c, "删除人物").Clicked() {
						a.confirmDelete("删除人物「"+card.Name+"」？", func() {
							world.Characters = append(world.Characters[:a.worldCharacter], world.Characters[a.worldCharacter+1:]...)
							a.worldCharacter = 0
							s.scheduleSave(a)
						})
					}
				}}, func() {
					if ui.TextInput(c, &card.Name).Label("姓名").Changed() {
						s.scheduleSave(a)
					}
					a.worldArea(c, s, "身份", &card.Identity, 72)
					a.worldArea(c, s, "性格", &card.Personality, 80)
					a.worldArea(c, s, "说话方式", &card.Voice, 72)
				})
				moduleCard(c, moduleHead{Title: "动机与边界"}, func() {
					a.worldArea(c, s, "目标", &card.Goals, 72)
					a.worldArea(c, s, "边界", &card.Boundaries, 72)
				})
				moduleCard(c, moduleHead{Title: "记忆与关系"}, func() {
					a.worldArea(c, s, "个人记忆", &card.PersonalMemory, 90)
					a.worldArea(c, s, "关系态度", &card.RelationshipAttitudes, 72)
					if len(card.Aliases) > 0 {
						ui.Text(c, "别名："+strings.Join(card.Aliases, "、")).TextColor(p.InkMuted).FontSize(TypeCaptionSize)
					}
					if len(card.Memories) > 0 {
						ui.Text(c, "已记录 "+strconv.Itoa(len(card.Memories))+" 条经历").TextColor(p.InkMuted).FontSize(TypeCaptionSize)
					}
					groupIDs := make([]string, 0, 1+len(world.CharacterGroups))
					groupIDs = append(groupIDs, "")
					groupName := func(id string) string {
						if id == "" {
							return "未分组"
						}
						for _, g := range world.CharacterGroups {
							if g.ID == id {
								return g.Name
							}
						}
						return "未分组"
					}
					for _, g := range world.CharacterGroups {
						groupIDs = append(groupIDs, g.ID)
					}
					ui.Row(c).FillWidth().Gap(Space2).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "所属分组").TextColor(p.InkMuted).FontSize(TypeSmallSize).Width(72)
						selectedGroup := card.GroupID
						selectField(c, &selectedGroup, groupIDs, groupName, 180, ControlHeight)
						if selectedGroup != card.GroupID {
							card.GroupID = selectedGroup
							s.scheduleSave(a)
						}
					})
					enabled := card.IsEnabled()
					if checkBox(c, &enabled, "启用这张人物卡").Changed() {
						card.Enabled = &enabled
						s.scheduleSave(a)
					}
				})
			})
		})
	})
	ui.Modal(c, &a.worldGroupOpen, func() {
		a.worldGroupDialog(c, s)
	})
	ui.Modal(c, &a.charLibraryOpen, func() {
		a.charLibraryDialog(c, s)
	})
}

func (a *App) saveCharacterToLibrary(card models.CharacterCard) {
	copyCard := card
	copyCard.Aliases = append([]string(nil), card.Aliases...)
	copyCard.GroupID = ""
	for i := range a.settings.CharacterLibrary {
		existing := &a.settings.CharacterLibrary[i]
		if existing.ID == card.ID || strings.EqualFold(strings.TrimSpace(existing.Name), strings.TrimSpace(card.Name)) {
			copyCard.ID = existing.ID
			*existing = copyCard
			a.scheduleSettingsSave()
			a.Toast("已更新人物卡库：" + copyCard.Name)
			return
		}
	}
	copyCard.ID = models.NewID()
	a.settings.CharacterLibrary = append(a.settings.CharacterLibrary, copyCard)
	a.scheduleSettingsSave()
	a.Toast("已存入人物卡库：" + copyCard.Name)
}

func (a *App) charLibraryDialog(c *ui.Context, s *Session) {
	p := deskPalette(c.Theme())
	world := &s.Payload.World
	ui.Column(c).Width(460).Gap(Space3).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "人物卡库（"+strconv.Itoa(len(a.settings.CharacterLibrary))+"）").
				FontSize(TypeBodySize).FontWeight(600).Grow(1)
			if textAction(c, "关闭").Clicked() {
				a.charLibraryOpen = false
			}
		})
		divider(c)
		if len(a.settings.CharacterLibrary) == 0 {
			ui.Column(c).FillWidth().Padding(Space4, 0).Gap(Space1).Children(func() {
				ui.Text(c, "人物卡库为空").FontSize(TypeSmallSize).FontWeight(600).TextColor(p.Ink)
				ui.Text(c, "在任意书的人物卡详情右上角点击「存入人物卡库」，即可跨书复用。").
					FontSize(TypeCaptionSize).TextColor(p.InkMuted)
			})
			return
		}
		deleteIdx := -1
		ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).FillWidth().MaxHeight(340).Children(func() {
			ui.Column(c).FillWidth().Gap(Space2).Children(func() {
				for i := range a.settings.CharacterLibrary {
					entry := a.settings.CharacterLibrary[i]
					ui.Row(c).FillWidth().Padding(Space2, Space3).Gap(Space2).Radius(RadiusControl).
						Background(p.Field).Border(1, p.Rule).AlignItems(ui.Center).Children(func() {
						ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
							ui.Text(c, entry.Name).FontSize(TypeSmallSize).FontWeight(600).TextColor(p.Ink).MaxLines(1)
							summary := strings.TrimSpace(entry.Identity)
							if summary == "" {
								summary = strings.TrimSpace(entry.Personality)
							}
							if summary != "" {
								ui.Text(c, summary).FontSize(TypeCaptionSize).TextColor(p.InkMuted).MaxLines(1)
							}
						})
						if textAction(c, "导入本书").Clicked() {
							imported := entry
							imported.ID = models.NewID()
							imported.Aliases = append([]string(nil), entry.Aliases...)
							enabled := true
							imported.Enabled = &enabled
							world.Characters = append(world.Characters, imported)
							a.worldCharacter = len(world.Characters) - 1
							s.scheduleSave(a)
							a.charLibraryOpen = false
							a.Toast("已导入人物：" + imported.Name)
						}
						if dangerAction(c, "移除").Clicked() {
							deleteIdx = i
						}
					})
				}
			})
		})
		if deleteIdx >= 0 && deleteIdx < len(a.settings.CharacterLibrary) {
			a.settings.CharacterLibrary = append(a.settings.CharacterLibrary[:deleteIdx], a.settings.CharacterLibrary[deleteIdx+1:]...)
			a.scheduleSettingsSave()
		}
	})
}

func (a *App) worldGroupDialog(c *ui.Context, s *Session) {
	p := deskPalette(c.Theme())
	world := &s.Payload.World
	ui.Column(c).Width(420).Gap(Space3).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "人物分组").FontSize(TypeBodySize).FontWeight(600).Grow(1)
			if textAction(c, "新建分组").Clicked() {
				world.CharacterGroups = append(world.CharacterGroups, models.CharacterGroup{
					ID: models.NewID(), Name: "新分组", Enabled: true,
				})
				s.scheduleSave(a)
			}
		})
		divider(c)
		if len(world.CharacterGroups) == 0 {
			ui.Text(c, "还没有分组。").FontSize(TypeSmallSize).TextColor(p.InkMuted).Padding(Space2, 0)
		} else {
			scrollFade(ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).Height(220)).Children(func() {
				ui.Column(c).FillWidth().Gap(Space2).Children(func() {
					for i := range world.CharacterGroups {
						group := &world.CharacterGroups[i]
						ui.Row(c).FillWidth().Gap(Space2).AlignItems(ui.Center).Children(func() {
							if ui.TextInput(c, &group.Name).Placeholder("分组名").Grow(1).Changed() {
								s.scheduleSave(a)
							}
							if checkBox(c, &group.Enabled, "启用").Changed() {
								s.scheduleSave(a)
							}
							if dangerAction(c, "删除").Clicked() {
								removedID := group.ID
								world.CharacterGroups = append(world.CharacterGroups[:i], world.CharacterGroups[i+1:]...)
								for ci := range world.Characters {
									if world.Characters[ci].GroupID == removedID {
										world.Characters[ci].GroupID = ""
									}
								}
								s.scheduleSave(a)
								return
							}
						})
					}
				})
			})
		}
		ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
			if primaryButton(c, "完成").Clicked() {
				a.worldGroupOpen = false
			}
		})
	})
}

func (a *App) worldEvents(c *ui.Context, s *Session) {
	theme := c.Theme()
	p := deskPalette(theme)
	world := &s.Payload.World
	a.clampIndex(&a.worldEvent, len(world.Events))
	narrow := isNarrow(c) || a.pageWidth(c) < 760
	pane := ui.Row(c).Fill().MinHeight(0).Padding(Space3, 0, Space5, 0).Gap(Space4).AlignItems(ui.Stretch)
	if narrow {
		pane = ui.Column(c).Fill().MinHeight(0).Padding(Space3, 0, Space5, 0).Gap(Space4)
	}
	pane.Children(func() {
		a.renderWorldEntityIndex(c, s, p, worldEntityPaneSpec{
			title: "事件卡", hint: "事件会按顺序接进大纲。", refreshLabel: "抽取", searchHint: "搜索事件或人物",
			createPlaceholder: "新事件标题", createAction: "新建事件", createFallback: "新事件",
			query: &a.worldEventQuery, draft: &a.newEventTitle, list: &a.worldEventList,
			selected: &a.worldEvent, count: len(world.Events),
			item: func(i int) (string, string, string) {
				ev := world.Events[i]
				return ev.ID, ev.Title, ev.Scene
			},
			onCreate: func(name string) {
				world.Events = append(world.Events, models.NewEventCard(name))
				a.worldEvent = len(world.Events) - 1
			},
		}, nil)
		scrollFade(ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).Fill().MinHeight(0)).Children(func() {
			ui.Column(c).Padding(Space2, Space2, Space6, Space2).Gap(Space5).Width(a.detailWidth(c)).Children(func() {
				if a.worldEvent < 0 || a.worldEvent >= len(world.Events) {
					a.worldEmptyState(c, iconSpark, "尚未选择事件卡", "在左侧输入标题新建事件，或使用重型蒸馏从正文抽取。", "重型蒸馏", func() {
						a.startLocalHeavyDistillation(s)
					})
					return
				}
				event := &world.Events[a.worldEvent]
				moduleCard(c, moduleHead{Title: event.Title, Actions: func() {
					if dangerAction(c, "删除事件").Clicked() {
						a.confirmDelete("删除事件「"+event.Title+"」？", func() {
							world.Events = append(world.Events[:a.worldEvent], world.Events[a.worldEvent+1:]...)
							a.worldEvent = 0
							s.scheduleSave(a)
						})
					}
				}}, func() {
					if ui.TextInput(c, &event.Title).Label("标题").Changed() {
						s.scheduleSave(a)
					}
					a.worldArea(c, s, "场景", &event.Scene, 80)
				})
				moduleCard(c, moduleHead{Title: "前因后果"}, func() {
					a.worldArea(c, s, "起因", &event.Cause, 72)
					a.worldArea(c, s, "发展", &event.Development, 100)
					a.worldArea(c, s, "结果", &event.Consequence, 80)
					if len(event.Characters) > 0 {
						ui.Text(c, "涉及人物："+strings.Join(event.Characters, "、")).TextColor(p.InkMuted).FontSize(TypeCaptionSize)
					}
				})
			})
		})
	})
}

func (a *App) worldEntries(c *ui.Context, s *Session) {
	theme := c.Theme()
	p := deskPalette(theme)
	world := &s.Payload.World
	query := strings.ToLower(strings.TrimSpace(a.worldBookQuery))
	filtered := make([]int, 0, len(world.WorldbookEntries))
	for i, entry := range world.WorldbookEntries {
		if query == "" || strings.Contains(strings.ToLower(entry.Title+"\n"+entry.Body+"\n"+strings.Join(entry.Keys, " ")), query) {
			filtered = append(filtered, i)
		}
	}
	a.clampIndex(&a.worldWorldbook, len(world.WorldbookEntries))
	narrow := isNarrow(c) || a.pageWidth(c) < 760
	pane := ui.Row(c).Fill().MinHeight(0).Padding(Space3, 0, Space5, 0).Gap(Space4).AlignItems(ui.Stretch)
	if narrow {
		pane = ui.Column(c).Fill().MinHeight(0).Padding(Space3, 0, Space5, 0).Gap(Space4)
	}
	pane.Children(func() {
		modulePane(c, moduleHead{Title: "世界书", Hint: "常驻条目每轮带上，关键词条目在正文出现时触发。"}, func() {
			ui.SearchField(c, &a.worldBookQuery).Placeholder("搜索世界书").FillWidth()
			a.worldWorldbookList.Selected = nil
			a.worldWorldbookList.Key = func(i int) any { return world.WorldbookEntries[filtered[i]].ID }
			a.worldWorldbookList.Label = func(i int) string { return world.WorldbookEntries[filtered[i]].Title }
			list := scrollFade(ui.List(c, &a.worldWorldbookList, len(filtered), func(i int) {
				idx := filtered[i]
				entry := world.WorldbookEntries[idx]
				row := worldIndexRow(c, p, entry.Title, preview(entry.Body, 28), idx == a.worldWorldbook)
				if row.Clicked() {
					a.worldWorldbook = idx
					a.syncWorldKeys(entry)
				}
			}).Scrollbars(false).MinHeight(0).Grow(1))
			if list.Changed() && a.worldWorldbook >= 0 && a.worldWorldbook < len(world.WorldbookEntries) {
				a.syncWorldKeys(world.WorldbookEntries[a.worldWorldbook])
			}
			a.worldCreateRow(c, &a.newWorldbookTitle, "新条目标题", "新建条目", "新条目", func(title string) {
				world.WorldbookEntries = append(world.WorldbookEntries, models.WorldbookEntry{
					ID: models.NewID(), Title: title, Enabled: true, UpdatedAt: models.Now(),
				})
				a.worldWorldbook = len(world.WorldbookEntries) - 1
				a.syncWorldKeys(world.WorldbookEntries[a.worldWorldbook])
				s.scheduleSave(a)
			})
		}).Scrollbars(false).Width(a.indexWidth(c)).FillHeight()
		scrollFade(ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).Fill().MinHeight(0)).Children(func() {
			ui.Column(c).Padding(Space2, Space2, Space6, Space2).Gap(Space5).Width(a.detailWidth(c)).Children(func() {
				if a.worldWorldbook < 0 || a.worldWorldbook >= len(world.WorldbookEntries) {
					a.worldEmptyState(c, iconBookPages, "尚未选择世界书条目", "在左侧输入标题新建条目，记录可跨场景复用的设定。", "", nil)
					return
				}
				entry := &world.WorldbookEntries[a.worldWorldbook]
				if a.worldKeysFor != entry.ID {
					a.syncWorldKeys(*entry)
				}
				moduleCard(c, moduleHead{Title: entry.Title, Actions: func() {
					if dangerAction(c, "删除条目").Clicked() {
						a.confirmDelete("删除条目「"+entry.Title+"」？", func() {
							world.WorldbookEntries = append(world.WorldbookEntries[:a.worldWorldbook], world.WorldbookEntries[a.worldWorldbook+1:]...)
							a.worldWorldbook = 0
							s.scheduleSave(a)
						})
					}
				}}, func() {
					if ui.TextInput(c, &entry.Title).Label("标题").Changed() {
						s.scheduleSave(a)
					}
					a.worldArea(c, s, "内容", &entry.Body, 160)
				})
				moduleCard(c, moduleHead{Title: "触发"}, func() {
					mode := "常量"
					if entry.ResolvedActivationMode() == models.WorldbookKeyword {
						mode = "关键词"
					}
					ui.Row(c).Gap(Space2).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "触发方式").TextColor(p.InkMuted).Width(72)
						selectField(c, &mode, []string{"常量", "关键词"}, func(option string) string { return option }, 140, ControlHeight)
					})
					if mode == "关键词" && entry.ResolvedActivationMode() != models.WorldbookKeyword {
						value := models.WorldbookKeyword
						entry.ActivationMode = &value
						s.scheduleSave(a)
					}
					if mode == "常量" && entry.ResolvedActivationMode() != models.WorldbookConstant {
						value := models.WorldbookConstant
						entry.ActivationMode = &value
						s.scheduleSave(a)
					}
					if entry.ResolvedActivationMode() == models.WorldbookKeyword {
						if ui.TextInput(c, &a.worldKeysDraft).Label("关键词（逗号分隔）").Changed() {
							entry.Keys = splitKeys(a.worldKeysDraft)
							s.scheduleSave(a)
						}
					}
					if checkBox(c, &entry.Enabled, "启用这条世界书").Changed() {
						s.scheduleSave(a)
					}
				})
			})
		})
	})
}

// worldAreaCard is one text field as its own card. The heading the form used to print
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
		Border(1, ui.Transparent).FocusRing(false).Transition(motionSurface).AccessSelected(selected)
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
	modulePane(c, head, func() {
		if query != nil {
			ui.SearchField(c, query).Placeholder(searchPlaceholder).FillWidth()
		}
		create()
		divider(c)
		list.Selected = nil
		ui.List(c, list, count, row).Scrollbars(false).Padding(Space1, 0, Space2, 0).Grow(1).MinHeight(0)
	}).Width(a.indexWidth(c)).FillHeight().MinHeight(0)
}

// worldCreateRow ends an index pane with its create control: a name field and the button
// that adds the entry. Characters, events and worldbook entries all need it, and all three
// used to spell it out.
func (a *App) worldCreateRow(c *ui.Context, draft *string, placeholder, action, fallback string, create func(name string)) {
	ui.Row(c).FillWidth().Gap(Space2).AlignItems(ui.Center).Children(func() {
		ui.TextInput(c, draft).Placeholder(placeholder).Grow(1)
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
		field := ui.TextArea(c, value).Label(label).Height(height).Padding(Space2, Space3).Clip().
			Placeholder("输入"+label+"…").
			Radius(RadiusControl).Background(p.Field).Border(1, p.Rule).Transition(motionSurface)
		if field.Focused() {
			field.BorderColor(p.Accent).Shadow(0, 0, 0, 3, p.Accent.Alpha(0.14))
		}
		if field.Changed() {
			s.scheduleSave(a)
		}
	})
}

func (a *App) importLocalSourceDocument(s *Session) {
	a.showOpenFile("导入本地参考资料", []string{"txt", "md", "markdown"}, func(path string) {
		data, err := os.ReadFile(path)
		if err != nil {
			a.Error("读取本地资料失败：" + err.Error())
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
	ui.Column(c).FillWidth().Padding(Space10, Space4, Space8, Space4).Gap(Space3).AlignItems(ui.Start).Children(func() {
		ui.Icon(c, glyph).Size(24, 24).TextColor(p.InkTertiary)
		ui.Column(c).Gap(Space1).Children(func() {
			ui.Text(c, title).FontSize(TypeHeadingSize).FontWeight(600).TextColor(p.Ink)
			ui.Text(c, subtitle).FontSize(TypeSmallSize).TextColor(p.InkMuted)
		})
		if actionLabel != "" && onAction != nil {
			if quietButton(c, actionLabel).Clicked() {
				onAction()
			}
		}
	})
}
