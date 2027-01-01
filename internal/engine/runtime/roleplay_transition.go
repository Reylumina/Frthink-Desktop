package runtime

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"

	"frthink/internal/core/models"
	"frthink/internal/core/roleplay"
)

// RunRoleplayTransition runs an LLM-predicted route move or time-skip
// transition. When the prediction requests player interception
// (StopForPlayer=true), session.PendingTransition is recorded and the player is
// left at the intermediate state so they can interact and later resume.
func (r *ProviderRuntime) RunRoleplayTransition(
	ctx context.Context,
	settings models.AppSettings,
	provider models.ProviderSetting,
	apiKey string,
	session *roleplay.Session,
	targetLocationID string,
	advanceSlots int,
	resume bool,
	chars []models.CharacterCard,
	_ []models.WorldbookEntry,
) (roleplay.Turn, error) {
	if session == nil {
		return roleplay.Turn{}, errors.New("session is nil")
	}
	session.World.Normalize()

	dest, slots, moving, err := resolveTransitionTarget(session, targetLocationID, advanceSlots, resume)
	if err != nil {
		return roleplay.Turn{}, err
	}

	req := roleplay.TransitionRequest{
		DestinationID: dest,
		AdvanceSlots:  slots,
		Resume:        resume,
	}
	messages, err := roleplay.BuildTransitionPredictionMessages(*session, req, chars)
	if err != nil {
		return roleplay.Turn{}, err
	}
	raw, err := r.completeRoleplay(ctx, settings, provider, apiKey, messages, roleplayDirectorTemp)
	if err != nil {
		return roleplay.Turn{}, err
	}
	pred := roleplay.ParseTransitionPrediction(raw)

	now := models.Now()
	action, input := transitionActionInput(session, dest, slots, moving, resume)
	if pred.StopForPlayer {
		return applyTransitionStop(session, pred, dest, slots, action, input, chars, now), nil
	}
	if !moving && len(session.World.TimeLockEventIDs) > 0 {
		return roleplay.Turn{}, errors.New("当前现场事件未解决，暂无法推进时间")
	}
	return applyTransitionArrival(session, pred, dest, slots, moving, action, input, chars, now), nil
}

func resolveTransitionTarget(
	session *roleplay.Session,
	targetLocationID string,
	advanceSlots int,
	resume bool,
) (dest string, slots int, moving bool, err error) {
	dest = strings.TrimSpace(targetLocationID)
	slots = advanceSlots
	if resume && session.PendingTransition != nil {
		if dest == "" {
			dest = strings.TrimSpace(session.PendingTransition.DestinationID)
		}
		if slots <= 0 {
			slots = session.PendingTransition.AdvanceSlots
		}
	}
	moving = dest != "" && dest != session.World.PlayerLocationID
	if dest != "" && !hasRoleplayLocation(session.World.Locations, dest) {
		return "", 0, false, errors.New("地点不存在")
	}
	if slots <= 0 && moving {
		slots = roleplay.RouteCost(session.World, session.World.PlayerLocationID, dest)
	}
	if !moving && slots <= 0 {
		slots = 1
	}
	return dest, slots, moving, nil
}

func transitionActionInput(
	session *roleplay.Session,
	dest string,
	slots int,
	moving, resume bool,
) (roleplay.ActionType, string) {
	action := roleplay.ActionTime
	input := fmt.Sprintf("推进 %d 时段", slots)
	if moving {
		action = roleplay.ActionMove
		input = roleplayLocationName(session.World.Locations, dest)
	}
	if resume {
		input = "继续前往：" + input
	}
	return action, input
}

func applyTransitionStop(
	session *roleplay.Session,
	pred roleplay.TransitionPrediction,
	dest string,
	slots int,
	action roleplay.ActionType,
	input string,
	chars []models.CharacterCard,
	now models.Date,
) roleplay.Turn {
	var changes []string
	elapsed := max(pred.ElapsedSlots, 0)
	if slots > 0 {
		elapsed = min(elapsed, slots)
	}
	if midLoc := strings.TrimSpace(pred.ArrivedLocationID); midLoc != "" && midLoc != dest && hasRoleplayLocation(session.World.Locations, midLoc) {
		session.World.PlayerLocationID = midLoc
		session.World.PlayerHiddenInSpotID = ""
		changes = append(changes, "中途停留："+roleplayLocationName(session.World.Locations, midLoc))
	}
	changes = advanceTransitionWorld(session, chars, elapsed, changes)
	changes = append(changes, roleplay.EvaluateStoryArcs(&session.World)...)
	remaining := max(slots-elapsed, 0)
	reason := cmp.Or(strings.TrimSpace(pred.StopReason), "途中遭遇事件，暂缓前往")
	session.PendingTransition = &roleplay.PendingTransition{
		Time:          session.World.Clock.Label(),
		DestinationID: dest,
		AdvanceSlots:  remaining,
		Reason:        reason,
	}
	changes = append(changes, "转场暂停："+reason)
	turn := roleplay.Turn{
		ID:        models.NewID(),
		Action:    action,
		Input:     input,
		Narration: cmp.Or(strings.TrimSpace(pred.Narration), reason),
		Changes:   changes,
		CreatedAt: now,
	}
	return recordTransitionTurn(session, turn, now)
}

func applyTransitionArrival(
	session *roleplay.Session,
	pred roleplay.TransitionPrediction,
	dest string,
	slots int,
	moving bool,
	action roleplay.ActionType,
	input string,
	chars []models.CharacterCard,
	now models.Date,
) roleplay.Turn {
	var changes []string
	if moving {
		session.World.PlayerLocationID = dest
		session.World.PlayerHiddenInSpotID = ""
		changes = append(changes, "前往："+roleplayLocationName(session.World.Locations, dest))
	}
	elapsed := slots
	if pred.ElapsedSlots > 0 {
		elapsed = pred.ElapsedSlots
	}
	changes = advanceTransitionWorld(session, chars, elapsed, changes)
	changes = append(changes, roleplay.EvaluateStoryArcs(&session.World)...)
	session.PendingTransition = nil
	turn := roleplay.Turn{
		ID:        models.NewID(),
		Action:    action,
		Input:     input,
		Narration: strings.TrimSpace(pred.Narration),
		Changes:   changes,
		CreatedAt: now,
	}
	return recordTransitionTurn(session, turn, now)
}

func advanceTransitionWorld(
	session *roleplay.Session,
	chars []models.CharacterCard,
	elapsed int,
	changes []string,
) []string {
	if elapsed <= 0 {
		return changes
	}
	session.World.Clock = roleplay.AdvanceClock(session.World.Clock, elapsed)
	changes = append(changes, fmt.Sprintf("时间推进至：%s", session.World.Clock.Label()))
	if len(chars) > 0 {
		changes = append(changes, roleplay.AdvanceCharacterSchedules(&session.World, chars)...)
	}
	return changes
}

func recordTransitionTurn(session *roleplay.Session, turn roleplay.Turn, now models.Date) roleplay.Turn {
	session.Turns = append(session.Turns, turn)
	session.Revision++
	session.UpdatedAt = now
	return turn
}

func hasRoleplayLocation(locs []roleplay.Location, id string) bool {
	for _, loc := range locs {
		if loc.ID == id {
			return true
		}
	}
	return false
}

func roleplayLocationName(locs []roleplay.Location, id string) string {
	for _, loc := range locs {
		if loc.ID == id {
			return cmp.Or(strings.TrimSpace(loc.Name), loc.ID)
		}
	}
	return id
}
