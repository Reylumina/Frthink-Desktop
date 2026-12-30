package app

import (
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/app/worldview"
	"frthink/internal/core/models"
	"frthink/internal/kit"
)

type worldEntityKind string

const (
	worldEntityCharacters worldEntityKind = "characters"
	worldEntityEvents     worldEntityKind = "events"
	worldEntityWorldbook  worldEntityKind = "worldbook"
)

type worldEntityPaneSpec struct {
	title, hint, searchHint         string
	createPlaceholder, createAction string
	createFallback                  string
	draft                           *string
	querySig                        *ui.Signal[string]
	selectedSig                     *ui.Signal[int]
	setSelected                     func(int)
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
	worldview.IndexPane(worldview.IndexPaneProps{
		Title:             spec.title,
		Hint:              spec.hint,
		Actions:           spec.extraAction,
		QuerySig:          spec.querySig,
		SearchPlaceholder: spec.searchHint,
		IndexRev:          c.worldIndexSignal(),
		Selected:          spec.selectedSig,
		Items:             func(_ string) []int { return c.worldIndexMemo.Peek() },
		Item:              spec.item,
		OnSelect: func(idx int) {
			if spec.setSelected != nil {
				spec.setSelected(idx)
			}
			if spec.onSelect != nil {
				spec.onSelect(idx)
			}
		},
		CreateDraft:       spec.draft,
		CreatePlaceholder: spec.createPlaceholder,
		CreateAction:      spec.createAction,
		CreateFallback:    spec.createFallback,
		OnCreate: func(name string) {
			spec.onCreate(name)
			s.scheduleSave(c.app)
			c.invalidateWorld()
		},
		OnChanged:  c.invalidateWorld,
		Narrow:     isNarrow() || c.app.pageWidth() < 760,
		IndexWidth: c.app.indexWidth(),
	})
}

func (c *worldController) worldCharacters(s *Session) {
	world := &s.Payload.World
	selSig := c.worldCharacterSignal()
	c.clampSignalIndex(selSig, len(world.Characters))
	narrow := isNarrow() || c.app.pageWidth() < 760
	worldview.SplitPane(narrow).Children(func() {
		c.renderWorldEntityIndex(s, worldEntityPaneSpec{
			title: "人物卡", hint: "只带上勾选的人物。", searchHint: "搜索姓名或别称",
			createPlaceholder: "新人物姓名", createAction: "新建人物", createFallback: "新人物",
			draft:       &c.newCharacterName,
			querySig:    c.worldCharQuerySignal(),
			selectedSig: selSig, setSelected: c.setWorldCharacter,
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
				kit.TextAction(sortLabel).OnClick(func() {
					c.worldCharSortByNew = !c.worldCharSortByNew
					writeWorldSignal(c, &c.worldCharSortSig, c.worldCharSortByNew)
					c.invalidateWorld()
				})
				kit.TextAction("分组").OnClick(func() {
					writeWorldSignal(c, c.worldGroupOpen, true)
				})
				kit.TextAction("人物卡库").OnClick(func() {
					writeWorldSignal(c, c.charLibraryOpen, true)
				})
			},
		})
		worldview.DetailPane(selSig, c.worldRevSignal(), c.app.detailWidth(), func(index int) {
			if index < 0 || index >= len(world.Characters) {
				worldview.EmptyState(kit.IconUniverse, "尚未选择人物卡", "在左侧输入姓名新建人物，或从正文自动提取。", "从正文提取设定", func() {
					c.startWorldRefresh(s)
				})
				return
			}
			card := &world.Characters[index]
			worldview.CharacterDetail(worldview.CharacterDetailProps{
				Card:       card,
				Groups:     world.CharacterGroups,
				TitleValue: c.worldIndexTitle(func() string { return card.Name }),
				OnChange:   func() { s.scheduleSave(c.app) },
				OnRename: func() {
					s.scheduleSave(c.app)
					c.bumpWorldIndexRev()
				},
				OnChanged: func() {
					s.scheduleSave(c.app)
					c.invalidateWorld()
				},
				OnSaveToLibrary: func() {
					c.saveCharacterToLibrary(*card)
					c.invalidateWorld()
				},
				OnDelete: func() {
					id := card.ID
					c.app.confirm.confirmDelete("删除人物「"+card.Name+"」？", func() {
						c.deleteWorldCharacter(s, id)
					})
				},
			})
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
	ui.Dynamic(func() {
		c.worldRevSignal().Get()
		world := &s.Payload.World
		ui.Column().Style(style.Width(460), style.Gap(Space3)).Children(func() {
			c.charLibraryHeader()
			kit.HairlineRule()
			if len(c.app.settings.CharacterLibrary) == 0 {
				c.charLibraryEmptyState()
				return
			}
			c.charLibraryList(s, world)
		})
	})
}

func (c *worldController) charLibraryHeader() {
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
		ui.Text("人物卡库（"+strconv.Itoa(len(c.app.settings.CharacterLibrary))+"）").Style(
			style.FontSize(TypeBodySize),
			style.FontWeight(600),
			style.Grow(1),
		)
		kit.TextAction("关闭").OnClick(func() {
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
			style.TextColor(kit.DeskColor(ctx, func(p palette) style.Color { return p.Ink })),
		)
		ui.Text("在人物卡详情点击「存入人物卡库」即可复用。").Style(
			style.FontSize(TypeCaptionSize),
			style.TextColor(kit.DeskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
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
		kit.DeskStyle(ctx, func(p palette) style.Attr {
			return style.Of(
				style.Background(p.Field),
				style.BorderWidth(1),
				style.BorderColor(p.Rule),
			)
		}),
	).Children(func() {
		c.charLibraryEntryInfo(entry)
		kit.TextAction("导入本书").OnClick(func() {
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
		kit.DangerAction("移除").OnClick(func() {
			settings := &c.app.settings
			if index := slices.IndexFunc(settings.CharacterLibrary, func(item models.CharacterCard) bool {
				return item.ID == entry.ID
			}); index >= 0 {
				settings.CharacterLibrary = slices.Delete(settings.CharacterLibrary, index, index+1)
			}
			c.app.scheduleSettingsSave()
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
			style.TextColor(kit.DeskColor(ctx, func(p palette) style.Color { return p.Ink })),
			style.MaxLines(1),
		)
		summary := strings.TrimSpace(entry.Identity)
		if summary == "" {
			summary = strings.TrimSpace(entry.Personality)
		}
		if summary != "" {
			ui.Text(summary).Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(kit.DeskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
				style.MaxLines(1),
			)
		}
	})
}

func (c *worldController) worldGroupDialog(s *Session) {
	ui.Dynamic(func() {
		c.worldRevSignal().Get()
		world := &s.Payload.World
		ui.Column().Style(style.Width(420), style.Gap(Space3)).Children(func() {
			c.worldGroupDialogHeader(s, world)
			kit.HairlineRule()
			if len(world.CharacterGroups) == 0 {
				c.worldGroupDialogEmptyState()
			} else {
				c.worldGroupDialogList(s, world)
			}
			c.worldGroupDialogFooter()
		})
	})
}

func (c *worldController) worldGroupDialogHeader(s *Session, world *models.WorldBook) {
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
		ui.Text("人物分组").Style(style.FontSize(TypeBodySize), style.FontWeight(600), style.Grow(1))
		kit.TextAction("新建分组").OnClick(func() {
			world.CharacterGroups = append(world.CharacterGroups, models.CharacterGroup{
				ID: models.NewID(), Name: "新分组", Enabled: true,
			})
			s.scheduleSave(c.app)
			c.invalidateWorld()
		})
	})
}

func (c *worldController) worldGroupDialogEmptyState() {
	ctx := ui.Current()
	ui.Text("还没有分组。").Style(
		style.FontSize(TypeSmallSize),
		style.TextColor(kit.DeskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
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
		kit.Checkbox(&group.Enabled, "启用").OnChange(func() {
			s.scheduleSave(c.app)
			c.invalidateWorld()
		})
		groupID := group.ID
		kit.DangerAction("删除").OnClick(func() {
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
	c.invalidateWorld()
}

func (c *worldController) worldGroupDialogFooter() {
	ui.Row().Style(style.Width(style.Fill), style.Justify(style.End)).Children(func() {
		kit.PrimaryButton("完成").OnClick(func() {
			writeWorldSignal(c, c.worldGroupOpen, false)
			c.invalidateWorld()
		})
	})
}
