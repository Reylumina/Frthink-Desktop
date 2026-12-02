package narrative

import (
	"strings"

	"frthink/internal/core/models"
)

// parseEpisodicEvents reads the key events of an excerpt. An event is kept only
// when the excerpt can ground it, which is the rule iOS applies: either the reply
// quotes the text, or the title itself appears in the excerpt, or the reply reuses
// an id the archive already holds. A guessed event would put a scene in the ledger
// that nobody wrote.
func (p *deltaParser) parseEpisodicEvents(object map[string]any) {
	items, _ := firstList(object, "events", "episodic_events", "episodicEvents")
	for _, item := range items {
		title := firstString(item, "title", "name")
		if title == "" {
			continue
		}
		rawID := firstString(item, "id", "event_id", "eventID")
		anchor := p.anchor(item)
		if rawID == "" && anchor == nil && !strings.Contains(strings.ToLower(p.excerpt), strings.ToLower(title)) {
			p.result.DroppedSpeculative++
			continue
		}
		event := EpisodicEvent{
			ID:                   rawID,
			Title:                title,
			ArcTitle:             firstString(item, "arc", "arc_title", "arcTitle", "storyline"),
			Scene:                firstString(item, "scene", "location"),
			ParticipantEntityIDs: p.resolveParticipants(item),
			Cause:                firstString(item, "cause", "reason"),
			Development:          firstString(item, "development", "progress", "detail"),
			Outcome:              firstString(item, "outcome", "consequence", "result"),
			Status:               ParseEpisodicStatus(firstString(item, "status", "state")),
			Authority:            AuthorityCanon,
			QuoteAnchor:          anchor,
			NodeID:               p.nodeID,
			UpdatedAt:            p.now,
		}
		if anchor == nil {
			event.Authority = AuthorityInferred
		}
		if event.ID == "" {
			// A stable id per title, so a later pass over the same scene merges into
			// this event instead of adding a second copy of it.
			event.ID = "evt_" + p.nodeID + "_" + models.ContentHash(title)[:8]
		}
		p.result.Delta.EpisodicEvents = append(p.result.Delta.EpisodicEvents, event)
	}
}

// resolveParticipants turns the ids or names a reply lists into entity ids the
// archive knows, dropping the ones it does not, so an event cannot point at a
// participant that has no page.
func (p *deltaParser) resolveParticipants(item map[string]any) []string {
	raw := stringList(item["participants"])
	if len(raw) == 0 {
		raw = stringList(item["characters"])
	}
	if len(raw) == 0 {
		raw = stringList(item["participant_entity_ids"])
	}
	if len(raw) == 0 {
		raw = stringList(item["participantEntityIDs"])
	}
	out := make([]string, 0, len(raw))
	for _, token := range raw {
		key := strings.ToLower(strings.TrimSpace(token))
		switch {
		case key == "":
			continue
		case p.knownIDs[token]:
			out = append(out, token)
		case p.nameToID[key] != "":
			out = append(out, p.nameToID[key])
		}
	}
	return dedupe(out)
}
