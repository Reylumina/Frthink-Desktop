package app

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/app/worldview"
	"frthink/internal/core/models"
	"frthink/internal/core/workflow"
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
	kind                            worldEntityKind
}

func filterWorldEntities(s *Session, kind worldEntityKind, queryText string, sortByNew bool) []int {
	if s == nil {
		return nil
	}
	world := &s.Payload.World
	count := worldEntityCount(world, kind)
	filtered := make([]int, 0, count)
	for i := range count {
		filtered = append(filtered, i)
	}
	if q := strings.ToLower(strings.TrimSpace(queryText)); q != "" {
		filtered = slices.DeleteFunc(filtered, func(i int) bool {
			return !strings.Contains(strings.ToLower(worldEntitySearchText(world, kind, i)), q)
		})
	}
	if kind == worldEntityCharacters {
		sortWorldCharacterIndex(world, filtered, sortByNew)
	}
	return filtered
}

func worldEntityCount(world *models.WorldBook, kind worldEntityKind) int {
	switch kind {
	case worldEntityCharacters:
		return len(world.Characters)
	case worldEntityEvents:
		return len(world.Events)
	case worldEntityWorldbook:
		return len(world.WorldbookEntries)
	default:
		return 0
	}
}

func worldEntitySearchText(world *models.WorldBook, kind worldEntityKind, index int) string {
	switch kind {
	case worldEntityCharacters:
		return world.Characters[index].Name + "\n" + world.Characters[index].Identity + "\n" + strings.Join(world.Characters[index].Aliases, " ")
	case worldEntityEvents:
		event := &world.Events[index]
		return event.Title + "\n" + event.Scene
	case worldEntityWorldbook:
		entry := &world.WorldbookEntries[index]
		return entry.Title + "\n" + entry.Body + "\n" + strings.Join(entry.Keys, " ")
	default:
		return ""
	}
}

func sortWorldCharacterIndex(world *models.WorldBook, indices []int, sortByNew bool) {
	if sortByNew {
		slices.SortStableFunc(indices, func(i, j int) int {
			return world.Characters[j].UpdatedAt.Compare(world.Characters[i].UpdatedAt.Time)
		})
		return
	}
	slices.SortStableFunc(indices, func(i, j int) int {
		return strings.Compare(world.Characters[i].Name, world.Characters[j].Name)
	})
}

func (c *worldController) renderWorldEntityIndex(spec worldEntityPaneSpec) {
	entries := ui.NewMemoFunc(func() []worldview.IndexEntry {
		indices := c.worldIndexMemo.Get()
		s := c.app.session
		if s == nil {
			return nil
		}
		world := &s.Payload.World
		out := make([]worldview.IndexEntry, 0, len(indices))
		for _, index := range indices {
			out = append(out, worldEntityIndexEntry(world, spec.kind, index))
		}
		return out
	}, slices.Equal)
	worldview.IndexPane(worldview.IndexPaneProps{
		Title:             spec.title,
		Hint:              spec.hint,
		Actions:           c,
		QuerySig:          spec.querySig,
		SearchPlaceholder: spec.searchHint,
		Selected:          spec.selectedSig,
		Entries:           entries,
		CreateDraft:       spec.draft,
		CreatePlaceholder: spec.createPlaceholder,
		CreateAction:      spec.createAction,
		CreateFallback:    spec.createFallback,
		Narrow:            isNarrow() || c.app.pageWidth() < 760,
		IndexWidth:        c.app.indexWidth(),
	})
}

func (c *worldController) RenderIndexActions() {
	switch c.worldSectionMemo.Peek() {
	case "人物卡":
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
	case "事件卡":
		kit.TextAction("从正文归纳").OnClick(func() {
			c.ExtractFromDocument(worldview.MaterialPlot)
		})
	}
}

func (c *worldController) SelectEntity(index int) {
	switch c.worldSectionMemo.Peek() {
	case "人物卡":
		c.setWorldCharacter(index)
	case "事件卡":
		c.setWorldEvent(index)
	case "世界书":
		c.setWorldWorldbook(index)
		s := c.app.session
		if s != nil && index >= 0 && index < len(s.Payload.World.WorldbookEntries) {
			c.syncWorldKeys(s.Payload.World.WorldbookEntries[index])
		}
	}
}

func (c *worldController) CreateEntity(name string) {
	s := c.app.session
	if s == nil {
		return
	}
	world := &s.Payload.World
	switch c.worldSectionMemo.Peek() {
	case "人物卡":
		c.createWorldCharacter(s, name)
	case "事件卡":
		world.Events = append(world.Events, models.NewEventCard(name))
		c.setWorldEvent(len(world.Events) - 1)
	case "世界书":
		world.WorldbookEntries = append(world.WorldbookEntries, models.WorldbookEntry{
			ID: models.NewID(), Title: name, Enabled: true, UpdatedAt: models.Now(),
		})
		c.setWorldWorldbook(len(world.WorldbookEntries) - 1)
		c.syncWorldKeys(world.WorldbookEntries[len(world.WorldbookEntries)-1])
	default:
		return
	}
	c.Change()
	c.invalidateWorld()
}

func (c *worldController) worldCharacters(s *Session) {
	world := &s.Payload.World
	selSig := c.worldCharacterSignal()
	c.clampSignalIndex(selSig, len(world.Characters))
	narrow := isNarrow() || c.app.pageWidth() < 760
	worldview.SplitPane(narrow).Children(func() {
		c.renderWorldEntityIndex(worldEntityPaneSpec{
			title: "人物卡", hint: "只带上勾选的人物。", searchHint: "搜索姓名或别称",
			createPlaceholder: "新人物姓名", createAction: "新建人物", createFallback: "新人物",
			draft:       &c.newCharacterName,
			querySig:    c.worldCharQuerySignal(),
			selectedSig: selSig,
			kind:        worldEntityCharacters,
		})
		worldview.DetailPane(selSig, c.worldRevSignal(), c.app.detailWidth(), func(index int) {
			if index < 0 || index >= len(world.Characters) {
				worldview.EmptyState(kit.IconUniverse, "尚未选择人物卡", "在左侧输入姓名新建人物，或从正文自动提取。", "从正文提取设定", c.RefreshWorld)
				return
			}
			card := &world.Characters[index]
			worldview.CharacterDetail(worldview.CharacterDetailProps{
				Card:       card,
				Groups:     world.CharacterGroups,
				TitleValue: c.worldCharacterTitle,
				Actions:    c,
			})
		})
	})
}

func (c *worldController) RenameCharacter() {
	c.Change()
	c.bumpWorldIndexRev()
}

func (c *worldController) SaveCharacterToLibrary() {
	s := c.app.session
	if s == nil {
		return
	}
	index := c.worldCharacterSignal().Peek()
	if index < 0 || index >= len(s.Payload.World.Characters) {
		return
	}
	c.saveCharacterToLibrary(s.Payload.World.Characters[index])
	c.invalidateWorld()
}

func (c *worldController) DeleteCharacter() {
	s := c.app.session
	if s == nil {
		return
	}
	index := c.worldCharacterSignal().Peek()
	if index < 0 || index >= len(s.Payload.World.Characters) {
		return
	}
	card := s.Payload.World.Characters[index]
	c.app.confirm.confirmDelete("删除人物「"+card.Name+"」？", func() {
		c.deleteWorldCharacter(s, card.ID)
	})
}

func (c *worldController) RenameEvent() {
	c.Change()
	c.bumpWorldIndexRev()
}

func (c *worldController) DeleteEvent() {
	s := c.app.session
	if s == nil {
		return
	}
	world := &s.Payload.World
	index := c.worldEventSignal().Peek()
	if index < 0 || index >= len(world.Events) {
		return
	}
	event := world.Events[index]
	c.app.confirm.confirmDelete("删除事件「"+event.Title+"」？", func() {
		var removed bool
		world.Events, removed = removeByID(world.Events, event.ID, func(e models.EventCard) string { return e.ID })
		if removed {
			c.setWorldEvent(0)
			s.scheduleSave(c.app)
		}
		c.invalidateWorld()
	})
}

func (c *worldController) RenameEntry() {
	c.Change()
	c.bumpWorldIndexRev()
}

func (c *worldController) DeleteEntry() {
	s := c.app.session
	if s == nil {
		return
	}
	world := &s.Payload.World
	index := c.worldWorldbookSignal().Peek()
	if index < 0 || index >= len(world.WorldbookEntries) {
		return
	}
	entry := world.WorldbookEntries[index]
	c.app.confirm.confirmDelete("删除条目「"+entry.Title+"」？", func() {
		var removed bool
		world.WorldbookEntries, removed = removeByID(world.WorldbookEntries, entry.ID, func(e models.WorldbookEntry) string { return e.ID })
		if removed {
			c.setWorldWorldbook(0)
			s.scheduleSave(c.app)
		}
		c.invalidateWorld()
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

func (c *worldController) worldEvents(s *Session) {
	world := &s.Payload.World
	selSig := c.worldEventSignal()
	c.clampSignalIndex(selSig, len(world.Events))
	narrow := isNarrow() || c.app.pageWidth() < 760
	worldview.SplitPane(narrow).Children(func() {
		c.renderWorldEntityIndex(worldEntityPaneSpec{
			title: "事件卡", hint: "事件会按顺序接进大纲。", searchHint: "搜索事件或人物",
			createPlaceholder: "新事件标题", createAction: "新建事件", createFallback: "新事件",
			draft:       &c.newEventTitle,
			querySig:    c.worldEventQuerySignal(),
			selectedSig: selSig,
			kind:        worldEntityEvents,
		})
		worldview.DetailPane(selSig, c.worldRevSignal(), c.app.detailWidth(), func(index int) {
			if index < 0 || index >= len(world.Events) {
				worldview.EmptyState(kit.IconSpark, "尚未选择事件卡", "在左侧输入标题新建事件，或使用重型蒸馏从正文抽取。", "重型蒸馏", c.StartHeavyDistill)
				return
			}
			ev := &world.Events[index]
			worldview.EventDetail(worldview.EventDetailProps{
				Event:      ev,
				TitleValue: c.worldEventTitle,
				Actions:    c,
			})
		})
	})
}

func (c *worldController) worldEntries(s *Session) {
	world := &s.Payload.World
	selSig := c.worldWorldbookSignal()
	c.clampSignalIndex(selSig, len(world.WorldbookEntries))
	narrow := isNarrow() || c.app.pageWidth() < 760
	worldview.SplitPane(narrow).Children(func() {
		c.renderWorldEntityIndex(worldEntityPaneSpec{
			title: "世界书", hint: "常驻条目每轮带上，关键词条目在正文出现时触发。",
			searchHint:        "搜索世界书",
			createPlaceholder: "新条目标题", createAction: "新建条目", createFallback: "新条目",
			draft:       &c.newWorldbookTitle,
			querySig:    c.worldBookQuerySignal(),
			selectedSig: selSig,
			kind:        worldEntityWorldbook,
		})
		worldview.DetailPane(selSig, c.worldRevSignal(), c.app.detailWidth(), func(index int) {
			if index < 0 || index >= len(world.WorldbookEntries) {
				worldview.EmptyState(kit.IconBookPages, "尚未选择世界书条目", "在左侧输入标题新建条目，记录可跨场景复用的设定。", "", nil)
				return
			}
			entry := &world.WorldbookEntries[index]
			if c.worldKeysFor != entry.ID {
				c.syncWorldKeys(*entry)
			}
			worldview.EntryDetail(worldview.EntryDetailProps{
				Entry:      entry,
				KeysDraft:  &c.worldKeysDraft,
				Characters: s.Payload.World.Characters,
				Locations:  c.roleplayTriggerLocations(s),
				TitleValue: c.worldWorldbookTitle,
				Actions:    c,
			})
		})
	})
}

func materialSuccessMessage(job materialExtractJob, res workflow.MaterialExtractResult) string {
	if job.spec.mode == workflow.MaterialExtractImitation {
		return fmt.Sprintf("%s完成：新增 %d 条文风规则（跳过 %d 段）", job.spec.label, res.AddedRules, res.Skipped)
	}
	return fmt.Sprintf("%s完成：新增 %d 条事件卡（跳过 %d 段）", job.spec.label, res.AddedEvents, res.Skipped)
}

func reviewApplyMessage(label string, patch models.VerifiedPatch, characters, events int) string {
	msg := fmt.Sprintf("%s完成：新增 %d 人物、%d 事件", label, characters, events)
	if patch.Imitation != nil && patch.Imitation.QuoteRatio > 0 {
		msg += fmt.Sprintf("（对白占比 %.1f%%）", patch.Imitation.QuoteRatio*100)
	}
	return msg
}

func (c *worldController) worldHistory(s *Session) {
	worldview.HistorySection(worldview.HistoryProps{
		Versions:     s.Payload.WorldVersions,
		ContentWidth: c.app.contentWidth(),
		Actions:      c,
	})
}

func (c *worldController) RestoreWorldVersion(id string) {
	s := c.app.session
	if s == nil {
		return
	}
	target, label, found := findWorldVersion(s.Payload.WorldVersions, id)
	if !found {
		c.app.Toast("未找到该历史版本")
		return
	}
	s.Payload.PushWorldVersion("回滚前自动保存")
	if !s.Payload.RestoreWorldVersion(id) {
		s.Payload.World = target
		s.Payload.World.Normalize()
	}
	s.SaveNow(c.app)
	c.app.Toast("已回滚世界书到「" + label + "」")
	c.invalidateWorld()
}

func findWorldVersion(versions []models.WorldVersionSnapshot, id string) (models.WorldBook, string, bool) {
	label := "历史世界版本"
	for i := range versions {
		if versions[i].ID != id {
			continue
		}
		if trimmed := strings.TrimSpace(versions[i].Label); trimmed != "" {
			label = trimmed
		}
		return versions[i].World.Clone(), label, true
	}
	return models.WorldBook{}, label, false
}

func (c *worldController) roleplayTriggerLocations(s *Session) []worldview.RoleplayTriggerOption {
	if c.app.roleplay == nil || s == nil {
		return nil
	}
	c.app.roleplay.loadForProject(s)
	world := c.app.roleplay.archive.World
	if sess := c.app.roleplay.activeSessionPtr(); sess != nil {
		world = sess.World
	}
	out := make([]worldview.RoleplayTriggerOption, 0, len(world.Locations))
	for _, loc := range world.Locations {
		id := strings.TrimSpace(loc.ID)
		if id == "" {
			continue
		}
		name := strings.TrimSpace(loc.Name)
		if name == "" {
			name = id
		}
		out = append(out, worldview.RoleplayTriggerOption{ID: id, Name: name})
	}
	return out
}
