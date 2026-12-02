package narrative

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"frthink/internal/core/models"
)

// EpisodicEventStatus marks whether an event still drives the story or its causal
// chain has already closed. It follows `EpisodicEventStatus` on iOS.
type EpisodicEventStatus string

const (
	// EpisodicOngoing is an event the story is still moving through.
	EpisodicOngoing EpisodicEventStatus = "ongoing"
	// EpisodicResolved is an event whose outcome is settled.
	EpisodicResolved EpisodicEventStatus = "resolved"
)

// DisplayName is the label the interface shows for the status.
func (s EpisodicEventStatus) DisplayName() string {
	if s == EpisodicResolved {
		return "已完结"
	}
	return "进行中"
}

// ParseEpisodicStatus maps the words a model or an older file may use onto the two
// states. Anything unrecognized stays ongoing, so an incomplete reply cannot close
// an event by accident.
func ParseEpisodicStatus(raw string) EpisodicEventStatus {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "resolved", "closed", "ended", "done", "已完结", "完结":
		return EpisodicResolved
	default:
		return EpisodicOngoing
	}
}

// EpisodicEvent is the structured bridge between the loose plot beats and the
// higher-level pyramid summary: it keeps the causal chain, the participants and the
// storyline an event belongs to. The JSON field names match the iOS Codable keys so
// one graph file can be read by either client.
type EpisodicEvent struct {
	ID                   string              `json:"id"`
	Title                string              `json:"title"`
	ArcTitle             string              `json:"arcTitle"`
	Scene                string              `json:"scene"`
	ParticipantEntityIDs []string            `json:"participantEntityIDs"`
	Cause                string              `json:"cause"`
	Development          string              `json:"development"`
	Outcome              string              `json:"outcome"`
	Status               EpisodicEventStatus `json:"status"`
	Authority            AuthorityRank       `json:"authority"`
	QuoteAnchor          *TextSpanAnchor     `json:"quoteAnchor,omitempty"`
	NodeID               string              `json:"nodeID"`
	UpdatedAt            models.Date         `json:"updatedAt"`
}

// NewEpisodicEvent builds an open event with the same defaults the iOS initializer
// uses: it belongs to the root node until a commit moves it.
func NewEpisodicEvent(title string) EpisodicEvent {
	return EpisodicEvent{
		ID:                   episodicEventID(title),
		Title:                strings.TrimSpace(title),
		ParticipantEntityIDs: []string{},
		Status:               EpisodicOngoing,
		Authority:            AuthorityCanon,
		NodeID:               "root",
	}
}

// ArcLabel is the heading the event is grouped under. An event with no storyline
// of its own belongs to the main line.
func (e EpisodicEvent) ArcLabel() string {
	if arc := strings.TrimSpace(e.ArcTitle); arc != "" {
		return arc
	}
	return "主线事件"
}

// SummaryLine renders the event the way the iOS model does: a header with the
// storyline and scene, then the causal clauses that are present.
func (e EpisodicEvent) SummaryLine() string {
	header := strings.TrimSpace(e.Title)
	if arc := strings.TrimSpace(e.ArcTitle); arc != "" {
		header += " [" + arc + "]"
	}
	if scene := strings.TrimSpace(e.Scene); scene != "" {
		header += "（" + scene + "）"
	}
	clauses := make([]string, 0, 3)
	for _, field := range []struct {
		label string
		text  string
	}{
		{"起因", e.Cause},
		{"经过", e.Development},
		{"结果", e.Outcome},
	} {
		if text := strings.TrimSpace(field.text); text != "" {
			clauses = append(clauses, field.label+"："+text)
		}
	}
	if len(clauses) == 0 {
		return header
	}
	return header + "｜" + strings.Join(clauses, "｜")
}

// episodicEventID is the fallback identity of an event the model did not name, so a
// later extraction that emits the same title merges instead of duplicating.
func episodicEventID(title string) string {
	return "evt_" + models.ContentHash(strings.TrimSpace(title))[:12]
}

// SortedEpisodicEvents orders the events newest first, the order the ledger lists
// them in and the order the dedupe pass reads them.
func (s MaterializedNarrativeState) SortedEpisodicEvents() []EpisodicEvent {
	out := make([]EpisodicEvent, 0, len(s.EpisodicEvents))
	for _, event := range s.EpisodicEvents {
		out = append(out, event)
	}
	slices.SortStableFunc(out, func(left, right EpisodicEvent) int {
		if order := right.UpdatedAt.Time.Compare(left.UpdatedAt.Time); order != 0 {
			return order
		}
		return cmp.Compare(left.ID, right.ID)
	})
	return out
}

// EpisodicEventsFor lists the events an entity takes part in, which is what the
// entity detail page shows.
func (s MaterializedNarrativeState) EpisodicEventsFor(entityID string) []EpisodicEvent {
	out := make([]EpisodicEvent, 0, 4)
	for _, event := range s.SortedEpisodicEvents() {
		for _, participant := range event.ParticipantEntityIDs {
			if participant == entityID {
				out = append(out, event)
				break
			}
		}
	}
	return out
}

// mergeEpisodicEvent folds an incoming event onto the recorded one. A weaker
// authority only fills what is still empty; an equal or stronger one replaces the
// descriptive fields and appends the causal ones, so two passes over the same scene
// converge instead of fighting.
func mergeEpisodicEvent(existing, incoming EpisodicEvent, nodeID string) EpisodicEvent {
	merged := existing
	merged.ParticipantEntityIDs = dedupe(append(append([]string(nil), existing.ParticipantEntityIDs...), incoming.ParticipantEntityIDs...))
	if incoming.Authority < merged.Authority {
		if strings.TrimSpace(merged.ArcTitle) == "" {
			merged.ArcTitle = strings.TrimSpace(incoming.ArcTitle)
		}
		if strings.TrimSpace(merged.Scene) == "" {
			merged.Scene = strings.TrimSpace(incoming.Scene)
		}
		if strings.TrimSpace(merged.Cause) == "" {
			merged.Cause = strings.TrimSpace(incoming.Cause)
		}
		if strings.TrimSpace(merged.Development) == "" {
			merged.Development = strings.TrimSpace(incoming.Development)
		}
		if strings.TrimSpace(merged.Outcome) == "" {
			merged.Outcome = strings.TrimSpace(incoming.Outcome)
		}
		if merged.QuoteAnchor == nil {
			merged.QuoteAnchor = incoming.QuoteAnchor
		}
		merged.UpdatedAt = newerDate(merged.UpdatedAt, incoming.UpdatedAt)
		return merged
	}
	if title := strings.TrimSpace(incoming.Title); title != "" {
		merged.Title = title
	}
	if arc := strings.TrimSpace(incoming.ArcTitle); arc != "" {
		merged.ArcTitle = arc
	}
	if scene := strings.TrimSpace(incoming.Scene); scene != "" {
		merged.Scene = scene
	}
	merged.Cause = appendUniqueSentencesWithin(merged.Cause, incoming.Cause, "")
	merged.Development = appendUniqueSentencesWithin(merged.Development, incoming.Development, "")
	merged.Outcome = appendUniqueSentencesWithin(merged.Outcome, incoming.Outcome, "")
	// A closed event only reopens when the author says so or the model reports it
	// open again; otherwise a later pass could quietly undo the author's call.
	if merged.Status != EpisodicResolved || incoming.Authority >= AuthorityAuthor || incoming.Status == EpisodicResolved {
		merged.Status = incoming.Status
	}
	merged.Authority = max(merged.Authority, incoming.Authority)
	if incoming.QuoteAnchor != nil {
		merged.QuoteAnchor = incoming.QuoteAnchor
	}
	merged.NodeID = nodeID
	merged.UpdatedAt = newerDate(merged.UpdatedAt, incoming.UpdatedAt)
	return merged
}

// applyEpisodicEvents replays the event half of one delta. The map is created on
// first use so a state read from an older graph file, which has no events at all,
// can still record one.
func applyEpisodicEvents(events []EpisodicEvent, removedIDs []string, nodeID string, state *MaterializedNarrativeState) {
	if state.EpisodicEvents == nil {
		state.EpisodicEvents = map[string]EpisodicEvent{}
	}
	for _, id := range removedIDs {
		if strings.TrimSpace(id) != "" {
			delete(state.EpisodicEvents, id)
		}
	}
	for _, incoming := range events {
		title := strings.TrimSpace(incoming.Title)
		if title == "" {
			continue
		}
		incoming.Title = title
		if strings.TrimSpace(incoming.NodeID) == "" {
			incoming.NodeID = nodeID
		}
		key := ""
		if incoming.ID != "" {
			if _, ok := state.EpisodicEvents[incoming.ID]; ok {
				key = incoming.ID
			}
		}
		if key == "" {
			for candidateID, candidate := range state.EpisodicEvents {
				if strings.EqualFold(strings.TrimSpace(candidate.Title), title) {
					key = candidateID
					break
				}
			}
		}
		if key == "" {
			if incoming.ID == "" {
				incoming.ID = episodicEventID(title)
			}
			if existing, taken := state.EpisodicEvents[incoming.ID]; taken {
				key = existing.ID
			} else {
				state.EpisodicEvents[incoming.ID] = incoming
				continue
			}
		}
		state.EpisodicEvents[key] = mergeEpisodicEvent(state.EpisodicEvents[key], incoming, incoming.NodeID)
	}
}

// newerDate keeps the later timestamp, so a replay from an older node cannot move
// an event's update time backwards.
func newerDate(left, right models.Date) models.Date {
	if right.After(left.Time) {
		return right
	}
	return left
}

// renderOpenEpisodicEvents gives the writer the events still in motion, capped so a
// long book cannot push the recent prose out of the context window.
func renderOpenEpisodicEvents(state MaterializedNarrativeState) string {
	open := make([]string, 0, 4)
	for _, event := range state.SortedEpisodicEvents() {
		if event.Status != EpisodicOngoing {
			continue
		}
		detail := strings.TrimSpace(event.Outcome)
		if detail == "" {
			detail = strings.TrimSpace(event.Development)
		}
		if detail == "" {
			detail = strings.TrimSpace(event.Cause)
		}
		line := "- [" + event.ArcLabel() + "] " + strings.TrimSpace(event.Title)
		if scene := strings.TrimSpace(event.Scene); scene != "" {
			line += "（" + scene + "）"
		}
		if detail != "" {
			line += "：" + TrimToSentenceBoundary(detail, 80)
		}
		open = append(open, line)
		if len(open) == 4 {
			break
		}
	}
	return bulletBlock(open, "【仍在进行的关键事件】")
}

// FormatEpisodicEventCount is the ledger's heading text: how many events are open
// out of how many recorded.
func FormatEpisodicEventCount(events []EpisodicEvent) string {
	open := 0
	for _, event := range events {
		if event.Status == EpisodicOngoing {
			open++
		}
	}
	return fmt.Sprintf("%d 条进行中 / %d 条", open, len(events))
}
