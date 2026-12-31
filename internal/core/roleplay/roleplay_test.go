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
