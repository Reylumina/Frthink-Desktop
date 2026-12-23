package app

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/kit"
)

func (a *App) worldEvents(s *Session) {
	c := ui.Current()
	world := &s.Payload.World
	a.clampIndex(&a.worldEvent, len(world.Events))
	selSig := a.worldEventSignal()
	narrow := isNarrow() || a.pageWidth() < 760
	pane := worldSplitPane(narrow)
	pane.Children(func() {
		a.renderWorldEntityIndex(s, worldEntityPaneSpec{
			kind:  "events",
			title: "事件卡", hint: "事件会按顺序接进大纲。", searchHint: "搜索事件或人物",
			createPlaceholder: "新事件标题", createAction: "新建事件", createFallback: "新事件",
			query: &a.worldEventQuery, draft: &a.newEventTitle,
			querySig: a.worldEventQuerySignal(),
			selected: &a.worldEvent, selectedSig: selSig, setSelected: a.setWorldEvent,
			count: len(world.Events),
			item: func(i int) (string, string, string) {
				ev := world.Events[i]
				return ev.ID, ev.Title, ev.Scene
			},
			onCreate: func(name string) {
				world.Events = append(world.Events, models.NewEventCard(name))
				a.setWorldEvent(len(world.Events) - 1)
			},
		}, nil)
		ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(fillScrollStyle).Children(func() {
			ui.Dynamic(func() {
				index := selSig.Get()
				ui.Column().Style(a.worldDetailStyle()).Children(func() {
					if index < 0 || index >= len(world.Events) {
						a.worldEmptyState(iconSpark, "尚未选择事件卡", "在左侧输入标题新建事件，或使用重型蒸馏从正文抽取。", "重型蒸馏", func() {
							a.startHeavyDistillation(s)
						})
						return
					}
					event := &world.Events[index]
					moduleCard(moduleHead{Title: event.Title, TitleValue: a.worldIndexTitle(func() string { return event.Title }), Actions: func() {
						dangerAction("删除事件").OnClick(func() {
							id := event.ID
							a.confirmDelete("删除事件「"+event.Title+"」？", func() {
								var removed bool
								world.Events, removed = removeByID(world.Events, id, func(e models.EventCard) string { return e.ID })
								if removed {
									a.setWorldEvent(0)
									s.scheduleSave(a)
								}
								a.Invalidate()
							})
						})
					}}, func() {
						kit.TextInput(&event.Title).Label("标题").OnChange(func() {
							s.scheduleSave(a)
							a.bumpWorldIndexRev()
						})
						a.worldArea(s, "场景", &event.Scene, 80)
					})
					moduleCard(moduleHead{Title: "前因后果"}, func() {
						a.worldArea(s, "起因", &event.Cause, 72)
						a.worldArea(s, "发展", &event.Development, 100)
						a.worldArea(s, "结果", &event.Consequence, 80)
						if len(event.Characters) > 0 {
							ui.Text("涉及人物："+strings.Join(event.Characters, "、")).Style(
								style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
								style.FontSize(TypeCaptionSize),
							)
						}
					})
				})
			})
		})
	})
}

func (a *App) worldEntries(s *Session) {
	c := ui.Current()
	world := &s.Payload.World
	a.clampIndex(&a.worldWorldbook, len(world.WorldbookEntries))
	selSig := a.worldWorldbookSignal()
	narrow := isNarrow() || a.pageWidth() < 760
	pane := worldSplitPane(narrow)
	pane.Children(func() {
		a.renderWorldEntityIndex(s, worldEntityPaneSpec{
			kind:  "worldbook",
			title: "世界书", hint: "常驻条目每轮带上，关键词条目在正文出现时触发。",
			searchHint:        "搜索世界书",
			createPlaceholder: "新条目标题", createAction: "新建条目", createFallback: "新条目",
			query: &a.worldBookQuery, draft: &a.newWorldbookTitle,
			querySig: a.worldBookQuerySignal(),
			selected: &a.worldWorldbook, selectedSig: selSig, setSelected: a.setWorldWorldbook,
			count: len(world.WorldbookEntries),
			item: func(i int) (string, string, string) {
				entry := world.WorldbookEntries[i]
				return entry.ID, entry.Title, entry.Body + "\n" + strings.Join(entry.Keys, " ")
			},
			onCreate: func(title string) {
				world.WorldbookEntries = append(world.WorldbookEntries, models.WorldbookEntry{
					ID: models.NewID(), Title: title, Enabled: true, UpdatedAt: models.Now(),
				})
				a.setWorldWorldbook(len(world.WorldbookEntries) - 1)
				a.syncWorldKeys(world.WorldbookEntries[a.worldWorldbook])
			},
			onSelect: func(index int) {
				if index >= 0 && index < len(world.WorldbookEntries) {
					a.syncWorldKeys(world.WorldbookEntries[index])
				}
			},
		}, nil)
		ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(fillScrollStyle).Children(func() {
			ui.Dynamic(func() {
				index := selSig.Get()
				ui.Column().Style(a.worldDetailStyle()).Children(func() {
					if index < 0 || index >= len(world.WorldbookEntries) {
						a.worldEmptyState(iconBookPages, "尚未选择世界书条目", "在左侧输入标题新建条目，记录可跨场景复用的设定。", "", nil)
						return
					}
					entry := &world.WorldbookEntries[index]
					if a.worldKeysFor != entry.ID {
						a.syncWorldKeys(*entry)
					}
					moduleCard(moduleHead{Title: entry.Title, TitleValue: a.worldIndexTitle(func() string { return entry.Title }), Actions: func() {
						dangerAction("删除条目").OnClick(func() {
							id := entry.ID
							a.confirmDelete("删除条目「"+entry.Title+"」？", func() {
								var removed bool
								world.WorldbookEntries, removed = removeByID(world.WorldbookEntries, id, func(e models.WorldbookEntry) string { return e.ID })
								if removed {
									a.setWorldWorldbook(0)
									s.scheduleSave(a)
								}
								a.Invalidate()
							})
						})
					}}, func() {
						kit.TextInput(&entry.Title).Label("标题").OnChange(func() {
							s.scheduleSave(a)
							a.bumpWorldIndexRev()
						})
						a.worldArea(s, "内容", &entry.Body, 160)
					})
					moduleCard(moduleHead{Title: "触发"}, func() {
						mode := "常量"
						if entry.ResolvedActivationMode() == models.WorldbookKeyword {
							mode = "关键词"
						}
						ui.Row().Style(style.Gap(Space2), style.Align(style.Center)).Children(func() {
							ui.Text("触发方式").Style(
								style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
								style.Width(72),
							)
							selectField(&mode, []string{"常量", "关键词"}, func(option string) string { return option }, 140, ControlHeight, func() {
								value := models.WorldbookConstant
								if mode == "关键词" {
									value = models.WorldbookKeyword
								}
								if entry.ResolvedActivationMode() == value {
									return
								}
								entry.ActivationMode = &value
								s.scheduleSave(a)
								a.Invalidate()
							})
						})
						if entry.ResolvedActivationMode() == models.WorldbookKeyword {
							kit.TextInput(&a.worldKeysDraft).Label("关键词（逗号分隔）").OnChange(func() {
								entry.Keys = splitKeys(a.worldKeysDraft)
								s.scheduleSave(a)
							})
						}
						checkBox(&entry.Enabled, "启用这条世界书").OnChange(func() {
							s.scheduleSave(a)
							a.Invalidate()
						})
					})
				})
			})
		})
	})
}
