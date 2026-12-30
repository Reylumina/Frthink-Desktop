package app

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/kit"
	"frthink/internal/textutil"
)

func (c *worldController) renderWorldDetailPane(selSig *ui.Signal[int], revSig *ui.Signal[uint64], render func(index int)) {
	ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(fillScrollStyle).Children(func() {
		ui.Dynamic(func() {
			revSig.Get()
			index := selSig.Get()
			ui.Column().Style(c.worldDetailStyle()).Children(func() {
				render(index)
			})
		})
	})
}

func (c *worldController) worldEvents(s *Session) {
	world := &s.Payload.World
	selSig := c.worldEventSignal()
	c.clampSignalIndex(selSig, len(world.Events))
	narrow := isNarrow() || c.app.pageWidth() < 760
	pane := worldSplitPane(narrow)
	pane.Children(func() {
		c.renderWorldEntityIndex(s, worldEntityPaneSpec{
			kind:  worldEntityEvents,
			title: "事件卡", hint: "事件会按顺序接进大纲。", searchHint: "搜索事件或人物",
			createPlaceholder: "新事件标题", createAction: "新建事件", createFallback: "新事件",
			draft:       &c.newEventTitle,
			querySig:    c.worldEventQuerySignal(),
			selectedSig: selSig, setSelected: c.setWorldEvent,
			count: len(world.Events),
			item: func(i int) (string, string, string) {
				ev := world.Events[i]
				return ev.ID, ev.Title, ev.Scene
			},
			onCreate: func(name string) {
				world.Events = append(world.Events, models.NewEventCard(name))
				c.setWorldEvent(len(world.Events) - 1)
			},
		})
		c.renderWorldDetailPane(selSig, c.worldRevSignal(), func(index int) {
			if index < 0 || index >= len(world.Events) {
				c.worldEmptyState(iconSpark, "尚未选择事件卡", "在左侧输入标题新建事件，或使用重型蒸馏从正文抽取。", "重型蒸馏", func() {
					c.app.pcCoreCtrl.startHeavyDistillation(s)
				})
				return
			}
			c.worldEventDetail(s, world, &world.Events[index])
		})
	})
}

func (c *worldController) worldEventDetail(s *Session, world *models.WorldBook, event *models.EventCard) {
	ctx := ui.Current()
	moduleCard(moduleHead{Title: event.Title, TitleValue: c.worldIndexTitle(func() string { return event.Title }), Actions: func() {
		dangerAction("删除事件").OnClick(func() {
			id := event.ID
			c.app.confirm.confirmDelete("删除事件「"+event.Title+"」？", func() {
				var removed bool
				world.Events, removed = removeByID(world.Events, id, func(e models.EventCard) string { return e.ID })
				if removed {
					c.setWorldEvent(0)
					s.scheduleSave(c.app)
				}
				c.invalidateWorld()
			})
		})
	}}, func() {
		kit.TextInput(&event.Title).Label("标题").OnChange(func() {
			s.scheduleSave(c.app)
			c.bumpWorldIndexRev()
		})
		c.worldArea(s, "场景", &event.Scene, 80)
	})
	moduleCard(moduleHead{Title: "前因后果"}, func() {
		c.worldArea(s, "起因", &event.Cause, 72)
		c.worldArea(s, "发展", &event.Development, 100)
		c.worldArea(s, "结果", &event.Consequence, 80)
		if len(event.Characters) > 0 {
			ui.Text("涉及人物："+strings.Join(event.Characters, "、")).Style(
				style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
				style.FontSize(TypeCaptionSize),
			)
		}
	})
}

func (c *worldController) worldEntries(s *Session) {
	world := &s.Payload.World
	selSig := c.worldWorldbookSignal()
	c.clampSignalIndex(selSig, len(world.WorldbookEntries))
	narrow := isNarrow() || c.app.pageWidth() < 760
	pane := worldSplitPane(narrow)
	pane.Children(func() {
		c.renderWorldEntityIndex(s, worldEntityPaneSpec{
			kind:  worldEntityWorldbook,
			title: "世界书", hint: "常驻条目每轮带上，关键词条目在正文出现时触发。",
			searchHint:        "搜索世界书",
			createPlaceholder: "新条目标题", createAction: "新建条目", createFallback: "新条目",
			draft:       &c.newWorldbookTitle,
			querySig:    c.worldBookQuerySignal(),
			selectedSig: selSig, setSelected: c.setWorldWorldbook,
			count: len(world.WorldbookEntries),
			item: func(i int) (string, string, string) {
				entry := world.WorldbookEntries[i]
				return entry.ID, entry.Title, entry.Body + "\n" + strings.Join(entry.Keys, " ")
			},
			onCreate: func(title string) {
				world.WorldbookEntries = append(world.WorldbookEntries, models.WorldbookEntry{
					ID: models.NewID(), Title: title, Enabled: true, UpdatedAt: models.Now(),
				})
				c.setWorldWorldbook(len(world.WorldbookEntries) - 1)
				c.syncWorldKeys(world.WorldbookEntries[c.worldWorldbookSignal().Peek()])
			},
			onSelect: func(index int) {
				if index >= 0 && index < len(world.WorldbookEntries) {
					c.syncWorldKeys(world.WorldbookEntries[index])
				}
			},
		})
		c.renderWorldDetailPane(selSig, c.worldRevSignal(), func(index int) {
			if index < 0 || index >= len(world.WorldbookEntries) {
				c.worldEmptyState(iconBookPages, "尚未选择世界书条目", "在左侧输入标题新建条目，记录可跨场景复用的设定。", "", nil)
				return
			}
			c.worldEntryDetail(s, world, &world.WorldbookEntries[index])
		})
	})
}

func (c *worldController) worldEntryDetail(s *Session, world *models.WorldBook, entry *models.WorldbookEntry) {
	ctx := ui.Current()
	if c.worldKeysFor != entry.ID {
		c.syncWorldKeys(*entry)
	}
	moduleCard(moduleHead{Title: entry.Title, TitleValue: c.worldIndexTitle(func() string { return entry.Title }), Actions: func() {
		dangerAction("删除条目").OnClick(func() {
			id := entry.ID
			c.app.confirm.confirmDelete("删除条目「"+entry.Title+"」？", func() {
				var removed bool
				world.WorldbookEntries, removed = removeByID(world.WorldbookEntries, id, func(e models.WorldbookEntry) string { return e.ID })
				if removed {
					c.setWorldWorldbook(0)
					s.scheduleSave(c.app)
				}
				c.invalidateWorld()
			})
		})
	}}, func() {
		kit.TextInput(&entry.Title).Label("标题").OnChange(func() {
			s.scheduleSave(c.app)
			c.bumpWorldIndexRev()
		})
		c.worldArea(s, "内容", &entry.Body, 160)
	})
	moduleCard(moduleHead{Title: "触发"}, func() {
		mode := "常量"
		if entry.ResolvedActivationMode() == models.WorldbookKeyword {
			mode = "关键词"
		}
		ui.Row().Style(style.Gap(Space2), style.Align(style.Center)).Children(func() {
			ui.Text("触发方式").Style(
				style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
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
				s.scheduleSave(c.app)
				c.invalidateWorld()
			})
		})
		if entry.ResolvedActivationMode() == models.WorldbookKeyword {
			kit.TextInput(&c.worldKeysDraft).Label("关键词（逗号分隔）").OnChange(func() {
				entry.Keys = textutil.SplitList(c.worldKeysDraft)
				s.scheduleSave(c.app)
			})
		}
		checkBox(&entry.Enabled, "启用这条世界书").OnChange(func() {
			s.scheduleSave(c.app)
		})
	})
}
