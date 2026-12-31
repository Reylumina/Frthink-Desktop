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
	result := SettlementResult{
		Narration: strings.TrimSpace(proposal.Narration),
	}

	charByID := make(map[string]models.CharacterCard, len(chars))
	for _, c := range chars {
		charByID[c.ID] = c
	}

	// 1. Filter speakers to known, enabled, alive characters and strip unauthorized basisFactIds.
	for _, sp := range proposal.Speakers {
		if _, ok := charByID[sp.ID]; !ok {
			result.RejectedReasons = append(result.RejectedReasons, fmt.Sprintf("speaker %s not found", sp.ID))
			continue
		}
		cs := session.World.CharacterStates[sp.ID]
		if cs.Deceased {
			result.RejectedReasons = append(result.RejectedReasons, fmt.Sprintf("speaker %s is deceased", sp.ID))
			continue
		}
		sp.BasisFactIDs = filterKnownFactIDs(cs.KnownFactIDs, sp.BasisFactIDs)
		result.Speakers = append(result.Speakers, sp)
	}

	// 2. Validate components against the 5-kind whitelist (forbidding TIME_SKIP & TEXT).
	currentLoc, _ := findLocation(session.World.Locations, session.World.PlayerLocationID)
	facilityIDs := make(map[string]struct{}, len(currentLoc.Facilities))
	for _, f := range currentLoc.Facilities {
		facilityIDs[f.ID] = struct{}{}
	}
	for _, rc := range proposal.Components {
		kind := ComponentKind(strings.ToUpper(strings.TrimSpace(cmpOr(rc.Component, rc.Kind))))
		if _, ok := allowedComponentKinds[kind]; !ok {
			result.RejectedReasons = append(result.RejectedReasons, fmt.Sprintf("component kind %s rejected", kind))
			continue
		}
		content := strings.TrimSpace(cmpOr(rc.Content, rc.Text))
		if kind == ComponentChoice {
			opts := trimNonEmpty(rc.Options)
			if len(opts) < 2 || len(opts) > 4 {
				result.RejectedReasons = append(result.RejectedReasons, "CHOICE component must have 2-4 options")
				continue
			}
			rc.Options = opts
		}
		if kind == ComponentDocument || kind == ComponentItem {
			if rc.ReferenceID != "" {
				if _, ok := facilityIDs[rc.ReferenceID]; !ok {
					result.RejectedReasons = append(result.RejectedReasons, fmt.Sprintf("%s reference %s not in current location", kind, rc.ReferenceID))
					continue
				}
			}
		}
		if kind == ComponentMessage && rc.ReferenceID != "" {
			if cs, ok := session.World.CharacterStates[rc.ReferenceID]; ok && cs.LocationID == session.World.PlayerLocationID {
				result.RejectedReasons = append(result.RejectedReasons, fmt.Sprintf("MESSAGE sender %s is in same scene", rc.ReferenceID))
				continue
			}
		}
		result.Components = append(result.Components, Component{
			Kind:        kind,
			Title:       strings.TrimSpace(rc.Title),
			Content:     content,
			ReferenceID: strings.TrimSpace(rc.ReferenceID),
			Options:     rc.Options,
		})
	}

	// 3. Apply signed net-sum relationship changes per (sourceId, targetId, dimensionId).
	appliedRels, relChanges, relRejected := applyRelationshipChanges(&session.World, proposal.Relationships, charByID)
	result.AppliedRelationships = appliedRels
	result.Changes = append(result.Changes, relChanges...)
	result.RejectedReasons = append(result.RejectedReasons, relRejected...)

	// 4. Clamp and apply numeric deltas.
	if len(proposal.NumberDeltas) > 0 {
		result.AppliedNumberDeltas = map[string]int{}
		for i := range session.World.Numbers {
			num := &session.World.Numbers[i]
			delta, ok := proposal.NumberDeltas[num.ID]
			if !ok || delta == 0 {
				continue
			}
			if num.MaxStep > 0 {
				delta = max(-num.MaxStep, min(num.MaxStep, delta))
			}
			next := num.Value + delta
			if num.Max > num.Min || num.Max != 0 || num.Min != 0 {
				next = max(num.Min, min(num.Max, next))
			}
			actualDelta := next - num.Value
			if actualDelta != 0 {
				num.Value = next
				result.AppliedNumberDeltas[num.ID] = actualDelta
				result.Changes = append(result.Changes, fmt.Sprintf("%s %+d（当前 %d）", cmpOr(num.Name, num.ID), actualDelta, num.Value))
			}
		}
	}

	// 5. Validate and apply variable changes.
	for varID, nextVal := range proposal.VariableChanges {
		for i := range session.World.Variables {
			v := &session.World.Variables[i]
			if v.ID != varID {
				continue
			}
			if len(v.Allowed) > 0 && !slices.Contains(v.Allowed, nextVal) {
				result.RejectedReasons = append(result.RejectedReasons, fmt.Sprintf("variable %s value %q not allowed", varID, nextVal))
				break
			}
			if v.Value != nextVal {
				v.Value = nextVal
				result.Changes = append(result.Changes, fmt.Sprintf("%s 设为 %s", cmpOr(v.Name, v.ID), nextVal))
			}
			break
		}
	}

	// 6. Cap and validate candidate facts (model candidates only).
	candLimit := min(len(proposal.CandidateFacts), maxCandidateFacts)
	existingFactIDs := make(map[string]struct{}, len(session.World.Facts))
	for _, f := range session.World.Facts {
		existingFactIDs[f.ID] = struct{}{}
	}
	for _, cf := range proposal.CandidateFacts[:candLimit] {
		fType := strings.ToLower(strings.TrimSpace(cf.Type))
		if _, ok := allowedCandidateFactTypes[fType]; !ok {
			result.RejectedReasons = append(result.RejectedReasons, fmt.Sprintf("candidate fact type %q rejected", cf.Type))
			continue
		}
		summary := strings.TrimSpace(cf.Summary)
		if summary == "" {
			result.RejectedReasons = append(result.RejectedReasons, "candidate fact summary is empty")
			continue
		}
		if cf.LocationID != "" {
			if _, ok := findLocation(session.World.Locations, cf.LocationID); !ok {
				result.RejectedReasons = append(result.RejectedReasons, fmt.Sprintf("candidate fact location %s not found", cf.LocationID))
				continue
			}
		}
		factID := strings.TrimSpace(cf.ID)
		if factID == "" {
			factID = fmt.Sprintf("%s:%s", fType, models.NewID()[:8])
		}
		if _, dup := existingFactIDs[factID]; dup {
			result.RejectedReasons = append(result.RejectedReasons, fmt.Sprintf("duplicate fact id %s", factID))
			continue
		}
		existingFactIDs[factID] = struct{}{}
		vis := FactVisibility(strings.ToUpper(strings.TrimSpace(cf.Visibility)))
		if vis != FactPrivate && vis != FactWitnessed && vis != FactPublic {
			vis = FactPrivate
		}
		fact := WorldFact{
			ID:             factID,
			Type:           fType,
			Summary:        summary,
			SubjectID:      cf.SubjectID,
			TargetID:       cf.TargetID,
			LocationID:     cmpOr(cf.LocationID, session.World.PlayerLocationID),
			Day:            session.World.Clock.Day,
			Slot:           session.World.Clock.Slot,
			Witnesses:      slices.Clone(cf.Witnesses),
			Visibility:     vis,
			Authority:      FactModelCandidate,
			Status:         FactActive,
			IdempotencyKey: cf.IdempotencyKey,
			ExpiresDay:     cf.ExpiresDay,
		}
		session.World.Facts = append(session.World.Facts, fact)
		result.AddedFacts = append(result.AddedFacts, fact)
		result.Changes = append(result.Changes, "新增事实："+truncateRunes(summary, 40))
	}

	// 7. Cap suggestedActions (advanceSlot forced false).
	for _, sa := range proposal.SuggestedActions {
		if len(result.SuggestedActions) >= maxSuggestedActions {
			break
		}
		label := strings.TrimSpace(sa.Label)
		if label == "" {
			continue
		}
		result.SuggestedActions = append(result.SuggestedActions, SuggestedAction{
			Label:       label,
			Description: strings.TrimSpace(sa.Description),
			AdvanceSlot: false,
		})
	}

	// 8. Cap proactiveMessages (deduplicated by senderId+intentTag, exclude same-scene NPCs).
	seenPM := map[string]struct{}{}
	for _, pm := range proposal.ProactiveMessages {
		if len(result.ProactiveMessages) >= maxProactiveMessages {
			break
		}
		sender := strings.TrimSpace(pm.SenderID)
		tag := strings.TrimSpace(pm.IntentTag)
		if sender == "" || tag == "" {
			continue
		}
		cs, ok := session.World.CharacterStates[sender]
		if !ok || cs.Deceased || AreLocationsAdjacentHierarchy(session.World.Locations, cs.LocationID, session.World.PlayerLocationID) {
			continue
		}
		key := sender + "|" + tag
		if _, dup := seenPM[key]; dup {
			continue
		}
		seenPM[key] = struct{}{}
		pm.BasisFactIDs = filterKnownFactIDs(cs.KnownFactIDs, pm.BasisFactIDs)
		result.ProactiveMessages = append(result.ProactiveMessages, pm)
	}

	// 9. Cap backgroundInteractions (exclude player's current location).
	// Record concise background logs and create private facts known only to participating absent characters.
	for _, bi := range proposal.BackgroundInteractions {
		if len(result.BackgroundInteractions) >= maxBackgroundInteractions {
			break
		}
		summary := strings.TrimSpace(bi.Summary)
		if bi.LocationID == "" || bi.LocationID == session.World.PlayerLocationID || summary == "" {
			continue
		}
		var participants []string
		for _, pid := range bi.ParticipantIDs {
			pid = strings.TrimSpace(pid)
			if pid == "" || slices.Contains(participants, pid) {
				continue
			}
			cs, ok := session.World.CharacterStates[pid]
			if !ok {
				if _, knownCard := charByID[pid]; !knownCard {
					continue
				}
			}
			if cs.Deceased || cs.LocationID == session.World.PlayerLocationID {
				continue
			}
			participants = append(participants, pid)
		}
		if len(participants) == 0 {
			continue
		}
		bi.ParticipantIDs = participants
		result.BackgroundInteractions = append(result.BackgroundInteractions, bi)
		session.World.BackgroundRecords = append(session.World.BackgroundRecords, BackgroundRecord{
			ID:             "bg:" + models.NewID()[:8],
			Time:           session.World.Clock.Label(),
			ParticipantIDs: slices.Clone(participants),
			LocationID:     bi.LocationID,
			Summary:        summary,
			Kind:           bi.Kind,
		})
		bgFact := WorldFact{
			ID:              "bgfact:" + models.NewID()[:8],
			Type:            "background",
			Summary:         summary,
			LocationID:      bi.LocationID,
			Day:             session.World.Clock.Day,
			Slot:            session.World.Clock.Slot,
			Witnesses:       slices.Clone(participants),
			Visibility:      FactPrivate,
			Authority:       FactModelCandidate,
			Status:          FactActive,
			EvidenceFactIDs: slices.Clone(bi.EvidenceFactIDs),
		}
		session.World.Facts = append(session.World.Facts, bgFact)
		result.AddedFacts = append(result.AddedFacts, bgFact)
		for _, pid := range participants {
			cs := session.World.CharacterStates[pid]
			if !slices.Contains(cs.KnownFactIDs, bgFact.ID) {
				cs.KnownFactIDs = append(cs.KnownFactIDs, bgFact.ID)
				session.World.CharacterStates[pid] = cs
			}
		}
	}
	capBackgroundRecords(&session.World)

	// 10. Resolve triggered events & add planned events (capped at 2).
	for _, evID := range proposal.EventIDs {
		evID = strings.TrimSpace(evID)
		if evID == "" || slices.Contains(session.World.ResolvedEventIDs, evID) {
			continue
		}
		session.World.ResolvedEventIDs = append(session.World.ResolvedEventIDs, evID)
		result.ResolvedEventIDs = append(result.ResolvedEventIDs, evID)
		result.Changes = append(result.Changes, "触发事件："+evID)
	}
	for _, pe := range proposal.PlannedEvents[:min(len(proposal.PlannedEvents), maxPlannedEvents)] {
		title := strings.TrimSpace(pe.Title)
		if title == "" {
			continue
		}
		session.World.PresetEvents = append(session.World.PresetEvents, SceneEvent{
			ID:         "director-evt-" + models.NewID()[:8],
			Label:      title,
			Summary:    strings.TrimSpace(pe.Summary),
			LocationID: cmpOr(pe.LocationID, session.World.PlayerLocationID),
			WhenLabel:  cmpOr(pe.WhenLabel, "稍后"),
		})
	}

	// 11. Time lock event IDs (program cap 4, reject resolved or director-evt- IDs).
	for _, id := range proposal.TimeLockEventIDs {
		if len(result.TimeLockEventIDs) >= maxTimeLockEvents {
			break
		}
		id = strings.TrimSpace(id)
		if id == "" || strings.HasPrefix(id, "director-evt-") || slices.Contains(session.World.ResolvedEventIDs, id) {
			continue
		}
		if !slices.Contains(result.TimeLockEventIDs, id) {
			result.TimeLockEventIDs = append(result.TimeLockEventIDs, id)
		}
	}
	session.World.TimeLockEventIDs = slices.Clone(result.TimeLockEventIDs)

	// 11b. Advance clock / schedules if requested and not time-locked, then evaluate story arcs.
	if req.AdvanceSlot && len(session.World.TimeLockEventIDs) == 0 {
		session.World.Clock = AdvanceClock(session.World.Clock, 1)
		result.Changes = append(result.Changes, fmt.Sprintf("时间推进至：%s", session.World.Clock.Label()))
		result.Changes = append(result.Changes, AdvanceCharacterSchedules(&session.World, chars)...)
	}
	result.Changes = append(result.Changes, EvaluateStoryArcs(&session.World)...)

	// 12. Build lines and record the settled Turn.
	lines := make([]Line, 0, len(result.Speakers))
	for _, sp := range result.Speakers {
		if strings.TrimSpace(sp.Text) == "" {
			continue
		}
		name := sp.ID
		if c, ok := charByID[sp.ID]; ok && c.Name != "" {
			name = c.Name
		}
		lines = append(lines, Line{
			SpeakerID:   sp.ID,
			SpeakerName: name,
			Text:        strings.TrimSpace(sp.Text),
		})
	}

	now := models.Now()
	turn := Turn{
		ID:               cmpOr(req.ID, models.NewID()),
		Action:           req.Action,
		ActorID:          req.ActorID,
		Input:            req.Input,
		Narration:        result.Narration,
		Lines:            lines,
		Components:       result.Components,
		SuggestedActions: result.SuggestedActions,
		Changes:          result.Changes,
		CreatedAt:        now,
	}
	session.Turns = append(session.Turns, turn)
	session.Revision++
	session.UpdatedAt = now
	return turn, result, nil
}

// applyRelationshipChanges merges deltas per (sourceId, targetId, dimensionId)
// using signed net-sum, checking |sum| <= maxStep and min <= current+sum <= max.
func applyRelationshipChanges(world *World, changes []RelationshipChange, charByID map[string]models.CharacterCard) ([]RelationshipChange, []string, []string) {
	if len(changes) == 0 {
		return nil, nil, nil
	}
	dimByID := make(map[string]RelationshipDimension, len(world.Relationships.Dimensions))
	for _, d := range world.Relationships.Dimensions {
		if d.MaxStep <= 0 {
			d.MaxStep = 10
		}
		if d.Min == 0 && d.Max == 0 {
			d.Min = -100
			d.Max = 100
		}
		dimByID[d.ID] = d
	}

	type relKey struct{ src, dst, dim string }
	order := make([]relKey, 0, len(changes))
	merged := make(map[relKey]*RelationshipChange, len(changes))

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
		k := relKey{src, dst, dimID}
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

	var applied []RelationshipChange
	var summaries []string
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
		for _, pv := range card.PortraitVariants {
			if strings.EqualFold(strings.TrimSpace(pv.ID), explicit) || strings.EqualFold(strings.TrimSpace(pv.Label), explicit) {
				return cmpOr(strings.TrimSpace(pv.Label), strings.TrimSpace(pv.ID))
			}
		}
		return explicit
	}
	matchTerm := func(term string) string {
		term = strings.TrimSpace(term)
		if term == "" {
			return ""
		}
		for _, pv := range card.PortraitVariants {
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
	if selfState != nil {
		if v := matchTerm(selfState.Mood); v != "" {
			return v
		}
		for _, tag := range selfState.StatusTags {
			if v := matchTerm(tag); v != "" {
				return v
			}
		}
	}
	if body := strings.TrimSpace(text); body != "" {
		for _, pv := range card.PortraitVariants {
			label := strings.TrimSpace(pv.Label)
			if label != "" && strings.Contains(body, label) {
				return cmpOr(label, strings.TrimSpace(pv.ID))
			}
		}
	}
	return ""
}
