package app

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/kit"
)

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
			title: "事件卡", hint: "事件会按顺序接进大纲。", searchHint: "搜索事件或人物",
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
		ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).Fill().MinHeight(0).Children(func() {
			ui.Column(c).Padding(Space3, Space3, Space6, Space3).Gap(Space5).Width(a.detailWidth(c)).Children(func() {
				if a.worldEvent < 0 || a.worldEvent >= len(world.Events) {
					a.worldEmptyState(c, iconSpark, "尚未选择事件卡", "在左侧输入标题新建事件，或使用重型蒸馏从正文抽取。", "重型蒸馏", func() {
						a.startHeavyDistillation(s)
					})
					return
				}
				event := &world.Events[a.worldEvent]
				moduleCard(c, moduleHead{Title: event.Title, Actions: func() {
					if dangerAction(c, "删除事件").Clicked() {
						id := event.ID
						a.confirmDelete("删除事件「"+event.Title+"」？", func() {
							var removed bool
							world.Events, removed = removeByID(world.Events, id, func(e models.EventCard) string { return e.ID })
							if removed {
								a.worldEvent = 0
								s.scheduleSave(a)
							}
						})
					}
				}}, func() {
					if kit.TextInput(c, &event.Title).Label("标题").Changed() {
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
		indexPane := modulePane(c, moduleHead{Title: "世界书", Hint: "常驻条目每轮带上，关键词条目在正文出现时触发。"}, func() {
			kit.SearchField(c, &a.worldBookQuery, "搜索世界书").FillWidth()
			a.worldWorldbookList.Selected = nil
			a.worldWorldbookList.Key = func(i int) any { return world.WorldbookEntries[filtered[i]].ID }
			a.worldWorldbookList.Label = func(i int) string { return world.WorldbookEntries[filtered[i]].Title }
			list := ui.List(c, &a.worldWorldbookList, len(filtered), func(i int) {
				idx := filtered[i]
				entry := world.WorldbookEntries[idx]
				row := worldIndexRow(c, p, entry.Title, preview(entry.Body, 28), idx == a.worldWorldbook)
				if row.Clicked() {
					a.worldWorldbook = idx
					a.syncWorldKeys(entry)
				}
			}).Scrollbars(false).MinHeight(0).Grow(1)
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
		}).Scrollbars(false)
		if narrow {
			indexPane.FillWidth().Height(260)
		} else {
			indexPane.Width(a.indexWidth(c)).FillHeight()
		}
		ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).Fill().MinHeight(0).Children(func() {
			ui.Column(c).Padding(Space3, Space3, Space6, Space3).Gap(Space5).Width(a.detailWidth(c)).Children(func() {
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
						id := entry.ID
						a.confirmDelete("删除条目「"+entry.Title+"」？", func() {
							var removed bool
							world.WorldbookEntries, removed = removeByID(world.WorldbookEntries, id, func(e models.WorldbookEntry) string { return e.ID })
							if removed {
								a.worldWorldbook = 0
								s.scheduleSave(a)
							}
						})
					}
				}}, func() {
					if kit.TextInput(c, &entry.Title).Label("标题").Changed() {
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
						if kit.TextInput(c, &a.worldKeysDraft).Label("关键词（逗号分隔）").Changed() {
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
