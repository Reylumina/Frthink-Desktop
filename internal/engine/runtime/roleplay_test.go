package runtime

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"frthink/internal/core/models"
	"frthink/internal/core/roleplay"
)

func newRoleplayTestEnv(t *testing.T, handler func(model string, temp float64, msgs []models.LLMMessage) string) (*ProviderRuntime, models.AppSettings, models.ProviderSetting) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model       string              `json:"model"`
			Temperature float64             `json:"temperature"`
			Stream      bool                `json:"stream"`
			Messages    []models.LLMMessage `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if body.Stream {
			http.Error(w, "expected non-streaming request", http.StatusBadRequest)
			return
		}
		reply := handler(body.Model, body.Temperature, body.Messages)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{
					"message":       map[string]any{"role": "assistant", "content": reply},
					"finish_reason": "stop",
				},
			},
		})
	}))
	t.Cleanup(srv.Close)

	provider := models.ProviderSetting{
		ID:      "p1",
		Kind:    models.ProviderOpenAICompatible,
		BaseURL: srv.URL,
		Model:   "model-default",
	}
	settings := models.AppSettings{
		RoleplayModel: "model-roleplay",
	}
	return NewProviderRuntime(nil), settings, provider
}

func makeRoleplayFixture() (roleplay.Session, []models.CharacterCard) {
	world := roleplay.World{
		Enabled:          true,
		StartLocationID:  "loc:inn",
		PlayerLocationID: "loc:inn",
		Clock:            roleplay.WorldClock{Year: 1, Month: 4, Day: 1, Slot: roleplay.SlotAfternoon},
		Locations: []roleplay.Location{
			{ID: "loc:inn", Name: "风雪客栈"},
			{ID: "loc:dock", Name: "江边码头"},
		},
		Routes: []roleplay.Route{
			{FromID: "loc:inn", ToID: "loc:dock", CostSlots: 1, Label: "石板路"},
		},
		CharacterStates: map[string]roleplay.CharacterState{
			"c1": {LocationID: "loc:inn", Mood: "平静", KnownFactIDs: []string{"f1"}},
			"c2": {LocationID: "loc:dock", Mood: "紧张", KnownFactIDs: []string{"f1"}},
		},
		Facts: []roleplay.WorldFact{
			{ID: "f1", Type: "clue", Summary: "码头今夜有船靠岸", LocationID: "loc:dock", Visibility: roleplay.FactWitnessed, Witnesses: []string{"c1", "c2"}, Authority: roleplay.FactAuthoritative, Status: roleplay.FactActive},
		},
		Relationships: roleplay.RelationshipGraph{
			Dimensions: []roleplay.RelationshipDimension{
				{ID: "trust", Name: "信任", Initial: 0, Min: -100, Max: 100, MaxStep: 10},
			},
		},
	}
	chars := []models.CharacterCard{
		{ID: "c1", Name: "沈青", Identity: "镖师"},
		{ID: "c2", Name: "林晚", Identity: "线人"},
	}
	sess := roleplay.NewSession("测试演绎", world, "player")
	return sess, chars
}

func TestRunRoleplayTurnRetryPerformanceAndProactiveMessage(t *testing.T) {
	var mu sync.Mutex
	var directorCalls int
	var perfCalls int
	var proactiveCalls int
	var modelsSeen []string

	longBody := strings.Repeat("夜", 650) + `{"selfState":{"mood":"焦急"}}`

	rt, settings, provider := newRoleplayTestEnv(t, func(model string, temp float64, msgs []models.LLMMessage) string {
		mu.Lock()
		defer mu.Unlock()
		modelsSeen = append(modelsSeen, model)
		sys := ""
		if len(msgs) > 0 {
			sys = msgs[0].Content
		}
		switch {
		case strings.Contains(sys, "手机主动消息"):
			proactiveCalls++
			return longBody
		case strings.Contains(sys, "已经由程序硬结算"):
			perfCalls++
			return `{"narration":"","speakers":[{"id":"c1","text":"外头风大了。"}]}`
		default:
			directorCalls++
			if directorCalls == 1 {
				if temp != roleplayDirectorTemp {
					t.Errorf("first director temp = %v, want %v", temp, roleplayDirectorTemp)
				}
				return "not valid json"
			}
			return `{
				"narration": "檐下灯笼轻轻晃动。",
				"speakers": [],
				"proactiveMessages": [{"senderId": "c2", "basisFactIds": ["f1"], "intentTag": "提醒"}]
			}`
		}
	})

	sess, chars := makeRoleplayFixture()
	turn, settlement, err := rt.RunRoleplayTurn(t.Context(), settings, provider, "k", &sess, roleplay.TurnRequest{
		Action: roleplay.ActionPlay,
		Input:  "我推开窗看了看外头。",
	}, chars, nil)
	if err != nil {
		t.Fatalf("RunRoleplayTurn error: %v", err)
	}
	if directorCalls != 2 {
		t.Errorf("directorCalls = %d, want 2 (1 retry)", directorCalls)
	}
	if perfCalls != 1 {
		t.Errorf("perfCalls = %d, want 1", perfCalls)
	}
	if proactiveCalls != 1 {
		t.Errorf("proactiveCalls = %d, want 1", proactiveCalls)
	}
	if len(turn.Lines) != 1 || turn.Lines[0].SpeakerName != "沈青" || turn.Lines[0].Text != "外头风大了。" {
		t.Errorf("unexpected turn.Lines: %+v", turn.Lines)
	}
	if len(settlement.ProactiveMessages) != 1 {
		t.Fatalf("len(settlement.ProactiveMessages) = %d, want 1", len(settlement.ProactiveMessages))
	}
	if len(sess.World.Mailbox) != 1 {
		t.Fatalf("len(Mailbox) = %d, want 1", len(sess.World.Mailbox))
	}
	msg := sess.World.Mailbox[0]
	if msg.Read {
		t.Error("expected proactive message to be unread")
	}
	if msg.Sender != "c2" || msg.Recipient != "player" {
		t.Errorf("unexpected message endpoints: %s -> %s", msg.Sender, msg.Recipient)
	}
	if gotRunes := len([]rune(msg.Text)); gotRunes != roleplayMaxMessageRunes {
		t.Errorf("proactive message rune length = %d, want %d", gotRunes, roleplayMaxMessageRunes)
	}
	if strings.Contains(msg.Text, "selfState") {
		t.Error("expected selfState block to be stripped from proactive message")
	}
	if sess.World.CharacterStates["c2"].Mood != "焦急" {
		t.Errorf("expected c2 mood updated to 焦急, got %q", sess.World.CharacterStates["c2"].Mood)
	}
	for _, m := range modelsSeen {
		if m != "model-roleplay" {
			t.Errorf("unexpected model %q, want model-roleplay", m)
		}
	}
}

func TestRunRoleplayReplayGuardsAndVariant(t *testing.T) {
	rt, settings, provider := newRoleplayTestEnv(t, func(model string, _ float64, _ []models.LLMMessage) string {
		if model != "model-roleplay" {
			t.Errorf("model = %q, want model-roleplay", model)
		}
		return `{"narration":"另一种风声掠过屋檐。","speakers":[{"id":"c1","text":"等等，再听一遍。"}]}`
	})

	sess, chars := makeRoleplayFixture()
	startTurn := roleplay.EnsureStartTurn(&sess)
	if _, err := rt.RunRoleplayReplay(t.Context(), settings, provider, "k", &sess, startTurn.ID, chars, nil); err == nil {
		t.Fatal("expected START turn replay to fail")
	}

	lockedTurn := roleplay.Turn{ID: "t-locked", Action: roleplay.ActionPlay, Input: "锁定回合", Locked: true}
	sess.Turns = append(sess.Turns, lockedTurn)
	if _, err := rt.RunRoleplayReplay(t.Context(), settings, provider, "k", &sess, lockedTurn.ID, chars, nil); err == nil {
		t.Fatal("expected locked turn replay to fail")
	}

	playable := roleplay.Turn{ID: "t-play", Action: roleplay.ActionPlay, Input: "我听了一会儿。", Narration: "原版旁白"}
	sess.Turns = append(sess.Turns, playable)

	variant, err := rt.RunRoleplayReplay(t.Context(), settings, provider, "k", &sess, playable.ID, chars, nil)
	if err != nil {
		t.Fatalf("RunRoleplayReplay error: %v", err)
	}
	if variant.Narration != "另一种风声掠过屋檐。" {
		t.Errorf("variant.Narration = %q", variant.Narration)
	}
	updated := sess.Turns[len(sess.Turns)-1]
	if updated.ActiveVariantIndex != 1 || len(updated.Variants) != 2 {
		t.Errorf("unexpected variant state: active=%d len=%d", updated.ActiveVariantIndex, len(updated.Variants))
	}
	if updated.Narration != "另一种风声掠过屋檐。" {
		t.Errorf("updated.Narration = %q", updated.Narration)
	}
}

func TestRunRoleplayPhoneReply(t *testing.T) {
	rt, settings, provider := newRoleplayTestEnv(t, func(model string, _ float64, msgs []models.LLMMessage) string {
		if model != "model-roleplay" {
			t.Errorf("model = %q, want model-roleplay", model)
		}
		if len(msgs) != 2 || !strings.Contains(msgs[1].Content, "渠道：phone") {
			t.Errorf("expected POV phone NPC prompt, got %+v", msgs)
		}
		return `[立绘:微笑]收到，我马上来。{"selfState":{"mood":"安心","statusTags":["赶路中"],"dailyActivity":"前往客栈"}} {"topic":{"ref":"码头暗号","act":"answer","outcome":"active","newInfo":true}}`
	})

	sess, chars := makeRoleplayFixture()
	npcMsg, reply, err := rt.RunRoleplayPhoneReply(t.Context(), settings, provider, "k", &sess, chars[1], "phone", "你在哪？")
	if err != nil {
		t.Fatalf("RunRoleplayPhoneReply error: %v", err)
	}
	if reply.PortraitVariant != "微笑" {
		t.Errorf("PortraitVariant = %q, want 微笑", reply.PortraitVariant)
	}
	if reply.Text != "收到，我马上来。" {
		t.Errorf("reply.Text = %q", reply.Text)
	}
	if npcMsg.Sender != "c2" || npcMsg.Recipient != "player" || npcMsg.Read {
		t.Errorf("unexpected npcMsg: %+v", npcMsg)
	}
	if len(sess.World.Mailbox) != 2 {
		t.Fatalf("len(Mailbox) = %d, want 2 (player + npc)", len(sess.World.Mailbox))
	}
	cs := sess.World.CharacterStates["c2"]
	if cs.Mood != "安心" || cs.DailyActivity != "前往客栈" || len(cs.StatusTags) != 1 || cs.StatusTags[0] != "赶路中" {
		t.Errorf("unexpected updated character state: %+v", cs)
	}
	if len(sess.World.DialogueTopics) != 1 {
		t.Fatalf("len(DialogueTopics) = %d, want 1", len(sess.World.DialogueTopics))
	}
	topic := sess.World.DialogueTopics[0]
	if topic.CharacterID != "c2" || topic.ID != "码头暗号" || topic.Status != "DISCUSSED" {
		t.Errorf("unexpected DialogueTopic: %+v", topic)
	}
}

func TestRunRoleplayMomentsObjectAndArray(t *testing.T) {
	responses := []string{
		`{"posts":[{"authorId":"c1","text":"今天雪很大。","location":"风雪客栈"}]}`,
		`[{"authorId":"c2","authorName":"林晚","text":"江风有点凉。"}]`,
	}
	idx := 0
	rt, settings, provider := newRoleplayTestEnv(t, func(_ string, _ float64, _ []models.LLMMessage) string {
		r := responses[idx]
		idx++
		return r
	})

	sess, chars := makeRoleplayFixture()
	posts1, err := rt.RunRoleplayMoments(t.Context(), settings, provider, "k", &sess, chars)
	if err != nil {
		t.Fatalf("RunRoleplayMoments(object) error: %v", err)
	}
	if len(posts1) != 1 || posts1[0].AuthorName != "沈青" {
		t.Errorf("unexpected posts1: %+v", posts1)
	}

	posts2, err := rt.RunRoleplayMoments(t.Context(), settings, provider, "k", &sess, chars)
	if err != nil {
		t.Fatalf("RunRoleplayMoments(array) error: %v", err)
	}
	if len(posts2) != 1 || posts2[0].AuthorName != "林晚" {
		t.Errorf("unexpected posts2: %+v", posts2)
	}
	if len(sess.World.Moments) != 2 {
		t.Errorf("len(Moments) = %d, want 2", len(sess.World.Moments))
	}
}

func TestRunRoleplaySummary(t *testing.T) {
	rt, settings, provider := newRoleplayTestEnv(t, func(_ string, _ float64, _ []models.LLMMessage) string {
		return "  主角在客栈得知码头今夜有船靠岸。  \n"
	})

	sess, _ := makeRoleplayFixture()
	sess.Turns = append(sess.Turns, roleplay.Turn{ID: "t1", Action: roleplay.ActionPlay, Input: "打听消息", Narration: "得知码头线索。"})
	sum, err := rt.RunRoleplaySummary(t.Context(), settings, provider, "k", sess)
	if err != nil {
		t.Fatalf("RunRoleplaySummary error: %v", err)
	}
	if sum != "主角在客栈得知码头今夜有船靠岸。" {
		t.Errorf("summary = %q", sum)
	}
}

func TestRunRoleplayMapExtract(t *testing.T) {
	var capturedUser string
	rt, settings, provider := newRoleplayTestEnv(t, func(_ string, _ float64, msgs []models.LLMMessage) string {
		if len(msgs) >= 2 {
			capturedUser = msgs[1].Content
		}
		return "```json\n" + `{
			"locations": [
				{"id":"loc:inn","name":"风雪客栈"},
				{"id":"loc:dock","name":"江边码头"},
				{"id":"loc:inn","name":"重复客栈"}
			],
			"routes": [
				{"fromId":"loc:inn","toId":"loc:dock","costSlots":-2,"label":"小路"},
				{"fromId":"loc:inn","toId":"loc:missing","costSlots":1,"label":"无效"}
			]
		}` + "\n```"
	})

	manuscript := strings.Repeat("前", 13000) + "尾声客栈"
	locs, routes, err := rt.RunRoleplayMapExtract(t.Context(), settings, provider, "k", manuscript, "风雪夜")
	if err != nil {
		t.Fatalf("RunRoleplayMapExtract error: %v", err)
	}
	if !strings.Contains(capturedUser, "尾声客栈") {
		t.Error("expected tail of manuscript to be included")
	}
	if len([]rune(capturedUser)) > roleplayMaxMapSampleRunes+64 {
		t.Errorf("captured user prompt too large: %d runes", len([]rune(capturedUser)))
	}
	if len(locs) != 2 {
		t.Fatalf("len(locs) = %d, want 2", len(locs))
	}
	if len(routes) != 1 || routes[0].CostSlots != 0 {
		t.Fatalf("unexpected routes: %+v", routes)
	}
}

func TestRunRoleplayGroupChatRecordsMailbox(t *testing.T) {
	rt, settings, provider := newRoleplayTestEnv(t, func(_ string, _ float64, _ []models.LLMMessage) string {
		return `{"narration":"群里热闹起来。","speakers":[{"id":"c1","text":"收到，今晚见。"}]}`
	})

	sess, chars := makeRoleplayFixture()
	_, _, err := rt.RunRoleplayTurn(t.Context(), settings, provider, "k", &sess, roleplay.TurnRequest{
		Action:  roleplay.ActionGroupChat,
		ActorID: "player",
		Input:   "大家今晚去客栈吗？",
	}, chars, nil)
	if err != nil {
		t.Fatalf("RunRoleplayTurn(group_chat) error: %v", err)
	}
	if len(sess.World.Mailbox) != 2 {
		t.Fatalf("len(Mailbox) = %d, want 2 (player + npc reply)", len(sess.World.Mailbox))
	}
	if sess.World.Mailbox[0].Sender != "player" || sess.World.Mailbox[0].Recipient != "group" || !sess.World.Mailbox[0].Read {
		t.Errorf("unexpected player group msg: %+v", sess.World.Mailbox[0])
	}
	if sess.World.Mailbox[1].Sender != "c1" || sess.World.Mailbox[1].Recipient != "group" || !sess.World.Mailbox[1].Read {
		t.Errorf("unexpected npc group reply: %+v", sess.World.Mailbox[1])
	}
}

func TestRunRoleplayReplayUsesBeforeWorldNoDoubleDelta(t *testing.T) {
	rt, settings, provider := newRoleplayTestEnv(t, func(_ string, _ float64, _ []models.LLMMessage) string {
		return `{"narration":"重新演绎。","numberDeltas":{"trust":1}}`
	})

	sess, chars := makeRoleplayFixture()
	sess.World.Numbers = []roleplay.SceneNumber{
		{ID: "trust", Name: "信任", Value: 0, Initial: 0, Min: -10, Max: 10, MaxStep: 5},
	}

	turn, _, err := rt.RunRoleplayTurn(t.Context(), settings, provider, "k", &sess, roleplay.TurnRequest{
		Action:  roleplay.ActionPlay,
		ActorID: "player",
		Input:   "我帮了他一把。",
	}, chars, nil)
	if err != nil {
		t.Fatalf("RunRoleplayTurn error: %v", err)
	}
	if turn.BeforeWorld == nil || sess.World.Numbers[0].Value != 1 {
		t.Fatalf("expected BeforeWorld saved and trust=1, got BeforeWorld=%v trust=%d", turn.BeforeWorld != nil, sess.World.Numbers[0].Value)
	}

	if _, err := rt.RunRoleplayReplay(t.Context(), settings, provider, "k", &sess, turn.ID, chars, nil); err != nil {
		t.Fatalf("RunRoleplayReplay error: %v", err)
	}
	if got := sess.World.Numbers[0].Value; got != 1 {
		t.Fatalf("expected trust=1 after replay (no double delta), got %d", got)
	}
}

func TestRunRoleplayTurnDirectorExecutesNPCSubAgentAndSyncsAfterWorld(t *testing.T) {
	var npcCalls int
	rt, settings, provider := newRoleplayTestEnv(t, func(_ string, _ float64, msgs []models.LLMMessage) string {
		sys := ""
		if len(msgs) > 0 {
			sys = msgs[0].Content
		}
		if strings.Contains(sys, "只扮演指定人物") && !strings.Contains(sys, "手机主动消息") {
			npcCalls++
			if len(msgs) != 2 || !strings.Contains(msgs[1].Content, "渠道：scene") {
				t.Errorf("expected POV scene NPC prompt, got %+v", msgs)
			}
			return `风雪停了再走吧。{"selfState":{"mood":"关切"}}`
		}
		if strings.Contains(sys, "手机主动消息") {
			return `今夜当心。`
		}
		return `{
			"narration": "炉火噼啪作响。",
			"speakers": [{"id": "c1", "intentTag": "提醒"}],
			"proactiveMessages": [{"senderId": "c2", "basisFactIds": ["f1"], "intentTag": "警告"}]
		}`
	})

	sess, chars := makeRoleplayFixture()
	chars[0].PortraitVariants = []models.PortraitVariant{
		{ID: "pv_care", Label: "关切", Trigger: "担心或关心", PortraitPath: "portraits/c1_care.png"},
	}

	turn, _, err := rt.RunRoleplayTurn(t.Context(), settings, provider, "k", &sess, roleplay.TurnRequest{
		Action:  roleplay.ActionSpeak,
		ActorID: "player",
		Input:   "我准备出门去码头。",
	}, chars, nil)
	if err != nil {
		t.Fatalf("RunRoleplayTurn error: %v", err)
	}
	if npcCalls != 1 {
		t.Fatalf("npcCalls = %d, want 1", npcCalls)
	}
	if len(turn.Lines) != 1 {
		t.Fatalf("len(turn.Lines) = %d, want 1", len(turn.Lines))
	}
	line := turn.Lines[0]
	if line.SpeakerID != "c1" || line.Text != "风雪停了再走吧。" || line.PortraitVariant != "关切" {
		t.Fatalf("unexpected NPC line: %+v", line)
	}
	if sess.World.CharacterStates["c1"].Mood != "关切" {
		t.Fatalf("expected c1 mood=关切, got %q", sess.World.CharacterStates["c1"].Mood)
	}
	if len(turn.Variants) == 0 || turn.Variants[0].AfterWorld == nil || len(turn.Variants[0].AfterWorld.Mailbox) != 1 {
		t.Fatalf("expected turn.Variants[0].AfterWorld synced with proactive mailbox, got %+v", turn.Variants)
	}
	last := sess.Turns[len(sess.Turns)-1]
	if len(last.Variants) == 0 || last.Variants[0].AfterWorld == nil || len(last.Variants[0].AfterWorld.Mailbox) != 1 {
		t.Fatalf("expected session.Turns[n-1].Variants[0].AfterWorld synced with proactive mailbox, got %+v", last.Variants)
	}
}

func TestRunRoleplayTransitionInterceptAndResume(t *testing.T) {
	var call int
	rt, settings, provider := newRoleplayTestEnv(t, func(model string, _ float64, msgs []models.LLMMessage) string {
		call++
		if model != "model-roleplay" {
			t.Errorf("model = %q, want model-roleplay", model)
		}
		if call == 1 {
			return `{"span":"SHORT","stopForPlayer":true,"stopReason":"巷口有人拦路","narration":"你刚走出客栈，便被陌生人拦住。","elapsedSlots":0}`
		}
		if !strings.Contains(msgs[1].Content, "续接之前暂停的转场") || !strings.Contains(msgs[1].Content, "巷口有人拦路") {
			t.Errorf("expected resume context in prompt, got %s", msgs[1].Content)
		}
		return `{"span":"SHORT","stopForPlayer":false,"narration":"摆脱纠缠后，你抵达江边码头。","elapsedSlots":1}`
	})

	sess, chars := makeRoleplayFixture()
	turn1, err := rt.RunRoleplayTransition(t.Context(), settings, provider, "k", &sess, "loc:dock", 1, false, chars, nil)
	if err != nil {
		t.Fatalf("RunRoleplayTransition intercept error: %v", err)
	}
	if sess.PendingTransition == nil {
		t.Fatal("expected PendingTransition to be set on interception")
	}
	if sess.PendingTransition.DestinationID != "loc:dock" || sess.PendingTransition.Reason != "巷口有人拦路" {
		t.Fatalf("unexpected PendingTransition: %+v", sess.PendingTransition)
	}
	if sess.World.PlayerLocationID != "loc:inn" {
		t.Fatalf("expected player to stay at loc:inn during interception, got %q", sess.World.PlayerLocationID)
	}
	if !strings.Contains(turn1.Narration, "陌生人拦住") {
		t.Fatalf("unexpected turn1 narration: %q", turn1.Narration)
	}

	turn2, err := rt.RunRoleplayTransition(t.Context(), settings, provider, "k", &sess, "", 0, true, chars, nil)
	if err != nil {
		t.Fatalf("RunRoleplayTransition resume error: %v", err)
	}
	if sess.PendingTransition != nil {
		t.Fatalf("expected PendingTransition cleared after resume, got %+v", sess.PendingTransition)
	}
	if sess.World.PlayerLocationID != "loc:dock" {
		t.Fatalf("expected player arrived at loc:dock, got %q", sess.World.PlayerLocationID)
	}
	if sess.World.Clock.Slot != roleplay.SlotEvening {
		t.Fatalf("expected clock advanced to evening, got %+v", sess.World.Clock)
	}
	if !strings.Contains(turn2.Narration, "抵达江边码头") {
		t.Fatalf("unexpected turn2 narration: %q", turn2.Narration)
	}
}
