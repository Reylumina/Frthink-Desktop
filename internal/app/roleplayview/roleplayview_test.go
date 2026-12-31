package roleplayview

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/core/roleplay"
)

func sampleCharacters() []models.CharacterCard {
	return []models.CharacterCard{
		{ID: "c1", Name: "林渊"},
		{ID: "c2", Name: "苏晚"},
	}
}

func sampleArchive() *roleplay.Archive {
	world := roleplay.World{
		Enabled:          true,
		PlayerLocationID: "loc:hall",
		StartLocationID:  "loc:hall",
		Clock:            roleplay.WorldClock{Year: 1, Month: 4, Day: 1, Slot: roleplay.SlotMorning},
		Locations: []roleplay.Location{
			{
				ID:             "loc:hall",
				Name:           "正厅",
				BackgroundPath: "雕梁画栋的议事厅。",
				HidingSpots:    []roleplay.HidingSpot{{ID: "sp:pillar", Name: "廊柱后"}},
			},
			{
				ID:       "loc:side",
				Name:     "偏房",
				ParentID: "loc:hall",
			},
			{
				ID:   "loc:market",
				Name: "集市",
			},
		},
		CharacterStates: map[string]roleplay.CharacterState{
			"c1": {LocationID: "loc:hall"},
			"c2": {LocationID: "loc:market"},
		},
		Numbers: []roleplay.SceneNumber{
			{ID: "hp", Name: "体力", Value: 80, Min: 0, Max: 100},
		},
		Relationships: roleplay.RelationshipGraph{
			Dimensions: []roleplay.RelationshipDimension{
				{ID: "affection", Name: "好感", Initial: 0, Min: -100, Max: 100, MaxStep: 10},
			},
		},
		Mailbox: []roleplay.PhoneMessage{
			{ID: "m1", Sender: "c1", Recipient: "player", Text: "厅里见。", Time: "上午", Read: false},
			{ID: "m2", Sender: "c2", Recipient: GroupChatPeerID, Text: "今晚集市灯会。", Time: "上午", Read: true},
		},
	}

	sess := roleplay.Session{
		ID:    "s1",
		Title: "主线",
		World: world,
		Turns: []roleplay.Turn{
			{
				ID:        "t0",
				Action:    roleplay.ActionStart,
				Narration: "晨光透进正厅。",
			},
			{
				ID:        "t1",
				Action:    roleplay.ActionSpeak,
				Input:     "林师兄，早。",
				Narration: "林渊抬眼看向你。",
				Lines: []roleplay.Line{
					{SpeakerID: "c1", SpeakerName: "林渊", Text: "来得正好。", PortraitVariant: "微笑"},
				},
				Components: []roleplay.Component{
					{Kind: roleplay.ComponentMessage, Title: "传音", Content: "门外有客"},
					{Kind: roleplay.ComponentNotice, Title: "告示", Content: "午时集合"},
					{Kind: roleplay.ComponentDocument, Title: "残卷", Content: "剑诀残页"},
					{Kind: roleplay.ComponentItem, Title: "青霜令", Content: "通行令牌"},
					{Kind: roleplay.ComponentChoice, Title: "抉择", Content: "如何回应？", Options: []string{"点头致意", "转身离开"}},
				},
				Changes: []string{"好感 +2"},
				SuggestedActions: []roleplay.SuggestedAction{
					{Label: "询问近况"},
				},
				Variants: []roleplay.TurnVariant{
					{ID: "v1", Narration: "版本一"},
					{ID: "v2", Narration: "版本二"},
				},
				ActiveVariantIndex: 0,
			},
		},
	}

	return &roleplay.Archive{
		FormatVersion: roleplay.ArchiveFormatV2,
		ActiveID:      "s1",
		Sessions:      []roleplay.Session{sess},
		World:         world,
	}
}

func TestEmptyMapGuardAndSwitchToConfig(t *testing.T) {
	tab := ui.NewSignal(TabStage)
	var inferred bool
	archive := &roleplay.Archive{
		FormatVersion: roleplay.ArchiveFormatV2,
		World:         roleplay.World{},
	}
	tt := ui.NewTester(func() {
		Render(Props{
			ProjectTitle:       "测试书稿",
			Archive:            archive,
			Tab:                tab,
			ContentWidth:       960,
			OnInferMapFromBook: func() { inferred = true },
		})
	}, 1100, 800)
	t.Cleanup(tt.Close)
	tt.Frame()

	if !tt.HasText("暂无可用场景，请先在演绎配置中建立地点或从正文归纳") {
		t.Fatalf("expected empty map guard banner; texts=%q", tt.Texts())
	}
	if err := tt.Click("从正文归纳"); err != nil {
		t.Fatalf("click infer map: %v", err)
	}
	if !inferred {
		t.Fatal("expected OnInferMapFromBook to be called")
	}
	if err := tt.Click("前往演绎配置"); err != nil {
		t.Fatalf("click jump to config: %v", err)
	}
	tt.Frame()
	if tab.Peek() != TabConfig {
		t.Fatalf("tab=%q, want %q", tab.Peek(), TabConfig)
	}
}

func TestStageInteractionsAndCallbacks(t *testing.T) {
	archive := sampleArchive()
	input := ui.NewSignal("你好")
	var (
		chosenTurn, chosenOpt string
		replayedTurn          string
		variantTurn           string
		variantIdx            int
		spokenText            string
		observed              bool
		suggestedLabel        string
		hidSpot               string
		advanced              int
	)
	tt := ui.NewTester(func() {
		Render(Props{
			ProjectTitle: "青霜剑录",
			Archive:      archive,
			Characters:   sampleCharacters(),
			Input:        input,
			ContentWidth: 960,
			OnChooseOption: func(turnID, opt string) {
				chosenTurn, chosenOpt = turnID, opt
			},
			OnReplayTurn: func(turnID string) {
				replayedTurn = turnID
			},
			OnSwitchVariant: func(turnID string, idx int) {
				variantTurn, variantIdx = turnID, idx
			},
			OnSpeak: func(text string) {
				spokenText = text
			},
			OnObserve: func() {
				observed = true
			},
			OnSuggestedClick: func(act roleplay.SuggestedAction) {
				suggestedLabel = act.Label
			},
			OnEnterStealth: func(spotID string) {
				hidSpot = spotID
			},
			OnAdvanceTime: func(slots int) {
				advanced = slots
			},
		})
	}, 1100, 1400)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{"自由演绎", "正厅", "来得正好。", "[立绘] 微笑", "传音", "告示", "残卷", "青霜令", "好感 +2", "1/2"} {
		if !tt.HasText(want) {
			t.Fatalf("stage missing %q; texts=%q", want, tt.Texts())
		}
	}

	if err := tt.Click("点头致意"); err != nil {
		t.Fatalf("click choice: %v", err)
	}
	if chosenTurn != "t1" || chosenOpt != "点头致意" {
		t.Fatalf("choice=(%q,%q)", chosenTurn, chosenOpt)
	}
	if err := tt.Click("重新演绎"); err != nil {
		t.Fatalf("click replay: %v", err)
	}
	if replayedTurn != "t1" {
		t.Fatalf("replayedTurn=%q, want t1", replayedTurn)
	}
	if err := tt.Click("下一版本"); err != nil {
		t.Fatalf("click next variant: %v", err)
	}
	if variantTurn != "t1" || variantIdx != 1 {
		t.Fatalf("variant=(%q,%d), want (t1,1)", variantTurn, variantIdx)
	}
	if err := tt.Click("询问近况"); err != nil {
		t.Fatalf("click suggested: %v", err)
	}
	if suggestedLabel != "询问近况" {
		t.Fatalf("suggested=%q", suggestedLabel)
	}
	if err := tt.Click("对话"); err != nil {
		t.Fatalf("click speak: %v", err)
	}
	if spokenText != "你好" {
		t.Fatalf("spoken=%q, want 你好", spokenText)
	}
	if err := tt.Click("静观"); err != nil {
		t.Fatalf("click observe: %v", err)
	}
	if !observed {
		t.Fatal("expected OnObserve")
	}
	if err := tt.Click("隐蔽"); err != nil {
		t.Fatalf("click stealth: %v", err)
	}
	if hidSpot != "sp:pillar" {
		t.Fatalf("hidSpot=%q, want sp:pillar", hidSpot)
	}
	if err := tt.Click("推进时间"); err != nil {
		t.Fatalf("click advance time: %v", err)
	}
	if advanced != 1 {
		t.Fatalf("advanced=%d, want 1", advanced)
	}
}

func TestPhoneMessagesAndMomentsCallbacks(t *testing.T) {
	archive := sampleArchive()
	tab := ui.NewSignal(TabPhone)
	phoneTab := ui.NewSignal(PhoneMessages)
	phoneInput := ui.NewSignal("马上就来")
	momentInput := ui.NewSignal("今日晴朗")
	rev := ui.NewSignal[uint64](0)
	var (
		sentPeer, sentText string
		refreshed          bool
		postedText         string
		likedID            string
	)
	tt := ui.NewTester(func() {
		Render(Props{
			Archive:            archive,
			Characters:         sampleCharacters(),
			Tab:                tab,
			PhoneTab:           phoneTab,
			PhoneInput:         phoneInput,
			MomentInput:        momentInput,
			Rev:                rev,
			ContentWidth:       960,
			OnSendPhoneMessage: func(peer, text string) { sentPeer, sentText = peer, text },
			OnRefreshMoments:   func() { refreshed = true },
			OnPostMoment:       func(text string) { postedText = text },
			OnToggleMomentLike: func(postID string) { likedID = postID },
		})
	}, 1100, 820)
	t.Cleanup(tt.Close)
	tt.Frame()

	if !tt.HasText("今晚集市灯会。") {
		t.Fatalf("expected group chat message; texts=%q", tt.Texts())
	}
	if err := tt.Click("发送消息"); err != nil {
		t.Fatalf("click send phone msg: %v", err)
	}
	if sentPeer != GroupChatPeerID || sentText != "马上就来" {
		t.Fatalf("sent=(%q,%q)", sentPeer, sentText)
	}

	// Switch to Moments tab (empty state first).
	if err := tt.Click("朋友圈"); err != nil {
		t.Fatalf("click moments tab: %v", err)
	}
	tt.Frame()
	if !tt.HasText("还没有朋友圈动态，点上方刷新或发一条") {
		t.Fatalf("expected empty moments hint; texts=%q", tt.Texts())
	}
	if err := tt.Click("刷新朋友圈"); err != nil {
		t.Fatalf("click refresh moments: %v", err)
	}
	if !refreshed {
		t.Fatal("expected OnRefreshMoments")
	}
	if err := tt.Click("发表"); err != nil {
		t.Fatalf("click post moment: %v", err)
	}
	if postedText != "今日晴朗" {
		t.Fatalf("postedText=%q", postedText)
	}

	// Populate a moment post and verify like callback.
	archive.Sessions[0].World.Moments = []roleplay.MomentPost{
		{ID: "p1", AuthorID: "c1", AuthorName: "林渊", Text: "剑意渐成。", Time: "上午"},
	}
	rev.Set(rev.Peek() + 1)
	tt.Frame()
	if !tt.HasText("剑意渐成。") {
		t.Fatalf("expected moment text; texts=%q", tt.Texts())
	}
	if err := tt.Click("赞 (0)"); err != nil {
		t.Fatalf("click like: %v", err)
	}
	if likedID != "p1" {
		t.Fatalf("likedID=%q, want p1", likedID)
	}
}

func TestMoveAndWorldConfigTabs(t *testing.T) {
	archive := sampleArchive()
	tab := ui.NewSignal(TabMove)
	rev := ui.NewSignal[uint64](0)
	var movedDest string
	var configChanged int

	tt := ui.NewTester(func() {
		Render(Props{
			Archive:              archive,
			Characters:           sampleCharacters(),
			Tab:                  tab,
			Rev:                  rev,
			ContentWidth:         960,
			OnMoveTo:             func(dest string) { movedDest = dest },
			OnWorldConfigChanged: func() { configChanged++ },
		})
	}, 1100, 960)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{"同一区域（即时）", "跨区域", "偏房", "集市", "即时（0 时段）", "耗时 1 时段"} {
		if !tt.HasText(want) {
			t.Fatalf("move tab missing %q; texts=%q", want, tt.Texts())
		}
	}
	if err := tt.Click("前往"); err != nil {
		t.Fatalf("click move: %v", err)
	}
	if movedDest != "loc:side" {
		t.Fatalf("movedDest=%q, want loc:side", movedDest)
	}

	tab.Set(TabConfig)
	tt.Frame()
	for _, want := range []string{"基础配置", "演绎地图", "路线", "关系维度与数值", "新建地点", "新建路线"} {
		if !tt.HasText(want) {
			t.Fatalf("config tab missing %q; texts=%q", want, tt.Texts())
		}
	}
	startLocs := len(archive.Sessions[0].World.Locations)
	if err := tt.Click("新建地点"); err != nil {
		t.Fatalf("click add loc: %v", err)
	}
	tt.Frame()
	if len(archive.Sessions[0].World.Locations) != startLocs+1 || configChanged == 0 {
		t.Fatalf("after add loc: len=%d changed=%d", len(archive.Sessions[0].World.Locations), configChanged)
	}
}
