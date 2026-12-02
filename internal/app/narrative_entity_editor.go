package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/core/narrative"
)

func (a *App) narrativeEntities(c *ui.Context, s *Session, pages []narrative.EntityPage) {
	theme := c.Theme()
	p := deskPalette(theme)
	ui.Row(c).Gap(Space2).Children(func() {
		ui.TextInput(c, &a.narrativeEntityName).Placeholder("人物、地点或物件").Grow(1)
		if quietButton(c, "记下").Clicked() {
			name := strings.TrimSpace(a.narrativeEntityName)
			if name != "" {
				id := models.NewID()
				s.ApplyNarrative(a, narrative.PlotNodeDelta{
					EntityPageUpserts: []narrative.EntityPage{
						narrative.NewEntityPage(id, narrative.EntityCharacter, name),
					},
				})
				a.narrativeEntityName = ""
				for i, page := range sortedEntityPages(s.NarrativeState) {
					if page.ID == id {
						a.narrativeEntity = i
					}
				}
			}
		}
	})
	if len(pages) == 0 {
		ui.Text(c, "还没有词条。人物卡不会自动并进来。").TextColor(p.InkMuted).FontSize(TypeCaptionSize)
		return
	}
	if a.narrativeEntity < 0 || a.narrativeEntity >= len(pages) {
		a.narrativeEntity = 0
	}
	// Master and detail sit side by side, split by one hairline: the index answers "which
	// entries are there" and the right pane answers "what do we know about this one". The
	// old stack put the whole list above the detail, so a long archive pushed the facts a
	// writer was editing off the card.
	ui.Row(c).FillWidth().AlignItems(ui.Stretch).Children(func() {
		ui.Column(c).Grow(3).Gap(1).Padding(0, Space2, 0, 0).
			BorderWidth(0, 1, 0, 0).BorderColor(p.Rule).Children(func() {
			for i, page := range pages {
				index := i
				row := clickableBase(c).Label(page.Name).FillWidth().Padding(Space1, Space2).Gap(Space1).
					Radius(RadiusTight).Transition(motionSurface).AccessSelected(index == a.narrativeEntity)
				if index == a.narrativeEntity {
					row.Background(p.Selected)
				} else if row.Hovered() {
					row.Background(p.Hover)
				}
				row.Children(func() {
					ui.Column(c).FillWidth().Gap(Space1).Children(func() {
						ui.Text(c, page.Name).FontSize(TypeUISize).FontWeight(600).MaxLines(1)
						ui.Text(c, narrative.EntityKindLabel(page.Kind)+" · "+fmt.Sprintf("%d 条记录", len(page.CurrentFactIDs))).
							FontSize(TypeCaptionSize).TextColor(p.InkMuted).MaxLines(1)
					})
				})
				if row.Clicked() {
					a.narrativeEntity = index
				}
			}
		})
		ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).Grow(7).Children(func() {
			ui.Column(c).FillWidth().Padding(0, 0, 0, Space4).Gap(Space3).Children(func() {
				a.narrativeEntityDetail(c, s, pages[a.narrativeEntity])
			})
		})
	})
}

// narrativeEntityDetail is the selected entry: its actions, the edit form when it is open,
// what the archive records about it and the events it takes part in.
func (a *App) narrativeEntityDetail(c *ui.Context, s *Session, selected narrative.EntityPage) {
	theme := c.Theme()
	p := deskPalette(theme)
	ui.Row(c).Gap(Space2).Children(func() {
		heading := "当前：" + selected.Name
		keepOneLine(ui.Text(c, heading).FontSize(TypeBodySize).FontWeight(600).Grow(1), heading)
		if quietButton(c, "改词条").Clicked() {
			a.narrativeEntityEditing = !a.narrativeEntityEditing
			if a.narrativeEntityEditing {
				a.loadEntityDraft(selected)
			}
		}
		if selected.Kind == narrative.EntityCharacter {
			label := "设为视角"
			if s.NarrativeState.ActivePOVCharacterID != nil && *s.NarrativeState.ActivePOVCharacterID == selected.ID {
				label = "取消视角"
			}
			if quietButton(c, label).Clicked() {
				s.ToggleActivePOV(a, selected.ID)
			}
		}
	})
	if a.narrativeEntityEditing {
		if a.narrativeEntityDraftID != selected.ID {
			a.loadEntityDraft(selected)
		}
		ui.TextInput(c, &a.narrativeEntityAliases).Placeholder("别名，用逗号或顿号分隔")
		ui.TextArea(c, &a.narrativeEntitySummary).Height(72).Placeholder("设定摘要（1-3 句）")
		ui.TextInput(c, &a.narrativeEntityIdentity).Placeholder("身份或角色定位")
		ui.TextInput(c, &a.narrativeEntityVoice).Placeholder("说话口吻（仅人物）")
		ui.TextArea(c, &a.narrativeEntityBoundaries).Height(64).Placeholder("行为底线，用逗号、顿号或换行分隔")
		ui.Row(c).Gap(Space2).Children(func() {
			if quietButton(c, "保存").Clicked() {
				updated := selected
				updated.Aliases = splitNarrativeList(a.narrativeEntityAliases)
				updated.Summary = strings.TrimSpace(a.narrativeEntitySummary)
				updated.Identity = strings.TrimSpace(a.narrativeEntityIdentity)
				updated.VoiceProfile = strings.TrimSpace(a.narrativeEntityVoice)
				updated.HardBoundaries = splitNarrativeList(a.narrativeEntityBoundaries)
				updated.UpdatedAt = models.Now()
				s.ApplyNarrative(a, narrative.PlotNodeDelta{EntityPageReplacements: []narrative.EntityPage{updated}})
				a.narrativeEntityEditing = false
			}
			if textAction(c, "取消").Clicked() {
				a.narrativeEntityEditing = false
			}
		})
	}
	ui.Row(c).Gap(Space2).Children(func() {
		ui.Text(c, "属性").TextColor(p.InkMuted).Width(48)
		selectField(c, &a.narrativeFactAttr, narrativeFactAttributes, func(option string) string { return option }, 140, ControlHeight)
		ui.TextInput(c, &a.narrativeFactValue).Placeholder("新事实的值").Height(ControlHeight).Grow(1)
		if quietButton(c, "记录事实").Height(ControlHeight).Clicked() {
			value := strings.TrimSpace(a.narrativeFactValue)
			if value != "" {
				s.ApplyNarrative(a, narrative.PlotNodeDelta{
					FactEvents: []narrative.WorldFactEvent{{
						ID: models.NewID(), EntityID: selected.ID, Attribute: narrativeFactKey(a.narrativeFactAttr),
						Value: value, NodeID: "manual", Authority: narrative.AuthorityAuthor,
						CreatedAt: models.Now(),
					}},
				})
				a.narrativeFactValue = ""
			}
		}
	})
	facts := s.NarrativeState.FactsFor(selected.ID)
	if len(facts) == 0 {
		ui.Text(c, "这个词条还没有记录。").TextColor(p.InkMuted).FontSize(TypeCaptionSize)
	}
	for _, fact := range facts {
		// The undo action stays out of the way until the row is under the pointer: a column
		// of retract links reads as an editing screen rather than as a record of what holds.
		row := ui.Row(c).FillWidth().Height(32).Gap(Space2).AlignItems(ui.Center).
			Padding(0, Space1).Radius(RadiusTight).Transition(motionHover)
		if row.Hovered() {
			row.Background(p.Hover)
		}
		row.Children(func() {
			ui.Text(c, narrativeFactLabel(fact.Attribute)+"：").TextColor(p.InkMuted).Width(72)
			ui.Text(c, fact.Value).Grow(1)
			undo := textAction(c, "撤回")
			undo.Transition(motionHover)
			if row.Hovered() {
				undo.Opacity(1)
			} else {
				undo.Opacity(0)
			}
			if undo.Clicked() {
				s.ApplyNarrative(a, narrative.PlotNodeDelta{
					FactEvents: []narrative.WorldFactEvent{{
						ID: models.NewID(), EntityID: fact.EntityID, Attribute: fact.Attribute,
						Value: fact.Value, NodeID: "manual", Authority: narrative.AuthorityAuthor,
						IsRetracted: true, CreatedAt: models.Now(),
					}},
				})
			}
		})
	}
	// The events an entity takes part in belong on its page: the ledger records them, and
	// the page is where a writer looks for what happened to this person.
	if events := s.NarrativeState.EpisodicEventsFor(selected.ID); len(events) > 0 {
		ui.Text(c, "相关事件").TextColor(p.InkMuted).FontSize(TypeCaptionSize)
		for _, event := range events {
			ui.Row(c).Gap(Space2).Children(func() {
				ui.Text(c, event.Status.DisplayName()).TextColor(p.InkMuted).FontSize(TypeCaptionSize)
				ui.Text(c, event.Title).Grow(1)
				if event.Scene != "" {
					ui.Text(c, event.Scene).TextColor(p.InkMuted).FontSize(TypeCaptionSize)
				}
			})
		}
	}
}

func (a *App) loadEntityDraft(page narrative.EntityPage) {
	a.narrativeEntityDraftID = page.ID
	a.narrativeEntityAliases = strings.Join(page.Aliases, "、")
	a.narrativeEntitySummary = page.Summary
	a.narrativeEntityIdentity = page.Identity
	a.narrativeEntityVoice = page.VoiceProfile
	a.narrativeEntityBoundaries = strings.Join(page.HardBoundaries, "\n")
}

func splitNarrativeList(text string) []string {
	parts := strings.FieldsFunc(text, func(r rune) bool {
		return r == '，' || r == ',' || r == '、' || r == ';' || r == '；' || r == '\n'
	})
	out := make([]string, 0, len(parts))
	seen := make(map[string]bool, len(parts))
	for _, part := range parts {
		clean := strings.TrimSpace(part)
		if clean == "" || seen[clean] {
			continue
		}
		seen[clean] = true
		out = append(out, clean)
	}
	return out
}
