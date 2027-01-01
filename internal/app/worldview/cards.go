package worldview

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
	"frthink/internal/textutil"
)

// Area renders a labeled multiline field bound to value.
func Area(label string, value *string, height float32, onChange func()) {
	AreaField(label, value, height, true, onChange)
}

// AreaField renders a multiline field with an optional visible label while
// keeping the label as the control's accessible name.
func AreaField(label string, value *string, height float32, showLabel bool, onChange func()) {
	ctx := ui.Current()
	ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space1)).Children(func() {
		if showLabel {
			ui.Text(label).Style(
				style.FontSize(design.TypeSmallSize),
				style.LineHeight(design.TypeSmallLine),
				style.FontWeight(500),
				style.TextColor(kit.DeskColor(ctx, func(p design.Palette) style.Color { return p.InkMuted })),
			)
		}
		field := kit.TextArea(value).Label(label).Placeholder("输入"+label+"…").Style(style.Height(height), style.Overflow(style.Clip))
		if onChange != nil {
			field.OnChange(onChange)
		}
	})
}

// AreaCard renders a single multiline field inside its own card.
func AreaCard(head ModuleHead, value *string, height float32, onChange func()) {
	ModuleCard(head, func() {
		AreaField(head.Title, value, height, false, onChange)
	})
}

// CharacterDetailProps configures the character card editor.
type CharacterDetailProps struct {
	Card       *models.CharacterCard
	Groups     []models.CharacterGroup
	TitleValue *ui.Memo[string]
	Actions    CharacterActions
}

// CharacterDetail renders the character card editor form.
func CharacterDetail(p CharacterDetailProps) {
	card := p.Card
	actions := p.Actions
	aliasesDraft := strings.Join(card.Aliases, "，")
	voiceDraft := strings.Join(card.VoiceSamples, "\n")
	ModuleCard(ModuleHead{Title: card.Name, TitleValue: p.TitleValue, Actions: func() {
		kit.TextAction("存入人物卡库").OnClick(actions.SaveCharacterToLibrary)
		kit.DangerAction("删除人物").OnClick(actions.DeleteCharacter)
	}}, func() {
		kit.TextInput(&card.Name).Label("姓名").OnChange(actions.RenameCharacter)
		kit.TextInput(&aliasesDraft).Label("别名（逗号分隔）").Placeholder("输入别称，用逗号或顿号分隔…").OnChange(func() {
			card.Aliases = textutil.SplitList(aliasesDraft)
			actions.Change()
		})
		Area("身份", &card.Identity, 72, actions.Change)
		Area("性格", &card.Personality, 80, actions.Change)
		Area("说话方式", &card.Voice, 72, actions.Change)
		Area("对白示例（每行一句）", &voiceDraft, 88, func() {
			card.VoiceSamples = splitNonEmptyLines(voiceDraft)
			actions.Change()
		})
	})
	ModuleCard(ModuleHead{Title: "动机与边界"}, func() {
		Area("目标", &card.Goals, 72, actions.Change)
		Area("边界", &card.Boundaries, 72, actions.Change)
	})
	ModuleCard(ModuleHead{Title: "记忆与关系"}, func() {
		Area("个人记忆", &card.PersonalMemory, 90, actions.Change)
		Area("关系态度", &card.RelationshipAttitudes, 72, actions.Change)
		kit.TextInput(&card.SocialTendency).Label("社交倾向").Placeholder("例如：内敛谨慎 / 热情外向…").OnChange(actions.Change)
		kit.TextInput(&card.Initiative).Label("主动性").Placeholder("例如：被动回应 / 主动试探…").OnChange(actions.Change)
		kit.TextInput(&card.InitialImpression).Label("初始印象").Placeholder("角色初见时留下的印象…").OnChange(actions.Change)
		characterMemoriesSection(card, actions.Changed)
		characterGroupRow(p.Groups, card, actions.Changed)
		enabled := new(card.IsEnabled())
		kit.Checkbox(enabled, "启用这张人物卡").OnChange(func() {
			card.Enabled = enabled
			actions.Changed()
		})
	})
	characterCustomEntriesCard(card, actions.Change, actions.Changed)
}

func characterMemoriesSection(card *models.CharacterCard, onChanged func()) {
	view := characterMemoriesView{ctx: ui.Current(), card: card, onChanged: onChanged}
	contentSig := ui.NewSignal("")
	evidenceSig := ui.NewSignal("")
	ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
		ui.Text("已记录 "+strconv.Itoa(len(card.Memories))+" 条经历").Style(
			style.FontSize(design.TypeSmallSize),
			style.FontWeight(500),
			style.TextColor(kit.DeskColor(view.ctx, func(pal design.Palette) style.Color { return pal.InkMuted })),
		)
		for i := range card.Memories {
			view.renderMemory(card.Memories[i])
		}
		view.renderComposer(contentSig, evidenceSig)
	})
}

type characterMemoriesView struct {
	ctx       *ui.Context
	card      *models.CharacterCard
	onChanged func()
}

func (v characterMemoriesView) renderMemory(mem models.CharacterMemory) {
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(1)).Children(func() {
			ui.Text(mem.Content).Style(
				style.FontSize(design.TypeSmallSize),
				style.TextColor(kit.DeskColor(v.ctx, func(pal design.Palette) style.Color { return pal.Ink })),
			)
			if ev := strings.TrimSpace(mem.Evidence); ev != "" {
				ui.Text("依据："+ev).Style(
					style.FontSize(design.TypeCaptionSize),
					style.TextColor(kit.DeskColor(v.ctx, func(pal design.Palette) style.Color { return pal.InkMuted })),
				)
			}
		})
		kit.DangerAction("删除").Label("删除经历").OnClick(func() {
			v.deleteMemory(mem.ID)
		})
	})
}

func (v characterMemoriesView) deleteMemory(id string) {
	v.card.Memories = slices.DeleteFunc(v.card.Memories, func(m models.CharacterMemory) bool {
		return m.ID == id
	})
	if v.onChanged != nil {
		v.onChanged()
	}
}

func (v characterMemoriesView) renderComposer(contentSig, evidenceSig *ui.Signal[string]) {
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
		cf := ui.TextInput(contentSig).Placeholder("新增经历内容…").Label("新经历内容")
		kit.ApplyFieldSurface(cf, design.RadiusTight).Style(
			style.Grow(2),
			style.Height(design.ControlHeight),
			style.Padding(0, design.Space2),
			style.FontSize(design.TypeCaptionSize),
			kit.TextInk(),
		)
		ef := ui.TextInput(evidenceSig).Placeholder("依据/出处（可选）").Label("新经历依据")
		kit.ApplyFieldSurface(ef, design.RadiusTight).Style(
			style.Grow(1),
			style.Height(design.ControlHeight),
			style.Padding(0, design.Space2),
			style.FontSize(design.TypeCaptionSize),
			kit.TextInk(),
		)
		kit.QuietButton("添加经历").OnClick(func() {
			v.addMemory(contentSig, evidenceSig)
		})
	})
}

func (v characterMemoriesView) addMemory(contentSig, evidenceSig *ui.Signal[string]) {
	content := strings.TrimSpace(contentSig.Peek())
	if content == "" {
		return
	}
	v.card.Memories = append(v.card.Memories, models.CharacterMemory{
		ID:        models.NewID(),
		Content:   content,
		Evidence:  strings.TrimSpace(evidenceSig.Peek()),
		CreatedAt: time.Now().UnixMilli(),
	})
	contentSig.Set("")
	evidenceSig.Set("")
	if v.onChanged != nil {
		v.onChanged()
	}
}

func characterCustomEntriesCard(card *models.CharacterCard, onChange, onChanged func()) {
	view := customEntriesView{ctx: ui.Current(), card: card, onChange: onChange, onChanged: onChanged}
	ModuleCard(
		ModuleHead{Title: "自定义词条", Hint: "记录补充设定或抽取的专有信息。", Actions: view.renderAddAction},
		view.renderBody,
	)
}

type customEntriesView struct {
	ctx       *ui.Context
	card      *models.CharacterCard
	onChange  func()
	onChanged func()
}

func (v customEntriesView) renderAddAction() {
	kit.TextAction("添加词条").OnClick(func() {
		v.card.CustomEntries = append(v.card.CustomEntries, models.CharacterCardCustomEntry{
			ID: models.NewID(),
		})
		v.notifyChanged()
	})
}

func (v customEntriesView) renderBody() {
	if len(v.card.CustomEntries) == 0 {
		ui.Text("暂无自定义词条。").Style(
			style.FontSize(design.TypeCaptionSize),
			style.TextColor(kit.DeskColor(v.ctx, func(pal design.Palette) style.Color { return pal.InkMuted })),
		)
		return
	}
	entries := make([]*models.CharacterCardCustomEntry, len(v.card.CustomEntries))
	for i := range v.card.CustomEntries {
		entries[i] = &v.card.CustomEntries[i]
	}
	ui.For(entries, func(entry *models.CharacterCardCustomEntry) string { return entry.ID }, func(entry *models.CharacterCardCustomEntry) {
		v.renderEntry(entry)
	})
}

func (v customEntriesView) renderEntry(entry *models.CharacterCardCustomEntry) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space1)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
			kit.CompactTextInput(&entry.Title).Label("词条标题").Placeholder("词条标题").Style(style.Grow(1)).OnChange(func() {
				v.notifyChange()
			})
			entryID := entry.ID
			kit.DangerAction("删除").Label("删除词条").OnClick(func() {
				v.deleteEntry(entryID)
			})
		})
		AreaField("词条内容", &entry.Body, 64, false, v.onChange)
	})
}

func (v customEntriesView) deleteEntry(id string) {
	v.card.CustomEntries = slices.DeleteFunc(v.card.CustomEntries, func(e models.CharacterCardCustomEntry) bool {
		return e.ID == id
	})
	v.notifyChanged()
}

func (v customEntriesView) notifyChange() {
	if v.onChange != nil {
		v.onChange()
	}
}

func (v customEntriesView) notifyChanged() {
	if v.onChanged != nil {
		v.onChanged()
	}
}

func splitNonEmptyLines(text string) []string {
	out := make([]string, 0)
	for line := range strings.Lines(text) {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func characterGroupRow(groups []models.CharacterGroup, card *models.CharacterCard, onChanged func()) {
	ctx := ui.Current()
	groupIDs := make([]string, 0, 1+len(groups))
	groupIDs = append(groupIDs, "")
	groupName := func(id string) string {
		if id == "" {
			return "未分组"
		}
		if i := slices.IndexFunc(groups, func(group models.CharacterGroup) bool {
			return group.ID == id
		}); i >= 0 {
			return groups[i].Name
		}
		return "未分组"
	}
	for _, g := range groups {
		groupIDs = append(groupIDs, g.ID)
	}
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
		ui.Text("所属分组").Style(
			style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkMuted })),
			style.FontSize(design.TypeSmallSize),
			style.Width(72),
		)
		selectedGroup := new(card.GroupID)
		kit.SelectField(selectedGroup, groupIDs, groupName, 180, design.ControlHeight, func() {
			if *selectedGroup == card.GroupID {
				return
			}
			card.GroupID = *selectedGroup
			if onChanged != nil {
				onChanged()
			}
		})
	})
}

// EventDetailProps configures the event card editor.
type EventDetailProps struct {
	Event      *models.EventCard
	TitleValue *ui.Memo[string]
	Actions    EventActions
}

// EventDetail renders the event card editor form.
func EventDetail(p EventDetailProps) {
	ctx := ui.Current()
	ev := p.Event
	actions := p.Actions
	ModuleCard(ModuleHead{Title: ev.Title, TitleValue: p.TitleValue, Actions: func() {
		kit.TextAction("从正文归纳").OnClick(func() {
			actions.ExtractFromDocument(MaterialPlot)
		})
		kit.DangerAction("删除事件").OnClick(actions.DeleteEvent)
	}}, func() {
		kit.TextInput(&ev.Title).Label("标题").OnChange(actions.RenameEvent)
		Area("场景", &ev.Scene, 80, actions.Change)
	})
	ModuleCard(ModuleHead{Title: "前因后果"}, func() {
		Area("起因", &ev.Cause, 72, actions.Change)
		Area("发展", &ev.Development, 100, actions.Change)
		Area("结果", &ev.Consequence, 80, actions.Change)
		if len(ev.Characters) > 0 {
			ui.Text("涉及人物："+strings.Join(ev.Characters, "、")).Style(
				style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkMuted })),
				style.FontSize(design.TypeCaptionSize),
			)
		}
	})
}

// RoleplayTriggerOption is one selectable character or location for venue triggers.
type RoleplayTriggerOption struct {
	ID   string
	Name string
}

// EntryDetailProps configures the worldbook entry editor.
type EntryDetailProps struct {
	Entry      *models.WorldbookEntry
	KeysDraft  *string
	Characters []models.CharacterCard
	Locations  []RoleplayTriggerOption
	TitleValue *ui.Memo[string]
	Actions    EntryActions
}

// EntryDetail renders the worldbook entry editor form.
func EntryDetail(p EntryDetailProps) {
	entry := p.Entry
	keysDraft := p.KeysDraft
	if keysDraft == nil {
		keysDraft = new(string)
	}
	entryContentCard(p, entry)
	entryTriggerCard(p, entry, keysDraft)
}

func entryContentCard(p EntryDetailProps, entry *models.WorldbookEntry) {
	ModuleCard(ModuleHead{Title: entry.Title, TitleValue: p.TitleValue, Actions: func() {
		kit.DangerAction("删除条目").OnClick(p.Actions.DeleteEntry)
	}}, func() {
		kit.TextInput(&entry.Title).Label("标题").OnChange(p.Actions.RenameEntry)
		Area("内容", &entry.Body, 160, p.Actions.Change)
	})
}

func entryTriggerCard(p EntryDetailProps, entry *models.WorldbookEntry, keysDraft *string) {
	ctx := ui.Current()
	ModuleCard(ModuleHead{Title: "触发"}, func() {
		entryActivationModeRow(ctx, p.Actions, entry)
		if entry.ResolvedActivationMode() == models.WorldbookKeyword {
			kit.TextInput(keysDraft).Label("关键词（逗号分隔）").OnChange(func() {
				entry.Keys = textutil.SplitList(*keysDraft)
				p.Actions.Change()
			})
		}
		kit.Checkbox(&entry.Enabled, "启用这条世界书").OnChange(p.Actions.Change)
		entryRoleplayTriggerCollapsible(entry, p.Characters, p.Locations, p.Actions.Change)
	})
}

func entryActivationModeRow(ctx *ui.Context, actions EntryActions, entry *models.WorldbookEntry) {
	mode := "常量"
	if entry.ResolvedActivationMode() == models.WorldbookKeyword {
		mode = "关键词"
	}
	ui.Row().Style(style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
		ui.Text("触发方式").Style(
			style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkMuted })),
			style.Width(72),
		)
		kit.SelectField(&mode, []string{"常量", "关键词"}, func(option string) string { return option }, 140, design.ControlHeight, func() {
			value := models.WorldbookConstant
			if mode == "关键词" {
				value = models.WorldbookKeyword
			}
			if entry.ResolvedActivationMode() == value {
				return
			}
			entry.ActivationMode = &value
			actions.Changed()
		})
	})
}

// StyleProps configures the template and rules section.
type StyleProps struct {
	World        *models.WorldBook
	Wide         bool
	ContentWidth float32

	RulesActive bool
	RulesStatus string
	TaskActive  *ui.Signal[bool]
	Actions     StyleActions
}

// StyleSection renders the long-term rules card, imitation template and style
// notes cards.
func StyleSection(p StyleProps) {
	ctx := ui.Current()
	world := p.World
	ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(kit.FillScrollStyle).Children(func() {
		ui.Column().Style(
			style.Padding(design.Space4, 0, design.Space6, 0),
			style.Gap(design.Space4),
			style.Width(p.ContentWidth),
			style.AlignSelf(style.Center),
		).Children(func() {
			styleRulesCard(p, ctx, world)
			styleNotesCards(p, world)
		})
	})
}

func styleRulesCard(p StyleProps, ctx *ui.Context, world *models.WorldBook) {
	ModuleCard(ModuleHead{Title: "长期规则", Hint: "可由近期对话归纳更新。", Actions: func() {
		if p.RulesActive {
			kit.TextAction("停止").OnClick(p.Actions.StopRules)
		} else {
			kit.TextAction("从最近对话归纳规则").OnClick(p.Actions.UpdateRules)
		}
	}}, func() {
		AreaField("长期规则", &world.LongTermRules, 180, false, p.Actions.Change)
		if p.RulesStatus == "" {
			return
		}
		ui.Text(p.RulesStatus).Style(
			style.FontSize(design.TypeCaptionSize),
			style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkMuted })),
			style.MaxLines(2),
		)
	})
}

func styleNotesCards(p StyleProps, world *models.WorldBook) {
	actions := func() {
		ui.Show(func() bool {
			return p.TaskActive == nil || !p.TaskActive.Get()
		}, func() {
			kit.TextAction("从正文提炼").OnClick(func() {
				p.Actions.ExtractFromDocument(MaterialStyle)
			})
		})
	}
	if p.Wide {
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space4), style.Align(style.Stretch)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				AreaCard(ModuleHead{Title: "仿写模板", Hint: "贴一段范文，让文风贴近它。"}, &world.StyleTemplate, 180, p.Actions.Change)
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				AreaCard(ModuleHead{Title: "文风笔记", Hint: "可从正文提炼更新。", Actions: actions}, &world.StyleNotes, 180, p.Actions.Change)
			})
		})
		return
	}
	AreaCard(ModuleHead{Title: "仿写模板", Hint: "贴一段范文，让文风贴近它。"}, &world.StyleTemplate, 180, p.Actions.Change)
	AreaCard(ModuleHead{Title: "文风笔记", Hint: "可从正文提炼更新。", Actions: actions}, &world.StyleNotes, 140, p.Actions.Change)
}
