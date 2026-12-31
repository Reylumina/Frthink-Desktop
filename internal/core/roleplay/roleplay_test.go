package roleplay

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"frthink/internal/core/models"
)

func sampleChars() []models.CharacterCard {
	return []models.CharacterCard{
		{
			ID:       "char_a",
			Name:     "林澈",
			Identity: "图书馆管理员",
			PortraitVariants: []models.PortraitVariant{
				{ID: "pv1", Label: "微笑", Trigger: "开心或放松", PortraitPath: "portraits/a_smile.png"},
			},
			Schedule: []models.CharacterScheduleSlot{
				{Slot: "上午", LocationID: "loc_lib", Activity: "整理书架"},
			},
		},
		{
			ID:       "char_b",
			Name:     "周屿",
			Identity: "咖啡店老板",
		},
	}
}

func sampleWorld() World {
	w := World{
		Enabled:          true,
		PlayerLocationID: "loc_lib",
		StartLocationID:  "loc_lib",
		Clock:            WorldClock{Year: 1, Month: 4, Day: 1, Slot: SlotMorning},
		Locations: []Location{
			{
				ID:   "loc_campus",
				Name: "校园",
			},
			{
				ID:       "loc_lib",
				Name:     "图书馆",
				ParentID: "loc_campus",
				HidingSpots: []HidingSpot{
					{ID: "spot_shelf", Name: "书架后"},
				},
				Facilities: []Facility{
					{ID: "fac_desk", Name: "借阅台"},
				},
			},
			{
				ID:   "loc_cafe",
				Name: "咖啡店",
			},
		},
		Routes: []Route{
			{FromID: "loc_lib", ToID: "loc_cafe", CostSlots: 2, Label: "步行去咖啡店"},
		},
		CharacterStates: map[string]CharacterState{
			"char_a": {LocationID: "loc_lib", Mood: "平静", KnownFactIDs: []string{"fact_known"}},
			"char_b": {LocationID: "loc_cafe", Mood: "悠闲"},
		},
		Facts: []WorldFact{
			{ID: "fact_known", Type: "clue", Summary: "林澈昨晚锁好了窗", LocationID: "loc_lib", Visibility: FactPrivate, Authority: FactAuthoritative, Status: FactActive},
			{ID: "fact_secret", Type: "fact", Summary: "后台秘密档案失踪", LocationID: "loc_lib", Visibility: FactPrivate, Authority: FactAuthoritative, Status: FactActive},
		},
		Relationships: RelationshipGraph{
			Dimensions: []RelationshipDimension{
				{ID: "affection", Name: "好感", Initial: 0, Min: -10, Max: 10, MaxStep: 5},
			},
		},
		Numbers: []SceneNumber{
			{ID: "stress", Name: "压力", Value: 5, Initial: 5, Min: 0, Max: 10, MaxStep: 3},
		},
		Variables: []SceneVariable{
			{ID: "weather", Name: "天气", Value: "晴", Initial: "晴", Allowed: []string{"晴", "雨"}},
		},
		PresetEvents: []SceneEvent{
			{ID: "evt_now", Label: "敲门声", LocationID: "loc_lib", WhenLabel: "现在"},
		},
	}
	w.Normalize()
	return w
}

func TestArchiveV1AndV2RoundTrip(t *testing.T) {
	sess := NewSession("主线", sampleWorld(), "player")
	EnsureStartTurn(&sess)
	arch := Archive{
		FormatVersion: ArchiveFormatV1,
		ActiveID:      sess.ID,
		Sessions:      []Session{sess},
		World:         sess.World,
	}

	rawV1, err := EncodeArchive(arch)
	if err != nil {
		t.Fatalf("encode v1: %v", err)
	}
	gotV1, err := DecodeArchive(rawV1)
	if err != nil {
		t.Fatalf("decode v1: %v", err)
	}
	if len(gotV1.Sessions) != 1 || gotV1.Sessions[0].ID != sess.ID {
		t.Fatalf("v1 roundtrip mismatch: %+v", gotV1.Sessions)
	}

	arch.FormatVersion = ArchiveFormatV2
	rawV2, err := EncodeArchive(arch)
	if err != nil {
		t.Fatalf("encode v2: %v", err)
	}
	gotV2, err := DecodeArchive(rawV2)
	if err != nil {
		t.Fatalf("decode v2: %v", err)
	}
	if gotV2.FormatVersion != ArchiveFormatV2 || len(gotV2.Sessions) != 1 || gotV2.Sessions[0].World.PlayerLocationID != "loc_lib" {
		t.Fatalf("v2 roundtrip mismatch: %+v", gotV2)
	}

	// Android v2 payload with separate states & variant afterStateId.
	statePayload, _ := json.Marshal(sampleWorld())
	androidV2 := map[string]any{
		"formatVersion": 2,
		"activeId":      "s1",
		"states": []map[string]string{
			{"id": "st_world", "payload": string(statePayload)},
			{"id": "st_var", "payload": string(statePayload)},
		},
		"sessions": []map[string]any{
			{
				"id":           "s1",
				"playerName":   "测试存档",
				"worldStateId": "st_world",
				"turns": []map[string]any{
					{
						"id":    "t1",
						"input": "你好",
						"reply": "早安",
						"variants": []map[string]any{
							{"id": "v1", "reply": "晚安", "afterStateId": "st_var"},
						},
					},
				},
			},
		},
	}
	androidBytes, _ := json.Marshal(androidV2)
	decoded, err := DecodeArchive(androidBytes)
	if err != nil {
		t.Fatalf("decode android v2: %v", err)
	}
	if decoded.Sessions[0].Title != "测试存档" || decoded.Sessions[0].Turns[0].Narration != "早安" {
		t.Fatalf("unexpected android v2 mapping: %+v", decoded.Sessions[0])
	}
	if decoded.Sessions[0].Turns[0].Variants[0].AfterWorld == nil {
		t.Fatal("expected variant AfterWorld resolved from afterStateId")
	}

	if _, err := DecodeArchive([]byte("not json")); err == nil {
		t.Fatal("expected error for corrupted archive")
	}
}

func TestActionsAndClockAndRouteCost(t *testing.T) {
	actions := AllActions()
	if len(actions) != 18 {
		t.Fatalf("expected 18 actions, got %d", len(actions))
	}
	for _, a := range actions {
		if a.Label() == "" {
			t.Fatalf("empty label for action %s", a)
		}
	}
	safe := []ActionType{ActionPhoneRead, ActionContact, ActionStealth, ActionManualAdjust, ActionPosition, ActionVariant}
	for _, a := range actions {
		if a.ReplaySafe() != slices.Contains(safe, a) {
			t.Fatalf("ReplaySafe mismatch for %s: got %v", a, a.ReplaySafe())
		}
	}
	if ActionFromEntryCode("talk") != ActionSpeak || ActionFromEntryCode("reroll") != ActionReplay {
		t.Fatal("entry code mapping failed")
	}
	if ActionFromActID("hide:enter:spot_shelf") != ActionStealth || ActionFromActID("hide:leave") != ActionStealth || ActionFromActID("drink_tea") != ActionAction {
		t.Fatal("ActionFromActID mapping failed")
	}

	c := WorldClock{Year: 1, Month: 4, Day: 30, Slot: SlotEvening}
	next := AdvanceClock(c, 2)
	if next.Month != 5 || next.Day != 1 || next.Slot != SlotMorning {
		t.Fatalf("unexpected clock wrap: %+v", next)
	}
	if CompareClock(c, next) >= 0 {
		t.Fatal("expected next clock > current clock")
	}
	if s, ok := ParseDaySlot("凌晨"); !ok || s != SlotNight {
		t.Fatalf("ParseDaySlot failed: %v %v", s, ok)
	}

	w := sampleWorld()
	if RouteCost(w, "loc_lib", "loc_lib") != 0 {
		t.Fatal("same location should cost 0")
	}
	if RouteCost(w, "loc_lib", "loc_campus") != 0 {
		t.Fatal("parent-child location should cost 0")
	}
	if RouteCost(w, "loc_lib", "loc_cafe") != 2 {
		t.Fatal("explicit route should cost 2")
	}
	if RouteCost(w, "loc_campus", "loc_cafe") != 1 {
		t.Fatal("default cross-area should cost 1")
	}

	boot := BootstrapWorldFromBook("雾城故事", models.WorldBook{
		Setting:    "阴雨连绵",
		Characters: sampleChars(),
	})
	if !boot.Enabled || boot.CharacterStates["char_a"].LocationID != "loc_lib" {
		t.Fatalf("unexpected bootstrap world: %+v", boot)
	}
}

func TestPromptsAndParseNPCReply(t *testing.T) {
	sess := NewSession("测试", sampleWorld(), "player")
	chars := sampleChars()
	wb := []models.WorldbookEntry{
		{ID: "wb1", Title: "图书馆规则", Body: "保持安静", Enabled: true, RoleplayKeywords: []string{"借书"}},
	}

	dirMsgs, err := BuildDirectorMessages(sess, TurnRequest{Action: ActionSpeak, Input: "我想借书"}, chars, wb)
	if err != nil || len(dirMsgs) != 2 {
		t.Fatalf("BuildDirectorMessages failed: %v", err)
	}
	if !strings.Contains(dirMsgs[1].Content, "图书馆规则") {
		t.Fatal("expected keyword-mounted worldbook entry in director prompt")
	}

	npcMsgs, err := BuildNPCMessages(sess, chars[0], "face_to_face", "昨晚发生了什么？")
	if err != nil || len(npcMsgs) != 2 {
		t.Fatalf("BuildNPCMessages failed: %v", err)
	}
	if !strings.Contains(npcMsgs[1].Content, "fact_known") {
		t.Fatal("expected known fact in NPC prompt")
	}
	if strings.Contains(npcMsgs[1].Content, "fact_secret") {
		t.Fatal("NPC prompt leaked unknown secret fact")
	}

	if _, err := BuildPerformanceMessages(sess, SettlementResult{Changes: []string{"好感 +2"}}, chars); err != nil {
		t.Fatalf("BuildPerformanceMessages failed: %v", err)
	}
	if _, err := BuildProactiveMessagePrompt(sess, chars[1], ProactiveMessageProposal{SenderID: "char_b", IntentTag: "约见"}); err != nil {
		t.Fatalf("BuildProactiveMessagePrompt failed: %v", err)
	}
	if _, err := BuildMomentsPrompt(sess, chars); err != nil {
		t.Fatalf("BuildMomentsPrompt failed: %v", err)
	}
	if _, err := BuildSummaryMessages(sess); err != nil {
		t.Fatalf("BuildSummaryMessages failed: %v", err)
	}

	raw := `[立绘:微笑] 早上好，今天想借哪本书？{"selfState":{"mood":"开心","intentKind":"APPROACH"}} {"topic":{"ref":"t1","act":"answer","outcome":"active","newInfo":false}}`
	parsed := ParseNPCReply(raw)
	if parsed.PortraitVariant != "微笑" {
		t.Fatalf("expected portrait variant 微笑, got %q", parsed.PortraitVariant)
	}
	if parsed.Text != "早上好，今天想借哪本书？" {
		t.Fatalf("unexpected stripped text: %q", parsed.Text)
	}
	if parsed.SelfState == nil || parsed.SelfState.Mood != "开心" || parsed.Topic == nil || parsed.Topic.Act != "answer" {
		t.Fatalf("unexpected stripped metadata: %+v", parsed)
	}
}

func TestDirectorProposalAndHardSettlement(t *testing.T) {
	raw := "```json\n" + `{
		"narration": "窗外的雨停了。",
		"speakers": [
			{"id": "char_a", "basisFactIds": ["fact_known", "fact_secret"], "intentTag": "回应", "text": "早啊。"},
			{"id": "ghost", "text": "不应出现"}
		],
		"components": [
			{"component": "TIME_SKIP", "text": "跳过"},
			{"component": "CHOICE", "title": "选择", "options": ["只有一项"]},
			{"component": "CHOICE", "title": "选择", "options": ["留下来", "先离开"]},
			{"component": "DOCUMENT", "title": "登记簿", "referenceId": "fac_desk", "text": "借阅记录"},
			{"component": "MESSAGE", "referenceId": "char_a", "text": "同场景禁止"}
		],
		"relationships": [
			{"sourceId": "char_a", "targetId": "player", "dimensionId": "affection", "delta": 4},
			{"sourceId": "char_a", "targetId": "player", "dimensionId": "affection", "delta": -1}
		],
		"numberDeltas": {"stress": 99},
		"variableChanges": {"weather": "冰雹"},
		"candidateFacts": [
			{"type": "fact", "summary": "越权类型"},
			{"type": "clue", "summary": "台面有钥匙", "visibility": "WITNESSED"},
			{"type": "observation", "summary": "观察2"},
			{"type": "promise", "summary": "约定3"},
			{"type": "turn", "summary": "超过上限4"}
		],
		"suggestedActions": [
			{"label": "查看借阅台", "advanceSlot": true},
			{"label": "泡茶"},
			{"label": "翻书"},
			{"label": "超出上限"}
		],
		"proactiveMessages": [
			{"senderId": "char_a", "intentTag": "日常"},
			{"senderId": "char_b", "intentTag": "约见"},
			{"senderId": "char_b", "intentTag": "提醒"},
			{"senderId": "char_b", "intentTag": "告别"}
		],
		"timeLockEventIds": ["evt_now", "director-evt-bad"]
	}` + "\n```"

	proposal, err := ParseDirectorProposal(raw)
	if err != nil {
		t.Fatalf("ParseDirectorProposal failed: %v", err)
	}

	sess := NewSession("结算测试", sampleWorld(), "player")
	turn, res, err := SettleTurn(&sess, TurnRequest{Action: ActionSpeak, Input: "早"}, proposal, sampleChars())
	if err != nil {
		t.Fatalf("SettleTurn failed: %v", err)
	}
	if len(res.Speakers) != 1 || len(res.Speakers[0].BasisFactIDs) != 1 || res.Speakers[0].BasisFactIDs[0] != "fact_known" {
		t.Fatalf("speaker or basisFactIds filtering failed: %+v", res.Speakers)
	}
	if len(res.Components) != 2 {
		t.Fatalf("expected 2 valid components, got %+v", res.Components)
	}
	if len(res.AppliedRelationships) != 1 || res.AppliedRelationships[0].Delta != 3 {
		t.Fatalf("expected signed net-sum +3, got %+v", res.AppliedRelationships)
	}
	if sess.World.Numbers[0].Value != 8 {
		t.Fatalf("expected stress clamped by maxStep 3 (5+3=8), got %d", sess.World.Numbers[0].Value)
	}
	if sess.World.Variables[0].Value != "晴" {
		t.Fatalf("disallowed variable value should not apply, got %s", sess.World.Variables[0].Value)
	}
	if len(res.AddedFacts) != 3 {
		t.Fatalf("expected 3 valid candidate facts (capped at 4 raw, 1 rejected), got %d", len(res.AddedFacts))
	}
	for _, f := range res.AddedFacts {
		if f.Authority != FactModelCandidate {
			t.Fatalf("expected MODEL_CANDIDATE authority, got %s", f.Authority)
		}
	}
	if len(res.SuggestedActions) != 3 || res.SuggestedActions[0].AdvanceSlot {
		t.Fatalf("suggestedActions cap/advanceSlot failed: %+v", res.SuggestedActions)
	}
	if len(res.ProactiveMessages) != 2 {
		t.Fatalf("expected 2 offscreen proactiveMessages, got %+v", res.ProactiveMessages)
	}
	if len(res.TimeLockEventIDs) != 1 || res.TimeLockEventIDs[0] != "evt_now" {
		t.Fatalf("unexpected timeLockEventIds: %+v", res.TimeLockEventIDs)
	}
	if len(turn.Changes) == 0 {
		t.Fatal("expected human-readable turn changes")
	}

	// Net-sum exceeding maxStep should be rejected.
	_, badRel, _ := SettleTurn(&sess, TurnRequest{Action: ActionSpeak, Input: "继续"}, DirectorProposal{
		Relationships: []RelationshipChange{
			{SourceID: "char_a", TargetID: "player", DimensionID: "affection", Delta: 6},
		},
	}, sampleChars())
	if len(badRel.AppliedRelationships) != 0 {
		t.Fatalf("expected over-maxStep delta rejected, got %+v", badRel.AppliedRelationships)
	}
}

func TestDirectActionsPhoneMomentsAndBranches(t *testing.T) {
	sess := NewSession("分支测试", sampleWorld(), "player")
	startTurn := EnsureStartTurn(&sess)

	// Stealth enter/leave.
	if _, err := ApplyStealth(&sess, "spot_shelf"); err != nil {
		t.Fatalf("ApplyStealth enter failed: %v", err)
	}
	if sess.World.PlayerHiddenInSpotID != "spot_shelf" {
		t.Fatal("expected player hidden")
	}
	if _, err := ApplyStealth(&sess, "hide:leave"); err != nil {
		t.Fatalf("ApplyStealth leave failed: %v", err)
	}

	// Move advances clock by RouteCost (2 slots).
	if _, err := ApplyMove(&sess, "loc_cafe"); err != nil {
		t.Fatalf("ApplyMove failed: %v", err)
	}
	if sess.World.PlayerLocationID != "loc_cafe" || sess.World.Clock.Slot != SlotEvening {
		t.Fatalf("unexpected post-move state: %+v", sess.World.Clock)
	}

	// Time lock blocks manual time advance.
	sess.World.TimeLockEventIDs = []string{"evt_now"}
	if _, err := ApplyTimeAdvance(&sess, 1); err == nil {
		t.Fatal("expected time lock to block time advance")
	}
	sess.World.TimeLockEventIDs = nil
	if _, err := ApplyTimeAdvance(&sess, 1); err != nil {
		t.Fatalf("ApplyTimeAdvance failed: %v", err)
	}

	// Manual position.
	if _, err := ApplyManualPosition(&sess, "char_a", "loc_cafe"); err != nil {
		t.Fatalf("ApplyManualPosition failed: %v", err)
	}
	if sess.World.CharacterStates["char_a"].LocationID != "loc_cafe" {
		t.Fatal("expected char_a moved to loc_cafe")
	}

	// Phone & Moments.
	if _, err := SendPhoneMessage(&sess, "player", "char_b", "马上到"); err != nil {
		t.Fatalf("SendPhoneMessage failed: %v", err)
	}
	post, err := PostMoment(&sess, "char_b", "周屿", "新豆子到了", "咖啡店")
	if err != nil {
		t.Fatalf("PostMoment failed: %v", err)
	}
	liked, err := ToggleMomentLike(&sess, post.ID, "player")
	if err != nil || !liked {
		t.Fatalf("expected like=true, got %v %v", liked, err)
	}
	liked, err = ToggleMomentLike(&sess, post.ID, "player")
	if err != nil || liked {
		t.Fatalf("expected like=false after toggle, got %v %v", liked, err)
	}
	if _, err := AddMomentComment(&sess, post.ID, "player", "我", "周屿", "留一杯"); err != nil {
		t.Fatalf("AddMomentComment failed: %v", err)
	}

	// Reject replay on START turn and locked turn.
	if err := ApplyReplayVariant(&sess, startTurn.ID, TurnVariant{Narration: "改写"}); err == nil {
		t.Fatal("expected START turn replay rejected")
	}
	lastTurn := &sess.Turns[len(sess.Turns)-1]
	lastTurn.Locked = true
	if err := ApplyReplayVariant(&sess, lastTurn.ID, TurnVariant{Narration: "改写"}); err == nil {
		t.Fatal("expected locked turn replay rejected")
	}
	lastTurn.Locked = false
	altWorld := CloneWorld(sess.World)
	altWorld.PlayerLocationID = "loc_lib"
	if err := ApplyReplayVariant(&sess, lastTurn.ID, TurnVariant{
		Narration:  "重抽版本",
		Lines:      []Line{{SpeakerID: "char_a", Text: "一句"}, {SpeakerID: "char_b", Text: "两句"}},
		AfterWorld: &altWorld,
	}); err != nil {
		t.Fatalf("ApplyReplayVariant failed: %v", err)
	}
	if sess.World.PlayerLocationID != "loc_lib" {
		t.Fatal("expected variant AfterWorld applied")
	}
	if err := SwitchVariant(&sess, lastTurn.ID, 0); err != nil {
		t.Fatalf("SwitchVariant back failed: %v", err)
	}
	if sess.World.PlayerLocationID != "loc_cafe" {
		t.Fatal("expected original variant AfterWorld restored")
	}

	// Pagination & Branching.
	pages := BuildPerformancePages(Turn{ID: "t", Lines: []Line{{Text: "1"}, {Text: "2"}, {Text: "3"}}}, 2)
	if len(pages) != 2 || len(pages[0].Lines) != 2 || len(pages[1].Lines) != 1 {
		t.Fatalf("unexpected pages: %+v", pages)
	}
	arch := Archive{ActiveID: sess.ID, Sessions: []Session{sess}}
	branch := CreateBranch(&arch, "分支A")
	if branch.ParentID != sess.ID || arch.ActiveID != branch.ID || len(arch.Sessions) != 2 {
		t.Fatalf("CreateBranch failed: %+v", branch)
	}
}

func TestApplyManualPositionPlayerAndMarkPhoneReadAndBeforeWorldCodec(t *testing.T) {
	sess := NewSession("批量修复测试", sampleWorld(), "char_p")
	sess.World.PlayerLocationID = "loc_lib"

	// Moving "player" updates PlayerLocationID.
	if _, err := ApplyManualPosition(&sess, "player", "loc_cafe"); err != nil {
		t.Fatalf("ApplyManualPosition(player) failed: %v", err)
	}
	if sess.World.PlayerLocationID != "loc_cafe" {
		t.Fatalf("expected PlayerLocationID=loc_cafe, got %q", sess.World.PlayerLocationID)
	}
	// Moving session.PlayerCharacterID updates PlayerLocationID.
	if _, err := ApplyManualPosition(&sess, "char_p", "loc_lib"); err != nil {
		t.Fatalf("ApplyManualPosition(PlayerCharacterID) failed: %v", err)
	}
	if sess.World.PlayerLocationID != "loc_lib" {
		t.Fatalf("expected PlayerLocationID=loc_lib, got %q", sess.World.PlayerLocationID)
	}

	// MarkPhoneRead for peer and group.
	if _, err := SendPhoneMessage(&sess, "char_a", "player", "私聊未读"); err != nil {
		t.Fatalf("SendPhoneMessage(peer) failed: %v", err)
	}
	if _, err := SendPhoneMessage(&sess, "char_b", "group", "群聊未读"); err != nil {
		t.Fatalf("SendPhoneMessage(group) failed: %v", err)
	}
	revBefore := sess.Revision
	if !MarkPhoneRead(&sess, "char_a") {
		t.Fatal("expected MarkPhoneRead(char_a) to return true")
	}
	if sess.Revision <= revBefore {
		t.Fatal("expected Revision bumped after MarkPhoneRead")
	}
	if MarkPhoneRead(&sess, "char_a") {
		t.Fatal("expected second MarkPhoneRead(char_a) to return false")
	}
	if !sess.World.Mailbox[0].Read || sess.World.Mailbox[1].Read {
		t.Fatalf("unexpected Read states: %+v", sess.World.Mailbox)
	}
	if !MarkPhoneRead(&sess, "group") {
		t.Fatal("expected MarkPhoneRead(group) to return true")
	}
	if !sess.World.Mailbox[1].Read {
		t.Fatal("expected group message marked read")
	}

	// Codec v2 round-trip of Turn.BeforeWorld.
	before := CloneWorld(sess.World)
	before.PlayerLocationID = "loc_before"
	sess.Turns = append(sess.Turns, Turn{
		ID:          "t-before",
		Action:      ActionPlay,
		Input:       "测试前置快照",
		BeforeWorld: &before,
	})
	arch := Archive{FormatVersion: ArchiveFormatV2, ActiveID: sess.ID, Sessions: []Session{sess}}
	data, err := EncodeArchive(arch)
	if err != nil {
		t.Fatalf("EncodeArchive v2 failed: %v", err)
	}
	decoded, err := DecodeArchive(data)
	if err != nil {
		t.Fatalf("DecodeArchive v2 failed: %v", err)
	}
	gotTurn := decoded.Sessions[0].Turns[len(decoded.Sessions[0].Turns)-1]
	if gotTurn.BeforeWorld == nil || gotTurn.BeforeWorld.PlayerLocationID != "loc_before" {
		t.Fatalf("BeforeWorld did not round-trip in v2 codec: %+v", gotTurn.BeforeWorld)
	}
}

func TestAndroidV08405RoleplayWorldSurrogateDecodeAndBranchSafeStateIDs(t *testing.T) {
	androidWorldPayload := `{
		"clock": {"year": 1, "month": 4, "day": 2, "slot": "傍晚"},
		"playerLocationId": "loc_lib",
		"locations": [{"id": "loc_lib", "name": "图书馆"}],
		"characterStates": {"char_a": {"locationId": "loc_lib", "mood": "平静"}},
		"facts": {"fact:1": "图书馆昨晚断电", "fact:2": "钥匙落在前台"},
		"numbers": {"stress": 7, "trust": 12},
		"variableValues": {"weather": "雨", "door": "锁着"},
		"variables": [{"id": "weather", "name": "天气", "value": "晴", "initial": "晴", "allowed": ["晴", "雨"]}],
		"mailbox": {
			"messages": [
				{"id": "m1", "sender": "char_b", "recipient": "player", "text": "带伞了吗？", "time": "傍晚", "read": false}
			]
		}
	}`
	androidArchive := map[string]any{
		"formatVersion": 2,
		"activeId":      "s_android",
		"states": []map[string]string{
			{"id": "st_1", "payload": androidWorldPayload},
		},
		"sessions": []map[string]any{
			{
				"id":           "s_android",
				"playerName":   "安卓存档",
				"worldStateId": "st_1",
				"turns":        []any{},
			},
		},
	}
	rawBytes, err := json.Marshal(androidArchive)
	if err != nil {
		t.Fatalf("marshal android fixture: %v", err)
	}
	decoded, err := DecodeArchive(rawBytes)
	if err != nil {
		t.Fatalf("DecodeArchive(android v0.8.405) failed: %v", err)
	}
	w := decoded.Sessions[0].World
	if len(w.Facts) != 2 || w.Facts[0].ID != "fact:1" || w.Facts[0].Summary != "图书馆昨晚断电" {
		t.Fatalf("unexpected decoded facts: %+v", w.Facts)
	}
	if len(w.Numbers) != 2 || w.Numbers[0].ID != "stress" || w.Numbers[0].Value != 7 {
		t.Fatalf("unexpected decoded numbers: %+v", w.Numbers)
	}
	if len(w.Variables) != 2 {
		t.Fatalf("expected 2 variables (merged weather + door), got %+v", w.Variables)
	}
	if w.Variables[0].ID != "weather" || w.Variables[0].Value != "雨" || len(w.Variables[0].Allowed) != 2 {
		t.Fatalf("expected existing weather variable updated preserving Allowed, got %+v", w.Variables[0])
	}
	if w.Variables[1].ID != "door" || w.Variables[1].Value != "锁着" {
		t.Fatalf("expected appended door variable, got %+v", w.Variables[1])
	}
	if len(w.Mailbox) != 1 || w.Mailbox[0].Text != "带伞了吗？" || w.Mailbox[0].Read {
		t.Fatalf("unexpected decoded mailbox: %+v", w.Mailbox)
	}

	// Branch-safe BeforeStateID & AfterStateID: two sessions sharing turn/variant IDs
	// must emit distinct IDs in raw.States.
	bw := CloneWorld(w)
	aw := CloneWorld(w)
	sharedTurn := Turn{
		ID:          "t_shared",
		Action:      ActionPlay,
		Input:       "共同回合",
		BeforeWorld: &bw,
		Variants: []TurnVariant{
			{ID: "v_shared", Narration: "共同版本", AfterWorld: &aw},
		},
	}
	arch := Archive{
		FormatVersion: ArchiveFormatV2,
		ActiveID:      "s1",
		Sessions: []Session{
			{ID: "s1", Title: "主线", World: CloneWorld(w), Turns: []Turn{sharedTurn}},
			{ID: "s2", Title: "分支", ParentID: "s1", World: CloneWorld(w), Turns: []Turn{sharedTurn}},
		},
	}
	encoded, err := EncodeArchive(arch)
	if err != nil {
		t.Fatalf("EncodeArchive branched v2 failed: %v", err)
	}
	var raw storedArchiveV2
	if err := json.Unmarshal(encoded, &raw); err != nil {
		t.Fatalf("unmarshal encoded v2: %v", err)
	}
	seen := make(map[string]bool, len(raw.States))
	for _, st := range raw.States {
		if seen[st.ID] {
			t.Fatalf("duplicate state ID in encoded v2 archive: %q", st.ID)
		}
		seen[st.ID] = true
	}
}

func TestMarkPhoneReadAlignsWithPlayerCharacterIDAndMatchPortraitVariant(t *testing.T) {
	sess := NewSession("未读对齐测试", sampleWorld(), "char_p")
	sess.World.Mailbox = []PhoneMessage{
		{ID: "m_out", Sender: "char_p", Recipient: "char_a", Text: "我发的", Read: false},
		{ID: "m_in", Sender: "char_a", Recipient: "char_p", Text: "发给玩家角色ID的", Read: false},
		{ID: "m_grp", Sender: "char_a", Recipient: "group", Text: "群聊", Read: false},
	}
	if MarkPhoneRead(&sess, "char_p") {
		t.Fatal("MarkPhoneRead must not clear messages sent by PlayerCharacterID")
	}
	if !MarkPhoneRead(&sess, "char_a") {
		t.Fatal("MarkPhoneRead should clear 1-on-1 message addressed to PlayerCharacterID")
	}
	if !sess.World.Mailbox[1].Read || sess.World.Mailbox[2].Read {
		t.Fatalf("unexpected mailbox read states: %+v", sess.World.Mailbox)
	}

	card := sampleChars()[0]
	if got := MatchPortraitVariant(card, "", &NPCSelfState{Mood: "开心"}, "你好"); got != "微笑" {
		t.Fatalf("MatchPortraitVariant(mood=开心) = %q, want 微笑", got)
	}
	if got := MatchPortraitVariant(card, "微笑", nil, ""); got != "微笑" {
		t.Fatalf("MatchPortraitVariant(explicit=微笑) = %q, want 微笑", got)
	}
	if got := MatchPortraitVariant(card, "", &NPCSelfState{Mood: "平静"}, "他只是淡淡一笑"); got != "" {
		t.Fatalf("MatchPortraitVariant(no match) = %q, want empty", got)
	}
}

func TestBuildAndParseTransitionPrediction(t *testing.T) {
	sess := NewSession("转场测试", sampleWorld(), "player")
	sess.PendingTransition = &PendingTransition{
		Time:          sess.World.Clock.Label(),
		DestinationID: "loc_cafe",
		AdvanceSlots:  2,
		Reason:        "路遇熟人",
	}
	msgs, err := BuildTransitionPredictionMessages(sess, TransitionRequest{
		DestinationID: "loc_cafe",
		AdvanceSlots:  2,
		Resume:        true,
	}, sampleChars())
	if err != nil {
		t.Fatalf("BuildTransitionPredictionMessages: %v", err)
	}
	if len(msgs) != 2 || !strings.Contains(msgs[1].Content, "路遇熟人") || !strings.Contains(msgs[1].Content, "咖啡店") {
		t.Fatalf("unexpected transition messages: %+v", msgs)
	}

	pred := ParseTransitionPrediction("```json\n{\"span\":\"days\",\"stopForPlayer\":true,\"stopReason\":\"突降暴雨\",\"narration\":\"途中雨势渐大。\",\"arrivedLocationId\":\"loc_lib\",\"elapsedSlots\":1}\n```")
	if pred.Span != "DAYS" || !pred.StopForPlayer || pred.StopReason != "突降暴雨" || pred.ElapsedSlots != 1 || pred.ArrivedLocationID != "loc_lib" {
		t.Fatalf("unexpected parsed prediction: %+v", pred)
	}

	fallback := ParseTransitionPrediction("风声呼啸，一路无事。")
	if fallback.Span != "SHORT" || fallback.StopForPlayer || fallback.Narration != "风声呼啸，一路无事。" {
		t.Fatalf("unexpected fallback prediction: %+v", fallback)
	}
}

func TestEncodeArchiveAndroidAndRoundTrip(t *testing.T) {
	sess := NewSession("安卓导出测试", sampleWorld(), "player")
	sess.World.Mailbox = []PhoneMessage{
		{ID: "m1", Sender: "char_b", Recipient: "player", Text: "过来喝咖啡", Time: "上午", Read: false},
	}
	sess.World.StoryArcs = []StoryArc{
		{ID: "arc1", Title: "失窃案", Status: "ACTIVE", Stages: []ArcStage{{ID: "st1", Title: "调查", Goal: "找线索"}}},
	}
	sess.World.DialogueTopics = []DialogueTopic{
		{ID: "tp1", CharacterID: "char_a", Title: "钥匙", Status: "OPEN"},
	}
	sess.World.Moments = []MomentPost{
		{ID: "po1", AuthorID: "char_b", AuthorName: "周屿", Text: "开店了"},
	}
	sess.World.GlobalActions = []SceneAction{
		{ID: "ga1", Label: "深呼吸"},
	}
	bw := CloneWorld(sess.World)
	aw := CloneWorld(sess.World)
	sess.Turns = append(sess.Turns, Turn{
		ID:          "t1",
		Action:      ActionPlay,
		Input:       "观察",
		BeforeWorld: &bw,
		Variants: []TurnVariant{
			{ID: "v1", Narration: "一切如常", AfterWorld: &aw},
		},
	})
	arch := Archive{
		FormatVersion: ArchiveFormatV2,
		ActiveID:      sess.ID,
		Sessions:      []Session{sess},
		World:         CloneWorld(sess.World),
	}

	encoded, err := EncodeArchiveAndroid(arch)
	if err != nil {
		t.Fatalf("EncodeArchiveAndroid failed: %v", err)
	}

	var wire struct {
		FormatVersion int `json:"formatVersion"`
		Sessions      []struct {
			World map[string]json.RawMessage `json:"world"`
			Turns []struct {
				BeforeWorld map[string]json.RawMessage `json:"beforeWorld"`
				Variants    []struct {
					AfterWorld map[string]json.RawMessage `json:"afterWorld"`
				} `json:"variants"`
			} `json:"turns"`
		} `json:"sessions"`
	}
	if err := json.Unmarshal(encoded, &wire); err != nil {
		t.Fatalf("unmarshal android wire: %v", err)
	}
	if wire.FormatVersion != ArchiveFormatV1 {
		t.Fatalf("formatVersion = %d, want 1", wire.FormatVersion)
	}
	checkAndroidWorld := func(label string, wm map[string]json.RawMessage) {
		t.Helper()
		var facts map[string]string
		if err := json.Unmarshal(wm["facts"], &facts); err != nil {
			t.Fatalf("%s facts not map[string]string: %v (%s)", label, err, wm["facts"])
		}
		if facts["fact_known"] != "林澈昨晚锁好了窗" {
			t.Fatalf("%s unexpected facts: %+v", label, facts)
		}
		var nums map[string]int
		if err := json.Unmarshal(wm["numbers"], &nums); err != nil {
			t.Fatalf("%s numbers not map[string]int: %v (%s)", label, err, wm["numbers"])
		}
		if nums["stress"] != 5 {
			t.Fatalf("%s unexpected numbers: %+v", label, nums)
		}
		var varVals map[string]string
		if err := json.Unmarshal(wm["variableValues"], &varVals); err != nil {
			t.Fatalf("%s variableValues not map[string]string: %v (%s)", label, err, wm["variableValues"])
		}
		if varVals["weather"] != "晴" {
			t.Fatalf("%s unexpected variableValues: %+v", label, varVals)
		}
		var box struct {
			Messages []PhoneMessage `json:"messages"`
		}
		if err := json.Unmarshal(wm["mailbox"], &box); err != nil {
			t.Fatalf("%s mailbox not {messages:[]}: %v (%s)", label, err, wm["mailbox"])
		}
		if len(box.Messages) != 1 || box.Messages[0].ID != "m1" {
			t.Fatalf("%s unexpected mailbox: %+v", label, box.Messages)
		}
	}
	checkAndroidWorld("session.world", wire.Sessions[0].World)
	checkAndroidWorld("turn.beforeWorld", wire.Sessions[0].Turns[0].BeforeWorld)
	checkAndroidWorld("variant.afterWorld", wire.Sessions[0].Turns[0].Variants[0].AfterWorld)

	decoded, err := DecodeArchive(encoded)
	if err != nil {
		t.Fatalf("DecodeArchive(EncodeArchiveAndroid) failed: %v", err)
	}
	got := decoded.Sessions[0].World
	if len(got.Facts) != 2 || len(got.Numbers) != 1 || got.Numbers[0].Value != 5 || len(got.Variables) != 1 || got.Variables[0].Value != "晴" {
		t.Fatalf("round-trip core collections mismatch: facts=%+v nums=%+v vars=%+v", got.Facts, got.Numbers, got.Variables)
	}
	if len(got.Mailbox) != 1 || got.Mailbox[0].Text != "过来喝咖啡" {
		t.Fatalf("round-trip mailbox mismatch: %+v", got.Mailbox)
	}
	if len(got.StoryArcs) != 1 || len(got.DialogueTopics) != 1 || len(got.Moments) != 1 || len(got.GlobalActions) != 1 {
		t.Fatalf("round-trip metadata lost: arcs=%d topics=%d moments=%d globalActions=%d",
			len(got.StoryArcs), len(got.DialogueTopics), len(got.Moments), len(got.GlobalActions))
	}
}
