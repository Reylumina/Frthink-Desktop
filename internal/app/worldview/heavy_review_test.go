package worldview

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

func TestFilterPatchBySelectionAndImitationCompose(t *testing.T) {
	patch := models.VerifiedPatch{
		Characters: []models.CharacterPatch{
			{Name: "林渊"},
			{Name: "苏晚"},
		},
		PlotEvents: []models.PlotEventPatch{
			{Title: "雨夜截杀"},
			{Title: "灯会相遇"},
		},
		Imitation: &models.ImitationPatch{
			TemplateAppend: "冷峻短句。",
			Sections: []models.ImitationSection{
				{Title: "节奏", Content: "长短句交替。"},
			},
		},
		Conflicts: []models.ConflictCase{
			{ConflictID: "k1", Subject: "林渊", Detail: "年龄冲突"},
		},
	}

	got := FilterPatchBySelection(patch, []bool{true, false}, []bool{false, true}, true)
	if len(got.Characters) != 1 || got.Characters[0].Name != "林渊" {
		t.Fatalf("characters = %+v", got.Characters)
	}
	if len(got.PlotEvents) != 1 || got.PlotEvents[0].Title != "灯会相遇" {
		t.Fatalf("events = %+v", got.PlotEvents)
	}
	if got.Imitation == nil || !strings.Contains(got.Imitation.TemplateAppend, "冷峻短句。") || !strings.Contains(got.Imitation.TemplateAppend, "节奏：长短句交替。") {
		t.Fatalf("imitation = %+v", got.Imitation)
	}
	if len(got.Conflicts) != 1 {
		t.Fatalf("conflicts = %+v", got.Conflicts)
	}

	allDefault := FilterPatchBySelection(patch, nil, nil, false)
	if len(allDefault.Characters) != 2 || len(allDefault.PlotEvents) != 2 || allDefault.Imitation != nil {
		t.Fatalf("default selection = %+v", allDefault)
	}

	filtered := FilterPatchByConflicts(got, []bool{false})
	if len(filtered.Characters) != 0 {
		t.Fatalf("keep-existing conflict should drop 林渊; got %+v", filtered.Characters)
	}
}

func TestRenderHeavyReviewWorkspace(t *testing.T) {
	patch := &models.VerifiedPatch{
		Characters: []models.CharacterPatch{
			{Name: "林渊", Identity: "剑修", Personality: "克制"},
			{Name: "苏晚", Identity: "医者"},
		},
		PlotEvents: []models.PlotEventPatch{
			{Title: "雨夜截杀", Scene: "城南石桥", Development: "黑衣人突袭。"},
		},
		Imitation: &models.ImitationPatch{
			TemplateAppend: "冷峻短句。",
			QuoteRatio:     0.25,
			Sections: []models.ImitationSection{
				{Title: "节奏", Content: "长短句交替。"},
			},
		},
		Conflicts: []models.ConflictCase{
			{ConflictID: "k1", Kind: "identity", Priority: "high", Subject: "林渊", Detail: "门派记录不一致"},
		},
	}
	open := ui.NewSignal(true)
	tab := ui.NewSignal(HeavyReviewCharacters)
	rev := ui.NewSignal[uint64](0)
	characters := []bool{true, true}
	events := []bool{true}
	imitation := true
	decisions := []bool{true}
	var (
		toggledCharIndex int
		toggledCharValue bool
		toggledEvent     *bool
		toggledStyle     *bool
		toggledConflict  *bool
		adoptAll         int
		keepAll          int
		applied          bool
		cancelled        bool
	)
	tt := ui.NewTester(func() {
		RenderHeavyReview(HeavyReviewProps{
			Open:              open,
			Tab:               tab,
			Title:             "重型蒸馏审核工作区",
			Patch:             patch,
			CharacterSelected: characters,
			EventSelected:     events,
			ImitationSelected: &imitation,
			ConflictDecisions: decisions,
			Rev:               rev,
			OnToggleCharacter: func(index int, selected bool) {
				toggledCharIndex, toggledCharValue = index, selected
				characters[index] = selected
				rev.Set(rev.Peek() + 1)
			},
			OnToggleEvent: func(index int, selected bool) {
				toggledEvent = &selected
				events[index] = selected
				rev.Set(rev.Peek() + 1)
			},
			OnToggleImitation: func(selected bool) {
				toggledStyle = &selected
				imitation = selected
				rev.Set(rev.Peek() + 1)
			},
			OnToggleConflict: func(index int, adopt bool) {
				toggledConflict = &adopt
				decisions[index] = adopt
				rev.Set(rev.Peek() + 1)
			},
			OnAdoptAllConflicts: func() {
				adoptAll++
				decisions[0] = true
				rev.Set(rev.Peek() + 1)
			},
			OnKeepAllConflicts: func() {
				keepAll++
				decisions[0] = false
				rev.Set(rev.Peek() + 1)
			},
			OnApply:  func() { applied = true },
			OnCancel: func() { cancelled = true },
		})
	}, 1200, 900)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{
		"重型蒸馏审核工作区",
		"人物", "事件", "仿写与冲突",
		"采用 林渊", "采用 苏晚",
		"姓名 · 林渊", "身份 · 林渊", "性格 · 林渊",
		"冲突 1 处", "应用所选", "取消",
	} {
		if !tt.HasText(want) {
			t.Fatalf("review workspace missing %q; texts=%q", want, tt.Texts())
		}
	}
	identity, ok := tt.AccessByRole(ui.RoleTextField, "身份 · 林渊")
	if !ok {
		t.Fatalf("expected editable identity field; texts=%q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: identity.Bounds.X + identity.Bounds.W/2, Y: identity.Bounds.Y + identity.Bounds.H/2})
	tt.Type("宗师")
	if !strings.Contains(patch.Characters[0].Identity, "宗师") {
		t.Fatalf("identity edit not written to patch: %q", patch.Characters[0].Identity)
	}

	if err := tt.Click("采用 林渊"); err != nil {
		t.Fatalf("toggle character: %v", err)
	}
	tt.Frame()
	if toggledCharIndex != 0 || toggledCharValue || characters[0] {
		t.Fatalf("character toggle = (%d,%v) state=%v", toggledCharIndex, toggledCharValue, characters)
	}

	if err := tt.Click("事件"); err != nil {
		t.Fatalf("switch to events tab: %v", err)
	}
	tt.Frame()
	for _, want := range []string{"采用事件 雨夜截杀", "事件标题 · 雨夜截杀", "场景 · 雨夜截杀", "发展 · 雨夜截杀"} {
		if !tt.HasText(want) {
			t.Fatalf("events tab missing %q; texts=%q", want, tt.Texts())
		}
	}
	if err := tt.Click("采用事件 雨夜截杀"); err != nil {
		t.Fatalf("toggle event: %v", err)
	}
	tt.Frame()
	if toggledEvent == nil || *toggledEvent || events[0] {
		t.Fatalf("event toggle = %v state=%v", toggledEvent, events)
	}

	if err := tt.Click("仿写与冲突"); err != nil {
		t.Fatalf("switch to style tab: %v", err)
	}
	tt.Frame()
	for _, want := range []string{
		"仿写与风格说明", "应用仿写与风格说明", "对白占比 25.0%",
		"节奏", "长短句交替。",
		"冲突（1）", "门派记录不一致", "全部采用新提炼", "全部保留已有",
	} {
		if !tt.HasText(want) {
			t.Fatalf("style/conflict tab missing %q; texts=%q", want, tt.Texts())
		}
	}
	if err := tt.Click("应用仿写与风格说明"); err != nil {
		t.Fatalf("toggle imitation: %v", err)
	}
	tt.Frame()
	if toggledStyle == nil || *toggledStyle || imitation {
		t.Fatalf("imitation toggle = %v state=%v", toggledStyle, imitation)
	}
	if err := tt.Click("保留已有"); err != nil {
		t.Fatalf("toggle conflict: %v", err)
	}
	tt.Frame()
	if toggledConflict == nil || *toggledConflict || decisions[0] {
		t.Fatalf("conflict toggle = %v state=%v", toggledConflict, decisions)
	}
	if err := tt.Click("全部采用新提炼"); err != nil {
		t.Fatalf("adopt all conflicts: %v", err)
	}
	tt.Frame()
	if err := tt.Click("全部保留已有"); err != nil {
		t.Fatalf("keep all conflicts: %v", err)
	}
	tt.Frame()
	if adoptAll != 1 || keepAll != 1 {
		t.Fatalf("adoptAll=%d keepAll=%d", adoptAll, keepAll)
	}
	if err := tt.Click("应用所选"); err != nil {
		t.Fatalf("apply review: %v", err)
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("cancel review: %v", err)
	}
	if !applied || !cancelled {
		t.Fatalf("applied=%v cancelled=%v", applied, cancelled)
	}
}
