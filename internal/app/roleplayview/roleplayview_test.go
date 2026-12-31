package roleplayview

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/core/roleplay"
)

func decodeTestPNG(t *testing.T) ui.ImageSource {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 120, G: 160, B: 200, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
	src, err := ui.DecodeBitmapScaled(buf.Bytes(), 64)
	if err != nil || src == nil {
		t.Fatalf("DecodeBitmapScaled: src=%v err=%v", src, err)
	}
	return src
}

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

func TestStageRendersImagesAndSimulationChips(t *testing.T) {
	src := decodeTestPNG(t)
	archive := sampleArchive()
	chars := sampleCharacters()
	chars[0].PortraitPath = "char_base.png"
	chars[0].PortraitVariants = []models.PortraitVariant{
		{ID: "pv1", Label: "微笑", PortraitPath: "char_smile.png"},
	}
	w := &archive.Sessions[0].World
	w.Locations[0].BackgroundPath = "scene_bg.png"
	w.StoryArcs = []roleplay.StoryArc{
		{
			ID:               "arc:1",
			Title:            "主线谜团",
			Status:           "ACTIVE",
			ActiveStageIndex: 0,
			Stages:           []roleplay.ArcStage{{ID: "st:1", Title: "初探"}},
		},
	}
	w.DialogueTopics = []roleplay.DialogueTopic{
		{ID: "top:1", CharacterID: "c1", Title: "失踪案", Status: "OPEN"},
		{ID: "top:2", CharacterID: "c1", Title: "旧事", Status: "RESOLVED"},
	}
	w.PresetEvents = []roleplay.SceneEvent{
		{ID: "ev:door", Label: "门外骚动", LocationID: "loc:hall"},
	}

	var requested []string
	var resolvedID string
	tt := ui.NewTester(func() {
		Render(Props{
			Archive:      archive,
			Characters:   chars,
			ContentWidth: 960,
			ResolveImage: func(path string) ui.ImageSource {
				requested = append(requested, path)
				if path == "scene_bg.png" || path == "char_smile.png" {
					return src
				}
				return nil
			},
			OnResolveBlockingEvent: func(id string) { resolvedID = id },
		})
	}, 1100, 1200)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, wantPath := range []string{"scene_bg.png", "char_smile.png"} {
		if !slices.Contains(requested, wantPath) {
			t.Fatalf("expected ResolveImage(%q), got %v", wantPath, requested)
		}
	}
	for _, want := range []string{"剧情：主线谜团 · 初探", "待谈 1：失踪案", "待处理事件", "门外骚动"} {
		if !tt.HasText(want) {
			t.Fatalf("stage missing %q; texts=%q", want, tt.Texts())
		}
	}
	if err := tt.Click("标记已处理"); err != nil {
		t.Fatalf("click resolve event: %v", err)
	}
	if resolvedID != "ev:door" {
		t.Fatalf("resolvedID=%q, want ev:door", resolvedID)
	}
}

func TestConfigTabCastArcAndEventCards(t *testing.T) {
	archive := sampleArchive()
	chars := sampleCharacters()
	tab := ui.NewSignal(TabConfig)
	rev := ui.NewSignal[uint64](0)
	var pickedChar string
	var configChanged int

	tt := ui.NewTester(func() {
		Render(Props{
			Archive:                 archive,
			Characters:              chars,
			Tab:                     tab,
			Rev:                     rev,
			ContentWidth:            960,
			OnPickCharacterPortrait: func(id string) { pickedChar = id },
			OnWorldConfigChanged:    func() { configChanged++ },
		})
	}, 1100, 3200)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{"演绎角色", "剧情弧与预设事件", "选择背景图", "新建剧情弧", "新建事件"} {
		if !tt.HasText(want) {
			t.Fatalf("config tab missing %q; texts=%q", want, tt.Texts())
		}
	}
	if err := tt.Click("选立绘"); err != nil {
		t.Fatalf("click pick portrait: %v", err)
	}
	if pickedChar != "c1" {
		t.Fatalf("pickedChar=%q, want c1", pickedChar)
	}
	if err := tt.Click("新建剧情弧"); err != nil {
		t.Fatalf("click new arc: %v", err)
	}
	if err := tt.Click("新建事件"); err != nil {
		t.Fatalf("click new event: %v", err)
	}
	tt.Frame()
	if len(archive.Sessions[0].World.StoryArcs) != 1 || len(archive.Sessions[0].World.PresetEvents) != 1 || configChanged < 2 {
		t.Fatalf("arcs=%d events=%d changed=%d", len(archive.Sessions[0].World.StoryArcs), len(archive.Sessions[0].World.PresetEvents), configChanged)
	}
}

func TestSwitchingToPhoneTabCallsOnSelectPhonePeer(t *testing.T) {
	archive := sampleArchive()
	tab := ui.NewSignal(TabStage)
	var selectedPeer string
	tt := ui.NewTester(func() {
		Render(Props{
			Archive:           archive,
			Characters:        sampleCharacters(),
			Tab:               tab,
			ContentWidth:      960,
			OnSelectPhonePeer: func(peerID string) { selectedPeer = peerID },
		})
	}, 1100, 820)
	t.Cleanup(tt.Close)
	tt.Frame()

	if err := tt.Click("手机"); err != nil {
		t.Fatalf("click phone tab: %v", err)
	}
	tt.Frame()
	if selectedPeer != GroupChatPeerID {
		t.Fatalf("selectedPeer=%q, want %q", selectedPeer, GroupChatPeerID)
	}
}

func TestConfigTabVariablesActionsAndEdges(t *testing.T) {
	archive := sampleArchive()
	chars := sampleCharacters()
	tab := ui.NewSignal(TabConfig)
	rev := ui.NewSignal[uint64](0)
	var configChanged int

	tt := ui.NewTester(func() {
		Render(Props{
			Archive:              archive,
			Characters:           chars,
			Tab:                  tab,
			Rev:                  rev,
			ContentWidth:         960,
			OnWorldConfigChanged: func() { configChanged++ },
		})
	}, 1100, 2600)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{"变量", "新建变量", "全局行动", "新建全局行动", "关系初始边", "新建关系边"} {
		if !tt.HasText(want) {
			t.Fatalf("config tab missing %q; texts=%q", want, tt.Texts())
		}
	}
	if err := tt.Click("新建变量"); err != nil {
		t.Fatalf("click new var: %v", err)
	}
	if err := tt.Click("新建全局行动"); err != nil {
		t.Fatalf("click new global action: %v", err)
	}
	if err := tt.Click("新建关系边"); err != nil {
		t.Fatalf("click new edge: %v", err)
	}
	tt.Frame()
	w := archive.Sessions[0].World
	if len(w.Variables) != 1 || len(w.GlobalActions) != 1 || len(w.Relationships.Edges) != 1 || configChanged < 3 {
		t.Fatalf("vars=%d globalActions=%d edges=%d changed=%d", len(w.Variables), len(w.GlobalActions), len(w.Relationships.Edges), configChanged)
	}
}

func TestStagePendingTransitionBanner(t *testing.T) {
	archive := sampleArchive()
	archive.Sessions[0].PendingTransition = &roleplay.PendingTransition{
		Time:          "第1年4月1日 上午",
		DestinationID: "loc:market",
		AdvanceSlots:  1,
		Reason:        "街口遇雨",
	}
	var resumed, cleared bool
	tt := ui.NewTester(func() {
		Render(Props{
			Archive:            archive,
			Characters:         sampleCharacters(),
			ContentWidth:       960,
			OnResumeTransition: func() { resumed = true },
			OnClearTransition:  func() { cleared = true },
		})
	}, 1100, 900)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{"待完成转场", "集市", "街口遇雨", "继续前往", "取消转场"} {
		if !tt.HasText(want) {
			t.Fatalf("missing pending transition text %q; texts=%q", want, tt.Texts())
		}
	}
	if err := tt.Click("继续前往"); err != nil {
		t.Fatalf("click resume: %v", err)
	}
	if !resumed {
		t.Fatal("expected OnResumeTransition to be called")
	}
	if err := tt.Click("取消转场"); err != nil {
		t.Fatalf("click clear: %v", err)
	}
	if !cleared {
		t.Fatal("expected OnClearTransition to be called")
	}
}

func TestStageGalgamePlaybackToggleAndStepping(t *testing.T) {
	archive := sampleArchive()
	archive.Sessions[0].Turns[1].Lines = []roleplay.Line{
		{SpeakerID: "c1", SpeakerName: "林渊", Text: "第一句台词。", PortraitVariant: "微笑"},
		{SpeakerID: "c2", SpeakerName: "苏晚", Text: "第二句台词。"},
		{SpeakerID: "c1", SpeakerName: "林渊", Text: "第三句台词。"},
	}
	galgame := ui.NewSignal(false)
	rev := ui.NewSignal[uint64](0)
	var stepTurn string
	var stepOffset int

	tt := ui.NewTester(func() {
		Render(Props{
			Archive:      archive,
			Characters:   sampleCharacters(),
			GalgameMode:  galgame,
			Rev:          rev,
			ContentWidth: 960,
			OnStepPlayback: func(turnID string, offset int) {
				stepTurn, stepOffset = turnID, offset
			},
		})
	}, 1100, 900)
	t.Cleanup(tt.Close)
	tt.Frame()

	if err := tt.Click("演出翻页"); err != nil {
		t.Fatalf("click galgame toggle: %v", err)
	}
	tt.Frame()
	if !tt.HasText("第 1/3 页") || !tt.HasText("第一句台词。") || !tt.HasText("[立绘] 微笑") {
		t.Fatalf("expected page 1/3 in galgame mode; texts=%q", tt.Texts())
	}
	if err := tt.Click("下一句"); err != nil {
		t.Fatalf("click next line: %v", err)
	}
	tt.Frame()
	if stepTurn != "t1" || stepOffset != 1 {
		t.Fatalf("step=(%q,%d), want (t1,1)", stepTurn, stepOffset)
	}
	if !tt.HasText("第 2/3 页") || !tt.HasText("第二句台词。") {
		t.Fatalf("expected page 2/3 after stepping next; texts=%q", tt.Texts())
	}
	if err := tt.Click("上一句"); err != nil {
		t.Fatalf("click prev line: %v", err)
	}
	tt.Frame()
	if stepOffset != 0 || !tt.HasText("第 1/3 页") || !tt.HasText("第一句台词。") {
		t.Fatalf("expected back at page 1/3; stepOffset=%d texts=%q", stepOffset, tt.Texts())
	}
}

func TestMomentCommentReplyTargetSelection(t *testing.T) {
	archive := sampleArchive()
	archive.Sessions[0].World.Moments = []roleplay.MomentPost{
		{
			ID:         "p1",
			AuthorID:   "c1",
			AuthorName: "林渊",
			Text:       "剑意渐成。",
			Time:       "上午",
			Comments: []roleplay.MomentComment{
				{ID: "cm1", AuthorID: "c2", AuthorName: "苏晚", ReplyToAuthorName: "林渊", Text: "收到。"},
				{ID: "cm2", AuthorID: "player", AuthorName: "我", Text: "我也看看。"},
			},
		},
	}
	tab := ui.NewSignal(TabPhone)
	phoneTab := ui.NewSignal(PhoneMoments)
	rev := ui.NewSignal[uint64](0)
	var (
		gotPost  string
		gotReply string
		gotText  string
	)
	tt := ui.NewTester(func() {
		Render(Props{
			Archive:      archive,
			Characters:   sampleCharacters(),
			Tab:          tab,
			PhoneTab:     phoneTab,
			Rev:          rev,
			ContentWidth: 960,
			OnCommentMoment: func(postID, replyTo, text string) {
				gotPost, gotReply, gotText = postID, replyTo, text
			},
		})
	}, 1100, 900)
	t.Cleanup(tt.Close)
	tt.Frame()

	if !tt.HasText("苏晚 回复 林渊：收到。") {
		t.Fatalf("expected existing reply display; texts=%q", tt.Texts())
	}
	if !tt.HasText("不指定回复") || !tt.HasText("回复 林渊") || !tt.HasText("回复 苏晚") {
		t.Fatalf("missing reply targets; texts=%q", tt.Texts())
	}
	if tt.HasText("回复 我") {
		t.Fatalf("player should not be offered as own reply target; texts=%q", tt.Texts())
	}

	if err := tt.Click("回复 苏晚"); err != nil {
		t.Fatalf("select reply target 苏晚: %v", err)
	}
	tt.Frame()
	if err := tt.Focus("评论 p1"); err != nil {
		t.Fatalf("focus comment field: %v", err)
	}
	tt.Type("同喜")
	if err := tt.Click("评论"); err != nil {
		t.Fatalf("click comment: %v", err)
	}
	if gotPost != "p1" || gotReply != "苏晚" || gotText != "同喜" {
		t.Fatalf("comment callback = (%q,%q,%q), want (p1,苏晚,同喜)", gotPost, gotReply, gotText)
	}

	if err := tt.Click("不指定回复"); err != nil {
		t.Fatalf("select no reply target: %v", err)
	}
	tt.Frame()
	if err := tt.Focus("评论 p1"); err != nil {
		t.Fatalf("focus comment field again: %v", err)
	}
	tt.Type("补充")
	if err := tt.Click("评论"); err != nil {
		t.Fatalf("click comment again: %v", err)
	}
	if gotReply != "" || gotText != "补充" {
		t.Fatalf("second comment callback = (%q,%q), want empty reply and 补充", gotReply, gotText)
	}
}

func TestPhone1v1ContactDetailCard(t *testing.T) {
	archive := sampleArchive()
	archive.Sessions[0].World.CharacterStates["c1"] = roleplay.CharacterState{
		LocationID:    "loc:hall",
		Mood:          "平静",
		StatusTags:    []string{"警戒", "负伤"},
		CurrentIntent: "查案",
		DailyActivity: "练剑",
		Affection:     12,
		Trust:         30,
	}
	chars := []models.CharacterCard{
		{ID: "c1", Name: "林渊", Identity: "剑修"},
		{ID: "c2", Name: "苏晚", Identity: "医者"},
	}
	tab := ui.NewSignal(TabPhone)
	phoneTab := ui.NewSignal(PhoneMessages)
	phonePeer := ui.NewSignal("c1")
	tt := ui.NewTester(func() {
		Render(Props{
			Archive:      archive,
			Characters:   chars,
			Tab:          tab,
			PhoneTab:     phoneTab,
			PhonePeerID:  phonePeer,
			ContentWidth: 960,
		})
	}, 1100, 900)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{
		"未读 1 条",
		"身份：剑修",
		"位置：正厅",
		"心情：平静",
		"状态：警戒、负伤",
		"意图：查案",
		"日程：练剑",
		"好感 12 · 信任 30",
	} {
		if !tt.HasText(want) {
			t.Fatalf("contact detail card missing %q; texts=%q", want, tt.Texts())
		}
	}

	phonePeer.Set(GroupChatPeerID)
	tt.Frame()
	if tt.HasText("未读 1 条") || tt.HasText("身份：剑修") {
		t.Fatalf("group chat should not show 1v1 contact detail card; texts=%q", tt.Texts())
	}
}

func TestStageSceneActionAndFacilityChips(t *testing.T) {
	archive := sampleArchive()
	w := &archive.Sessions[0].World
	w.Locations[0].Actions = []roleplay.SceneAction{
		{ID: "act:tea", Label: "沏茶", AdvanceSlot: true},
		{ID: "act:disabled", Label: "已禁用", Disabled: true},
	}
	w.Locations[0].Facilities = []roleplay.Facility{
		{ID: "fac:desk", Name: "案几"},
	}
	w.GlobalActions = []roleplay.SceneAction{
		{ID: "ga:rest", Label: "闭目养神", AdvanceSlot: false},
	}

	var clicked []roleplay.SuggestedAction
	tt := ui.NewTester(func() {
		Render(Props{
			Archive:      archive,
			Characters:   sampleCharacters(),
			ContentWidth: 960,
			OnSuggestedClick: func(act roleplay.SuggestedAction) {
				clicked = append(clicked, act)
			},
		})
	}, 1100, 1200)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{"场景行动", "设施", "沏茶", "闭目养神", "案几"} {
		if !tt.HasText(want) {
			t.Fatalf("stage missing %q; texts=%q", want, tt.Texts())
		}
	}
	if tt.HasText("已禁用") {
		t.Fatal("disabled action should not be rendered")
	}
	if err := tt.Click("沏茶"); err != nil {
		t.Fatalf("click location action: %v", err)
	}
	if err := tt.Click("闭目养神"); err != nil {
		t.Fatalf("click global action: %v", err)
	}
	if err := tt.Click("案几"); err != nil {
		t.Fatalf("click facility: %v", err)
	}
	if len(clicked) != 3 {
		t.Fatalf("clicked len = %d, want 3: %+v", len(clicked), clicked)
	}
	if clicked[0].Label != "沏茶" || !clicked[0].AdvanceSlot {
		t.Fatalf("clicked[0] = %+v", clicked[0])
	}
	if clicked[1].Label != "闭目养神" || clicked[1].AdvanceSlot {
		t.Fatalf("clicked[1] = %+v", clicked[1])
	}
	if clicked[2].Label != "查看设施：案几" {
		t.Fatalf("clicked[2] = %+v", clicked[2])
	}
}

func TestConfigRelationshipDimensionRulesAndLevels(t *testing.T) {
	archive := sampleArchive()
	dim := &archive.Sessions[0].World.Relationships.Dimensions[0]
	dim.RiseRule = "共同历险升温"
	dim.FallRule = "失信降温"
	dim.Levels = []roleplay.RelationshipLevel{
		{ID: "lv1", Name: "初识", Min: 0, Max: 30},
	}
	tab := ui.NewSignal(TabConfig)
	rev := ui.NewSignal[uint64](0)
	var configChanged int

	tt := ui.NewTester(func() {
		Render(Props{
			Archive:              archive,
			Characters:           sampleCharacters(),
			Tab:                  tab,
			Rev:                  rev,
			ContentWidth:         960,
			OnWorldConfigChanged: func() { configChanged++ },
		})
	}, 1100, 2600)
	t.Cleanup(tt.Close)
	tt.Frame()

	if !tt.HasText("等级区间（1）") {
		t.Fatalf("missing levels section; texts=%q", tt.Texts())
	}
	if !tt.HasText("添加等级") || !tt.HasText("删除等级") {
		t.Fatalf("missing add/delete level buttons; texts=%q", tt.Texts())
	}
	if err := tt.Click("添加等级"); err != nil {
		t.Fatalf("click add level: %v", err)
	}
	tt.Frame()
	if len(dim.Levels) != 2 || configChanged == 0 {
		t.Fatalf("after add level: len=%d changed=%d", len(dim.Levels), configChanged)
	}
	if err := tt.Click("删除等级"); err != nil {
		t.Fatalf("click delete level: %v", err)
	}
	tt.Frame()
	if len(dim.Levels) != 1 {
		t.Fatalf("after delete level: len=%d, want 1", len(dim.Levels))
	}
}
