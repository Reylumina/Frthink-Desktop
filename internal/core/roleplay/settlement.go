package roleplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"frthink/internal/core/models"
)

const (
	maxProactiveMessages      = 2
	maxBackgroundInteractions = 2
	maxCandidateFacts         = 4
	maxSuggestedActions       = 3
	maxPlannedEvents          = 2
	maxTimeLockEvents         = 4
)

var allowedCandidateFactTypes = map[string]struct{}{
	"claim":       {},
	"clue":        {},
	"observation": {},
	"promise":     {},
	"turn":        {},
}

var allowedComponentKinds = map[ComponentKind]struct{}{
	ComponentMessage:  {},
	ComponentNotice:   {},
	ComponentDocument: {},
	ComponentChoice:   {},
	ComponentItem:     {},
}

// ParseDirectorProposal extracts and parses a DirectorProposal JSON payload,
// stripping optional markdown code fences cleanly.
func ParseDirectorProposal(raw string) (DirectorProposal, error) {
	cleaned := stripJSONFence(raw)
	if cleaned == "" || cleaned[0] != '{' {
		return DirectorProposal{}, errors.New("模型返回的演绎数据无效")
	}
	var proposal DirectorProposal
	if err := json.Unmarshal([]byte(cleaned), &proposal); err != nil {
		return DirectorProposal{}, fmt.Errorf("模型返回的演绎数据无效: %w", err)
	}
	return proposal, nil
}

func stripJSONFence(raw string) string {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, "```") {
		if nl := strings.IndexByte(s, '\n'); nl >= 0 {
			s = s[nl+1:]
		}
		if end := strings.LastIndex(s, "```"); end >= 0 {
			s = s[:end]
		}
		s = strings.TrimSpace(s)
	}
	if start := strings.IndexByte(s, '{'); start >= 0 {
		if end := strings.LastIndexByte(s, '}'); end >= start {
			s = s[start : end+1]
		}
	}
	return strings.TrimSpace(s)
}

// SettleTurn validates and deterministically applies a DirectorProposal onto session.
// Hard rules follow Android v0.8.405 spec/05-roleplay.md §4.
func SettleTurn(session *Session, req TurnRequest, proposal DirectorProposal, chars []models.CharacterCard) (Turn, SettlementResult, error) {
	if session == nil {
		return Turn{}, SettlementResult{}, errors.New("session is nil")
	}
	session.World.Normalize()
	settlement := newTurnSettlement(session, req, proposal, chars)
	settlement.filterSpeakers()
	settlement.validateComponents()
	settlement.applyRelationships()
	settlement.applyNumberDeltas()
	settlement.applyVariableChanges()
	settlement.appendCandidateFacts()
	settlement.capSuggestedActions()
	settlement.capProactiveMessages()
	settlement.applyBackgroundInteractions()
	settlement.resolveEvents()
	settlement.appendPlannedEvents()
	settlement.applyTimeLock()
	settlement.advanceClockAndEvaluateArcs()
	return settlement.finish()
}

// applyRelationshipChanges merges deltas per (sourceId, targetId, dimensionId)
// using signed net-sum, checking |sum| <= maxStep and min <= current+sum <= max.
func applyRelationshipChanges(world *World, changes []RelationshipChange, charByID map[string]models.CharacterCard) ([]RelationshipChange, []string, []string) {
	if len(changes) == 0 {
		return nil, nil, nil
	}
	dimByID := relationshipDimensionsByID(world.Relationships.Dimensions)
	order, merged, rejected := mergeRelationshipChanges(changes, dimByID)
	applied, summaries, applyRejected := applyMergedRelationshipChanges(world, order, merged, dimByID, charByID)
	return applied, summaries, append(rejected, applyRejected...)
}

type relationshipKey struct {
	src, dst, dim string
}

func relationshipDimensionsByID(dimensions []RelationshipDimension) map[string]RelationshipDimension {
	dimByID := make(map[string]RelationshipDimension, len(dimensions))
	for _, d := range dimensions {
		if d.MaxStep <= 0 {
			d.MaxStep = 10
		}
		if d.Min == 0 && d.Max == 0 {
			d.Min = -100
			d.Max = 100
		}
		dimByID[d.ID] = d
	}
	return dimByID
}

func mergeRelationshipChanges(changes []RelationshipChange, dimByID map[string]RelationshipDimension) ([]relationshipKey, map[relationshipKey]*RelationshipChange, []string) {
	order := make([]relationshipKey, 0, len(changes))
	merged := make(map[relationshipKey]*RelationshipChange, len(changes))
	var rejected []string
	for _, ch := range changes {
		src := strings.TrimSpace(ch.SourceID)
		dst := strings.TrimSpace(ch.TargetID)
		dimID := strings.TrimSpace(ch.DimensionID)
		if src == "" || dst == "" || dimID == "" || src == dst {
			rejected = append(rejected, "invalid relationship endpoints")
			continue
		}
		if _, ok := dimByID[dimID]; !ok {
			rejected = append(rejected, fmt.Sprintf("unknown relationship dimension %s", dimID))
			continue
		}
		k := relationshipKey{src, dst, dimID}
		if existing, ok := merged[k]; ok {
			existing.Delta += ch.Delta
			if existing.Reason == "" {
				existing.Reason = ch.Reason
			}
			continue
		}
		cp := ch
		cp.SourceID = src
		cp.TargetID = dst
		cp.DimensionID = dimID
		merged[k] = &cp
		order = append(order, k)
	}
	return order, merged, rejected
}

func applyMergedRelationshipChanges(
	world *World,
	order []relationshipKey,
	merged map[relationshipKey]*RelationshipChange,
	dimByID map[string]RelationshipDimension,
	charByID map[string]models.CharacterCard,
) ([]RelationshipChange, []string, []string) {
	var applied []RelationshipChange
	var summaries []string
	var rejected []string
	for _, k := range order {
		ch := merged[k]
		dim := dimByID[k.dim]
		if ch.Delta < -dim.MaxStep || ch.Delta > dim.MaxStep {
			rejected = append(rejected, fmt.Sprintf("relationship %s->%s.%s net delta %d exceeds maxStep %d", k.src, k.dst, k.dim, ch.Delta, dim.MaxStep))
			continue
		}
		edge := findOrCreateEdge(&world.Relationships, k.src, k.dst)
		current := dim.Initial
		if v, ok := edge.Values[k.dim]; ok {
			current = v
		}
		next := current + ch.Delta
		if next < dim.Min || next > dim.Max {
			rejected = append(rejected, fmt.Sprintf("relationship %s->%s.%s value %d out of [%d,%d]", k.src, k.dst, k.dim, next, dim.Min, dim.Max))
			continue
		}
		if ch.Delta != 0 {
			edge.Values[k.dim] = next
			srcName := k.src
			if c, ok := charByID[k.src]; ok && c.Name != "" {
				srcName = c.Name
			}
			summaries = append(summaries, fmt.Sprintf("%s 的%s %+d（当前 %d）", srcName, cmpOr(dim.Name, dim.ID), ch.Delta, next))
		}
		applied = append(applied, *ch)
	}
	return applied, summaries, rejected
}

func findOrCreateEdge(graph *RelationshipGraph, src, dst string) *RelationshipEdge {
	for i := range graph.Edges {
		if graph.Edges[i].SourceID == src && graph.Edges[i].TargetID == dst {
			if graph.Edges[i].Values == nil {
				graph.Edges[i].Values = map[string]int{}
			}
			return &graph.Edges[i]
		}
	}
	graph.Edges = append(graph.Edges, RelationshipEdge{
		SourceID: src,
		TargetID: dst,
		Values:   map[string]int{},
		Revealed: true,
	})
	return &graph.Edges[len(graph.Edges)-1]
}

func filterKnownFactIDs(known, proposed []string) []string {
	if len(proposed) == 0 || len(known) == 0 {
		return nil
	}
	knownSet := make(map[string]struct{}, len(known))
	for _, id := range known {
		knownSet[id] = struct{}{}
	}
	var out []string
	for _, id := range proposed {
		id = strings.TrimSpace(id)
		if _, ok := knownSet[id]; ok && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

func trimNonEmpty(items []string) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		if trimmed := strings.TrimSpace(item); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

// MatchPortraitVariant resolves the best PortraitVariant label for a character
// given an explicit tag from the model, optional selfState mood/statusTags, and
// generated dialogue text. Returns "" when no variant matches.
func MatchPortraitVariant(card models.CharacterCard, explicit string, selfState *NPCSelfState, text string) string {
	explicit = strings.TrimSpace(explicit)
	if len(card.PortraitVariants) == 0 {
		return explicit
	}
	if explicit != "" {
		return matchExplicitPortraitVariant(card.PortraitVariants, explicit)
	}
	if selfState != nil {
		if v := matchPortraitTerm(card.PortraitVariants, selfState.Mood); v != "" {
			return v
		}
		for _, tag := range selfState.StatusTags {
			if v := matchPortraitTerm(card.PortraitVariants, tag); v != "" {
				return v
			}
		}
	}
	return matchPortraitText(card.PortraitVariants, text)
}

func matchExplicitPortraitVariant(variants []models.PortraitVariant, explicit string) string {
	for _, pv := range variants {
		id := strings.TrimSpace(pv.ID)
		label := strings.TrimSpace(pv.Label)
		if strings.EqualFold(id, explicit) || strings.EqualFold(label, explicit) {
			return cmpOr(label, id)
		}
	}
	return explicit
}

func matchPortraitTerm(variants []models.PortraitVariant, term string) string {
	term = strings.TrimSpace(term)
	if term == "" {
		return ""
	}
	for _, pv := range variants {
		label := strings.TrimSpace(pv.Label)
		id := strings.TrimSpace(pv.ID)
		trigger := strings.TrimSpace(pv.Trigger)
		if label != "" && (strings.EqualFold(term, label) || strings.Contains(term, label) || strings.Contains(label, term)) {
			return cmpOr(label, id)
		}
		if id != "" && strings.EqualFold(term, id) {
			return cmpOr(label, id)
		}
		if trigger != "" && strings.Contains(trigger, term) {
			return cmpOr(label, id)
		}
	}
	return ""
}

func matchPortraitText(variants []models.PortraitVariant, text string) string {
	body := strings.TrimSpace(text)
	if body == "" {
		return ""
	}
	for _, pv := range variants {
		label := strings.TrimSpace(pv.Label)
		if label != "" && strings.Contains(body, label) {
			return cmpOr(label, strings.TrimSpace(pv.ID))
		}
	}
	return ""
}
