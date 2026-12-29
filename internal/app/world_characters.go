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

func (a *App) renderWorldEntityIndex(s *Session, spec worldEntityPaneSpec) {
	c := ui.Current()
	sortByNew := a.worldCharSortByNew && spec.kind == worldEntityCharacters
	filterItems := func(queryText string) []int {
		q := strings.ToLower(strings.TrimSpace(queryText))
		key := worldIndexCacheKey{
			kind: spec.kind, query: q,
			sortByNew:   sortByNew,
			count:       spec.count,
			fingerprint: worldIndexFingerprint(spec.kind, s, spec.count),
		}
		if a.worldFilterValid && a.worldFilterKey == key {
			return a.worldFiltered
		}
		filtered := make([]int, 0, spec.count)
		if q == "" {
			for i := range spec.count {
				filtered = append(filtered, i)
			}
		} else {
			for i := range spec.count {
				_, name, detail := spec.item(i)
				if strings.Contains(strings.ToLower(name+"\n"+detail), q) {
					filtered = append(filtered, i)
				}
			}
		}
		if spec.kind == worldEntityCharacters {
			if sortByNew {
				slices.SortStableFunc(filtered, func(i, j int) int {
					return s.Payload.World.Characters[j].UpdatedAt.Compare(s.Payload.World.Characters[i].UpdatedAt.Time)
				})
			} else {
				slices.SortStableFunc(filtered, func(i, j int) int {
					return strings.Compare(s.Payload.World.Characters[i].Name, s.Payload.World.Characters[j].Name)
				})
			}
		}
		a.worldFiltered = filtered
		a.worldFilterKey = key
		a.worldFilterValid = true
		return filtered
	}
	sel := ui.NewSelector(spec.selectedSig)
	a.worldIndexPane(worldIndexPaneProps{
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
				ctx:    c,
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
			a.worldCreateRow(worldCreateRowProps{
				draft:       spec.draft,
				placeholder: spec.createPlaceholder,
				action:      spec.createAction,
				fallback:    spec.createFallback,
				onCreate: func(name string) {
					spec.onCreate(name)
					s.scheduleSave(a)
					a.invalidateWorld()
				},
			})
		},
	})
}

func (s *worldState) worldCharQuerySignal() *ui.Signal[string] { return &s.worldCharQuerySig }

func (s *worldState) worldEventQuerySignal() *ui.Signal[string] { return &s.worldEventQuerySig }

// worldIndexSignal is the revision shared by the world entity index and the
// matching detail headings.
func (s *worldState) worldIndexSignal() *ui.Signal[uint64] {
	return &s.worldIndexRev
}

// bumpWorldIndexRev refreshes the index and headings after an entity rename
// without rebuilding the editor column that holds the text input.
func (s *worldState) bumpWorldIndexRev() {
	s.worldIndexRev.Set(s.worldIndexRev.Peek() + 1)
}

// worldIndexTitle binds a card heading to live entity changes.
func (s *worldState) worldIndexTitle(value func() string) func() string {
	return func() string {
		s.worldIndexRev.Get()
		return value()
	}
}

func (s *worldState) worldBookQuerySignal() *ui.Signal[string] { return &s.worldBookQuerySig }

func worldIndexFingerprint(kind worldEntityKind, s *Session, count int) uint64 {
	h := hashAddString(uint64(fnvOffset64), string(kind))
	h = hashAddInt(h, count)
	if s == nil {
		return h
	}
	world := &s.Payload.World
	switch kind {
	case worldEntityCharacters:
		for i := range min(count, len(world.Characters)) {
			card := &world.Characters[i]
			h = hashAddString(h, card.ID)
			h = hashAddString(h, card.Name)
			h = hashAddString(h, card.Identity)
			h = hashAddInt(h, len(card.Aliases))
			for _, alias := range card.Aliases {
				h = hashAddString(h, alias)
			}
			h = hashAddInt(h, int(card.UpdatedAt.UnixNano()))
		}
	case worldEntityEvents:
		for i := range min(count, len(world.Events)) {
			ev := &world.Events[i]
			h = hashAddString(h, ev.ID)
			h = hashAddString(h, ev.Title)
			h = hashAddString(h, ev.Scene)
		}
	case worldEntityWorldbook:
		for i := range min(count, len(world.WorldbookEntries)) {
			entry := &world.WorldbookEntries[i]
			h = hashAddString(h, entry.ID)
			h = hashAddString(h, entry.Title)
			h = hashAddString(h, entry.Body)
			h = hashAddInt(h, len(entry.Keys))
			for _, key := range entry.Keys {
				h = hashAddString(h, key)
			}
		}
	}
	return h
}

func (a *App) worldCharacters(s *Session) {
	world := &s.Payload.World
	selSig := a.worldCharacterSignal()
	a.clampSignalIndex(selSig, len(world.Characters))
	narrow := isNarrow() || a.pageWidth() < 760
	pane := worldSplitPane(narrow)
	pane.Children(func() {
		a.renderWorldEntityIndex(s, worldEntityPaneSpec{
			kind:  worldEntityCharacters,
			title: "人物卡", hint: "只带上勾选的人物。", searchHint: "搜索姓名或别称",
			createPlaceholder: "新人物姓名", createAction: "新建人物", createFallback: "新人物",
			draft:       &a.newCharacterName,
			querySig:    a.worldCharQuerySignal(),
			selectedSig: selSig, setSelected: a.setWorldCharacter,
			count: len(world.Characters),
			item: func(i int) (string, string, string) {
				card := world.Characters[i]
				return card.ID, card.Name, card.Identity + "\n" + strings.Join(card.Aliases, " ")
			},
			onCreate: func(name string) {
				a.createWorldCharacter(s, name)
			},
			extraAction: func() {
				sortLabel := "按姓名"
				if a.worldCharSortByNew {
					sortLabel = "最近更新"
				}
				textAction(sortLabel).OnClick(func() {
					a.worldCharSortByNew = !a.worldCharSortByNew
					a.invalidateWorld()
				})
				textAction("分组").OnClick(func() {
					writeSignal(a, a.worldGroupOpen, true)
				})
				textAction("人物卡库").OnClick(func() {
					writeSignal(a, a.charLibraryOpen, true)
				})
			},
		})
		a.renderWorldDetailPane(selSig, a.worldRevSignal(), func(index int) {
			if index < 0 || index >= len(world.Characters) {
				a.worldEmptyState(iconUniverse, "尚未选择人物卡", "在左侧输入姓名新建人物，或从正文自动提取。", "从正文提取设定", func() {
					a.startWorldRefresh(s)
				})
				return
			}
			a.worldCharacterDetail(s, world, &world.Characters[index])
		})
	})
}

func (a *App) worldCharacterDetail(s *Session, world *models.WorldBook, card *models.CharacterCard) {
	c := ui.Current()
	moduleCard(moduleHead{Title: card.Name, TitleValue: a.worldIndexTitle(func() string { return card.Name }), Actions: func() {
		textAction("存入人物卡库").OnClick(func() {
			a.saveCharacterToLibrary(*card)
			a.invalidateWorld()
		})
		dangerAction("删除人物").OnClick(func() {
			id := card.ID
			a.confirmDelete("删除人物「"+card.Name+"」？", func() {
				a.deleteWorldCharacter(s, id)
			})
		})
	}}, func() {
		kit.TextInput(&card.Name).Label("姓名").OnChange(func() {
			s.scheduleSave(a)
			a.bumpWorldIndexRev()
		})
		a.worldArea(s, "身份", &card.Identity, 72)
		a.worldArea(s, "性格", &card.Personality, 80)
		a.worldArea(s, "说话方式", &card.Voice, 72)
	})
	moduleCard(moduleHead{Title: "动机与边界"}, func() {
		a.worldArea(s, "目标", &card.Goals, 72)
		a.worldArea(s, "边界", &card.Boundaries, 72)
	})
	moduleCard(moduleHead{Title: "记忆与关系"}, func() {
		a.worldArea(s, "个人记忆", &card.PersonalMemory, 90)
		a.worldArea(s, "关系态度", &card.RelationshipAttitudes, 72)
		if len(card.Aliases) > 0 {
			ui.Text("别名："+strings.Join(card.Aliases, "、")).Style(
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
				style.FontSize(TypeCaptionSize),
			)
		}
		if len(card.Memories) > 0 {
			ui.Text("已记录 "+strconv.Itoa(len(card.Memories))+" 条经历").Style(
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
				style.FontSize(TypeCaptionSize),
			)
		}
		a.worldCharacterGroupRow(s, world, card)
		enabled := new(card.IsEnabled())
		checkBox(enabled, "启用这张人物卡").OnChange(func() {
			card.Enabled = enabled
			s.scheduleSave(a)
			a.invalidateWorld()
		})
	})
}

func (a *App) worldCharacterGroupRow(s *Session, world *models.WorldBook, card *models.CharacterCard) {
	c := ui.Current()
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
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			style.FontSize(TypeSmallSize),
			style.Width(72),
		)
		selectedGroup := new(card.GroupID)
		selectField(selectedGroup, groupIDs, groupName, 180, ControlHeight, func() {
			if *selectedGroup == card.GroupID {
				return
			}
			card.GroupID = *selectedGroup
			s.scheduleSave(a)
			a.invalidateWorld()
		})
	})
}

// createWorldCharacter appends a new card and points the detail pane at it.
func (a *App) createWorldCharacter(s *Session, name string) {
	world := &s.Payload.World
	world.Characters = append(world.Characters, models.NewCharacterCard(name))
	a.setWorldCharacter(len(world.Characters) - 1)
}

// deleteWorldCharacter removes a character and refreshes the mounted world
// panes without rebuilding the routed page.
func (a *App) deleteWorldCharacter(s *Session, id string) bool {
	world := &s.Payload.World
	var removed bool
	world.Characters, removed = removeByID(world.Characters, id, func(c models.CharacterCard) string { return c.ID })
	if removed {
		a.setWorldCharacter(0)
		s.scheduleSave(a)
	}
	a.invalidateWorld()
	return removed
}

func (a *App) saveCharacterToLibrary(card models.CharacterCard) {
	copyCard := card
	copyCard.Aliases = slices.Clone(card.Aliases)
	copyCard.GroupID = ""
	if i := slices.IndexFunc(a.settings.CharacterLibrary, func(existing models.CharacterCard) bool {
		return existing.ID == card.ID ||
			strings.EqualFold(strings.TrimSpace(existing.Name), strings.TrimSpace(card.Name))
	}); i >= 0 {
		existing := &a.settings.CharacterLibrary[i]
		copyCard.ID = existing.ID
		*existing = copyCard
		a.scheduleSettingsSave()
		a.Toast("已更新人物卡库：" + copyCard.Name)
		return
	}
	copyCard.ID = models.NewID()
	a.settings.CharacterLibrary = append(a.settings.CharacterLibrary, copyCard)
	a.scheduleSettingsSave()
	a.Toast("已存入人物卡库：" + copyCard.Name)
}

func (a *App) charLibraryDialog(s *Session) {
	world := &s.Payload.World
	ui.Column().Style(style.Width(460), style.Gap(Space3)).Children(func() {
		a.charLibraryHeader()
		divider()
		if len(a.settings.CharacterLibrary) == 0 {
			a.charLibraryEmptyState()
			return
		}
		a.charLibraryList(s, world)
	})
}

func (a *App) charLibraryHeader() {
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
		ui.Text("人物卡库（"+strconv.Itoa(len(a.settings.CharacterLibrary))+"）").Style(
			style.FontSize(TypeBodySize),
			style.FontWeight(600),
			style.Grow(1),
		)
		textAction("关闭").OnClick(func() {
			writeSignal(a, a.charLibraryOpen, false)
		})
	})
}

func (a *App) charLibraryEmptyState() {
	c := ui.Current()
	ui.Column().Style(style.Width(style.Fill), style.Padding(Space4, 0), style.Gap(Space1)).Children(func() {
		ui.Text("人物卡库为空").Style(
			style.FontSize(TypeSmallSize),
			style.FontWeight(600),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
		)
		ui.Text("在人物卡详情点击「存入人物卡库」即可复用。").Style(
			style.FontSize(TypeCaptionSize),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
		)
	})
}

func (a *App) charLibraryList(s *Session, world *models.WorldBook) {
	ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(
		style.Width(style.Fill),
		style.MaxHeight(340),
	).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
			ui.For(a.settings.CharacterLibrary, func(entry models.CharacterCard) string { return entry.ID }, func(entry models.CharacterCard) {
				a.charLibraryEntryRow(s, world, entry)
			})
		})
	})
}

func (a *App) charLibraryEntryRow(s *Session, world *models.WorldBook, entry models.CharacterCard) {
	c := ui.Current()
	ui.Row().Style(
		style.Width(style.Fill),
		style.Padding(Space2, Space3),
		style.Gap(Space2),
		style.Radius(RadiusControl),
		style.Align(style.Center),
		deskStyle(c, func(p palette) style.Attr {
			return style.Of(
				style.Background(p.Field),
				style.BorderWidth(1),
				style.BorderColor(p.Rule),
			)
		}),
	).Children(func() {
		a.charLibraryEntryInfo(entry)
		textAction("导入本书").OnClick(func() {
			imported := entry
			imported.ID = models.NewID()
			imported.Aliases = slices.Clone(entry.Aliases)
			imported.Enabled = new(true)
			world.Characters = append(world.Characters, imported)
			a.setWorldCharacter(len(world.Characters) - 1)
			s.scheduleSave(a)
			writeSignal(a, a.charLibraryOpen, false)
			a.Toast("已导入人物：" + imported.Name)
			a.invalidateWorld()
		})
		dangerAction("移除").OnClick(func() {
			if index := slices.IndexFunc(a.settings.CharacterLibrary, func(item models.CharacterCard) bool {
				return item.ID == entry.ID
			}); index >= 0 {
				a.settings.CharacterLibrary = slices.Delete(a.settings.CharacterLibrary, index, index+1)
			}
			a.scheduleSettingsSave()
			a.invalidateDialogs()
			a.invalidateWorld()
		})
	})
}

func (a *App) charLibraryEntryInfo(entry models.CharacterCard) {
	c := ui.Current()
	ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
		ui.Text(entry.Name).Style(
			style.FontSize(TypeSmallSize),
			style.FontWeight(600),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
			style.MaxLines(1),
		)
		summary := strings.TrimSpace(entry.Identity)
		if summary == "" {
			summary = strings.TrimSpace(entry.Personality)
		}
		if summary != "" {
			ui.Text(summary).Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
				style.MaxLines(1),
			)
		}
	})
}

func (a *App) worldGroupDialog(s *Session) {
	world := &s.Payload.World
	ui.Column().Style(style.Width(420), style.Gap(Space3)).Children(func() {
		a.worldGroupDialogHeader(s, world)
		divider()
		if len(world.CharacterGroups) == 0 {
			a.worldGroupDialogEmptyState()
		} else {
			a.worldGroupDialogList(s, world)
		}
		a.worldGroupDialogFooter()
	})
}

func (a *App) worldGroupDialogHeader(s *Session, world *models.WorldBook) {
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
		ui.Text("人物分组").Style(style.FontSize(TypeBodySize), style.FontWeight(600), style.Grow(1))
		textAction("新建分组").OnClick(func() {
			world.CharacterGroups = append(world.CharacterGroups, models.CharacterGroup{
				ID: models.NewID(), Name: "新分组", Enabled: true,
			})
			s.scheduleSave(a)
			a.invalidateDialogs()
			a.invalidateWorld()
		})
	})
}

func (a *App) worldGroupDialogEmptyState() {
	c := ui.Current()
	ui.Text("还没有分组。").Style(
		style.FontSize(TypeSmallSize),
		style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
		style.Padding(Space2, 0),
	)
}

func (a *App) worldGroupDialogList(s *Session, world *models.WorldBook) {
	ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(style.Height(220)).Children(func() {
		groups := make([]*models.CharacterGroup, len(world.CharacterGroups))
		for i := range world.CharacterGroups {
			groups[i] = &world.CharacterGroups[i]
		}
		ui.Column().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
			ui.For(groups, func(group *models.CharacterGroup) string { return group.ID }, func(group *models.CharacterGroup) {
				a.worldGroupRow(s, world, group)
			})
		})
	})
}

func (a *App) worldGroupRow(s *Session, world *models.WorldBook, group *models.CharacterGroup) {
	ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Center)).Children(func() {
		kit.CompactTextInput(&group.Name).Placeholder("分组名").Style(style.Grow(1)).OnChange(func() {
			s.scheduleSave(a)
		})
		checkBox(&group.Enabled, "启用").OnChange(func() {
			s.scheduleSave(a)
			a.invalidateDialogs()
			a.invalidateWorld()
		})
		groupID := group.ID
		dangerAction("删除").OnClick(func() {
			a.deleteWorldGroup(s, world, groupID)
		})
	})
}

func (a *App) deleteWorldGroup(s *Session, world *models.WorldBook, groupID string) {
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
	s.scheduleSave(a)
	a.invalidateDialogs()
	a.invalidateWorld()
}

func (a *App) worldGroupDialogFooter() {
	ui.Row().Style(style.Width(style.Fill), style.Justify(style.End)).Children(func() {
		primaryButton("完成").OnClick(func() {
			writeSignal(a, a.worldGroupOpen, false)
			a.invalidateWorld()
		})
	})
}
