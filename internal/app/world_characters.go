package app

import (
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/kit"
)

type worldEntityPaneSpec struct {
	kind                                  string
	title, hint, refreshLabel, searchHint string
	createPlaceholder, createAction       string
	createFallback                        string
	query, draft                          *string
	list                                  *ui.ListState
	selected                              *int
	count                                 int
	item                                  func(index int) (id, name, detail string)
	onCreate                              func(name string)
	onSelect                              func(index int)
}

func (a *App) renderWorldEntityIndex(c *ui.Context, s *Session, p palette, spec worldEntityPaneSpec, extraAction func()) {
	q := strings.ToLower(strings.TrimSpace(*spec.query))
	key := worldIndexCacheKey{
		kind: spec.kind, query: q,
		sortByNew:   a.worldCharSortByNew && spec.kind == "characters",
		count:       spec.count,
		fingerprint: worldIndexFingerprint(spec.kind, s, spec.count),
	}
	var filtered []int
	if a.worldFilterValid && a.worldFilterKey == key {
		filtered = a.worldFiltered
	} else {
		filtered = make([]int, 0, spec.count)
		if q == "" {
			for i := range spec.count {
				filtered = append(filtered, i)
			}
		} else {
			for i := 0; i < spec.count; i++ {
				_, name, detail := spec.item(i)
				if strings.Contains(strings.ToLower(name+"\n"+detail), q) {
					filtered = append(filtered, i)
				}
			}
		}
		if spec.kind == "characters" {
			if key.sortByNew {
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
	}
	spec.list.Key = func(i int) any { id, _, _ := spec.item(filtered[i]); return id }
	spec.list.Label = func(i int) string { _, name, _ := spec.item(filtered[i]); return name }
	a.worldIndexPane(c, moduleHead{Title: spec.title, Hint: spec.hint, Actions: func() {
		if extraAction != nil {
			extraAction()
		}
		if spec.refreshLabel != "" && !a.worldTask.active() && textAction(c, spec.refreshLabel).Clicked() {
			a.startWorldRefresh(s)
		}
	}}, spec.query, spec.searchHint, spec.list, len(filtered), func(i int) {
		idx := filtered[i]
		_, name, detail := spec.item(idx)
		row := worldIndexRow(c, p, name, preview(detail, 28), idx == *spec.selected)
		if row.Clicked() {
			*spec.selected = idx
			if spec.onSelect != nil {
				spec.onSelect(idx)
			}
		}
	}, func() {
		a.worldCreateRow(c, spec.draft, spec.createPlaceholder, spec.createAction, spec.createFallback, func(name string) {
			spec.onCreate(name)
			s.scheduleSave(a)
		})
	})
}

func worldIndexFingerprint(kind string, s *Session, count int) uint64 {
	h := hashAddString(uint64(fnvOffset64), kind)
	h = hashAddInt(h, count)
	if s == nil {
		return h
	}
	world := &s.Payload.World
	switch kind {
	case "characters":
		for i := 0; i < count && i < len(world.Characters); i++ {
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
	case "events":
		for i := 0; i < count && i < len(world.Events); i++ {
			ev := &world.Events[i]
			h = hashAddString(h, ev.ID)
			h = hashAddString(h, ev.Title)
			h = hashAddString(h, ev.Scene)
		}
	case "worldbook":
		for i := 0; i < count && i < len(world.WorldbookEntries); i++ {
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
			kind:  "characters",
			title: "人物卡", hint: "只带上勾选的人物。", searchHint: "搜索姓名或别称",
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
		ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).Fill().MinHeight(0).Children(func() {
			ui.Column(c).Padding(Space3, Space3, Space6, Space3).Gap(Space5).Width(a.detailWidth(c)).Children(func() {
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
						id := card.ID
						a.confirmDelete("删除人物「"+card.Name+"」？", func() {
							var removed bool
							world.Characters, removed = removeByID(world.Characters, id, func(c models.CharacterCard) string { return c.ID })
							if removed {
								a.worldCharacter = 0
								s.scheduleSave(a)
							}
						})
					}
				}}, func() {
					if kit.TextInput(c, &card.Name).Label("姓名").Changed() {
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
	a.worldGroupDialog(c, s)
	a.charLibraryDialog(c, s)
}

// removeByID deletes the first element whose id matches target, returning the
// updated slice and whether an element was removed.
func removeByID[T any](items []T, target string, idOf func(T) string) ([]T, bool) {
	for i := range items {
		if idOf(items[i]) == target {
			return append(items[:i], items[i+1:]...), true
		}
	}
	return items, false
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
	kit.Dialog(c, &a.charLibraryOpen, func() {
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
					ui.Text(c, "在人物卡详情点击「存入人物卡库」即可复用。").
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
	})
}

func (a *App) worldGroupDialog(c *ui.Context, s *Session) {
	p := deskPalette(c.Theme())
	world := &s.Payload.World
	kit.Dialog(c, &a.worldGroupOpen, func() {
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
				ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).Height(220).Children(func() {
					ui.Column(c).FillWidth().Gap(Space2).Children(func() {
						removeID := ""
						for i := range world.CharacterGroups {
							group := &world.CharacterGroups[i]
							ui.Row(c).FillWidth().Gap(Space2).AlignItems(ui.Center).Children(func() {
								if kit.CompactTextInput(c, &group.Name).Placeholder("分组名").Grow(1).Changed() {
									s.scheduleSave(a)
								}
								if checkBox(c, &group.Enabled, "启用").Changed() {
									s.scheduleSave(a)
								}
								if dangerAction(c, "删除").Clicked() {
									removeID = group.ID
								}
							})
						}
						if removeID != "" {
							world.CharacterGroups, _ = removeByID(world.CharacterGroups, removeID, func(group models.CharacterGroup) string { return group.ID })
							for ci := range world.Characters {
								if world.Characters[ci].GroupID == removeID {
									world.Characters[ci].GroupID = ""
								}
							}
							s.scheduleSave(a)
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
	})
}
