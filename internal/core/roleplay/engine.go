package roleplay

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"frthink/internal/core/models"
)

// NewSession creates a fresh roleplay session seeded with a copy of world.
func NewSession(title string, world World, playerCharID string) Session {
	w := CloneWorld(world)
	if playerCharID != "" {
		w.PlayerCharacterID = playerCharID
	}
	if w.PlayerLocationID == "" && w.StartLocationID != "" {
		w.PlayerLocationID = w.StartLocationID
	}
	now := models.Now()
	s := Session{
		ID:                models.NewID(),
		Title:             cmpOr(strings.TrimSpace(title), "新演绎"),
		PlayerCharacterID: w.PlayerCharacterID,
		World:             w,
		Turns:             []Turn{},
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	return s
}

// EnsureStartTurn appends the initial START turn if the session has no turns yet.
func EnsureStartTurn(session *Session) Turn {
	if len(session.Turns) > 0 {
		return session.Turns[0]
	}
	now := models.Now()
	turn := Turn{
		ID:        "start:" + session.ID,
		Action:    ActionStart,
		Input:     "开始",
		Narration: "开始",
		CreatedAt: now,
	}
	session.Turns = append(session.Turns, turn)
	session.Revision++
	session.UpdatedAt = now
	return turn
}

// ApplyMove deterministically moves the player to destLocationID, advancing the clock by RouteCost.
func ApplyMove(session *Session, destLocationID string) (Turn, error) {
	return ApplyMoveWithChars(session, destLocationID, nil)
}

// ApplyMoveWithChars deterministically moves the player to destLocationID,
// advances the clock by RouteCost, dispatches character schedules when time
// advances, and evaluates active story arcs.
func ApplyMoveWithChars(session *Session, destLocationID string, chars []models.CharacterCard) (Turn, error) {
	dest := strings.TrimSpace(destLocationID)
	if _, ok := findLocation(session.World.Locations, dest); !ok {
		return Turn{}, errors.New("地点不存在")
	}
	from := session.World.PlayerLocationID
	cost := RouteCost(session.World, from, dest)
	session.World.PlayerLocationID = dest
	session.World.PlayerHiddenInSpotID = ""
	var changes []string
	destName := locationDisplayName(session.World, dest)
	changes = append(changes, "前往："+destName)
	if cost > 0 {
		session.World.Clock = AdvanceClock(session.World.Clock, cost)
		changes = append(changes, fmt.Sprintf("时间推进至：%s", session.World.Clock.Label()))
		if len(chars) > 0 {
			changes = append(changes, AdvanceCharacterSchedules(&session.World, chars)...)
		}
	}
	changes = append(changes, EvaluateStoryArcs(&session.World)...)
	return appendDirectTurn(session, ActionMove, "", destName, changes), nil
}

// ApplyTimeAdvance advances the world clock monotonically by slots (> 0).
func ApplyTimeAdvance(session *Session, slots int) (Turn, error) {
	return ApplyTimeAdvanceWithChars(session, slots, nil)
}

// ApplyTimeAdvanceWithChars advances the world clock monotonically by slots (> 0),
// dispatches character schedules, and evaluates active story arcs.
func ApplyTimeAdvanceWithChars(session *Session, slots int, chars []models.CharacterCard) (Turn, error) {
	if slots <= 0 {
		return Turn{}, errors.New("时间必须向前")
	}
	if len(session.World.TimeLockEventIDs) > 0 {
		return Turn{}, errors.New("当前现场事件未解决，暂无法推进时间")
	}
	session.World.Clock = AdvanceClock(session.World.Clock, slots)
	label := session.World.Clock.Label()
	changes := []string{fmt.Sprintf("时间推进至：%s", label)}
	if len(chars) > 0 {
		changes = append(changes, AdvanceCharacterSchedules(&session.World, chars)...)
	}
	changes = append(changes, EvaluateStoryArcs(&session.World)...)
	return appendDirectTurn(session, ActionTime, "", label, changes), nil
}

// ApplyStealth enters a hiding spot or leaves stealth when spotID is empty or "hide:leave".
func ApplyStealth(session *Session, spotID string) (Turn, error) {
	trimmed := strings.TrimSpace(spotID)
	if trimmed == "" || trimmed == "hide:leave" {
		if session.World.PlayerHiddenInSpotID == "" {
			return Turn{}, errors.New("当前不在藏身处")
		}
		session.World.PlayerHiddenInSpotID = ""
		return appendDirectTurn(session, ActionStealth, "", "离开藏身处", []string{"已离开藏身处"}), nil
	}
	loc, ok := findLocation(session.World.Locations, session.World.PlayerLocationID)
	if !ok {
		return Turn{}, errors.New("地点不存在")
	}
	var spotName string
	for _, s := range loc.HidingSpots {
		if s.ID == trimmed {
			spotName = cmpOr(s.Name, s.ID)
			break
		}
	}
	if spotName == "" {
		return Turn{}, errors.New("这个藏身处当前不可用")
	}
	session.World.PlayerHiddenInSpotID = trimmed
	return appendDirectTurn(session, ActionStealth, "", "藏身："+spotName, []string{"已藏身于：" + spotName}), nil
}

// ApplyManualPosition repositions a character without invoking the director.
func ApplyManualPosition(session *Session, charID, locationID string) (Turn, error) {
	if _, ok := findLocation(session.World.Locations, locationID); !ok {
		return Turn{}, errors.New("地点不存在")
	}
	session.World.Normalize()
	if charID == "player" || (session.PlayerCharacterID != "" && charID == session.PlayerCharacterID) {
		session.World.PlayerLocationID = locationID
	}
	cs := session.World.CharacterStates[charID]
	cs.LocationID = locationID
	session.World.CharacterStates[charID] = cs
	desc := fmt.Sprintf("调整站位：%s → %s", charID, locationDisplayName(session.World, locationID))
	return appendDirectTurn(session, ActionPosition, charID, desc, []string{desc}), nil
}

// MarkPhoneRead marks incoming mailbox messages for peerID as read and returns
// true if any message changed.
func MarkPhoneRead(session *Session, peerID string) bool {
	if session == nil {
		return false
	}
	changed := false
	for i := range session.World.Mailbox {
		msg := &session.World.Mailbox[i]
		if msg.Read {
			continue
		}
		if peerID == "group" {
			if msg.Recipient == "group" {
				msg.Read = true
				changed = true
			}
		} else if msg.Recipient != "group" && msg.Sender == peerID && msg.Sender != "player" && (session.PlayerCharacterID == "" || msg.Sender != session.PlayerCharacterID) {
			msg.Read = true
			changed = true
		}
	}
	if changed {
		session.Revision++
		session.UpdatedAt = models.Now()
	}
	return changed
}

// SendPhoneMessage appends a message to the session mailbox.
func SendPhoneMessage(session *Session, sender, recipient, text string) (PhoneMessage, error) {
	body := strings.TrimSpace(text)
	if body == "" {
		return PhoneMessage{}, errors.New("消息不能为空")
	}
	session.World.Normalize()
	msg := PhoneMessage{
		ID:        models.NewID(),
		Sender:    strings.TrimSpace(sender),
		Recipient: strings.TrimSpace(recipient),
		Text:      body,
		Time:      session.World.Clock.Label(),
		Read:      sender == "player",
		CreatedAt: models.Now(),
	}
	session.World.Mailbox = append(session.World.Mailbox, msg)
	session.Revision++
	session.UpdatedAt = models.Now()
	return msg, nil
}

// PostMoment appends a new Moments (朋友圈) post to the world feed.
func PostMoment(session *Session, authorID, authorName, text, location string) (MomentPost, error) {
	body := strings.TrimSpace(text)
	if body == "" {
		return MomentPost{}, errors.New("动态内容不能为空")
	}
	session.World.Normalize()
	post := MomentPost{
		ID:         models.NewID(),
		AuthorID:   strings.TrimSpace(authorID),
		AuthorName: cmpOr(strings.TrimSpace(authorName), strings.TrimSpace(authorID)),
		Text:       body,
		Location:   strings.TrimSpace(location),
		Time:       session.World.Clock.Label(),
		LikedBy:    []string{},
		Comments:   []MomentComment{},
	}
	session.World.Moments = append(session.World.Moments, post)
	session.Revision++
	session.UpdatedAt = models.Now()
	return post, nil
}

// AddMomentComment appends a comment to an existing MomentPost.
func AddMomentComment(session *Session, postID, authorID, authorName, replyTo, text string) (MomentComment, error) {
	body := strings.TrimSpace(text)
	if body == "" {
		return MomentComment{}, errors.New("评论不能为空")
	}
	for i := range session.World.Moments {
		if session.World.Moments[i].ID != postID {
			continue
		}
		comment := MomentComment{
			ID:                models.NewID(),
			AuthorID:          strings.TrimSpace(authorID),
			AuthorName:        cmpOr(strings.TrimSpace(authorName), strings.TrimSpace(authorID)),
			ReplyToAuthorName: strings.TrimSpace(replyTo),
			Text:              body,
			Time:              session.World.Clock.Label(),
		}
		session.World.Moments[i].Comments = append(session.World.Moments[i].Comments, comment)
		session.Revision++
		session.UpdatedAt = models.Now()
		return comment, nil
	}
	return MomentComment{}, errors.New("动态不存在")
}

// ToggleMomentLike toggles actorID's like on postID and returns the new liked state.
func ToggleMomentLike(session *Session, postID, actorID string) (bool, error) {
	actor := strings.TrimSpace(actorID)
	if actor == "" {
		return false, errors.New("角色 ID 不能为空")
	}
	for i := range session.World.Moments {
		if session.World.Moments[i].ID != postID {
			continue
		}
		liked := session.World.Moments[i].LikedBy
		if idx := slices.Index(liked, actor); idx >= 0 {
			session.World.Moments[i].LikedBy = slices.Delete(liked, idx, idx+1)
			session.Revision++
			session.UpdatedAt = models.Now()
			return false, nil
		}
		session.World.Moments[i].LikedBy = append(session.World.Moments[i].LikedBy, actor)
		session.Revision++
		session.UpdatedAt = models.Now()
		return true, nil
	}
	return false, errors.New("动态不存在")
}

// BuildPerformancePages paginates a turn's spoken lines into Galgame playback pages.
func BuildPerformancePages(turn Turn, linesPerPage int) []PerformancePage {
	if linesPerPage <= 0 {
		linesPerPage = 1
	}
	lines := turn.Lines
	if len(lines) == 0 && strings.TrimSpace(turn.Narration) != "" {
		lines = []Line{{Text: strings.TrimSpace(turn.Narration)}}
	}
	if len(lines) == 0 {
		return nil
	}
	var pages []PerformancePage
	for idx, chunk := range slices.Collect(slices.Chunk(lines, linesPerPage)) {
		pages = append(pages, PerformancePage{
			TurnID:    turn.ID,
			PageIndex: idx,
			Lines:     slices.Clone(chunk),
		})
	}
	return pages
}

// CreateBranch forks the archive's active session (or first session) into a new branch session.
func CreateBranch(archive *Archive, title string) Session {
	var parent *Session
	for i := range archive.Sessions {
		if archive.Sessions[i].ID == archive.ActiveID {
			parent = &archive.Sessions[i]
			break
		}
	}
	if parent == nil && len(archive.Sessions) > 0 {
		parent = &archive.Sessions[0]
	}

	now := models.Now()
	branch := Session{
		ID:        models.NewID(),
		Title:     cmpOr(strings.TrimSpace(title), "新分支"),
		CreatedAt: now,
		UpdatedAt: now,
	}
	if parent != nil {
		branch.ParentID = parent.ID
		branch.PlayerCharacterID = parent.PlayerCharacterID
		branch.Revision = parent.Revision
		branch.World = CloneWorld(parent.World)
		branch.Turns = slices.Clone(parent.Turns)
	} else {
		branch.World = CloneWorld(archive.World)
		branch.Turns = []Turn{}
	}
	archive.Sessions = append(archive.Sessions, branch)
	archive.ActiveID = branch.ID
	return branch
}

// SwitchVariant activates variantIdx on turnID and updates session.World if it is the last turn.
func SwitchVariant(session *Session, turnID string, variantIdx int) error {
	for i := range session.Turns {
		t := &session.Turns[i]
		if t.ID != turnID {
			continue
		}
		if variantIdx < 0 || variantIdx >= len(t.Variants) {
			return errors.New("版本索引无效")
		}
		v := t.Variants[variantIdx]
		t.ActiveVariantIndex = variantIdx
		t.Narration = v.Narration
		t.Lines = slices.Clone(v.Lines)
		t.Components = slices.Clone(v.Components)
		t.SuggestedActions = slices.Clone(v.SuggestedActions)
		if i == len(session.Turns)-1 && v.AfterWorld != nil {
			session.World = CloneWorld(*v.AfterWorld)
		}
		session.Revision++
		session.UpdatedAt = models.Now()
		return nil
	}
	return errors.New("回合不存在")
}

// ApplyReplayVariant appends a new variant to turnID and selects it.
// Per spec/11-ui.md §4.5, locked turns and START turns cannot be replayed.
func ApplyReplayVariant(session *Session, turnID string, variant TurnVariant) error {
	for i := range session.Turns {
		t := &session.Turns[i]
		if t.ID != turnID {
			continue
		}
		if t.Locked {
			return errors.New("已锁定的回合不能重抽")
		}
		if t.Action == ActionStart {
			return errors.New("开场回合不能重抽")
		}
		if len(t.Variants) == 0 {
			snapshot := CloneWorld(session.World)
			t.Variants = append(t.Variants, TurnVariant{
				ID:               models.NewID(),
				Narration:        t.Narration,
				Lines:            slices.Clone(t.Lines),
				Components:       slices.Clone(t.Components),
				SuggestedActions: slices.Clone(t.SuggestedActions),
				AfterWorld:       &snapshot,
				CreatedAt:        t.CreatedAt,
			})
		}
		if variant.ID == "" {
			variant.ID = models.NewID()
		}
		if variant.CreatedAt.IsZero() {
			variant.CreatedAt = models.Now()
		}
		t.Variants = append(t.Variants, variant)
		idx := len(t.Variants) - 1
		return SwitchVariant(session, turnID, idx)
	}
	return errors.New("当前没有可重抽的回合")
}

func appendDirectTurn(session *Session, action ActionType, actorID, input string, changes []string) Turn {
	now := models.Now()
	turn := Turn{
		ID:        models.NewID(),
		Action:    action,
		ActorID:   actorID,
		Input:     input,
		Changes:   changes,
		CreatedAt: now,
	}
	session.Turns = append(session.Turns, turn)
	session.Revision++
	session.UpdatedAt = now
	return turn
}

// CloneSession deep-copies a Session including its World, Turns, Variants, and PendingTransition.
func CloneSession(s Session) Session {
	out := s
	out.World = CloneWorld(s.World)
	if s.PendingTransition != nil {
		pt := *s.PendingTransition
		out.PendingTransition = &pt
	}
	out.Turns = slices.Clone(s.Turns)
	for i := range out.Turns {
		if s.Turns[i].BeforeWorld != nil {
			bw := CloneWorld(*s.Turns[i].BeforeWorld)
			out.Turns[i].BeforeWorld = &bw
		}
		out.Turns[i].Lines = slices.Clone(s.Turns[i].Lines)
		out.Turns[i].Components = slices.Clone(s.Turns[i].Components)
		out.Turns[i].SuggestedActions = slices.Clone(s.Turns[i].SuggestedActions)
		out.Turns[i].Changes = slices.Clone(s.Turns[i].Changes)
		if len(s.Turns[i].Variants) > 0 {
			out.Turns[i].Variants = slices.Clone(s.Turns[i].Variants)
			for j := range out.Turns[i].Variants {
				v := &out.Turns[i].Variants[j]
				v.Lines = slices.Clone(v.Lines)
				v.Components = slices.Clone(v.Components)
				v.SuggestedActions = slices.Clone(v.SuggestedActions)
				if v.AfterWorld != nil {
					w := CloneWorld(*v.AfterWorld)
					v.AfterWorld = &w
				}
			}
		}
	}
	return out
}

// SyncLastTurnAfterWorld keeps turn.Lines and Variants[0] (including its
// AfterWorld snapshot) aligned with session.World after post-settlement passes.
func SyncLastTurnAfterWorld(session *Session, turn *Turn) {
	if session == nil || turn == nil {
		return
	}
	snap := CloneWorld(session.World)
	if len(turn.Variants) == 0 {
		turn.Variants = []TurnVariant{{
			ID:               models.NewID(),
			Narration:        turn.Narration,
			Lines:            slices.Clone(turn.Lines),
			Components:       slices.Clone(turn.Components),
			SuggestedActions: slices.Clone(turn.SuggestedActions),
			AfterWorld:       &snap,
			CreatedAt:        turn.CreatedAt,
		}}
	} else {
		turn.Variants[0].Lines = slices.Clone(turn.Lines)
		turn.Variants[0].AfterWorld = &snap
	}
	if n := len(session.Turns); n > 0 && session.Turns[n-1].ID == turn.ID {
		sessSnap := CloneWorld(session.World)
		session.Turns[n-1].Lines = slices.Clone(turn.Lines)
		if len(session.Turns[n-1].Variants) == 0 {
			session.Turns[n-1].Variants = slices.Clone(turn.Variants)
			session.Turns[n-1].Variants[0].AfterWorld = &sessSnap
		} else {
			session.Turns[n-1].Variants[0].Lines = slices.Clone(turn.Lines)
			session.Turns[n-1].Variants[0].AfterWorld = &sessSnap
		}
	}
}

// MergeExtractedMap merges extracted locations and routes into world,
// deduplicating locations by ID and routes by (FromID, ToID).
func MergeExtractedMap(world *World, locs []Location, routes []Route) {
	if world == nil {
		return
	}
	world.Normalize()
	seenLoc := make(map[string]struct{}, len(world.Locations))
	for _, l := range world.Locations {
		seenLoc[l.ID] = struct{}{}
	}
	for _, l := range locs {
		id := strings.TrimSpace(l.ID)
		if id == "" {
			continue
		}
		if _, exists := seenLoc[id]; exists {
			continue
		}
		l.ID = id
		seenLoc[id] = struct{}{}
		world.Locations = append(world.Locations, l)
	}
	type routeKey struct{ from, to string }
	seenRoute := make(map[routeKey]struct{}, len(world.Routes))
	for _, r := range world.Routes {
		seenRoute[routeKey{r.FromID, r.ToID}] = struct{}{}
	}
	for _, r := range routes {
		from := strings.TrimSpace(r.FromID)
		to := strings.TrimSpace(r.ToID)
		if from == "" || to == "" || from == to {
			continue
		}
		k := routeKey{from, to}
		if _, exists := seenRoute[k]; exists {
			continue
		}
		if _, ok := seenLoc[from]; !ok {
			continue
		}
		if _, ok := seenLoc[to]; !ok {
			continue
		}
		seenRoute[k] = struct{}{}
		r.FromID = from
		r.ToID = to
		r.CostSlots = max(r.CostSlots, 0)
		world.Routes = append(world.Routes, r)
	}
}
