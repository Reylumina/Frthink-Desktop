package runtime

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"frthink/internal/core/models"
	"frthink/internal/core/roleplay"
	"frthink/internal/textutil"
)

func roleplayMapMessages(manuscript, bookTitle string) []models.LLMMessage {
	sample := textutil.TailRunes(strings.TrimSpace(manuscript), roleplayMaxMapSampleRunes)
	var user strings.Builder
	if strings.TrimSpace(bookTitle) != "" {
		fmt.Fprintf(&user, "书名：%s\n", strings.TrimSpace(bookTitle))
	}
	user.WriteString("正文片段：\n")
	user.WriteString(sample)
	return []models.LLMMessage{
		models.SystemMessage(roleplayMapExtractSystem),
		models.UserMessage(user.String()),
	}
}

func parseRoleplayMapResponse(raw string) ([]roleplay.Location, []roleplay.Route, error) {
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
	locations, seenLoc := normalizeRoleplayLocations(payload.Locations)
	routes := normalizeRoleplayRoutes(payload.Routes, seenLoc)
	return locations, routes, nil
}

func normalizeRoleplayLocations(raw []roleplay.Location) ([]roleplay.Location, map[string]struct{}) {
	seenLoc := make(map[string]struct{}, len(raw))
	locations := make([]roleplay.Location, 0, len(raw))
	for _, loc := range raw {
		loc.ID = strings.TrimSpace(loc.ID)
		loc.Name = strings.TrimSpace(loc.Name)
		if loc.Name == "" {
			continue
		}
		if loc.ID == "" {
			loc.ID = "loc:" + models.NewID()[:8]
		}
		if _, duplicate := seenLoc[loc.ID]; duplicate {
			continue
		}
		seenLoc[loc.ID] = struct{}{}
		loc.ParentID = strings.TrimSpace(loc.ParentID)
		locations = append(locations, loc)
	}
	return locations, seenLoc
}

func normalizeRoleplayRoutes(raw []roleplay.Route, seenLoc map[string]struct{}) []roleplay.Route {
	routes := make([]roleplay.Route, 0, len(raw))
	for _, rt := range raw {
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
	return routes
}

func recordGroupChatLines(session *roleplay.Session, lines []roleplay.Line) {
	for _, line := range lines {
		if body := strings.TrimSpace(line.Text); body != "" {
			sendGroupChatMessage(session, cmp.Or(line.SpeakerID, "narrator"), body)
		}
	}
}

func sendGroupChatMessage(session *roleplay.Session, sender, body string) {
	msg, err := roleplay.SendPhoneMessage(session, sender, "group", body)
	if err == nil {
		markMailboxRead(session, msg.ID)
	}
}

func markMailboxRead(session *roleplay.Session, id string) {
	for i := range session.World.Mailbox {
		if session.World.Mailbox[i].ID == id {
			session.World.Mailbox[i].Read = true
			return
		}
	}
}

func speakerLineSet(lines []roleplay.Line) map[string]bool {
	present := make(map[string]bool, len(lines))
	for _, line := range lines {
		if strings.TrimSpace(line.SpeakerID) != "" && strings.TrimSpace(line.Text) != "" {
			present[line.SpeakerID] = true
		}
	}
	return present
}

func syncLastTurnLines(session *roleplay.Session, turn *roleplay.Turn) {
	if n := len(session.Turns); n > 0 && session.Turns[n-1].ID == turn.ID {
		session.Turns[n-1].Lines = slices.Clone(turn.Lines)
	}
}

func attachRoleplayBeforeWorld(
	session *roleplay.Session,
	turn *roleplay.Turn,
	before *roleplay.World,
) {
	turn.BeforeWorld = before
	if n := len(session.Turns); n > 0 && session.Turns[n-1].ID == turn.ID {
		session.Turns[n-1].BeforeWorld = before
	}
}

func (r *ProviderRuntime) deliverProactiveMessages(
	ctx context.Context,
	settings models.AppSettings,
	provider models.ProviderSetting,
	apiKey string,
	session *roleplay.Session,
	settlement roleplay.SettlementResult,
	chars []models.CharacterCard,
) {
	charByID := indexCharactersByID(chars)
	count := min(len(settlement.ProactiveMessages), 2)
	for _, pm := range settlement.ProactiveMessages[:count] {
		card, ok := charByID[pm.SenderID]
		if !ok {
			continue
		}
		cs := session.World.CharacterStates[card.ID]
		if cs.Deceased || roleplay.AreLocationsAdjacentHierarchy(
			session.World.Locations, cs.LocationID, session.World.PlayerLocationID,
		) {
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
		body := textutil.HeadRunes(strings.TrimSpace(parsed.Text), roleplayMaxMessageRunes)
		if body == "" {
			continue
		}
		if _, sendErr := roleplay.SendPhoneMessage(session, card.ID, "player", body); sendErr == nil && parsed.SelfState != nil {
			applyNPCSelfState(session, card.ID, parsed.SelfState)
		}
	}
}

func (r *ProviderRuntime) generateNPCSpeakerLine(
	ctx context.Context,
	settings models.AppSettings,
	provider models.ProviderSetting,
	apiKey string,
	session *roleplay.Session,
	card models.CharacterCard,
	promptText string,
) (roleplay.Line, bool) {
	npcMsgs, err := roleplay.BuildNPCMessages(*session, card, "scene", promptText)
	if err != nil {
		return roleplay.Line{}, false
	}
	raw, err := r.completeRoleplay(ctx, settings, provider, apiKey, npcMsgs, roleplayNPCTemp)
	if err != nil {
		return roleplay.Line{}, false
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
		return roleplay.Line{}, false
	}
	return roleplay.Line{
		SpeakerID:       card.ID,
		SpeakerName:     cmp.Or(card.Name, card.ID),
		Text:            body,
		PortraitVariant: roleplay.MatchPortraitVariant(card, reply.PortraitVariant, reply.SelfState, body),
	}, true
}

func normalizeMomentPost(
	post roleplay.MomentPost,
	charByID map[string]models.CharacterCard,
	nowLabel string,
) (roleplay.MomentPost, bool) {
	body := strings.TrimSpace(post.Text)
	if body == "" {
		return roleplay.MomentPost{}, false
	}
	if post.ID == "" {
		post.ID = models.NewID()
	}
	if post.AuthorName == "" {
		if card, ok := charByID[post.AuthorID]; ok && card.Name != "" {
			post.AuthorName = card.Name
		} else {
			post.AuthorName = post.AuthorID
		}
	}
	if post.Time == "" {
		post.Time = nowLabel
	}
	post.Text = body
	for i := range post.Comments {
		if post.Comments[i].ID == "" {
			post.Comments[i].ID = models.NewID()
		}
		if post.Comments[i].Time == "" {
			post.Comments[i].Time = nowLabel
		}
	}
	return post, true
}
