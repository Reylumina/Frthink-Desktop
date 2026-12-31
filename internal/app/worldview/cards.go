package worldview

import (
	"slices"
	"strconv"
	"strings"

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
	Card            *models.CharacterCard
	Groups          []models.CharacterGroup
	TitleValue      func() string
	OnChange        func()
	OnRename        func()
	OnChanged       func()
	OnSaveToLibrary func()
	OnDelete        func()
}

// CharacterDetail renders the character card editor form.
func CharacterDetail(p CharacterDetailProps) {
	ctx := ui.Current()
	card := p.Card
	aliasesDraft := strings.Join(card.Aliases, "，")
	voiceDraft := strings.Join(card.VoiceSamples, "\n")
	ModuleCard(ModuleHead{Title: card.Name, TitleValue: p.TitleValue, Actions: func() {
		kit.TextAction("存入人物卡库").OnClick(func() {
			if p.OnSaveToLibrary != nil {
				p.OnSaveToLibrary()
			}
		})
		kit.DangerAction("删除人物").OnClick(func() {
			if p.OnDelete != nil {
				p.OnDelete()
			}
		})
	}}, func() {
		kit.TextInput(&card.Name).Label("姓名").OnChange(func() {
			if p.OnRename != nil {
				p.OnRename()
			}
		})
		kit.TextInput(&aliasesDraft).Label("别名（逗号分隔）").Placeholder("输入别称，用逗号或顿号分隔…").OnChange(func() {
			card.Aliases = textutil.SplitList(aliasesDraft)
			if p.OnChange != nil {
				p.OnChange()
			}
		})
		Area("身份", &card.Identity, 72, p.OnChange)
		Area("性格", &card.Personality, 80, p.OnChange)
		Area("说话方式", &card.Voice, 72, p.OnChange)
		Area("对白示例（每行一句）", &voiceDraft, 88, func() {
			card.VoiceSamples = splitNonEmptyLines(voiceDraft)
			if p.OnChange != nil {
				p.OnChange()
			}
		})
	})
	ModuleCard(ModuleHead{Title: "动机与边界"}, func() {
		Area("目标", &card.Goals, 72, p.OnChange)
		Area("边界", &card.Boundaries, 72, p.OnChange)
	})
	ModuleCard(ModuleHead{Title: "记忆与关系"}, func() {
		Area("个人记忆", &card.PersonalMemory, 90, p.OnChange)
		Area("关系态度", &card.RelationshipAttitudes, 72, p.OnChange)
		if len(card.Memories) > 0 {
			ui.Text("已记录 "+strconv.Itoa(len(card.Memories))+" 条经历").Style(
				style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkMuted })),
				style.FontSize(design.TypeCaptionSize),
			)
		}
		characterGroupRow(p.Groups, card, p.OnChanged)
		enabled := new(card.IsEnabled())
		kit.Checkbox(enabled, "启用这张人物卡").OnChange(func() {
			card.Enabled = enabled
			if p.OnChanged != nil {
				p.OnChanged()
			}
		})
	})
	characterCustomEntriesCard(card, p.OnChange, p.OnChanged)
}

func characterCustomEntriesCard(card *models.CharacterCard, onChange, onChanged func()) {
	ctx := ui.Current()
	ModuleCard(ModuleHead{Title: "自定义词条", Hint: "记录补充设定或抽取的专有信息。", Actions: func() {
		kit.TextAction("添加词条").OnClick(func() {
			card.CustomEntries = append(card.CustomEntries, models.CharacterCardCustomEntry{
				ID: models.NewID(),
			})
			if onChanged != nil {
				onChanged()
			}
		})
	}}, func() {
		if len(card.CustomEntries) == 0 {
			ui.Text("暂无自定义词条。").Style(
				style.FontSize(design.TypeCaptionSize),
				style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkMuted })),
			)
			return
		}
		entries := make([]*models.CharacterCardCustomEntry, len(card.CustomEntries))
		for i := range card.CustomEntries {
			entries[i] = &card.CustomEntries[i]
		}
		ui.For(entries, func(entry *models.CharacterCardCustomEntry) string { return entry.ID }, func(entry *models.CharacterCardCustomEntry) {
			ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space1)).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
					kit.CompactTextInput(&entry.Title).Label("词条标题").Placeholder("词条标题").Style(style.Grow(1)).OnChange(func() {
						if onChange != nil {
							onChange()
						}
					})
					entryID := entry.ID
					kit.DangerAction("删除").Label("删除词条").OnClick(func() {
						card.CustomEntries = slices.DeleteFunc(card.CustomEntries, func(e models.CharacterCardCustomEntry) bool {
							return e.ID == entryID
						})
						if onChanged != nil {
							onChanged()
						}
					})
				})
				AreaField("词条内容", &entry.Body, 64, false, onChange)
			})
		})
	})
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
	Event            *models.EventCard
	TitleValue       func() string
	OnChange         func()
	OnRename         func()
	OnExtractFromDoc func()
	OnDelete         func()
}

// EventDetail renders the event card editor form.
func EventDetail(p EventDetailProps) {
	ctx := ui.Current()
	ev := p.Event
	ModuleCard(ModuleHead{Title: ev.Title, TitleValue: p.TitleValue, Actions: func() {
		if p.OnExtractFromDoc != nil {
			kit.TextAction("从正文归纳").OnClick(p.OnExtractFromDoc)
		}
		kit.DangerAction("删除事件").OnClick(func() {
			if p.OnDelete != nil {
				p.OnDelete()
			}
		})
	}}, func() {
		kit.TextInput(&ev.Title).Label("标题").OnChange(func() {
			if p.OnRename != nil {
				p.OnRename()
			}
		})
		Area("场景", &ev.Scene, 80, p.OnChange)
	})
	ModuleCard(ModuleHead{Title: "前因后果"}, func() {
		Area("起因", &ev.Cause, 72, p.OnChange)
		Area("发展", &ev.Development, 100, p.OnChange)
		Area("结果", &ev.Consequence, 80, p.OnChange)
		if len(ev.Characters) > 0 {
			ui.Text("涉及人物："+strings.Join(ev.Characters, "、")).Style(
				style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkMuted })),
				style.FontSize(design.TypeCaptionSize),
			)
		}
	})
}

// EntryDetailProps configures the worldbook entry editor.
type EntryDetailProps struct {
	Entry      *models.WorldbookEntry
	KeysDraft  *string
	TitleValue func() string
	OnChange   func()
	OnRename   func()
	OnChanged  func()
	OnDelete   func()
}

// EntryDetail renders the worldbook entry editor form.
func EntryDetail(p EntryDetailProps) {
	ctx := ui.Current()
	entry := p.Entry
	keysDraft := p.KeysDraft
	if keysDraft == nil {
		keysDraft = new(string)
	}
	ModuleCard(ModuleHead{Title: entry.Title, TitleValue: p.TitleValue, Actions: func() {
		kit.DangerAction("删除条目").OnClick(func() {
			if p.OnDelete != nil {
				p.OnDelete()
			}
		})
	}}, func() {
		kit.TextInput(&entry.Title).Label("标题").OnChange(func() {
			if p.OnRename != nil {
				p.OnRename()
			}
		})
		Area("内容", &entry.Body, 160, p.OnChange)
	})
	ModuleCard(ModuleHead{Title: "触发"}, func() {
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
				if p.OnChanged != nil {
					p.OnChanged()
				}
			})
		})
		if entry.ResolvedActivationMode() == models.WorldbookKeyword {
			kit.TextInput(keysDraft).Label("关键词（逗号分隔）").OnChange(func() {
				entry.Keys = textutil.SplitList(*keysDraft)
				if p.OnChange != nil {
					p.OnChange()
				}
			})
		}
		kit.Checkbox(&entry.Enabled, "启用这条世界书").OnChange(func() {
			if p.OnChange != nil {
				p.OnChange()
			}
		})
		entryRoleplayTriggerCollapsible(entry, p.OnChange)
	})
}

func entryRoleplayTriggerCollapsible(entry *models.WorldbookEntry, onChange func()) {
	ctx := ui.Current()
	open := ui.NewSignal(false)
	kit.Collapsible("演绎触发设置", open, func() {
		currentMount := strings.ToUpper(strings.TrimSpace(entry.RoleplayMountMode))
		if currentMount != "TRIGGERED" && currentMount != "PROGRESSIVE" {
			currentMount = "ALWAYS"
		}
		selectedMount := new(currentMount)
		mountLabel := func(option string) string {
			switch option {
			case "TRIGGERED":
				return "场景触发"
			case "PROGRESSIVE":
				return "渐进披露"
			default:
				return "常驻"
			}
		}
		ui.Row().Style(style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
			ui.Text("挂载模式").Style(
				style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkMuted })),
				style.Width(72),
			)
			kit.SelectField(selectedMount, []string{"ALWAYS", "TRIGGERED", "PROGRESSIVE"}, mountLabel, 140, design.ControlHeight, func() {
				prev := strings.ToUpper(strings.TrimSpace(entry.RoleplayMountMode))
				if prev == "" {
					prev = "ALWAYS"
				}
				if *selectedMount == prev {
					return
				}
				entry.RoleplayMountMode = *selectedMount
				if onChange != nil {
					onChange()
				}
			})
		})
		kit.TextInput(&entry.RoleplaySummary).Label("演绎摘要").Placeholder("导演提示词优先使用的简短摘要（可选）").OnChange(func() {
			if onChange != nil {
				onChange()
			}
		})
		roleplayKeysDraft := strings.Join(entry.RoleplayKeywords, "，")
		kit.TextInput(&roleplayKeysDraft).Label("触发关键词（逗号分隔）").Placeholder("输入触发词，用逗号或顿号分隔…").OnChange(func() {
			entry.RoleplayKeywords = textutil.SplitList(roleplayKeysDraft)
			if onChange != nil {
				onChange()
			}
		})
		stickyDraft := ""
		if entry.RoleplayStickyTurns > 0 {
			stickyDraft = strconv.Itoa(entry.RoleplayStickyTurns)
		}
		probDraft := ""
		if entry.RoleplayTriggerProbability > 0 {
			probDraft = strconv.Itoa(entry.RoleplayTriggerProbability)
		}
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space4), style.Wrap(true), style.Align(style.Center)).Children(func() {
			ui.Row().Style(style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
				ui.Text("粘滞回合").Style(
					style.FontSize(design.TypeSmallSize),
					style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkMuted })),
				)
				kit.CompactTextInput(&stickyDraft).Label("粘滞回合").Placeholder("0").Style(style.Width(72)).OnChange(func() {
					trimmed := strings.TrimSpace(stickyDraft)
					next := 0
					if trimmed != "" {
						v, err := strconv.Atoi(trimmed)
						if err != nil || v < 0 {
							return
						}
						next = v
					}
					if entry.RoleplayStickyTurns == next {
						return
					}
					entry.RoleplayStickyTurns = next
					if onChange != nil {
						onChange()
					}
				})
			})
			ui.Row().Style(style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
				ui.Text("触发概率 %").Style(
					style.FontSize(design.TypeSmallSize),
					style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkMuted })),
				)
				kit.CompactTextInput(&probDraft).Label("触发概率 %").Placeholder("0–100").Style(style.Width(72)).OnChange(func() {
					trimmed := strings.TrimSpace(probDraft)
					next := 0
					if trimmed != "" {
						v, err := strconv.Atoi(trimmed)
						if err != nil {
							return
						}
						next = max(0, min(100, v))
					}
					if entry.RoleplayTriggerProbability == next {
						return
					}
					entry.RoleplayTriggerProbability = next
					if onChange != nil {
						onChange()
					}
				})
			})
		})
	})
}

// StyleProps configures the template and rules section.
type StyleProps struct {
	World        *models.WorldBook
	Wide         bool
	ContentWidth float32

	RulesActive      bool
	RulesStatus      string
	TaskActive       *ui.Signal[bool]
	OnStopRules      func()
	OnUpdateRules    func()
	OnRefreshFromDoc func()
	OnChange         func()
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
			ModuleCard(ModuleHead{Title: "长期规则", Hint: "可由近期对话归纳更新。", Actions: func() {
				if p.RulesActive {
					kit.TextAction("停止").OnClick(func() {
						if p.OnStopRules != nil {
							p.OnStopRules()
						}
					})
				} else {
					kit.TextAction("从最近对话归纳规则").OnClick(func() {
						if p.OnUpdateRules != nil {
							p.OnUpdateRules()
						}
					})
				}
			}}, func() {
				AreaField("长期规则", &world.LongTermRules, 180, false, p.OnChange)
				if p.RulesStatus != "" {
					ui.Text(p.RulesStatus).Style(
						style.FontSize(design.TypeCaptionSize),
						style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkMuted })),
						style.MaxLines(2),
					)
				}
			})
			styleNotesActions := func() {
				ui.Show(func() bool {
					return p.TaskActive == nil || !p.TaskActive.Get()
				}, func() {
					kit.TextAction("从正文提炼").OnClick(func() {
						if p.OnRefreshFromDoc != nil {
							p.OnRefreshFromDoc()
						}
					})
				})
			}
			if p.Wide {
				ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space4), style.Align(style.Stretch)).Children(func() {
					ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
						AreaCard(ModuleHead{Title: "仿写模板", Hint: "贴一段范文，让文风贴近它。"}, &world.StyleTemplate, 180, p.OnChange)
					})
					ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
						AreaCard(ModuleHead{Title: "文风笔记", Hint: "可从正文提炼更新。", Actions: styleNotesActions}, &world.StyleNotes, 180, p.OnChange)
					})
				})
				return
			}
			AreaCard(ModuleHead{Title: "仿写模板", Hint: "贴一段范文，让文风贴近它。"}, &world.StyleTemplate, 180, p.OnChange)
			AreaCard(ModuleHead{Title: "文风笔记", Hint: "可从正文提炼更新。", Actions: styleNotesActions}, &world.StyleNotes, 140, p.OnChange)
		})
	})
}
