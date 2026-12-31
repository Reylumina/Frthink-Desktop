package skillsview

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/textutil"
)

func assertReactiveClean(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if reads := tt.Untracked(); len(reads) > 0 {
		t.Fatalf("untracked signal reads: %v", reads)
	}
	if effects := tt.StaticEffects(); len(effects) > 0 {
		t.Fatalf("static effects: %v", effects)
	}
}

func TestRendersSkillIndexAndSelectedEditor(t *testing.T) {
	presets := ui.NewStore([]models.GlobalPresetItem{
		{ID: "p1", Title: "默认预设", Content: "始终使用第三人称限知。", Enabled: true},
	})
	flavors := ui.NewStore([]models.AIFlavorRule{
		{ID: "r1", Text: "少用形容词。", Enabled: true, Kind: "rule"},
	})
	skills := []models.Skill{
		{ID: "skill-a", Name: "语气控制", Content: "保持冷静，少用形容词。", Enabled: true},
		{ID: "skill-b", Content: "", Enabled: false},
	}
	selected := ui.NewSignal("skill-a")
	tt := ui.NewTester(func() {
		Render(Props{
			Skills:        skills,
			GlobalPresets: presets,
			AIFlavorRules: flavors,
			Selected:      selected,
		})
	}, 1280, 820)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{
		"技能", "预设与规则", "全局预设", "去 AI 味规则",
		"语气控制", "保持冷静，少用形容词。", "未命名技能", "未填写",
		"技能名", "技能内容", "启用技能", "保存", "删除技能",
	} {
		if !tt.HasText(want) {
			t.Fatalf("skills workspace is missing %q: %q", want, tt.Texts())
		}
	}
	name, ok := tt.AccessByRole(ui.RoleTextField, "技能名")
	if !ok || name.Value != "语气控制" {
		t.Fatalf("selected skill name field = %+v, %v", name, ok)
	}
	content, ok := tt.AccessByRole(ui.RoleTextField, "技能内容")
	if !ok || content.Value != "保持冷静，少用形容词。" {
		t.Fatalf("selected skill content field = %+v, %v", content, ok)
	}
	enabled, ok := tt.AccessByRole(ui.RoleCheckBox, "启用技能")
	if !ok || !enabled.Checked {
		t.Fatalf("selected skill enabled check box = %+v, %v", enabled, ok)
	}
	assertReactiveClean(t, tt)
}

func TestSwitchingSelectionUpdatesEditorReactively(t *testing.T) {
	presets := ui.NewStore([]models.GlobalPresetItem{
		{ID: "p1", Title: "主预设", Content: "全局预设正文", Enabled: true},
	})
	flavors := ui.NewStore([]models.AIFlavorRule{
		{ID: "r1", Text: "去 AI 味规则正文", Enabled: true, Kind: "rule"},
	})
	skills := []models.Skill{
		{ID: "skill-a", Name: "技能甲", Content: "甲内容", Enabled: true},
		{ID: "skill-b", Name: "技能乙", Content: "乙内容", Enabled: true},
	}
	selected := ui.NewSignal("skill-a")
	var picked []string
	builds := 0
	tt := ui.NewTester(func() {
		builds++
		Render(Props{
			Skills:        skills,
			GlobalPresets: presets,
			AIFlavorRules: flavors,
			Selected:      selected,
			OnSelect: func(id string) {
				picked = append(picked, id)
				selected.Set(id)
			},
		})
	}, 1280, 820)
	t.Cleanup(tt.Close)
	tt.Frame()

	field, ok := tt.AccessByRole(ui.RoleTextField, "技能名")
	if !ok || field.Value != "技能甲" {
		t.Fatalf("initial skill editor = %+v, %v; texts = %q", field, ok, tt.Texts())
	}

	from := len(tt.Remakes())
	if err := tt.Click("全局预设"); err != nil {
		t.Fatalf("click preset row: %v", err)
	}
	tt.Frame()
	if selected.Peek() != PresetID {
		t.Fatalf("selection = %q, want %q", selected.Peek(), PresetID)
	}
	title, ok := tt.AccessByRole(ui.RoleTextField, "预设标题")
	if !ok || title.Value != "主预设" {
		t.Fatalf("preset title editor = %+v, %v", title, ok)
	}
	area, ok := tt.AccessByRole(ui.RoleTextField, "预设内容")
	if !ok || area.Value != "全局预设正文" {
		t.Fatalf("preset editor = %+v, %v", area, ok)
	}
	if _, ok := tt.AccessByRole(ui.RoleTextField, "技能名"); ok {
		t.Fatal("custom skill editor stayed mounted after selecting the preset")
	}
	if cur, ok := tt.AccessByRole(ui.RoleButton, "全局预设"); !ok || !cur.Selected {
		t.Fatalf("preset row did not highlight: %+v, %v", cur, ok)
	}
	if old, ok := tt.AccessByRole(ui.RoleButton, "技能甲"); !ok || old.Selected {
		t.Fatalf("previous skill row stayed selected: %+v, %v", old, ok)
	}
	if len(tt.Remakes()) <= from {
		t.Fatal("switching to the preset did not remake the reactive editor")
	}

	if err := tt.Click("去 AI 味规则"); err != nil {
		t.Fatalf("click flavor row: %v", err)
	}
	tt.Frame()
	if selected.Peek() != FlavorID {
		t.Fatalf("selection = %q, want %q", selected.Peek(), FlavorID)
	}
	ruleField, ok := tt.AccessByRole(ui.RoleTextField, "规则内容")
	if !ok || ruleField.Value != "去 AI 味规则正文" {
		t.Fatalf("flavor editor = %+v, %v", ruleField, ok)
	}

	if err := tt.Click("技能乙"); err != nil {
		t.Fatalf("click custom skill row: %v", err)
	}
	tt.Frame()
	if selected.Peek() != "skill-b" {
		t.Fatalf("selection = %q, want skill-b", selected.Peek())
	}
	field, ok = tt.AccessByRole(ui.RoleTextField, "技能名")
	if !ok || field.Value != "技能乙" {
		t.Fatalf("custom editor did not follow selection: %+v, %v", field, ok)
	}
	if want := []string{PresetID, FlavorID, "skill-b"}; !slices.Equal(picked, want) {
		t.Fatalf("selection callbacks = %v, want %v", picked, want)
	}
	if builds != 1 {
		t.Fatalf("selecting rebuilt the page %d times", builds)
	}
	assertReactiveClean(t, tt)
}

func TestLayoutStacksAtNarrowWidthsAndSplitsAtWideWidths(t *testing.T) {
	presets := ui.NewStore([]models.GlobalPresetItem{
		{ID: "p1", Title: "主预设", Content: "全局预设", Enabled: true},
	})
	skills := []models.Skill{{ID: "skill-a", Name: "技能甲", Content: "甲内容", Enabled: true}}
	render := func(width float32, narrow bool) *ui.Tester {
		selected := ui.NewSignal("skill-a")
		tt := ui.NewTester(func() {
			Render(Props{
				Skills:        skills,
				GlobalPresets: presets,
				AIFlavorRules: ui.NewStore([]models.AIFlavorRule{}),
				Selected:      selected,
				Narrow:        narrow,
			})
		}, width, 820)
		t.Cleanup(tt.Close)
		tt.Frame()
		return tt
	}

	wide := render(1280, false)
	index, ok := wide.Find("预设与规则")
	if !ok {
		t.Fatalf("wide index heading missing: %q", wide.Texts())
	}
	editor, ok := wide.Find("技能名")
	if !ok {
		t.Fatalf("wide editor missing: %q", wide.Texts())
	}
	if editor.X <= index.X {
		t.Fatalf("wide editor sits at x=%.1f beside index x=%.1f", editor.X, index.X)
	}
	assertReactiveClean(t, wide)

	narrow := render(760, true)
	index, ok = narrow.Find("预设与规则")
	if !ok {
		t.Fatalf("narrow index heading missing: %q", narrow.Texts())
	}
	editor, ok = narrow.Find("技能名")
	if !ok {
		t.Fatalf("narrow editor missing: %q", narrow.Texts())
	}
	if editor.Y <= index.Y {
		t.Fatalf("narrow editor sits at y=%.1f above index y=%.1f", editor.Y, index.Y)
	}
	assertReactiveClean(t, narrow)
}

func TestCreateAndDeleteCallbacks(t *testing.T) {
	presets := ui.NewStore([]models.GlobalPresetItem{})
	flavors := ui.NewStore([]models.AIFlavorRule{})
	skills := []models.Skill{{ID: "skill-a", Name: "技能甲", Content: "甲内容", Enabled: true}}
	selected := ui.NewSignal("skill-a")
	created := 0
	var deleted, prompts []string
	tt := ui.NewTester(func() {
		Render(Props{
			Skills:        skills,
			GlobalPresets: presets,
			AIFlavorRules: flavors,
			Selected:      selected,
			OnCreate:      func() { created++ },
			OnDelete:      func(id string) { deleted = append(deleted, id) },
			OnConfirmDelete: func(prompt string, accept func()) {
				prompts = append(prompts, prompt)
				accept()
			},
		})
	}, 1280, 820)
	t.Cleanup(tt.Close)
	tt.Frame()

	if err := tt.Click("删除技能"); err != nil {
		t.Fatalf("click delete: %v", err)
	}
	if want := []string{"删除「技能甲」？"}; !slices.Equal(prompts, want) {
		t.Fatalf("delete prompts = %v, want %v", prompts, want)
	}
	if want := []string{"skill-a"}; !slices.Equal(deleted, want) {
		t.Fatalf("deleted skill ids = %v, want %v", deleted, want)
	}
	assertReactiveClean(t, tt)

	missing := ui.NewSignal("missing-skill")
	empty := ui.NewTester(func() {
		Render(Props{
			GlobalPresets: presets,
			AIFlavorRules: flavors,
			Selected:      missing,
			OnCreate:      func() { created++ },
		})
	}, 1280, 820)
	t.Cleanup(empty.Close)
	empty.Frame()
	if !empty.HasText("还没有技能") {
		t.Fatalf("empty skills state missing: %q", empty.Texts())
	}
	if err := empty.Click("新建技能"); err != nil {
		t.Fatalf("click create: %v", err)
	}
	if created != 1 {
		t.Fatalf("create callbacks = %d, want 1", created)
	}
	assertReactiveClean(t, empty)
}

func TestPreviewTruncatesSingleAndMultiLine(t *testing.T) {
	cases := []struct {
		name  string
		text  string
		limit int
		want  string
	}{
		{"empty", "", 4, ""},
		{"single fits", "雨夜", 4, "雨夜"},
		{"single clips", "雨夜石阶", 2, "雨夜…"},
		{"single zero", "雨夜", 0, "…"},
		{"lines joined", " 第一行 \n\n 第二行 ", 12, "第一行；第二行"},
		{"lines clip exact", "第一行\n第二行", 3, "第一行…"},
		{"lines clip separator", "第一行\n第二行", 4, "第一行；…"},
		{"lines clip part", "第一行\n第二行", 6, "第一行；第二…"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := textutil.Preview(tc.text, tc.limit); got != tc.want {
				t.Fatalf("preview(%q, %d) = %q, want %q", tc.text, tc.limit, got, tc.want)
			}
		})
	}
}

func TestForbiddenWordsAndImportSkillAndCategory(t *testing.T) {
	draft := ui.NewSignal("宛如，仿佛")
	var added, removed string
	var importSkill bool
	skills := []models.Skill{{ID: "s1", Name: "叙事", Category: "写作", Content: "内容", Enabled: true}}
	selected := ui.NewSignal(FlavorID)
	tt := ui.NewTester(func() {
		Render(Props{
			Skills:                skills,
			GlobalPresets:         ui.NewStore([]models.GlobalPresetItem{}),
			AIFlavorRules:         ui.NewStore([]models.AIFlavorRule{}),
			ForbiddenWords:        []string{"突然"},
			ForbiddenDraft:        draft,
			Selected:              selected,
			OnImportSkill:         func() { importSkill = true },
			OnAddForbiddenWords:   func(raw string) { added = raw },
			OnRemoveForbiddenWord: func(word string) { removed = word },
		})
	}, 1280, 900)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{"禁止词汇", "突然", "导入转通用"} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q; texts=%q", want, tt.Texts())
		}
	}
	if err := tt.Click("批量添加"); err != nil {
		t.Fatalf("click batch add: %v", err)
	}
	if added != "宛如，仿佛" {
		t.Fatalf("added = %q, want 宛如，仿佛", added)
	}
	if err := tt.Click("删除禁止词「突然」"); err != nil {
		t.Fatalf("click remove chip: %v", err)
	}
	if removed != "突然" {
		t.Fatalf("removed = %q, want 突然", removed)
	}
	if err := tt.Click("导入转通用"); err != nil {
		t.Fatalf("click import skill: %v", err)
	}
	if !importSkill {
		t.Fatal("expected OnImportSkill fired")
	}

	selected.Set("s1")
	tt.Frame()
	cat, ok := tt.AccessByRole(ui.RoleTextField, "分类")
	if !ok || cat.Value != "写作" {
		t.Fatalf("category field = %+v, %v", cat, ok)
	}
}
