package worldview

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

func TestFilterPatchByConflicts(t *testing.T) {
	patch := models.VerifiedPatch{
		Characters: []models.CharacterPatch{
			{ID: "c1", Name: "林渊"},
			{ID: "c2", Name: "苏晴", Aliases: []string{"阿晴"}},
			{ID: "c3", Name: "周行"},
		},
		Conflicts: []models.ConflictCase{
			{ConflictID: "k1", Subject: "林渊", Detail: "年龄冲突"},
			{ConflictID: "k2", Subject: "阿晴", Detail: "身份冲突"},
		},
	}

	got := FilterPatchByConflicts(patch, []bool{true, false})
	if len(got.Characters) != 2 {
		t.Fatalf("got %d chars, want 2: %+v", len(got.Characters), got.Characters)
	}
	if got.Characters[0].Name != "林渊" || got.Characters[1].Name != "周行" {
		t.Fatalf("unexpected characters: %+v", got.Characters)
	}

	allKeep := FilterPatchByConflicts(patch, []bool{false, false})
	if len(allKeep.Characters) != 1 || allKeep.Characters[0].Name != "周行" {
		t.Fatalf("allKeep unexpected characters: %+v", allKeep.Characters)
	}

	allAdopt := FilterPatchByConflicts(patch, []bool{true, true})
	if len(allAdopt.Characters) != 3 {
		t.Fatalf("allAdopt got %d chars, want 3", len(allAdopt.Characters))
	}
}

func TestRenderConflictDialog(t *testing.T) {
	open := ui.NewSignal(true)
	rev := ui.NewSignal[uint64](0)
	decisions := []bool{true, true}
	var adoptAll, keepAll, applied, cancelled bool
	var toggledIdx int
	var toggledVal bool

	conflicts := []models.ConflictCase{
		{ConflictID: "k1", Kind: "identity", Priority: "high", Subject: "林渊", Detail: "门派记录不一致"},
		{ConflictID: "k2", Kind: "voice", Priority: "medium", Subject: "苏晴", Detail: "口癖描述不同"},
	}

	tt := ui.NewTester(func() {
		RenderConflictDialog(ConflictProps{
			Open:      open,
			Title:     "重型蒸馏冲突裁决",
			Conflicts: conflicts,
			Decisions: decisions,
			Rev:       rev,
			OnToggle: func(index int, adopt bool) {
				toggledIdx = index
				toggledVal = adopt
				decisions[index] = adopt
				rev.Set(rev.Peek() + 1)
			},
			OnAdoptAll: func() { adoptAll = true },
			OnKeepAll:  func() { keepAll = true },
			OnApply:    func() { applied = true },
			OnCancel:   func() { cancelled = true },
		})
	}, 960, 760)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{
		"重型蒸馏冲突裁决",
		"林渊",
		"门派记录不一致",
		"苏晴",
		"口癖描述不同",
		"全部采用新提炼",
		"全部保留已有",
		"应用裁决",
		"取消",
	} {
		if !tt.HasText(want) {
			t.Fatalf("conflict dialog missing %q; texts=%q", want, tt.Texts())
		}
	}

	if err := tt.Click("全部采用新提炼"); err != nil {
		t.Fatalf("click adopt all: %v", err)
	}
	if err := tt.Click("全部保留已有"); err != nil {
		t.Fatalf("click keep all: %v", err)
	}
	if err := tt.Click("保留已有"); err != nil {
		t.Fatalf("click keep row: %v", err)
	}
	if err := tt.Click("应用裁决"); err != nil {
		t.Fatalf("click apply: %v", err)
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("click cancel: %v", err)
	}
	if !adoptAll || !keepAll || !applied || !cancelled {
		t.Fatalf("callbacks adoptAll=%v keepAll=%v applied=%v cancelled=%v", adoptAll, keepAll, applied, cancelled)
	}
	if toggledIdx != 0 || toggledVal {
		t.Fatalf("toggled (%d, %v), want (0, false)", toggledIdx, toggledVal)
	}
}

func TestSettingHeavyDistillBar(t *testing.T) {
	world := models.WorldBook{}
	var preset string
	var maxChars int
	tt := ui.NewTester(func() {
		SettingSection(SettingProps{
			World:                 &world,
			Wide:                  true,
			ContentWidth:          900,
			HeavyPresetKey:        "neutral",
			HeavyMaxCharacters:    0,
			OnSelectHeavyPreset:   func(key string) { preset = key },
			OnSelectHeavyMaxChars: func(limit int) { maxChars = limit },
		})
	}, 960, 760)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{"蒸馏预设", "客观中立", "人物关系", "剧情节奏", "多线势力", "人物上限", "20", "40", "60", "不限"} {
		if !tt.HasText(want) {
			t.Fatalf("heavy distill bar missing %q; texts=%q", want, tt.Texts())
		}
	}
	if err := tt.Click("人物关系"); err != nil {
		t.Fatalf("click preset: %v", err)
	}
	if err := tt.Click("40"); err != nil {
		t.Fatalf("click max chars: %v", err)
	}
	if preset != "relationships" || maxChars != 40 {
		t.Fatalf("got preset=%q maxChars=%d, want relationships/40", preset, maxChars)
	}
}
