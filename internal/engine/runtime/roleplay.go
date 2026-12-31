package runtime

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/core/roleplay"
)

const (
	roleplayMaxMessageRunes   = 600
	roleplayMaxMapSampleRunes = 12000
	roleplayDefaultMaxTokens  = 2048
	roleplayDirectorTemp      = 0.7
	roleplayRetryTemp         = 0.2
	roleplayNPCTemp           = 0.7
	roleplayMapExtractTemp    = 0.2
	roleplayMapExtractSystem  = `你是小说场景地图提取助手。请从给定正文片段中提取主要地点与地点之间的移动路线。只输出严格 JSON，不要解释或代码块。输出格式：{"locations":[{"id":"loc:唯一英文或拼音短id","name":"地点名称","parentId":"可选父地点id"}],"routes":[{"fromId":"起点id","toId":"终点id","costSlots":1,"label":"可选路线说明"}]}。地点不超过 12 个，路线不超过 18 条，costSlots 为 0 或正整数。`
)

func (r *ProviderRuntime) completeRoleplay(
	ctx context.Context,
	settings models.AppSettings,
	provider models.ProviderSetting,
	apiKey string,
	messages []models.LLMMessage,
	temperature float64,
) (string, error) {
	model := ResolveRoleModel(settings, provider, models.ModelRoleRoleplay)
	req := llm.NewRequest(model, messages)
	req.Stream = false
	req.Temperature = temperature
	req.MaxTokens = max(provider.MaxTokens, roleplayDefaultMaxTokens)
	client := r.NewClient(provider, apiKey)
	return client.Complete(ctx, req)
}

func (r *ProviderRuntime) callDirectorWithRetry(
	ctx context.Context,
	settings models.AppSettings,
	provider models.ProviderSetting,
	apiKey string,
	messages []models.LLMMessage,
) (roleplay.DirectorProposal, error) {
	raw, err := r.completeRoleplay(ctx, settings, provider, apiKey, messages, roleplayDirectorTemp)
	if err != nil {
		return roleplay.DirectorProposal{}, err
	}
	proposal, parseErr := roleplay.ParseDirectorProposal(raw)
	if parseErr == nil {
		return proposal, nil
	}
	retryMsgs := append(slices.Clone(messages),
		models.AssistantMessage(raw),
		models.UserMessage("你上一次返回的内容不是合法 JSON，请仅返回一个合法的 JSON 对象，不要包含解释文字或多余代码块。"),
	)
	retryRaw, retryErr := r.completeRoleplay(ctx, settings, provider, apiKey, retryMsgs, roleplayRetryTemp)
	if retryErr != nil {
		return roleplay.DirectorProposal{}, parseErr
	}
	proposal, retryParseErr := roleplay.ParseDirectorProposal(retryRaw)
	if retryParseErr != nil {
		return roleplay.DirectorProposal{}, retryParseErr
	}
	return proposal, nil
}

// RunRoleplayTurn executes one director turn, settles it deterministically,
// optionally runs a short post-settlement performance pass for narrative turns
// without dialogue lines, and generates proactive phone messages from eligible
// absent contacts.
func (r *ProviderRuntime) RunRoleplayTurn(
	ctx context.Context,
	settings models.AppSettings,
	provider models.ProviderSetting,
	apiKey string,
	session *roleplay.Session,
	req roleplay.TurnRequest,
	chars []models.CharacterCard,
	worldbook []models.WorldbookEntry,
) (roleplay.Turn, roleplay.SettlementResult, error) {
	if session == nil {
		return roleplay.Turn{}, roleplay.SettlementResult{}, errors.New("session is nil")
	}
	messages, err := roleplay.BuildDirectorMessages(*session, req, chars, worldbook)
	if err != nil {
		return roleplay.Turn{}, roleplay.SettlementResult{}, err
	}
	proposal, err := r.callDirectorWithRetry(ctx, settings, provider, apiKey, messages)
	if err != nil {
		return roleplay.Turn{}, roleplay.SettlementResult{}, err
	}
	before := roleplay.CloneWorld(session.World)
	turn, settlement, err := roleplay.SettleTurn(session, req, proposal, chars)
	if err != nil {
		return roleplay.Turn{}, roleplay.SettlementResult{}, err
	}
	turn.BeforeWorld = &before
	if n := len(session.Turns); n > 0 && session.Turns[n-1].ID == turn.ID {
		session.Turns[n-1].BeforeWorld = &before
	}

	if isNarrativeAction(req.Action) && len(settlement.Speakers) > 0 {
		r.fillSpeakerLinesWithNPC(ctx, settings, provider, apiKey, session, req, &turn, &settlement, chars)
	}

	if len(turn.Lines) == 0 && strings.TrimSpace(turn.Narration) != "" && isNarrativeAction(req.Action) {
		r.fillPerformanceLines(ctx, settings, provider, apiKey, session, &turn, &settlement, chars)
	}

	if req.Action == roleplay.ActionGroupChat {
		recordGroupChatMailbox(session, req.Input, turn)
	}

	if len(settlement.ProactiveMessages) > 0 {
		charByID := indexCharactersByID(chars)
		count := min(len(settlement.ProactiveMessages), 2)
		for _, pm := range settlement.ProactiveMessages[:count] {
			card, ok := charByID[pm.SenderID]
			if !ok {
				continue
			}
			cs := session.World.CharacterStates[card.ID]
			if cs.Deceased || roleplay.AreLocationsAdjacentHierarchy(session.World.Locations, cs.LocationID, session.World.PlayerLocationID) {
				continue
			}
			pmMsgs, buildErr := roleplay.BuildProactiveMessagePrompt(*session, card, pm)
			if buildErr != nil {
				continue
			}
			raw, callErr := r.completeRoleplay(ctx, settings, provider, apiKey, pmMsgs, roleplayNPCTemp)
			if callErr != nil {
				continue
			}
			parsed := roleplay.ParseNPCReply(raw)
			body := truncateRoleplayRunes(strings.TrimSpace(parsed.Text), roleplayMaxMessageRunes)
			if body == "" {
				continue
			}
			if _, sendErr := roleplay.SendPhoneMessage(session, card.ID, "player", body); sendErr == nil && parsed.SelfState != nil {
				applyNPCSelfState(session, card.ID, parsed.SelfState)
			}
		}
	}

	roleplay.SyncLastTurnAfterWorld(session, &turn)
	return turn, settlement, nil
}

func (r *ProviderRuntime) fillSpeakerLinesWithNPC(
	ctx context.Context,
	settings models.AppSettings,
	provider models.ProviderSetting,
	apiKey string,
	session *roleplay.Session,
	req roleplay.TurnRequest,
	turn *roleplay.Turn,
	settlement *roleplay.SettlementResult,
	chars []models.CharacterCard,
) {
	charByID := indexCharactersByID(chars)
	hasLine := make(map[string]bool, len(turn.Lines))
	for _, line := range turn.Lines {
		if strings.TrimSpace(line.SpeakerID) != "" && strings.TrimSpace(line.Text) != "" {
			hasLine[line.SpeakerID] = true
		}
	}
	appended := false
	for _, sp := range settlement.Speakers[:min(len(settlement.Speakers), 2)] {
		if strings.TrimSpace(sp.Text) != "" || hasLine[sp.ID] {
			continue
		}
		card, ok := charByID[sp.ID]
		if !ok {
			continue
		}
		npcMsgs, err := roleplay.BuildNPCMessages(*session, card, "scene", req.Input)
		if err != nil {
			continue
		}
		raw, err := r.completeRoleplay(ctx, settings, provider, apiKey, npcMsgs, roleplayNPCTemp)
		if err != nil {
			continue
		}
		reply := roleplay.ParseNPCReply(raw)
		if reply.SelfState != nil {
			applyNPCSelfState(session, card.ID, reply.SelfState)
		}
		if reply.Topic != nil {
			roleplay.ApplyTopicHint(&session.World, card.ID, reply.Topic)
		}
		body := strings.TrimSpace(reply.Text)
		if body == "" {
			continue
		}
		turn.Lines = append(turn.Lines, roleplay.Line{
			SpeakerID:       card.ID,
			SpeakerName:     cmp.Or(card.Name, card.ID),
			Text:            body,
			PortraitVariant: roleplay.MatchPortraitVariant(card, reply.PortraitVariant, reply.SelfState, body),
		})
		hasLine[card.ID] = true
		appended = true
	}
	if appended {
		if n := len(session.Turns); n > 0 && session.Turns[n-1].ID == turn.ID {
			session.Turns[n-1].Lines = slices.Clone(turn.Lines)
		}
	}
}

func (r *ProviderRuntime) fillPerformanceLines(
	ctx context.Context,
	settings models.AppSettings,
	provider models.ProviderSetting,
	apiKey string,
	session *roleplay.Session,
	turn *roleplay.Turn,
	settlement *roleplay.SettlementResult,
	chars []models.CharacterCard,
) {
	perfMsgs, err := roleplay.BuildPerformanceMessages(*session, *settlement, chars)
	if err != nil {
		return
	}
	raw, err := r.completeRoleplay(ctx, settings, provider, apiKey, perfMsgs, roleplayDirectorTemp)
	if err != nil {
		return
	}
	perfProp, err := roleplay.ParseDirectorProposal(raw)
	if err != nil {
		return
	}
	charByID := indexCharactersByID(chars)
	var lines []roleplay.Line
	for _, sp := range perfProp.Speakers {
		text := strings.TrimSpace(sp.Text)
		if text == "" {
			continue
		}
		card, ok := charByID[sp.ID]
		if !ok {
			continue
		}
		name := cmp.Or(card.Name, sp.ID)
		lines = append(lines, roleplay.Line{
			SpeakerID:   sp.ID,
			SpeakerName: name,
			Text:        text,
		})
	}
	if len(lines) == 0 {
		return
	}
	turn.Lines = lines
	settlement.Speakers = perfProp.Speakers
	if n := len(session.Turns); n > 0 && session.Turns[n-1].ID == turn.ID {
		session.Turns[n-1].Lines = slices.Clone(lines)
	}
}

// RunRoleplayReplay rerolls a non-START, unlocked turn and applies the new
// variant onto session via roleplay.ApplyReplayVariant.
func (r *ProviderRuntime) RunRoleplayReplay(
	ctx context.Context,
	settings models.AppSettings,
	provider models.ProviderSetting,
	apiKey string,
	session *roleplay.Session,
	turnID string,
	chars []models.CharacterCard,
	worldbook []models.WorldbookEntry,
) (roleplay.TurnVariant, error) {
	if session == nil {
		return roleplay.TurnVariant{}, errors.New("session is nil")
	}
	targetIdx := -1
	for i := range session.Turns {
		if session.Turns[i].ID == turnID {
			targetIdx = i
			break
		}
	}
	if targetIdx < 0 {
		return roleplay.TurnVariant{}, errors.New("当前没有可重抽的回合")
	}
	target := session.Turns[targetIdx]
	if target.Action == roleplay.ActionStart {
		return roleplay.TurnVariant{}, errors.New("开场回合不能重抽")
	}
	if target.Locked {
		return roleplay.TurnVariant{}, errors.New("已锁定的回合不能重抽")
	}

	preSession := *session
	if target.BeforeWorld != nil {
		preSession.World = roleplay.CloneWorld(*target.BeforeWorld)
	} else {
		preSession.World = roleplay.CloneWorld(session.World)
	}
	preSession.Turns = slices.Clone(session.Turns[:targetIdx])
	req := roleplay.TurnRequest{
		Action:  target.Action,
		ActorID: target.ActorID,
		Input:   target.Input,
	}
	messages, err := roleplay.BuildDirectorMessages(preSession, req, chars, worldbook)
	if err != nil {
		return roleplay.TurnVariant{}, err
	}
	proposal, err := r.callDirectorWithRetry(ctx, settings, provider, apiKey, messages)
	if err != nil {
		return roleplay.TurnVariant{}, err
	}
	settledTurn, _, err := roleplay.SettleTurn(&preSession, req, proposal, chars)
	if err != nil {
		return roleplay.TurnVariant{}, err
	}
	afterWorld := roleplay.CloneWorld(preSession.World)
	variant := roleplay.TurnVariant{
		ID:               models.NewID(),
		Narration:        settledTurn.Narration,
		Lines:            slices.Clone(settledTurn.Lines),
		Components:       slices.Clone(settledTurn.Components),
		SuggestedActions: slices.Clone(settledTurn.SuggestedActions),
		AfterWorld:       &afterWorld,
		CreatedAt:        models.Now(),
	}
	if err := roleplay.ApplyReplayVariant(session, turnID, variant); err != nil {
		return roleplay.TurnVariant{}, err
	}
	return variant, nil
}

// RunRoleplayPhoneReply records the player's outbound message, invokes the
// target NPC with strict POV isolation, applies Mood/StatusTags/DailyActivity
// from selfState, and appends the NPC's reply to the mailbox.
func (r *ProviderRuntime) RunRoleplayPhoneReply(
	ctx context.Context,
	settings models.AppSettings,
	provider models.ProviderSetting,
	apiKey string,
	session *roleplay.Session,
	targetChar models.CharacterCard,
	channel string,
	text string,
) (roleplay.PhoneMessage, roleplay.NPCReply, error) {
	if session == nil {
		return roleplay.PhoneMessage{}, roleplay.NPCReply{}, errors.New("session is nil")
	}
	if _, err := roleplay.SendPhoneMessage(session, "player", targetChar.ID, text); err != nil {
		return roleplay.PhoneMessage{}, roleplay.NPCReply{}, err
	}
	ch := cmp.Or(strings.TrimSpace(channel), "phone")
	messages, err := roleplay.BuildNPCMessages(*session, targetChar, ch, text)
	if err != nil {
		return roleplay.PhoneMessage{}, roleplay.NPCReply{}, err
	}
	raw, err := r.completeRoleplay(ctx, settings, provider, apiKey, messages, roleplayNPCTemp)
	if err != nil {
		return roleplay.PhoneMessage{}, roleplay.NPCReply{}, err
	}
	reply := roleplay.ParseNPCReply(raw)
	reply.Text = truncateRoleplayRunes(strings.TrimSpace(reply.Text), roleplayMaxMessageRunes)
	if reply.SelfState != nil {
		applyNPCSelfState(session, targetChar.ID, reply.SelfState)
	}
	if reply.Topic != nil {
		roleplay.ApplyTopicHint(&session.World, targetChar.ID, reply.Topic)
	}
	if reply.Text == "" {
		return roleplay.PhoneMessage{}, reply, nil
	}
	npcMsg, err := roleplay.SendPhoneMessage(session, targetChar.ID, "player", reply.Text)
	if err != nil {
		return roleplay.PhoneMessage{}, reply, err
	}
	return npcMsg, reply, nil
}

// RunRoleplayMoments generates new Moments (朋友圈) posts and appends them to
// session.World.Moments.
func (r *ProviderRuntime) RunRoleplayMoments(
	ctx context.Context,
	settings models.AppSettings,
	provider models.ProviderSetting,
	apiKey string,
	session *roleplay.Session,
	chars []models.CharacterCard,
) ([]roleplay.MomentPost, error) {
	if session == nil {
		return nil, errors.New("session is nil")
	}
	messages, err := roleplay.BuildMomentsPrompt(*session, chars)
	if err != nil {
		return nil, err
	}
	raw, err := r.completeRoleplay(ctx, settings, provider, apiKey, messages, roleplayDirectorTemp)
	if err != nil {
		return nil, err
	}
	posts, err := parseMomentsResponse(raw)
	if err != nil {
		return nil, err
	}
	if len(posts) == 0 {
		return []roleplay.MomentPost{}, nil
	}
	session.World.Normalize()
	charByID := indexCharactersByID(chars)
	nowLabel := session.World.Clock.Label()
	created := make([]roleplay.MomentPost, 0, len(posts))
	for _, p := range posts {
		body := strings.TrimSpace(p.Text)
		if body == "" {
			continue
		}
		if p.ID == "" {
			p.ID = models.NewID()
		}
		if p.AuthorName == "" {
			if c, ok := charByID[p.AuthorID]; ok && c.Name != "" {
				p.AuthorName = c.Name
			} else {
				p.AuthorName = p.AuthorID
			}
		}
		if p.Time == "" {
			p.Time = nowLabel
		}
		p.Text = body
		for i := range p.Comments {
			if p.Comments[i].ID == "" {
				p.Comments[i].ID = models.NewID()
			}
			if p.Comments[i].Time == "" {
				p.Comments[i].Time = nowLabel
			}
		}
		session.World.Moments = append(session.World.Moments, p)
		created = append(created, p)
	}
	if len(created) > 0 {
		session.Revision++
		session.UpdatedAt = models.Now()
	}
	return created, nil
}

// RunRoleplaySummary condenses a session's turns into a concise plot summary.
func (r *ProviderRuntime) RunRoleplaySummary(
	ctx context.Context,
	settings models.AppSettings,
	provider models.ProviderSetting,
	apiKey string,
	session roleplay.Session,
) (string, error) {
	messages, err := roleplay.BuildSummaryMessages(session)
	if err != nil {
		return "", err
	}
	raw, err := r.completeRoleplay(ctx, settings, provider, apiKey, messages, roleplayRetryTemp)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(raw), nil
}

// RunRoleplayMapExtract extracts initial locations and routes from manuscript
// text (sampled up to 12,000 runes from the tail) for 「从正文归纳」.
func (r *ProviderRuntime) RunRoleplayMapExtract(
	ctx context.Context,
	settings models.AppSettings,
	provider models.ProviderSetting,
	apiKey string,
	manuscript string,
	bookTitle string,
) ([]roleplay.Location, []roleplay.Route, error) {
	sample := tailRunes(strings.TrimSpace(manuscript), roleplayMaxMapSampleRunes)
	var user strings.Builder
	if strings.TrimSpace(bookTitle) != "" {
		fmt.Fprintf(&user, "书名：%s\n", strings.TrimSpace(bookTitle))
	}
	user.WriteString("正文片段：\n")
	user.WriteString(sample)

	messages := []models.LLMMessage{
		models.SystemMessage(roleplayMapExtractSystem),
		models.UserMessage(user.String()),
	}
	raw, err := r.completeRoleplay(ctx, settings, provider, apiKey, messages, roleplayMapExtractTemp)
	if err != nil {
		return nil, nil, err
	}
	cleaned := stripRoleplayJSONFence(raw)
	if cleaned == "" {
		return nil, nil, errors.New("模型返回的地图数据无效")
	}
	var payload struct {
		Locations []roleplay.Location `json:"locations"`
		Routes    []roleplay.Route    `json:"routes"`
	}
	if err := json.Unmarshal([]byte(cleaned), &payload); err != nil {
		return nil, nil, fmt.Errorf("模型返回的地图数据无效: %w", err)
	}
	seenLoc := make(map[string]struct{}, len(payload.Locations))
	locations := make([]roleplay.Location, 0, len(payload.Locations))
	for _, loc := range payload.Locations {
		loc.ID = strings.TrimSpace(loc.ID)
		loc.Name = strings.TrimSpace(loc.Name)
		if loc.Name == "" {
			continue
		}
		if loc.ID == "" {
			loc.ID = "loc:" + models.NewID()[:8]
		}
		if _, dup := seenLoc[loc.ID]; dup {
			continue
		}
		seenLoc[loc.ID] = struct{}{}
		loc.ParentID = strings.TrimSpace(loc.ParentID)
		locations = append(locations, loc)
	}
	routes := make([]roleplay.Route, 0, len(payload.Routes))
	for _, rt := range payload.Routes {
		rt.FromID = strings.TrimSpace(rt.FromID)
		rt.ToID = strings.TrimSpace(rt.ToID)
		if rt.FromID == "" || rt.ToID == "" || rt.FromID == rt.ToID {
			continue
		}
		if _, ok := seenLoc[rt.FromID]; !ok {
			continue
		}
		if _, ok := seenLoc[rt.ToID]; !ok {
			continue
		}
		rt.CostSlots = max(rt.CostSlots, 0)
		rt.Label = strings.TrimSpace(rt.Label)
		routes = append(routes, rt)
	}
	return locations, routes, nil
}

func recordGroupChatMailbox(session *roleplay.Session, input string, turn roleplay.Turn) {
	if body := strings.TrimSpace(input); body != "" {
		_, _ = roleplay.SendPhoneMessage(session, "player", "group", body)
	}
	markRead := func(id string) {
		for i := range session.World.Mailbox {
			if session.World.Mailbox[i].ID == id {
				session.World.Mailbox[i].Read = true
				return
			}
		}
	}
	if len(turn.Lines) > 0 {
		for _, line := range turn.Lines {
			if body := strings.TrimSpace(line.Text); body != "" {
				if msg, err := roleplay.SendPhoneMessage(session, cmp.Or(line.SpeakerID, "narrator"), "group", body); err == nil {
					markRead(msg.ID)
				}
			}
		}
		return
	}
	if body := strings.TrimSpace(turn.Narration); body != "" {
		if msg, err := roleplay.SendPhoneMessage(session, "narrator", "group", body); err == nil {
			markRead(msg.ID)
		}
	}
}

func isNarrativeAction(action roleplay.ActionType) bool {
	switch action {
	case roleplay.ActionStart, roleplay.ActionPlay, roleplay.ActionSpeak, roleplay.ActionGroupChat, roleplay.ActionObserve, roleplay.ActionAction:
		return true
	default:
		return false
	}
}

func applyNPCSelfState(session *roleplay.Session, charID string, state *roleplay.NPCSelfState) {
	if session == nil || state == nil || charID == "" {
		return
	}
	session.World.Normalize()
	cs := session.World.CharacterStates[charID]
	changed := false
	if mood := strings.TrimSpace(state.Mood); mood != "" {
		cs.Mood = mood
		changed = true
	}
	if len(state.StatusTags) > 0 {
		cs.StatusTags = slices.Clone(state.StatusTags)
		changed = true
	}
	if activity := strings.TrimSpace(state.DailyActivity); activity != "" {
		cs.DailyActivity = activity
		changed = true
	}
	if changed {
		session.World.CharacterStates[charID] = cs
		session.Revision++
		session.UpdatedAt = models.Now()
	}
}

func parseMomentsResponse(raw string) ([]roleplay.MomentPost, error) {
	cleaned := stripRoleplayJSONFence(raw)
	if cleaned == "" {
		return nil, errors.New("模型返回的朋友圈数据无效")
	}
	if strings.HasPrefix(cleaned, "[") {
		var list []roleplay.MomentPost
		if err := json.Unmarshal([]byte(cleaned), &list); err != nil {
			return nil, fmt.Errorf("模型返回的朋友圈数据无效: %w", err)
		}
		return list, nil
	}
	var env struct {
		Posts []roleplay.MomentPost `json:"posts"`
	}
	if err := json.Unmarshal([]byte(cleaned), &env); err != nil {
		return nil, fmt.Errorf("模型返回的朋友圈数据无效: %w", err)
	}
	return env.Posts, nil
}

func stripRoleplayJSONFence(raw string) string {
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
	objStart := strings.IndexByte(s, '{')
	arrStart := strings.IndexByte(s, '[')
	switch {
	case arrStart >= 0 && (objStart < 0 || arrStart < objStart):
		if arrEnd := strings.LastIndexByte(s, ']'); arrEnd >= arrStart {
			s = s[arrStart : arrEnd+1]
		}
	case objStart >= 0:
		if objEnd := strings.LastIndexByte(s, '}'); objEnd >= objStart {
			s = s[objStart : objEnd+1]
		}
	}
	return strings.TrimSpace(s)
}

func indexCharactersByID(chars []models.CharacterCard) map[string]models.CharacterCard {
	out := make(map[string]models.CharacterCard, len(chars))
	for _, c := range chars {
		out[c.ID] = c
	}
	return out
}

func truncateRoleplayRunes(s string, maxRunes int) string {
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes])
}

func tailRunes(s string, maxRunes int) string {
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[len(r)-maxRunes:])
}
