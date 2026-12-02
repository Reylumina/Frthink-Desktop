package app

import (
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/core/narrative"
)

// eventDraftState holds the inline editor of the event ledger. The editor replaces a
// sheet on iOS: it opens under the list, keeps what has been typed when another row is
// opened, and posts one delta on save.
type eventDraftState struct {
	open         bool
	editingID    string
	title        string
	arcTitle     string
	scene        string
	cause        string
	development  string
	outcome      string
	resolved     bool
	participants map[string]bool
}

// eventFilters are the three views of the ledger, in the order the segmented control
// on iOS shows them.
var eventFilters = []string{"进行中", "全部", "已完结"}

// narrativeEvents is the key-event ledger: the structured causal record between the
// loose plot beats and the pyramid summary. The list is grouped by storyline, the way
// iOS groups it, and every row can be edited, closed or deleted.
func (a *App) narrativeEvents(c *ui.Context, s *Session) {
	theme := c.Theme()
	p := deskPalette(theme)
	all := s.NarrativeState.SortedEpisodicEvents()
	ui.Row(c).Gap(Space2).Children(func() {
		ui.Segmented(c, &a.eventFilter, eventFilters...)
		if quietButton(c, "新建关键事件").Clicked() {
			a.openEventDraft(s, "")
		}
	})
	// The editor sits directly under the head, where the 新建关键事件 button was pressed,
	// and stays on screen while the list below it may already be scrolled past.
	if a.eventDraft.open {
		a.narrativeEventEditor(c, s)
	}
	shown := filterEpisodicEvents(all, a.eventFilter)
	if len(shown) == 0 {
		ui.Text(c, emptyEventMessage(a.eventFilter)).TextColor(p.InkMuted).FontSize(TypeCaptionSize)
	} else {
		first := true
		for _, group := range groupEpisodicEvents(shown) {
			ui.Text(c, group.title+"（"+strconv.Itoa(len(group.events))+"）").TextColor(p.InkMuted).FontSize(TypeCaptionSize)
			for _, event := range group.events {
				if !first {
					ui.Box(c).FillWidth().Height(1).Background(p.Rule)
				}
				first = false
				a.narrativeEventRow(c, s, event)
			}
		}
	}
}

func (a *App) narrativeEventRow(c *ui.Context, s *Session, event narrative.EpisodicEvent) {
	theme := c.Theme()
	p := deskPalette(theme)
	ui.Column(c).FillWidth().Padding(Space3, 0).Gap(Space2).Children(func() {
		head := ui.Row(c).Gap(Space2)
		revealed := head.Hovered()
		head.Children(func() {
			if event.Status == narrative.EpisodicResolved {
				statusPill(c, "已完结")
			} else {
				statusPillIn(c, "进行中", theme.Accent)
			}
			if scene := strings.TrimSpace(event.Scene); scene != "" {
				ui.Text(c, scene).TextColor(p.InkMuted).FontSize(TypeCaptionSize)
			}
			keepOneLine(ui.Text(c, event.Title).Grow(1), event.Title)
			edit := quietUntilHover(textAction(c, "编辑"), revealed)
			if edit.Clicked() {
				a.openEventDraft(s, event.ID)
			}
			if !a.eventDraft.open {
				label := "标为已完结"
				if event.Status == narrative.EpisodicResolved {
					label = "重新打开"
				}
				settle := quietUntilHover(textAction(c, label), revealed)
				if settle.Clicked() {
					a.closeEpisodicEvent(s, event, event.Status != narrative.EpisodicResolved)
				}
				remove := quietUntilHover(textAction(c, "删除"), revealed)
				if remove.Clicked() {
					a.deleteEpisodicEvent(s, event)
				}
			}
		})
		if len(event.ParticipantEntityIDs) > 0 {
			ui.Text(c, "相关档案："+a.participantNames(s, event.ParticipantEntityIDs)).
				TextColor(p.InkMuted).FontSize(TypeCaptionSize)
		}
		for _, line := range []string{causalLine("起因", event.Cause), causalLine("经过", event.Development), causalLine("结果", event.Outcome)} {
			if line != "" {
				ui.Text(c, line).TextColor(p.InkMuted).FontSize(TypeCaptionSize)
			}
		}
	})
}

// openEventDraft opens the inline editor, empty for a new event or filled from the one
// whose row was clicked.
func (a *App) openEventDraft(s *Session, id string) {
	draft := eventDraftState{open: true, participants: map[string]bool{}}
	if id != "" {
		if event, ok := s.NarrativeState.EpisodicEvents[id]; ok {
			draft.editingID = id
			draft.title = event.Title
			draft.arcTitle = event.ArcTitle
			draft.scene = event.Scene
			draft.cause = event.Cause
			draft.development = event.Development
			draft.outcome = event.Outcome
			draft.resolved = event.Status == narrative.EpisodicResolved
			for _, participant := range event.ParticipantEntityIDs {
				draft.participants[participant] = true
			}
		}
	}
	a.eventDraft = draft
}

func (a *App) narrativeEventEditor(c *ui.Context, s *Session) {
	theme := c.Theme()
	p := deskPalette(theme)
	ui.Column(c).FillWidth().Padding(Space3, 0).Gap(Space2).
		BorderWidth(0, 0, 1, 0).BorderColor(p.Rule).Children(func() {
		ui.Text(c, eventEditorTitle(a.eventDraft)).FontWeight(600)
		ui.Field(c, "标题", func() {
			ui.TextInput(c, &a.eventDraft.title).FillWidth().Height(ControlHeight).Placeholder("如：雾港码头夜审")
		})
		ui.Field(c, "故事线", func() {
			ui.TextInput(c, &a.eventDraft.arcTitle).FillWidth().Height(ControlHeight).Placeholder("可选，如：南疆追查线")
		})
		ui.Field(c, "场次", func() {
			ui.TextInput(c, &a.eventDraft.scene).FillWidth().Height(ControlHeight).Placeholder("可选，发生地点或场次")
		})
		ui.Field(c, "起因", func() {
			ui.TextInput(c, &a.eventDraft.cause).FillWidth().Height(ControlHeight).Placeholder("可选")
		})
		ui.Field(c, "经过", func() {
			ui.TextInput(c, &a.eventDraft.development).FillWidth().Height(ControlHeight).Placeholder("可选")
		})
		ui.Field(c, "结果", func() {
			ui.TextInput(c, &a.eventDraft.outcome).FillWidth().Height(ControlHeight).Placeholder("可选，结果或遗留影响")
		})
		if len(a.participantChoices(s)) > 0 {
			ui.Text(c, "相关档案").TextColor(p.InkMuted).FontSize(TypeCaptionSize)
			ui.Row(c).Gap(Space2).Wrap().Children(func() {
				for _, page := range a.participantChoices(s) {
					a.eventParticipantChip(c, page)
				}
			})
		}
		ui.Row(c).Gap(Space2).Children(func() {
			ui.Toggle(c, &a.eventDraft.resolved, "此事已完结")
			ui.Spacer(c)
			if quietButton(c, "取消").Clicked() {
				a.eventDraft = eventDraftState{}
			}
			if quietButton(c, eventSaveLabel(a.eventDraft)).Clicked() {
				a.saveEpisodicEvent(s)
			}
		})
	})
}

func (a *App) eventParticipantChip(c *ui.Context, page narrative.EntityPage) {
	selected := a.eventDraft.participants[page.ID]
	label := page.Name
	if selected {
		label = "✓ " + label
	}
	if quietButton(c, label).Clicked() {
		if a.eventDraft.participants == nil {
			a.eventDraft.participants = map[string]bool{}
		}
		a.eventDraft.participants[page.ID] = !selected
	}
}

// saveEpisodicEvent posts one authored delta. The event keeps its id when it was
// opened for editing, so the reducer merges rather than adds, and the author's rank
// lets the edit win over anything the model inferred.
func (a *App) saveEpisodicEvent(s *Session) {
	title := strings.TrimSpace(a.eventDraft.title)
	if title == "" {
		return
	}
	event := narrative.EpisodicEvent{
		ID:                   a.eventDraft.editingID,
		Title:                title,
		ArcTitle:             strings.TrimSpace(a.eventDraft.arcTitle),
		Scene:                strings.TrimSpace(a.eventDraft.scene),
		ParticipantEntityIDs: a.orderedParticipants(s),
		Cause:                strings.TrimSpace(a.eventDraft.cause),
		Development:          strings.TrimSpace(a.eventDraft.development),
		Outcome:              strings.TrimSpace(a.eventDraft.outcome),
		Status:               narrative.EpisodicOngoing,
		Authority:            narrative.AuthorityAuthor,
		NodeID:               s.NarrativeGraph.HeadNodeID,
		UpdatedAt:            models.Now(),
	}
	if a.eventDraft.resolved {
		event.Status = narrative.EpisodicResolved
	}
	if event.ID == "" {
		event.ID = models.NewID()
	} else if existing, ok := s.NarrativeState.EpisodicEvents[event.ID]; ok {
		event.QuoteAnchor = existing.QuoteAnchor
	}
	s.ApplyNarrative(a, narrative.PlotNodeDelta{EpisodicEvents: []narrative.EpisodicEvent{event}})
	a.eventDraft = eventDraftState{}
	a.Toast("关键事件已保存")
}

// closeEpisodicEvent flips the status through the same authored path the editor uses,
// which is how the ledger's row action closes or reopens an event.
func (a *App) closeEpisodicEvent(s *Session, event narrative.EpisodicEvent, resolve bool) {
	updated := event
	updated.Authority = narrative.AuthorityAuthor
	updated.NodeID = s.NarrativeGraph.HeadNodeID
	updated.UpdatedAt = models.Now()
	if resolve {
		updated.Status = narrative.EpisodicResolved
	} else {
		updated.Status = narrative.EpisodicOngoing
	}
	s.ApplyNarrative(a, narrative.PlotNodeDelta{EpisodicEvents: []narrative.EpisodicEvent{updated}})
	a.Toast("已标为" + updated.Status.DisplayName())
}

func (a *App) deleteEpisodicEvent(s *Session, event narrative.EpisodicEvent) {
	s.ApplyNarrative(a, narrative.PlotNodeDelta{RemovedEpisodicEventIDs: []string{event.ID}})
	a.Toast("已删除事件")
}

// participantChoices lists the enabled pages the editor offers, so an event can only
// point at an entity the book actually has.
func (a *App) participantChoices(s *Session) []narrative.EntityPage {
	pages := sortedEntityPages(s.NarrativeState)
	out := make([]narrative.EntityPage, 0, len(pages))
	for _, page := range pages {
		if page.Enabled {
			out = append(out, page)
		}
	}
	return out
}

func (a *App) orderedParticipants(s *Session) []string {
	out := make([]string, 0, len(a.eventDraft.participants))
	for _, page := range a.participantChoices(s) {
		if a.eventDraft.participants[page.ID] {
			out = append(out, page.ID)
		}
	}
	return out
}

// participantNames renders the participants as names, falling back to the raw id when
// the page is gone so a stale event still says who it was about.
func (a *App) participantNames(s *Session, ids []string) string {
	names := make([]string, 0, len(ids))
	for _, id := range ids {
		if page, ok := s.NarrativeState.EntityPages[id]; ok && page.Name != "" {
			names = append(names, page.Name)
			continue
		}
		names = append(names, id)
	}
	return strings.Join(names, "、")
}

// episodicGroup is one storyline heading with the events under it.
type episodicGroup struct {
	title  string
	events []narrative.EpisodicEvent
}

// groupEpisodicEvents buckets the events by storyline, keeping the order the sorted
// list already has.
func groupEpisodicEvents(events []narrative.EpisodicEvent) []episodicGroup {
	groups := make([]episodicGroup, 0, 4)
	index := map[string]int{}
	for _, event := range events {
		label := event.ArcLabel()
		at, ok := index[label]
		if !ok {
			at = len(groups)
			index[label] = at
			groups = append(groups, episodicGroup{title: label})
		}
		groups[at].events = append(groups[at].events, event)
	}
	return groups
}

// filterEpisodicEvents maps the segmented control onto the status filter.
func filterEpisodicEvents(events []narrative.EpisodicEvent, filter int) []narrative.EpisodicEvent {
	if filter == 1 {
		return events
	}
	wanted := narrative.EpisodicOngoing
	if filter == 2 {
		wanted = narrative.EpisodicResolved
	}
	return slices.DeleteFunc(slices.Clone(events), func(event narrative.EpisodicEvent) bool {
		return event.Status != wanted
	})
}

func emptyEventMessage(filter int) string {
	switch filter {
	case 1:
		return "暂时还没有记下的关键事件。"
	case 2:
		return "还没有已收尾的关键事件。"
	default:
		return "眼下暂无进行中的关键事件，写到关键转折时会自动收进来。"
	}
}

func eventEditorTitle(draft eventDraftState) string {
	if draft.editingID != "" {
		return "编辑关键事件"
	}
	return "新建关键事件"
}

func eventSaveLabel(draft eventDraftState) string {
	if draft.editingID != "" {
		return "保存"
	}
	return "添加"
}

func causalLine(label, text string) string {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return ""
	}
	return label + "：" + trimmed
}
