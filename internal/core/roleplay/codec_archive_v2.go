package roleplay

import (
	"cmp"
	"fmt"
)

func decodeArchiveV2States(storedStates []storedStateV2) (map[string]World, error) {
	stateByID := make(map[string]World, len(storedStates))
	for _, stored := range storedStates {
		if stored.ID == "" {
			continue
		}
		world, err := decodeArchiveV2State(stored)
		if err != nil {
			return nil, err
		}
		stateByID[stored.ID] = world
	}
	return stateByID, nil
}

func decodeArchiveV2State(stored storedStateV2) (World, error) {
	var world World
	if stored.Payload != "" {
		decoded, err := decodeWorldFlex([]byte(stored.Payload))
		if err != nil {
			return World{}, fmt.Errorf("%w: 演绎存档状态无效 %s", ErrCorruptedArchive, stored.ID)
		}
		world = decoded
	}
	world.Normalize()
	return world, nil
}

func decodeArchiveV2Session(stored storedSessionV2, stateByID map[string]World) (Session, error) {
	session := Session{
		ID:                stored.ID,
		Title:             cmp.Or(stored.Title, stored.PlayerName),
		ParentID:          stored.ParentID,
		PlayerCharacterID: stored.PlayerCardID,
		Revision:          stored.Revision,
		PendingTransition: stored.PendingTransition,
		PlaybackTurnID:    stored.PlaybackTurnID,
		PlaybackOffset:    stored.PlaybackOffset,
		CreatedAt:         stored.CreatedAt,
		UpdatedAt:         stored.UpdatedAt,
	}
	if stored.WorldStateID != "" {
		world, ok := cloneArchiveV2State(stateByID, stored.WorldStateID)
		if !ok {
			return Session{}, fmt.Errorf("%w: 演绎存档缺少世界状态: %s", ErrCorruptedArchive, stored.WorldStateID)
		}
		session.World = world
	}
	turns, err := decodeArchiveV2Turns(stored.Turns, stateByID)
	if err != nil {
		return Session{}, err
	}
	session.Turns = turns
	return session, nil
}

func decodeArchiveV2Turns(storedTurns []storedTurnV2, stateByID map[string]World) ([]Turn, error) {
	turns := make([]Turn, 0, len(storedTurns))
	for _, stored := range storedTurns {
		turn, err := decodeArchiveV2Turn(stored, stateByID)
		if err != nil {
			return nil, err
		}
		turns = append(turns, turn)
	}
	return turns, nil
}

func decodeArchiveV2Turn(stored storedTurnV2, stateByID map[string]World) (Turn, error) {
	turn := Turn{
		ID:                 stored.ID,
		Action:             stored.Action,
		ActorID:            stored.ActorID,
		Input:              stored.Input,
		Summary:            stored.Summary,
		Narration:          stored.Narration,
		Lines:              stored.Lines,
		Components:         stored.Components,
		SuggestedActions:   stored.SuggestedActions,
		Changes:            stored.Changes,
		Locked:             stored.Locked,
		BeforeWorld:        stored.BeforeWorld,
		ActiveVariantIndex: stored.ActiveVariantIndex,
		CreatedAt:          stored.CreatedAt,
	}
	if err := applyArchiveV2BeforeWorld(&turn, stored.BeforeStateID, stateByID); err != nil {
		return Turn{}, err
	}
	applyArchiveV2TurnFallbacks(&turn, stored)
	variants, err := decodeArchiveV2Variants(stored.Variants, stateByID)
	if err != nil {
		return Turn{}, err
	}
	turn.Variants = variants
	return turn, nil
}

func applyArchiveV2BeforeWorld(turn *Turn, stateID string, stateByID map[string]World) error {
	if turn.BeforeWorld != nil || stateID == "" {
		return nil
	}
	world, ok := cloneArchiveV2State(stateByID, stateID)
	if !ok {
		return fmt.Errorf("%w: 演绎存档回合前置状态缺失: %s", ErrCorruptedArchive, stateID)
	}
	turn.BeforeWorld = &world
	return nil
}

func applyArchiveV2TurnFallbacks(turn *Turn, stored storedTurnV2) {
	turn.Action = cmp.Or(turn.Action, ActionLegacy)
	turn.ActorID = cmp.Or(turn.ActorID, stored.SpeakerID)
	turn.Narration = cmp.Or(turn.Narration, stored.Reply)
	if len(turn.Lines) == 0 && len(stored.Performance) > 0 {
		turn.Lines = stored.Performance
	}
}

func decodeArchiveV2Variants(storedVariants []storedVariantV2, stateByID map[string]World) ([]TurnVariant, error) {
	if len(storedVariants) == 0 {
		return nil, nil
	}
	variants := make([]TurnVariant, 0, len(storedVariants))
	for _, stored := range storedVariants {
		variant, err := decodeArchiveV2Variant(stored, stateByID)
		if err != nil {
			return nil, err
		}
		variants = append(variants, variant)
	}
	return variants, nil
}

func decodeArchiveV2Variant(stored storedVariantV2, stateByID map[string]World) (TurnVariant, error) {
	variant := TurnVariant{
		ID:               stored.ID,
		Narration:        stored.Narration,
		Lines:            stored.Lines,
		Components:       stored.Components,
		SuggestedActions: stored.SuggestedActions,
		AfterWorld:       stored.AfterWorld,
		CreatedAt:        stored.CreatedAt,
	}
	applyArchiveV2VariantFallbacks(&variant, stored)
	if err := applyArchiveV2AfterWorld(&variant, stored.AfterStateID, stateByID); err != nil {
		return TurnVariant{}, err
	}
	return variant, nil
}

func applyArchiveV2VariantFallbacks(variant *TurnVariant, stored storedVariantV2) {
	variant.Narration = cmp.Or(variant.Narration, stored.Reply)
	if len(variant.Lines) == 0 && len(stored.Performance) > 0 {
		variant.Lines = stored.Performance
	}
}

func applyArchiveV2AfterWorld(variant *TurnVariant, stateID string, stateByID map[string]World) error {
	if variant.AfterWorld != nil || stateID == "" {
		return nil
	}
	world, ok := cloneArchiveV2State(stateByID, stateID)
	if !ok {
		return fmt.Errorf("%w: 演绎存档变体状态缺失: %s", ErrCorruptedArchive, stateID)
	}
	variant.AfterWorld = &world
	return nil
}

func cloneArchiveV2State(stateByID map[string]World, stateID string) (World, bool) {
	world, ok := stateByID[stateID]
	if !ok {
		return World{}, false
	}
	return CloneWorld(world), true
}
