package roleplay

import (
	"fmt"
	"slices"
	"strings"

	"frthink/internal/core/models"
)

const maxBackgroundRecords = 50

// EvaluateStoryArcs evaluates each active story arc's current stage condition
// against world clock, player location, numbers, and variables. It advances
// ActiveStageIndex when satisfied (or marks the arc COMPLETED past its last
// stage) and returns human-readable change summaries.
func EvaluateStoryArcs(world *World) []string {
	if world == nil {
		return nil
	}
	var changes []string
	for i := range world.StoryArcs {
		arc := &world.StoryArcs[i]
		if !strings.EqualFold(strings.TrimSpace(arc.Status), "ACTIVE") {
			continue
		}
		if len(arc.Stages) == 0 {
			continue
		}
		for arc.ActiveStageIndex >= 0 && arc.ActiveStageIndex < len(arc.Stages) {
			stage := arc.Stages[arc.ActiveStageIndex]
			if !arcConditionMatches(*world, stage.Condition) {
				break
			}
			arc.ActiveStageIndex++
			if arc.ActiveStageIndex >= len(arc.Stages) {
				arc.Status = "COMPLETED"
				changes = append(changes, fmt.Sprintf("剧情弧「%s」已完成", cmpOr(arc.Title, arc.ID)))
				break
			}
			next := arc.Stages[arc.ActiveStageIndex]
			changes = append(changes, fmt.Sprintf("剧情弧「%s」推进至：%s", cmpOr(arc.Title, arc.ID), cmpOr(next.Title, next.Goal)))
		}
	}
	return changes
}

func arcConditionMatches(world World, cond *ArcCondition) bool {
	if cond == nil {
		return false
	}
	matched, active := arcSlotCondition(world, cond)
	if active && !matched {
		return false
	}
	hasAny := active
	matched, active = arcLocationCondition(world, cond)
	if active && !matched {
		return false
	}
	hasAny = hasAny || active
	matched, active = arcNumberCondition(world, cond)
	if active && !matched {
		return false
	}
	hasAny = hasAny || active
	matched, active = arcVariableCondition(world, cond)
	if active && !matched {
		return false
	}
	return hasAny || active
}

func arcSlotCondition(world World, cond *ArcCondition) (matched, active bool) {
	if cond.Slot == "" {
		return false, false
	}
	return world.Clock.Slot == cond.Slot, true
}

func arcLocationCondition(world World, cond *ArcCondition) (matched, active bool) {
	locID := strings.TrimSpace(cond.LocationID)
	if locID == "" {
		return false, false
	}
	return world.PlayerLocationID == locID, true
}

func arcNumberCondition(world World, cond *ArcCondition) (matched, active bool) {
	numID := strings.TrimSpace(cond.NumberID)
	if numID == "" {
		return false, false
	}
	for _, n := range world.Numbers {
		if n.ID != numID {
			continue
		}
		if cond.MinValue != nil && n.Value < *cond.MinValue {
			return false, true
		}
		return true, true
	}
	return false, true
}

func arcVariableCondition(world World, cond *ArcCondition) (matched, active bool) {
	varKey := strings.TrimSpace(cond.VarKey)
	if varKey == "" {
		return false, false
	}
	for _, v := range world.Variables {
		if v.ID != varKey {
			continue
		}
		return v.Value == cond.VarValue, true
	}
	return false, true
}

// ApplyTopicHint creates or updates a DialogueTopic for charID from an NPC's
// trailing topic hint metadata, transitioning cleanly OPEN -> DISCUSSED -> RESOLVED.
func ApplyTopicHint(world *World, charID string, hint *NPCTopicHint) {
	if world == nil || hint == nil {
		return
	}
	cid := strings.TrimSpace(charID)
	ref := strings.TrimSpace(hint.Ref)
	if cid == "" || ref == "" {
		return
	}
	world.Normalize()

	nextStatus := topicStatusFromHint(hint)
	now := models.Now()
	for i := range world.DialogueTopics {
		t := &world.DialogueTopics[i]
		if t.CharacterID != cid || (t.ID != ref && t.Title != ref) {
			continue
		}
		if topicStatusRank(nextStatus) > topicStatusRank(t.Status) {
			t.Status = nextStatus
		}
		t.UpdatedAt = now
		return
	}

	world.DialogueTopics = append(world.DialogueTopics, DialogueTopic{
		ID:          ref,
		CharacterID: cid,
		Title:       ref,
		Status:      nextStatus,
		UpdatedAt:   now,
	})
}

func topicStatusFromHint(hint *NPCTopicHint) string {
	act := strings.ToLower(strings.TrimSpace(hint.Act))
	outcome := strings.ToLower(strings.TrimSpace(hint.Outcome))
	if outcome == "resolved" || act == "resolve" {
		return "RESOLVED"
	}
	switch act {
	case "answer", "agree", "refuse", "acknowledge", "deflect", "continue", "pause", "wait":
		return "DISCUSSED"
	}
	switch outcome {
	case "active", "waiting", "paused":
		return "DISCUSSED"
	}
	if act == "ask" || hint.NewInfo {
		return "OPEN"
	}
	return "OPEN"
}

func topicStatusRank(status string) int {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "RESOLVED":
		return 2
	case "DISCUSSED":
		return 1
	default:
		return 0
	}
}

// AdvanceCharacterSchedules dispatches enabled, alive, unlocked characters
// whose Schedule contains an entry matching world.Clock.Slot (enum code or
// Chinese label, case-insensitive). Updates LocationID and DailyActivity,
// appends concise records to BackgroundRecords (capped at 50), and returns
// human-readable change summaries.
func AdvanceCharacterSchedules(world *World, chars []models.CharacterCard) []string {
	if world == nil || len(chars) == 0 {
		return nil
	}
	world.Normalize()

	var changes []string
	nowLabel := world.Clock.Label()
	for _, card := range chars {
		if !card.IsEnabled() {
			continue
		}
		cs := world.CharacterStates[card.ID]
		if cs.Deceased || cs.Locked {
			continue
		}
		record, summary, changed := advanceCharacterSchedule(world, card, cs, nowLabel)
		if !changed {
			continue
		}
		world.BackgroundRecords = append(world.BackgroundRecords, record)
		changes = append(changes, summary)
	}
	capBackgroundRecords(world)
	return changes
}

func advanceCharacterSchedule(
	world *World,
	card models.CharacterCard,
	cs CharacterState,
	nowLabel string,
) (BackgroundRecord, string, bool) {
	matched := matchingScheduleSlot(card.Schedule, world.Clock.Slot)
	if matched == nil {
		return BackgroundRecord{}, "", false
	}
	nextLoc := strings.TrimSpace(matched.LocationID)
	nextAct := strings.TrimSpace(matched.Activity)
	locChanged := nextLoc != "" && nextLoc != cs.LocationID
	actChanged := nextAct != "" && nextAct != cs.DailyActivity
	if !locChanged && !actChanged {
		return BackgroundRecord{}, "", false
	}
	if nextLoc != "" {
		cs.LocationID = nextLoc
	}
	if nextAct != "" {
		cs.DailyActivity = nextAct
	}
	world.CharacterStates[card.ID] = cs
	summary := scheduleChangeSummary(*world, card, cs, locChanged, nextAct)
	record := BackgroundRecord{
		ID:             "sched:" + models.NewID()[:8],
		Time:           nowLabel,
		ParticipantIDs: []string{card.ID},
		LocationID:     cs.LocationID,
		Summary:        summary,
		Kind:           "schedule",
	}
	return record, summary, true
}

func matchingScheduleSlot(schedule []models.CharacterScheduleSlot, slot DaySlot) *models.CharacterScheduleSlot {
	for i := range schedule {
		if ds, ok := ParseDaySlot(schedule[i].Slot); ok && ds == slot {
			return &schedule[i]
		}
	}
	return nil
}

func scheduleChangeSummary(world World, card models.CharacterCard, cs CharacterState, locChanged bool, nextAct string) string {
	charName := cmpOr(card.Name, card.ID)
	locName := locationDisplayName(world, cs.LocationID)
	switch {
	case locChanged && nextAct != "":
		return fmt.Sprintf("%s前往%s（%s）", charName, locName, nextAct)
	case locChanged:
		return fmt.Sprintf("%s前往%s", charName, locName)
	default:
		return fmt.Sprintf("%s正在%s", charName, nextAct)
	}
}

func capBackgroundRecords(world *World) {
	if len(world.BackgroundRecords) > maxBackgroundRecords {
		world.BackgroundRecords = slices.Clone(world.BackgroundRecords[len(world.BackgroundRecords)-maxBackgroundRecords:])
	}
}

// ActiveBlockingEvents returns unresolved preset events at the player's current
// location matching optional slot and variable conditions. When the player is
// hidden in a hiding spot, no events block them.
func ActiveBlockingEvents(world World) []SceneEvent {
	if strings.TrimSpace(world.PlayerHiddenInSpotID) != "" {
		return nil
	}
	var out []SceneEvent
	for _, ev := range world.PresetEvents {
		if ev.ID == "" || slices.Contains(world.ResolvedEventIDs, ev.ID) {
			continue
		}
		if ev.LocationID != world.PlayerLocationID {
			continue
		}
		if len(ev.Slots) > 0 && !slices.Contains(ev.Slots, world.Clock.Slot) {
			continue
		}
		if !requiresMatch(world, ev.Requires) {
			continue
		}
		out = append(out, ev)
	}
	return out
}

// ResolveEvent marks eventID as resolved (deduplicated) and removes it from
// TimeLockEventIDs if present.
func ResolveEvent(world *World, eventID string) {
	if world == nil {
		return
	}
	id := strings.TrimSpace(eventID)
	if id == "" {
		return
	}
	if !slices.Contains(world.ResolvedEventIDs, id) {
		world.ResolvedEventIDs = append(world.ResolvedEventIDs, id)
	}
	if idx := slices.Index(world.TimeLockEventIDs, id); idx >= 0 {
		world.TimeLockEventIDs = slices.Delete(world.TimeLockEventIDs, idx, idx+1)
	}
}

// FilterRoleplayWorldbook selects enabled worldbook entries that should be
// mounted for the current roleplay context.
//   - "" or "ALWAYS": always mounted.
//   - "TRIGGERED" / "PROGRESSIVE": mounted when matching RoleplayLocationIDs,
//     RoleplayCharacterIDs (any presentCharIDs), or RoleplayKeywords (case-insensitive
//     substring match against inputText or current location name).
func FilterRoleplayWorldbook(world World, entries []models.WorldbookEntry, presentCharIDs []string, inputText string) []models.WorldbookEntry {
	var out []models.WorldbookEntry
	presentSet := roleplayCharacterSet(presentCharIDs)
	lowerInput := strings.ToLower(inputText)
	lowerLoc := strings.ToLower(locationDisplayName(world, world.PlayerLocationID))
	for _, entry := range entries {
		if roleplayWorldbookMounted(world, entry, presentSet, lowerInput, lowerLoc) {
			out = append(out, entry)
		}
	}
	return out
}

func roleplayCharacterSet(ids []string) map[string]struct{} {
	present := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if id != "" {
			present[id] = struct{}{}
		}
	}
	return present
}

func roleplayWorldbookMounted(
	world World,
	entry models.WorldbookEntry,
	present map[string]struct{},
	lowerInput string,
	lowerLoc string,
) bool {
	if !entry.Enabled {
		return false
	}
	switch strings.ToUpper(strings.TrimSpace(entry.RoleplayMountMode)) {
	case "", "ALWAYS":
		return true
	case "OFF", "DISABLED":
		return false
	case "TRIGGERED", "PROGRESSIVE":
		return roleplayWorldbookTriggersMatch(world, entry, present, lowerInput, lowerLoc)
	default:
		return false
	}
}

func roleplayWorldbookTriggersMatch(
	world World,
	entry models.WorldbookEntry,
	present map[string]struct{},
	lowerInput string,
	lowerLoc string,
) bool {
	if len(entry.RoleplayLocationIDs) > 0 && slices.Contains(entry.RoleplayLocationIDs, world.PlayerLocationID) {
		return true
	}
	for _, id := range entry.RoleplayCharacterIDs {
		if _, ok := present[id]; ok {
			return true
		}
	}
	for _, keyword := range entry.RoleplayKeywords {
		lowerKeyword := strings.ToLower(strings.TrimSpace(keyword))
		if lowerKeyword != "" && (strings.Contains(lowerInput, lowerKeyword) || strings.Contains(lowerLoc, lowerKeyword)) {
			return true
		}
	}
	return false
}
