package roleplay

import (
	"fmt"
	"slices"
	"strings"

	"frthink/internal/core/models"
	"frthink/internal/textutil"
)

type turnSettlement struct {
	session  *Session
	req      TurnRequest
	proposal DirectorProposal
	chars    []models.CharacterCard
	charByID map[string]models.CharacterCard
	result   SettlementResult
}

func newTurnSettlement(session *Session, req TurnRequest, proposal DirectorProposal, chars []models.CharacterCard) *turnSettlement {
	charByID := make(map[string]models.CharacterCard, len(chars))
	for _, c := range chars {
		charByID[c.ID] = c
	}
	return &turnSettlement{
		session:  session,
		req:      req,
		proposal: proposal,
		chars:    chars,
		charByID: charByID,
		result:   SettlementResult{Narration: strings.TrimSpace(proposal.Narration)},
	}
}

// 1. Filter speakers to known, enabled, alive characters and strip unauthorized basisFactIds.
func (s *turnSettlement) filterSpeakers() {
	for _, sp := range s.proposal.Speakers {
		if _, ok := s.charByID[sp.ID]; !ok {
			s.result.RejectedReasons = append(s.result.RejectedReasons, fmt.Sprintf("speaker %s not found", sp.ID))
			continue
		}
		cs := s.session.World.CharacterStates[sp.ID]
		if cs.Deceased {
			s.result.RejectedReasons = append(s.result.RejectedReasons, fmt.Sprintf("speaker %s is deceased", sp.ID))
			continue
		}
		sp.BasisFactIDs = filterKnownFactIDs(cs.KnownFactIDs, sp.BasisFactIDs)
		s.result.Speakers = append(s.result.Speakers, sp)
	}
}

// 2. Validate components against the 5-kind whitelist (forbidding TIME_SKIP & TEXT).
func (s *turnSettlement) validateComponents() {
	currentLoc, _ := findLocation(s.session.World.Locations, s.session.World.PlayerLocationID)
	facilityIDs := make(map[string]struct{}, len(currentLoc.Facilities))
	for _, f := range currentLoc.Facilities {
		facilityIDs[f.ID] = struct{}{}
	}
	for _, rc := range s.proposal.Components {
		component, rejection := validateComponent(rc, facilityIDs, s.session.World)
		if rejection != "" {
			s.result.RejectedReasons = append(s.result.RejectedReasons, rejection)
			continue
		}
		s.result.Components = append(s.result.Components, component)
	}
}

func validateComponent(rc rawComponentProposal, facilityIDs map[string]struct{}, world World) (Component, string) {
	kind := ComponentKind(strings.ToUpper(strings.TrimSpace(cmpOr(rc.Component, rc.Kind))))
	if _, ok := allowedComponentKinds[kind]; !ok {
		return Component{}, fmt.Sprintf("component kind %s rejected", kind)
	}
	content := strings.TrimSpace(cmpOr(rc.Content, rc.Text))
	if kind == ComponentChoice {
		opts := trimNonEmpty(rc.Options)
		if len(opts) < 2 || len(opts) > 4 {
			return Component{}, "CHOICE component must have 2-4 options"
		}
		rc.Options = opts
	}
	if rejection := validateComponentReference(kind, rc.ReferenceID, facilityIDs, world); rejection != "" {
		return Component{}, rejection
	}
	return Component{
		Kind:        kind,
		Title:       strings.TrimSpace(rc.Title),
		Content:     content,
		ReferenceID: strings.TrimSpace(rc.ReferenceID),
		Options:     rc.Options,
	}, ""
}

func validateComponentReference(kind ComponentKind, ref string, facilityIDs map[string]struct{}, world World) string {
	if ref == "" {
		return ""
	}
	switch kind {
	case ComponentDocument, ComponentItem:
		if _, ok := facilityIDs[ref]; !ok {
			return fmt.Sprintf("%s reference %s not in current location", kind, ref)
		}
	case ComponentMessage:
		if cs, ok := world.CharacterStates[ref]; ok && cs.LocationID == world.PlayerLocationID {
			return fmt.Sprintf("MESSAGE sender %s is in same scene", ref)
		}
	default:
	}
	return ""
}

// 3. Apply signed net-sum relationship changes per (sourceId, targetId, dimensionId).
func (s *turnSettlement) applyRelationships() {
	applied, changes, rejected := applyRelationshipChanges(&s.session.World, s.proposal.Relationships, s.charByID)
	s.result.AppliedRelationships = applied
	s.result.Changes = append(s.result.Changes, changes...)
	s.result.RejectedReasons = append(s.result.RejectedReasons, rejected...)
}

// 4. Clamp and apply numeric deltas.
func (s *turnSettlement) applyNumberDeltas() {
	if len(s.proposal.NumberDeltas) == 0 {
		return
	}
	s.result.AppliedNumberDeltas = map[string]int{}
	for i := range s.session.World.Numbers {
		s.applyNumberDelta(&s.session.World.Numbers[i])
	}
}

func (s *turnSettlement) applyNumberDelta(num *SceneNumber) {
	delta, ok := s.proposal.NumberDeltas[num.ID]
	if !ok || delta == 0 {
		return
	}
	next := clampNumberDelta(num, delta)
	actualDelta := next - num.Value
	if actualDelta == 0 {
		return
	}
	num.Value = next
	s.result.AppliedNumberDeltas[num.ID] = actualDelta
	s.result.Changes = append(s.result.Changes, fmt.Sprintf("%s %+d（当前 %d）", cmpOr(num.Name, num.ID), actualDelta, num.Value))
}

func clampNumberDelta(num *SceneNumber, delta int) int {
	if num.MaxStep > 0 {
		delta = max(-num.MaxStep, min(num.MaxStep, delta))
	}
	next := num.Value + delta
	if num.Max > num.Min || num.Max != 0 || num.Min != 0 {
		next = max(num.Min, min(num.Max, next))
	}
	return next
}

// 5. Validate and apply variable changes.
func (s *turnSettlement) applyVariableChanges() {
	for varID, nextVal := range s.proposal.VariableChanges {
		for i := range s.session.World.Variables {
			v := &s.session.World.Variables[i]
			if v.ID != varID {
				continue
			}
			s.applyVariableChange(v, varID, nextVal)
			break
		}
	}
}

func (s *turnSettlement) applyVariableChange(v *SceneVariable, varID, nextVal string) {
	if len(v.Allowed) > 0 && !slices.Contains(v.Allowed, nextVal) {
		s.result.RejectedReasons = append(s.result.RejectedReasons, fmt.Sprintf("variable %s value %q not allowed", varID, nextVal))
		return
	}
	if v.Value != nextVal {
		v.Value = nextVal
		s.result.Changes = append(s.result.Changes, fmt.Sprintf("%s 设为 %s", cmpOr(v.Name, v.ID), nextVal))
	}
}

// 6. Cap and validate candidate facts (model candidates only).
func (s *turnSettlement) appendCandidateFacts() {
	candLimit := min(len(s.proposal.CandidateFacts), maxCandidateFacts)
	existingFactIDs := make(map[string]struct{}, len(s.session.World.Facts))
	for _, f := range s.session.World.Facts {
		existingFactIDs[f.ID] = struct{}{}
	}
	for _, cf := range s.proposal.CandidateFacts[:candLimit] {
		s.appendCandidateFact(cf, existingFactIDs)
	}
}

func (s *turnSettlement) appendCandidateFact(cf CandidateFactProposal, existingFactIDs map[string]struct{}) {
	fType := strings.ToLower(strings.TrimSpace(cf.Type))
	if _, ok := allowedCandidateFactTypes[fType]; !ok {
		s.result.RejectedReasons = append(s.result.RejectedReasons, fmt.Sprintf("candidate fact type %q rejected", cf.Type))
		return
	}
	summary := strings.TrimSpace(cf.Summary)
	if summary == "" {
		s.result.RejectedReasons = append(s.result.RejectedReasons, "candidate fact summary is empty")
		return
	}
	if cf.LocationID != "" {
		if _, ok := findLocation(s.session.World.Locations, cf.LocationID); !ok {
			s.result.RejectedReasons = append(s.result.RejectedReasons, fmt.Sprintf("candidate fact location %s not found", cf.LocationID))
			return
		}
	}
	factID := strings.TrimSpace(cf.ID)
	if factID == "" {
		factID = fmt.Sprintf("%s:%s", fType, models.NewID()[:8])
	}
	if _, dup := existingFactIDs[factID]; dup {
		s.result.RejectedReasons = append(s.result.RejectedReasons, fmt.Sprintf("duplicate fact id %s", factID))
		return
	}
	existingFactIDs[factID] = struct{}{}
	fact := buildCandidateFact(cf, fType, summary, factID, candidateVisibility(cf.Visibility), s.session.World)
	s.session.World.Facts = append(s.session.World.Facts, fact)
	s.result.AddedFacts = append(s.result.AddedFacts, fact)
	s.result.Changes = append(s.result.Changes, "新增事实："+textutil.HeadRunes(summary, 40))
}

func candidateVisibility(raw string) FactVisibility {
	vis := FactVisibility(strings.ToUpper(strings.TrimSpace(raw)))
	if vis != FactPrivate && vis != FactWitnessed && vis != FactPublic {
		return FactPrivate
	}
	return vis
}

func buildCandidateFact(cf CandidateFactProposal, fType, summary, factID string, vis FactVisibility, world World) WorldFact {
	return WorldFact{
		ID:             factID,
		Type:           fType,
		Summary:        summary,
		SubjectID:      cf.SubjectID,
		TargetID:       cf.TargetID,
		LocationID:     cmpOr(cf.LocationID, world.PlayerLocationID),
		Day:            world.Clock.Day,
		Slot:           world.Clock.Slot,
		Witnesses:      slices.Clone(cf.Witnesses),
		Visibility:     vis,
		Authority:      FactModelCandidate,
		Status:         FactActive,
		IdempotencyKey: cf.IdempotencyKey,
		ExpiresDay:     cf.ExpiresDay,
	}
}

// 7. Cap suggestedActions (advanceSlot forced false).
func (s *turnSettlement) capSuggestedActions() {
	for _, sa := range s.proposal.SuggestedActions {
		if len(s.result.SuggestedActions) >= maxSuggestedActions {
			break
		}
		label := strings.TrimSpace(sa.Label)
		if label == "" {
			continue
		}
		s.result.SuggestedActions = append(s.result.SuggestedActions, SuggestedAction{
			Label:       label,
			Description: strings.TrimSpace(sa.Description),
			AdvanceSlot: false,
		})
	}
}

// 8. Cap proactiveMessages (deduplicated by senderId+intentTag, exclude same-scene NPCs).
func (s *turnSettlement) capProactiveMessages() {
	seenPM := map[string]struct{}{}
	for _, pm := range s.proposal.ProactiveMessages {
		if len(s.result.ProactiveMessages) >= maxProactiveMessages {
			break
		}
		s.appendProactiveMessage(pm, seenPM)
	}
}

func (s *turnSettlement) appendProactiveMessage(pm ProactiveMessageProposal, seenPM map[string]struct{}) {
	sender := strings.TrimSpace(pm.SenderID)
	tag := strings.TrimSpace(pm.IntentTag)
	if sender == "" || tag == "" {
		return
	}
	cs, ok := s.session.World.CharacterStates[sender]
	if !ok || cs.Deceased || AreLocationsAdjacentHierarchy(s.session.World.Locations, cs.LocationID, s.session.World.PlayerLocationID) {
		return
	}
	key := sender + "|" + tag
	if _, dup := seenPM[key]; dup {
		return
	}
	seenPM[key] = struct{}{}
	pm.BasisFactIDs = filterKnownFactIDs(cs.KnownFactIDs, pm.BasisFactIDs)
	s.result.ProactiveMessages = append(s.result.ProactiveMessages, pm)
}

// 9. Cap backgroundInteractions (exclude player's current location).
func (s *turnSettlement) applyBackgroundInteractions() {
	for _, bi := range s.proposal.BackgroundInteractions {
		if len(s.result.BackgroundInteractions) >= maxBackgroundInteractions {
			break
		}
		s.appendBackgroundInteraction(bi)
	}
	capBackgroundRecords(&s.session.World)
}

func (s *turnSettlement) appendBackgroundInteraction(bi BackgroundInteractionProposal) {
	summary := strings.TrimSpace(bi.Summary)
	if bi.LocationID == "" || bi.LocationID == s.session.World.PlayerLocationID || summary == "" {
		return
	}
	participants := s.filterBackgroundParticipants(bi.ParticipantIDs)
	if len(participants) == 0 {
		return
	}
	bi.ParticipantIDs = participants
	s.result.BackgroundInteractions = append(s.result.BackgroundInteractions, bi)
	s.session.World.BackgroundRecords = append(s.session.World.BackgroundRecords, newBackgroundRecord(bi, participants, summary, s.session.World.Clock))
	bgFact := newBackgroundFact(bi, participants, summary, s.session.World)
	s.session.World.Facts = append(s.session.World.Facts, bgFact)
	s.result.AddedFacts = append(s.result.AddedFacts, bgFact)
	s.learnBackgroundFact(participants, bgFact.ID)
}

func (s *turnSettlement) filterBackgroundParticipants(ids []string) []string {
	var participants []string
	for _, pid := range ids {
		pid = strings.TrimSpace(pid)
		if pid == "" || slices.Contains(participants, pid) {
			continue
		}
		if !s.isEligibleBackgroundParticipant(pid) {
			continue
		}
		participants = append(participants, pid)
	}
	return participants
}

func (s *turnSettlement) isEligibleBackgroundParticipant(pid string) bool {
	cs, ok := s.session.World.CharacterStates[pid]
	if !ok {
		if _, knownCard := s.charByID[pid]; !knownCard {
			return false
		}
	}
	return !cs.Deceased && cs.LocationID != s.session.World.PlayerLocationID
}

func newBackgroundRecord(bi BackgroundInteractionProposal, participants []string, summary string, clock WorldClock) BackgroundRecord {
	return BackgroundRecord{
		ID:             "bg:" + models.NewID()[:8],
		Time:           clock.Label(),
		ParticipantIDs: slices.Clone(participants),
		LocationID:     bi.LocationID,
		Summary:        summary,
		Kind:           bi.Kind,
	}
}

func newBackgroundFact(bi BackgroundInteractionProposal, participants []string, summary string, world World) WorldFact {
	return WorldFact{
		ID:              "bgfact:" + models.NewID()[:8],
		Type:            "background",
		Summary:         summary,
		LocationID:      bi.LocationID,
		Day:             world.Clock.Day,
		Slot:            world.Clock.Slot,
		Witnesses:       slices.Clone(participants),
		Visibility:      FactPrivate,
		Authority:       FactModelCandidate,
		Status:          FactActive,
		EvidenceFactIDs: slices.Clone(bi.EvidenceFactIDs),
	}
}

func (s *turnSettlement) learnBackgroundFact(participants []string, factID string) {
	for _, pid := range participants {
		cs := s.session.World.CharacterStates[pid]
		if slices.Contains(cs.KnownFactIDs, factID) {
			continue
		}
		cs.KnownFactIDs = append(cs.KnownFactIDs, factID)
		s.session.World.CharacterStates[pid] = cs
	}
}

func (s *turnSettlement) resolveEvents() {
	for _, evID := range s.proposal.EventIDs {
		evID = strings.TrimSpace(evID)
		if evID == "" || slices.Contains(s.session.World.ResolvedEventIDs, evID) {
			continue
		}
		s.session.World.ResolvedEventIDs = append(s.session.World.ResolvedEventIDs, evID)
		s.result.ResolvedEventIDs = append(s.result.ResolvedEventIDs, evID)
		s.result.Changes = append(s.result.Changes, "触发事件："+evID)
	}
}

func (s *turnSettlement) appendPlannedEvents() {
	limit := min(len(s.proposal.PlannedEvents), maxPlannedEvents)
	for _, pe := range s.proposal.PlannedEvents[:limit] {
		title := strings.TrimSpace(pe.Title)
		if title == "" {
			continue
		}
		s.session.World.PresetEvents = append(s.session.World.PresetEvents, SceneEvent{
			ID:         "director-evt-" + models.NewID()[:8],
			Label:      title,
			Summary:    strings.TrimSpace(pe.Summary),
			LocationID: cmpOr(pe.LocationID, s.session.World.PlayerLocationID),
			WhenLabel:  cmpOr(pe.WhenLabel, "稍后"),
		})
	}
}

// 11. Time lock event IDs (program cap 4, reject resolved or director-evt- IDs).
func (s *turnSettlement) applyTimeLock() {
	for _, id := range s.proposal.TimeLockEventIDs {
		if len(s.result.TimeLockEventIDs) >= maxTimeLockEvents {
			break
		}
		s.appendTimeLockEvent(id)
	}
	s.session.World.TimeLockEventIDs = slices.Clone(s.result.TimeLockEventIDs)
}

func (s *turnSettlement) appendTimeLockEvent(raw string) {
	id := strings.TrimSpace(raw)
	if id == "" || strings.HasPrefix(id, "director-evt-") || slices.Contains(s.session.World.ResolvedEventIDs, id) {
		return
	}
	if !slices.Contains(s.result.TimeLockEventIDs, id) {
		s.result.TimeLockEventIDs = append(s.result.TimeLockEventIDs, id)
	}
}

// 11b. Advance clock / schedules if requested and not time-locked, then evaluate story arcs.
func (s *turnSettlement) advanceClockAndEvaluateArcs() {
	if s.req.AdvanceSlot && len(s.session.World.TimeLockEventIDs) == 0 {
		s.session.World.Clock = AdvanceClock(s.session.World.Clock, 1)
		s.result.Changes = append(s.result.Changes, fmt.Sprintf("时间推进至：%s", s.session.World.Clock.Label()))
		s.result.Changes = append(s.result.Changes, AdvanceCharacterSchedules(&s.session.World, s.chars)...)
	}
	s.result.Changes = append(s.result.Changes, EvaluateStoryArcs(&s.session.World)...)
}

// 12. Build lines and record the settled Turn.
func (s *turnSettlement) finish() (Turn, SettlementResult, error) {
	lines := make([]Line, 0, len(s.result.Speakers))
	for _, sp := range s.result.Speakers {
		if strings.TrimSpace(sp.Text) == "" {
			continue
		}
		name := sp.ID
		if c, ok := s.charByID[sp.ID]; ok && c.Name != "" {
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
		ID:               cmpOr(s.req.ID, models.NewID()),
		Action:           s.req.Action,
		ActorID:          s.req.ActorID,
		Input:            s.req.Input,
		Narration:        s.result.Narration,
		Lines:            lines,
		Components:       s.result.Components,
		SuggestedActions: s.result.SuggestedActions,
		Changes:          s.result.Changes,
		CreatedAt:        now,
	}
	s.session.Turns = append(s.session.Turns, turn)
	s.session.Revision++
	s.session.UpdatedAt = now
	return turn, s.result, nil
}
