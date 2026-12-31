package roleplay

import (
	"fmt"
	"strings"
	"testing"

	"frthink/internal/core/models"
)

func TestEvaluateStoryArcs(t *testing.T) {
	w := sampleWorld()
	minStress := 7
	w.StoryArcs = []StoryArc{
		{
			ID:     "arc_mystery",
			Title:  "失踪的借阅簿",
			Status: "ACTIVE",
			Stages: []ArcStage{
				{
					ID:    "s1",
					Title: "调查图书馆",
					Goal:  "检查压力值或前往咖啡店",
					Condition: &ArcCondition{
						Slot:       SlotAfternoon,
						LocationID: "loc_cafe",
						NumberID:   "stress",
						MinValue:   &minStress,
						VarKey:     "weather",
						VarValue:   "雨",
					},
				},
				{
					ID:        "s2",
					Title:     "对质",
					Goal:      "夜晚再次回到图书馆",
					Condition: &ArcCondition{Slot: SlotNight},
				},
			},
		},
		{
			ID:     "arc_paused",
			Title:  "暂停的支线",
			Status: "PAUSED",
			Stages: []ArcStage{
				{ID: "p1", Title: "不应推进", Goal: "无", Condition: &ArcCondition{LocationID: "loc_lib"}},
			},
		},
	}

	// Conditions not met yet.
	if ch := EvaluateStoryArcs(&w); len(ch) != 0 {
		t.Fatalf("expected no arc change, got %v", ch)
	}
	if w.StoryArcs[0].ActiveStageIndex != 0 || w.StoryArcs[0].Status != "ACTIVE" {
		t.Fatalf("unexpected arc state: %+v", w.StoryArcs[0])
	}

	// Satisfy stage 1 conditions.
	w.Clock.Slot = SlotAfternoon
	w.PlayerLocationID = "loc_cafe"
	w.Numbers[0].Value = 7
	w.Variables[0].Value = "雨"

	ch := EvaluateStoryArcs(&w)
	if len(ch) != 1 || !strings.Contains(ch[0], "失踪的借阅簿") || !strings.Contains(ch[0], "对质") {
		t.Fatalf("unexpected arc advancement message: %v", ch)
	}
	if w.StoryArcs[0].ActiveStageIndex != 1 || w.StoryArcs[0].Status != "ACTIVE" {
		t.Fatalf("expected arc at stage 1, got %+v", w.StoryArcs[0])
	}
	if w.StoryArcs[1].ActiveStageIndex != 0 {
		t.Fatal("paused arc should not advance")
	}

	// Satisfy final stage condition -> COMPLETED.
	w.Clock.Slot = SlotNight
	ch = EvaluateStoryArcs(&w)
	if len(ch) != 1 || !strings.Contains(ch[0], "已完成") {
		t.Fatalf("expected completion message, got %v", ch)
	}
	if w.StoryArcs[0].Status != "COMPLETED" {
		t.Fatalf("expected arc COMPLETED, got %s", w.StoryArcs[0].Status)
	}
}

func TestApplyTopicHintLifecycle(t *testing.T) {
	w := sampleWorld()
	ApplyTopicHint(&w, "char_a", &NPCTopicHint{Ref: "钥匙下落", Act: "ask", NewInfo: true})
	if len(w.DialogueTopics) != 1 || w.DialogueTopics[0].Status != "OPEN" {
		t.Fatalf("expected OPEN topic created, got %+v", w.DialogueTopics)
	}

	// OPEN -> DISCUSSED.
	ApplyTopicHint(&w, "char_a", &NPCTopicHint{Ref: "钥匙下落", Act: "answer", Outcome: "active"})
	if w.DialogueTopics[0].Status != "DISCUSSED" {
		t.Fatalf("expected DISCUSSED, got %s", w.DialogueTopics[0].Status)
	}

	// DISCUSSED -> RESOLVED.
	ApplyTopicHint(&w, "char_a", &NPCTopicHint{Ref: "钥匙下落", Act: "resolve", Outcome: "resolved"})
	if w.DialogueTopics[0].Status != "RESOLVED" {
		t.Fatalf("expected RESOLVED, got %s", w.DialogueTopics[0].Status)
	}

	// Never regress RESOLVED back to OPEN/DISCUSSED.
	ApplyTopicHint(&w, "char_a", &NPCTopicHint{Ref: "钥匙下落", Act: "ask", Outcome: "active"})
	if w.DialogueTopics[0].Status != "RESOLVED" {
		t.Fatalf("expected RESOLVED to stay sticky, got %s", w.DialogueTopics[0].Status)
	}
}

func TestAdvanceCharacterSchedulesAndCap(t *testing.T) {
	w := sampleWorld()
	// Pre-populate 49 records so dispatching pushes past 50.
	for i := range 49 {
		w.BackgroundRecords = append(w.BackgroundRecords, BackgroundRecord{
			ID:      fmt.Sprintf("old:%d", i),
			Summary: "旧记录",
		})
	}
	chars := []models.CharacterCard{
		{
			ID:   "char_a",
			Name: "林澈",
			Schedule: []models.CharacterScheduleSlot{
				{Slot: "afternoon", LocationID: "loc_cafe", Activity: "喝手冲咖啡"},
			},
		},
		{
			ID:   "char_b",
			Name: "周屿",
			Schedule: []models.CharacterScheduleSlot{
				{Slot: "下午", LocationID: "loc_lib", Activity: "还书"},
			},
		},
	}

	sess := NewSession("日程测试", w, "player")
	if _, err := ApplyTimeAdvanceWithChars(&sess, 1, chars); err != nil {
		t.Fatalf("ApplyTimeAdvanceWithChars failed: %v", err)
	}
	if sess.World.Clock.Slot != SlotAfternoon {
		t.Fatalf("expected AFTERNOON, got %s", sess.World.Clock.Slot)
	}
	if sess.World.CharacterStates["char_a"].LocationID != "loc_cafe" || sess.World.CharacterStates["char_a"].DailyActivity != "喝手冲咖啡" {
		t.Fatalf("unexpected char_a state: %+v", sess.World.CharacterStates["char_a"])
	}
	if sess.World.CharacterStates["char_b"].LocationID != "loc_lib" || sess.World.CharacterStates["char_b"].DailyActivity != "还书" {
		t.Fatalf("unexpected char_b state: %+v", sess.World.CharacterStates["char_b"])
	}
	if len(sess.World.BackgroundRecords) != maxBackgroundRecords {
		t.Fatalf("expected BackgroundRecords capped at %d, got %d", maxBackgroundRecords, len(sess.World.BackgroundRecords))
	}
	last := sess.World.BackgroundRecords[len(sess.World.BackgroundRecords)-1]
	if last.Kind != "schedule" {
		t.Fatalf("expected schedule record at tail, got %+v", last)
	}

	// Test ApplyMoveWithChars advances clock and dispatches schedules when RouteCost > 0.
	chars[0].Schedule = []models.CharacterScheduleSlot{
		{Slot: "夜晚", LocationID: "loc_lib", Activity: "夜班闭馆"},
	}
	// Route loc_lib -> loc_cafe costs 2 slots: AFTERNOON -> NIGHT.
	if _, err := ApplyMoveWithChars(&sess, "loc_cafe", chars); err != nil {
		t.Fatalf("ApplyMoveWithChars failed: %v", err)
	}
	if sess.World.Clock.Slot != SlotNight {
		t.Fatalf("expected NIGHT, got %s", sess.World.Clock.Slot)
	}
	if sess.World.CharacterStates["char_a"].DailyActivity != "夜班闭馆" {
		t.Fatalf("expected char_a updated on move time advance, got %+v", sess.World.CharacterStates["char_a"])
	}
}

func TestActiveBlockingEventsAndResolve(t *testing.T) {
	w := sampleWorld()
	w.PresetEvents = append(w.PresetEvents,
		SceneEvent{ID: "evt_slot", Label: "傍晚钟声", LocationID: "loc_lib", Slots: []DaySlot{SlotEvening}},
		SceneEvent{ID: "evt_var", Label: "雨夜来客", LocationID: "loc_lib", Requires: map[string]string{"weather": "雨"}},
		SceneEvent{ID: "evt_other", Label: "咖啡店异响", LocationID: "loc_cafe"},
	)

	blocking := ActiveBlockingEvents(w)
	if len(blocking) != 1 || blocking[0].ID != "evt_now" {
		t.Fatalf("expected only evt_now blocking, got %+v", blocking)
	}

	// Hidden player is not blocked.
	w.PlayerHiddenInSpotID = "spot_shelf"
	if got := ActiveBlockingEvents(w); len(got) != 0 {
		t.Fatalf("expected no blocking events while hidden, got %+v", got)
	}
	w.PlayerHiddenInSpotID = ""

	// Resolving event removes it from blocking and TimeLockEventIDs.
	w.TimeLockEventIDs = []string{"evt_now"}
	ResolveEvent(&w, "evt_now")
	ResolveEvent(&w, "evt_now") // deduplicated
	if len(w.ResolvedEventIDs) != 1 || len(w.TimeLockEventIDs) != 0 {
		t.Fatalf("unexpected resolved/timelock state: resolved=%v timelock=%v", w.ResolvedEventIDs, w.TimeLockEventIDs)
	}
	if got := ActiveBlockingEvents(w); len(got) != 0 {
		t.Fatalf("expected no blocking events after resolve, got %+v", got)
	}
}

func TestBackgroundInteractionsCreatePrivateFacts(t *testing.T) {
	w := sampleWorld()
	w.CharacterStates["char_c"] = CharacterState{LocationID: "loc_cafe", Mood: "严肃"}
	chars := append(sampleChars(), models.CharacterCard{ID: "char_c", Name: "顾言"})
	sess := NewSession("后台交互", w, "player")

	proposal := DirectorProposal{
		Narration: "图书馆里很安静。",
		BackgroundInteractions: []BackgroundInteractionProposal{
			{
				ParticipantIDs: []string{"char_b", "char_c", "char_a"}, // char_a is at player's loc and must be excluded
				LocationID:     "loc_cafe",
				Summary:        "周屿和顾言在咖啡店交换了一枚铜钥匙。",
				Kind:           "handoff",
			},
			{
				ParticipantIDs: []string{"char_b"},
				LocationID:     "loc_cafe",
				Summary:        "第二条后台交互。",
			},
			{
				ParticipantIDs: []string{"char_b"},
				LocationID:     "loc_cafe",
				Summary:        "第三条应被截断。",
			},
		},
	}

	_, res, err := SettleTurn(&sess, TurnRequest{Action: ActionObserve, Input: ""}, proposal, chars)
	if err != nil {
		t.Fatalf("SettleTurn failed: %v", err)
	}
	if len(res.BackgroundInteractions) != 2 {
		t.Fatalf("expected 2 background interactions (capped), got %d", len(res.BackgroundInteractions))
	}
	if len(sess.World.BackgroundRecords) != 2 {
		t.Fatalf("expected 2 background records, got %d", len(sess.World.BackgroundRecords))
	}
	if len(res.AddedFacts) != 2 {
		t.Fatalf("expected 2 private background facts, got %d", len(res.AddedFacts))
	}
	firstFact := res.AddedFacts[0]
	if firstFact.Visibility != FactPrivate {
		t.Fatalf("expected FactPrivate, got %s", firstFact.Visibility)
	}
	if !strings.Contains(strings.Join(sess.World.CharacterStates["char_b"].KnownFactIDs, ","), firstFact.ID) {
		t.Fatal("expected participant char_b to know private background fact")
	}
	if strings.Contains(strings.Join(sess.World.CharacterStates["char_a"].KnownFactIDs, ","), firstFact.ID) {
		t.Fatal("present character char_a should not receive absent background fact")
	}
}

func TestFilterRoleplayWorldbookModes(t *testing.T) {
	w := sampleWorld()
	entries := []models.WorldbookEntry{
		{ID: "always_empty", Title: "默认常驻", Body: "body", Enabled: true, RoleplayMountMode: ""},
		{ID: "always_explicit", Title: "显式常驻", Body: "body", Enabled: true, RoleplayMountMode: "ALWAYS"},
		{ID: "trig_loc", Title: "地点触发", Body: "body", Enabled: true, RoleplayMountMode: "TRIGGERED", RoleplayLocationIDs: []string{"loc_lib"}},
		{ID: "trig_char", Title: "角色触发", Body: "body", Enabled: true, RoleplayMountMode: "PROGRESSIVE", RoleplayCharacterIDs: []string{"char_a"}},
		{ID: "trig_kw_input", Title: "输入关键词", Body: "body", Enabled: true, RoleplayMountMode: "TRIGGERED", RoleplayKeywords: []string{"cipher"}},
		{ID: "trig_kw_loc", Title: "地点名关键词", Body: "body", Enabled: true, RoleplayMountMode: "TRIGGERED", RoleplayKeywords: []string{"图书"}},
		{ID: "trig_miss", Title: "未命中", Body: "body", Enabled: true, RoleplayMountMode: "TRIGGERED", RoleplayLocationIDs: []string{"loc_cafe"}, RoleplayCharacterIDs: []string{"char_b"}, RoleplayKeywords: []string{"咖啡"}},
		{ID: "disabled", Title: "禁用", Body: "body", Enabled: false, RoleplayMountMode: "ALWAYS"},
		{ID: "mode_off", Title: "关闭", Body: "body", Enabled: true, RoleplayMountMode: "OFF"},
	}

	got := FilterRoleplayWorldbook(w, entries, []string{"char_a"}, "tell me the CIPHER")
	gotIDs := make([]string, 0, len(got))
	for _, e := range got {
		gotIDs = append(gotIDs, e.ID)
	}
	want := []string{"always_empty", "always_explicit", "trig_loc", "trig_char", "trig_kw_input", "trig_kw_loc"}
	if strings.Join(gotIDs, ",") != strings.Join(want, ",") {
		t.Fatalf("FilterRoleplayWorldbook = %v, want %v", gotIDs, want)
	}
}

func TestCloneSessionAndMergeExtractedMapAndPromptInjection(t *testing.T) {
	w := sampleWorld()
	w.StoryArcs = []StoryArc{
		{ID: "a1", Title: "主线弧", Status: "ACTIVE", Stages: []ArcStage{{ID: "s1", Title: "第一阶段", Goal: "寻找线索"}}},
	}
	w.DialogueTopics = []DialogueTopic{
		{ID: "t1", CharacterID: "char_a", Title: "失物", Status: "OPEN"},
	}
	sess := NewSession("克隆测试", w, "player")
	cloned := CloneSession(sess)
	cloned.World.StoryArcs[0].Title = "已修改"
	if sess.World.StoryArcs[0].Title == "已修改" {
		t.Fatal("CloneSession did not deep-copy StoryArcs")
	}

	MergeExtractedMap(&cloned.World,
		[]Location{{ID: "loc_lib", Name: "重复"}, {ID: "loc_roof", Name: "天台"}},
		[]Route{{FromID: "loc_lib", ToID: "loc_roof", CostSlots: 1}, {FromID: "loc_lib", ToID: "missing", CostSlots: 1}},
	)
	if len(cloned.World.Locations) != 4 || len(cloned.World.Routes) != 2 {
		t.Fatalf("unexpected merged map: locs=%d routes=%d", len(cloned.World.Locations), len(cloned.World.Routes))
	}

	wb := []models.WorldbookEntry{
		{ID: "wb_sum", Title: "规则", Body: "完整正文", RoleplaySummary: "摘要优先", Enabled: true, RoleplayMountMode: "ALWAYS"},
	}
	dirMsgs, err := BuildDirectorMessages(sess, TurnRequest{Action: ActionSpeak, Input: "你好"}, sampleChars(), wb)
	if err != nil {
		t.Fatalf("BuildDirectorMessages failed: %v", err)
	}
	for _, want := range []string{"摘要优先", "主线弧", "寻找线索", "失物"} {
		if !strings.Contains(dirMsgs[1].Content, want) {
			t.Fatalf("expected %q in director prompt:\n%s", want, dirMsgs[1].Content)
		}
	}
	npcMsgs, err := BuildNPCMessages(sess, sampleChars()[0], "face_to_face", "在吗")
	if err != nil {
		t.Fatalf("BuildNPCMessages failed: %v", err)
	}
	if !strings.Contains(npcMsgs[1].Content, "失物") {
		t.Fatalf("expected DialogueTopic in NPC prompt:\n%s", npcMsgs[1].Content)
	}
}
