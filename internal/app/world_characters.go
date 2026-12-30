package app

import (
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/kit"
	"frthink/internal/textutil"
)

type worldEntityKind string

const (
	worldEntityCharacters worldEntityKind = "characters"
	worldEntityEvents     worldEntityKind = "events"
	worldEntityWorldbook  worldEntityKind = "worldbook"
)

type worldEntityPaneSpec struct {
	kind                            worldEntityKind
	title, hint, searchHint         string
	createPlaceholder, createAction string
	createFallback                  string
	draft                           *string
	querySig                        *ui.Signal[string]
	selectedSig                     *ui.Signal[int]
	setSelected                     func(int)
	count                           int
	item                            func(index int) (id, name, detail string)
	onCreate                        func(name string)
	onSelect                        func(index int)
	extraAction                     func()
}

func filterWorldEntities(s *Session, kind worldEntityKind, queryText string, sortByNew bool) []int {
	if s == nil {
		return nil
	}
	world := &s.Payload.World
	var count int
	switch kind {
	case worldEntityCharacters:
		count = len(world.Characters)
	case worldEntityEvents:
		count = len(world.Events)
	case worldEntityWorldbook:
		count = len(world.WorldbookEntries)
	}
	q := strings.ToLower(strings.TrimSpace(queryText))
	filtered := make([]int, 0, count)
	if q == "" {
		for i := range count {
			filtered = append(filtered, i)
		}
	} else {
		for i := range count {
			var name, detail string
			switch kind {
			case worldEntityCharacters:
				card := &world.Characters[i]
				name = card.Name
				detail = card.Identity + "\n" + strings.Join(card.Aliases, " ")
			case worldEntityEvents:
				ev := &world.Events[i]
				name = ev.Title
				detail = ev.Scene
			case worldEntityWorldbook:
				entry := &world.WorldbookEntries[i]
				name = entry.Title
				detail = entry.Body + "\n" + strings.Join(entry.Keys, " ")
			}
			if strings.Contains(strings.ToLower(name+"\n"+detail), q) {
				filtered = append(filtered, i)
			}
		}
	}
	if kind == worldEntityCharacters {
		if sortByNew {
			slices.SortStableFunc(filtered, func(i, j int) int {
				return world.Characters[j].UpdatedAt.Compare(world.Characters[i].UpdatedAt.Time)
			})
		} else {
			slices.SortStableFunc(filtered, func(i, j int) int {
				return strings.Compare(world.Characters[i].Name, world.Characters[j].Name)
			})
		}
	}
	return filtered
}

func (c *worldController) renderWorldEntityIndex(s *Session, spec worldEntityPaneSpec) {
	ctx := ui.Current()
	filterItems := func(_ string) []int {
		return c.worldIndexMemo.Peek()
	}
	sel := ui.NewSelector(spec.selectedSig)
	c.worldIndexPane(worldIndexPaneProps{
		title:             spec.title,
		hint:              spec.hint,
		actions:           spec.extraAction,
		querySig:          spec.querySig,
		searchPlaceholder: spec.searchHint,
		items:             filterItems,
		key: func(i int) string {
			id, _, _ := spec.item(i)
			return id
		},
		label: func(i int) string {
			_, name, _ := spec.item(i)
			return name
		},
		row: func(idx int) {
			_, name, detail := spec.item(idx)
			row := worldIndexRow(worldIndexRowProps{
				ctx:    ctx,
				name:   name,
				detail: textutil.Preview(detail, 28),
				selected: func() bool {
					return sel.Is(idx)
				},
			})
			row.OnClick(func() {
				if spec.setSelected != nil {
					spec.setSelected(idx)
				}
				if spec.onSelect != nil {
					spec.onSelect(idx)
				}
			})
		},
		create: func() {
			c.worldCreateRow(worldCreateRowProps{
				draft:       spec.draft,
				placeholder: spec.createPlaceholder,
				action:      spec.createAction,
				fallback:    spec.createFallback,
				onCreate: func(name string) {
					spec.onCreate(name)
					s.scheduleSave(c.app)
					c.invalidateWorld()
				},
			})
		},
	})
}

func (c *worldController) worldCharQuerySignal() *ui.Signal[string] { return &c.worldCharQuerySig }

func (c *worldController) worldEventQuerySignal() *ui.Signal[string] { return &c.worldEventQuerySig }

// worldIndexSignal is the revision shared by the world entity index and the
// matching detail headings.
func (c *worldController) worldIndexSignal() *ui.Signal[uint64] {
	return &c.worldIndexRev
}

// bumpWorldIndexRev refreshes the index and headings after an entity rename
// without rebuilding the editor column that holds the text input.
func (c *worldController) bumpWorldIndexRev() {
	c.worldIndexRev.Set(c.worldIndexRev.Peek() + 1)
}

// worldIndexTitle binds a card heading to live entity changes.
func (c *worldController) worldIndexTitle(value func() string) func() string {
	return func() string {
		c.worldIndexRev.Get()
		return value()
	}
}

func (c *worldController) worldBookQuerySignal() *ui.Signal[string] { return &c.worldBookQuerySig }

func (c *worldController) worldCharacters(s *Session) {
	world := &s.Payload.World
	selSig := c.worldCharacterSignal()
	c.clampSignalIndex(selSig, len(world.Characters))
	narrow := isNarrow() || c.app.pageWidth() < 760
	pane := worldSplitPane(narrow)
	pane.Children(func() {
		c.renderWorldEntityIndex(s, worldEntityPaneSpec{
			kind:  worldEntityCharacters,
			title: "人物卡", hint: "只带上勾选的人物。", searchHint: "搜索姓名或别称",
			createPlaceholder: "新人物姓名", createAction: "新建人物", createFallback: "新人物",
			draft:       &c.newCharacterName,
			querySig:    c.worldCharQuerySignal(),
			selectedSig: selSig, setSelected: c.setWorldCharacter,
			count: len(world.Characters),
			item: func(i int) (string, string, string) {
				card := world.Characters[i]
				return card.ID, card.Name, card.Identity + "\n" + strings.Join(card.Aliases, " ")
			},
			onCreate: func(name string) {
				c.createWorldCharacter(s, name)
			},
			extraAction: func() {
				sortLabel := "按姓名"
				if c.worldCharSortByNew {
					sortLabel = "最近更新"
				}
				textAction(sortLabel).OnClick(func() {
					c.worldCharSortByNew = !c.worldCharSortByNew
					writeWorldSignal(c, &c.worldCharSortSig, c.worldCharSortByNew)
					c.invalidateWorld()
				})
				textAction("分组").OnClick(func() {
					writeWorldSignal(c, c.worldGroupOpen, true)
				})
				textAction("人物卡库").OnClick(func() {
					writeWorldSignal(c, c.charLibraryOpen, true)
				})
			},
		})
		c.renderWorldDetailPane(selSig, c.worldRevSignal(), func(index int) {
			if index < 0 || index >= len(world.Characters) {
				c.worldEmptyState(iconUniverse, "尚未选择人物卡", "在左侧输入姓名新建人物，或从正文自动提取。", "从正文提取设定", func() {
					c.startWorldRefresh(s)
				})
				return
			}
			c.worldCharacterDetail(s, world, &world.Characters[index])
		})
	})
}

func (c *worldController) worldCharacterDetail(s *Session, world *models.WorldBook, card *models.CharacterCard) {
	ctx := ui.Current()
	moduleCard(moduleHead{Title: card.Name, TitleValue: c.worldIndexTitle(func() string { return card.Name }), Actions: func() {
		textAction("存入人物卡库").OnClick(func() {
			c.saveCharacterToLibrary(*card)
			c.invalidateWorld()
		})
		dangerAction("删除人物").OnClick(func() {
			id := card.ID
			c.app.confirm.confirmDelete("删除人物「"+card.Name+"」？", func() {
				c.deleteWorldCharacter(s, id)
			})
		})
	}}, func() {
		kit.TextInput(&card.Name).Label("姓名").OnChange(func() {
			s.scheduleSave(c.app)
			c.bumpWorldIndexRev()
		})
		c.worldArea(s, "身份", &card.Identity, 72)
		c.worldArea(s, "性格", &card.Personality, 80)
		c.worldArea(s, "说话方式", &card.Voice, 72)
	})
	moduleCard(moduleHead{Title: "动机与边界"}, func() {
		c.worldArea(s, "目标", &card.Goals, 72)
		c.worldArea(s, "边界", &card.Boundaries, 72)
	})
	moduleCard(moduleHead{Title: "记忆与关系"}, func() {
		c.worldArea(s, "个人记忆", &card.PersonalMemory, 90)
		c.worldArea(s, "关系态度", &card.RelationshipAttitudes, 72)
		if len(card.Aliases) > 0 {
			ui.Text("别名："+strings.Join(card.Aliases, "、")).Style(
				style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
				style.FontSize(TypeCaptionSize),
			)
		}
		if len(card.Memories) > 0 {
			ui.Text("已记录 "+strconv.Itoa(len(card.Memories))+" 条经历").Style(
				style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
				style.FontSize(TypeCaptionSize),
			)
		}
		c.worldCharacterGroupRow(s, world, card)
		enabled := new(card.IsEnabled())
		checkBox(enabled, "启用这张人物卡").OnChange(func() {
			card.Enabled = enabled
			s.scheduleSave(c.app)
			c.invalidateWorld()
		})
	})
}

func (c *worldController) worldCharacterGroupRow(s *Session, world *models.WorldBook, card *models.CharacterCard) {
	ctx := ui.Current()
	groupIDs := make([]string, 0, 1+len(world.CharacterGroups))
	groupIDs = append(groupIDs, "")
	groupName := func(id string) string {
		if id == "" {
			return "未分组"
		}
		if i := slices.IndexFunc(world.CharacterGroups, func(group models.CharacterGroup) bool {
			return group.ID == id
		}); i >= 0 {
			return world.CharacterGroups[i].Name
		}
		return "未分组"
	}
	for _, g := range world.CharacterGroups {
		groupIDs = append(groupIDs, g.ID)
	}
	ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Center)).Children(func() {
		ui.Text("所属分组").Style(
			style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
			style.FontSize(TypeSmallSize),
			style.Width(72),
		)
		selectedGroup := new(card.GroupID)
		selectField(selectedGroup, groupIDs, groupName, 180, ControlHeight, func() {
			if *selectedGroup == card.GroupID {
				return
			}
			card.GroupID = *selectedGroup
			s.scheduleSave(c.app)
			c.invalidateWorld()
		})
	})
}

// createWorldCharacter appends a new card and points the detail pane at it.
func (c *worldController) createWorldCharacter(s *Session, name string) {
	world := &s.Payload.World
	world.Characters = append(world.Characters, models.NewCharacterCard(name))
	c.setWorldCharacter(len(world.Characters) - 1)
}

// deleteWorldCharacter removes a character and refreshes the mounted world
// panes without rebuilding the routed page.
func (c *worldController) deleteWorldCharacter(s *Session, id string) bool {
	world := &s.Payload.World
	var removed bool
	world.Characters, removed = removeByID(world.Characters, id, func(card models.CharacterCard) string { return card.ID })
	if removed {
		c.setWorldCharacter(0)
		s.scheduleSave(c.app)
	}
	c.invalidateWorld()
	return removed
}

func (c *worldController) saveCharacterToLibrary(card models.CharacterCard) {
	settings := &c.app.settings
	copyCard := card
	copyCard.Aliases = slices.Clone(card.Aliases)
	copyCard.GroupID = ""
	if i := slices.IndexFunc(settings.CharacterLibrary, func(existing models.CharacterCard) bool {
		return existing.ID == card.ID ||
			strings.EqualFold(strings.TrimSpace(existing.Name), strings.TrimSpace(card.Name))
	}); i >= 0 {
		existing := &settings.CharacterLibrary[i]
		copyCard.ID = existing.ID
		*existing = copyCard
		c.app.scheduleSettingsSave()
		c.app.Toast("已更新人物卡库：" + copyCard.Name)
		return
	}
	copyCard.ID = models.NewID()
	settings.CharacterLibrary = append(settings.CharacterLibrary, copyCard)
	c.app.scheduleSettingsSave()
	c.app.Toast("已存入人物卡库：" + copyCard.Name)
}

func (c *worldController) charLibraryDialog(s *Session) {
	world := &s.Payload.World
	ui.Column().Style(style.Width(460), style.Gap(Space3)).Children(func() {
		c.charLibraryHeader()
		divider()
		if len(c.app.settings.CharacterLibrary) == 0 {
			c.charLibraryEmptyState()
			return
		}
		c.charLibraryList(s, world)
	})
}

func (c *worldController) charLibraryHeader() {
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
		ui.Text("人物卡库（"+strconv.Itoa(len(c.app.settings.CharacterLibrary))+"）").Style(
			style.FontSize(TypeBodySize),
			style.FontWeight(600),
			style.Grow(1),
		)
		textAction("关闭").OnClick(func() {
			writeWorldSignal(c, c.charLibraryOpen, false)
		})
	})
}

func (c *worldController) charLibraryEmptyState() {
	ctx := ui.Current()
	ui.Column().Style(style.Width(style.Fill), style.Padding(Space4, 0), style.Gap(Space1)).Children(func() {
		ui.Text("人物卡库为空").Style(
			style.FontSize(TypeSmallSize),
			style.FontWeight(600),
			style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.Ink })),
		)
		ui.Text("在人物卡详情点击「存入人物卡库」即可复用。").Style(
			style.FontSize(TypeCaptionSize),
			style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
		)
	})
}

func (c *worldController) charLibraryList(s *Session, world *models.WorldBook) {
	ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(
		style.Width(style.Fill),
		style.MaxHeight(340),
	).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
			ui.For(c.app.settings.CharacterLibrary, func(entry models.CharacterCard) string { return entry.ID }, func(entry models.CharacterCard) {
				c.charLibraryEntryRow(s, world, entry)
			})
		})
	})
}

func (c *worldController) charLibraryEntryRow(s *Session, world *models.WorldBook, entry models.CharacterCard) {
	ctx := ui.Current()
	ui.Row().Style(
		style.Width(style.Fill),
		style.Padding(Space2, Space3),
		style.Gap(Space2),
		style.Radius(RadiusControl),
		style.Align(style.Center),
		deskStyle(ctx, func(p palette) style.Attr {
			return style.Of(
				style.Background(p.Field),
				style.BorderWidth(1),
				style.BorderColor(p.Rule),
			)
		}),
	).Children(func() {
		c.charLibraryEntryInfo(entry)
		textAction("导入本书").OnClick(func() {
			imported := entry
			imported.ID = models.NewID()
			imported.Aliases = slices.Clone(entry.Aliases)
			imported.Enabled = new(true)
			world.Characters = append(world.Characters, imported)
			c.setWorldCharacter(len(world.Characters) - 1)
			s.scheduleSave(c.app)
			writeWorldSignal(c, c.charLibraryOpen, false)
			c.app.Toast("已导入人物：" + imported.Name)
			c.invalidateWorld()
		})
		dangerAction("移除").OnClick(func() {
			settings := &c.app.settings
			if index := slices.IndexFunc(settings.CharacterLibrary, func(item models.CharacterCard) bool {
				return item.ID == entry.ID
			}); index >= 0 {
				settings.CharacterLibrary = slices.Delete(settings.CharacterLibrary, index, index+1)
			}
			c.app.scheduleSettingsSave()
			c.app.invalidateDialogs()
			c.invalidateWorld()
		})
	})
}

func (c *worldController) charLibraryEntryInfo(entry models.CharacterCard) {
	ctx := ui.Current()
	ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
		ui.Text(entry.Name).Style(
			style.FontSize(TypeSmallSize),
			style.FontWeight(600),
			style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.Ink })),
			style.MaxLines(1),
		)
		summary := strings.TrimSpace(entry.Identity)
		if summary == "" {
			summary = strings.TrimSpace(entry.Personality)
		}
		if summary != "" {
			ui.Text(summary).Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
				style.MaxLines(1),
			)
		}
	})
}

func (c *worldController) worldGroupDialog(s *Session) {
	world := &s.Payload.World
	ui.Column().Style(style.Width(420), style.Gap(Space3)).Children(func() {
		c.worldGroupDialogHeader(s, world)
		divider()
		if len(world.CharacterGroups) == 0 {
			c.worldGroupDialogEmptyState()
		} else {
			c.worldGroupDialogList(s, world)
		}
		c.worldGroupDialogFooter()
	})
}

func (c *worldController) worldGroupDialogHeader(s *Session, world *models.WorldBook) {
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
		ui.Text("人物分组").Style(style.FontSize(TypeBodySize), style.FontWeight(600), style.Grow(1))
		textAction("新建分组").OnClick(func() {
			world.CharacterGroups = append(world.CharacterGroups, models.CharacterGroup{
				ID: models.NewID(), Name: "新分组", Enabled: true,
			})
			s.scheduleSave(c.app)
			c.app.invalidateDialogs()
			c.invalidateWorld()
		})
	})
}

func (c *worldController) worldGroupDialogEmptyState() {
	ctx := ui.Current()
	ui.Text("还没有分组。").Style(
		style.FontSize(TypeSmallSize),
		style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
		style.Padding(Space2, 0),
	)
}

func (c *worldController) worldGroupDialogList(s *Session, world *models.WorldBook) {
	ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(style.Height(220)).Children(func() {
		groups := make([]*models.CharacterGroup, len(world.CharacterGroups))
		for i := range world.CharacterGroups {
			groups[i] = &world.CharacterGroups[i]
		}
		ui.Column().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
			ui.For(groups, func(group *models.CharacterGroup) string { return group.ID }, func(group *models.CharacterGroup) {
				c.worldGroupRow(s, world, group)
			})
		})
	})
}

func (c *worldController) worldGroupRow(s *Session, world *models.WorldBook, group *models.CharacterGroup) {
	ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Center)).Children(func() {
		kit.CompactTextInput(&group.Name).Placeholder("分组名").Style(style.Grow(1)).OnChange(func() {
			s.scheduleSave(c.app)
		})
		checkBox(&group.Enabled, "启用").OnChange(func() {
			s.scheduleSave(c.app)
			c.app.invalidateDialogs()
			c.invalidateWorld()
		})
		groupID := group.ID
		dangerAction("删除").OnClick(func() {
			c.deleteWorldGroup(s, world, groupID)
		})
	})
}

func (c *worldController) deleteWorldGroup(s *Session, world *models.WorldBook, groupID string) {
	world.CharacterGroups, _ = removeByID(
		world.CharacterGroups,
		groupID,
		func(group models.CharacterGroup) string { return group.ID },
	)
	for ci := range world.Characters {
		if world.Characters[ci].GroupID == groupID {
			world.Characters[ci].GroupID = ""
		}
	}
	s.scheduleSave(c.app)
	c.app.invalidateDialogs()
	c.invalidateWorld()
}

func (c *worldController) worldGroupDialogFooter() {
	ui.Row().Style(style.Width(style.Fill), style.Justify(style.End)).Children(func() {
		primaryButton("完成").OnClick(func() {
			writeWorldSignal(c, c.worldGroupOpen, false)
			c.invalidateWorld()
		})
	})
}
