package stylelibview

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

func TestStyleLibraryViewRendersAndHandlesActions(t *testing.T) {
	store := ui.NewStore([]models.StyleSkill{
		{
			ID:      "s1",
			Name:    "冷峻白描",
			Enabled: true,
			Summary: "短句推进，克制抒情",
			Tags:    []string{"短句", "白描"},
			Analysis: models.StyleAnalysis{
				Vocabulary: "动词主导",
				Syntax:     "短句为主",
			},
			SkillPrompt:   "用动作代替情绪总结。",
			AvoidPatterns: []string{"强行升华"},
			Examples: []models.StyleExample{
				{Title: "动作", Original: "她很焦虑。", Styled: "她把茶杯转了半圈。", Features: []string{"外化"}},
			},
		},
	})
	selected := ui.NewSignal("s1")
	bookStyle := ui.NewSignal("")
	learnOpen := ui.NewSignal(false)
	importOpen := ui.NewSignal(false)
	importRes := ui.NewSignal[*models.ImportedAsset](&models.ImportedAsset{
		Name:         "导入风格",
		Instruction:  "男角色言简意赅。",
		Replacements: []models.NameReplacement{{From: "林深", To: "男角色"}},
	})
	var mounted string
	var applied bool

	tt := ui.NewTester(func() {
		Render(Props{
			Styles:       store,
			Selected:     selected,
			BookStyleID:  bookStyle,
			HasSession:   true,
			LearnOpen:    learnOpen,
			ImportOpen:   importOpen,
			ImportResult: importRes,
			OnMountForBook: func(id string) {
				mounted = id
				bookStyle.Set(id)
			},
			OnApplyImport: func(_ string, _ models.ImportedAsset) {
				applied = true
			},
		})
	}, 1280, 1400)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{"文风库", "冷峻白描", "八维文学品读", "动词主导", "对比范例", "挂载到当前书"} {
		if !tt.HasText(want) {
			t.Fatalf("missing text %q in %q", want, tt.Texts())
		}
	}

	if err := tt.Click("挂载到当前书"); err != nil {
		t.Fatalf("click mount: %v", err)
	}
	tt.Frame()
	if mounted != "s1" {
		t.Fatalf("mounted = %q, want s1", mounted)
	}

	// Open import panel and verify replacement preview + apply action.
	if err := tt.Click("导入转换"); err != nil {
		t.Fatalf("click import: %v", err)
	}
	tt.Frame()
	for _, want := range []string{"导入转换（Skill / 文风）", "抹除人名", "林深 → 男角色", "应用并保存"} {
		if !tt.HasText(want) {
			t.Fatalf("missing import text %q in %q", want, tt.Texts())
		}
	}
	if err := tt.Click("应用并保存"); err != nil {
		t.Fatalf("click apply import: %v", err)
	}
	if !applied {
		t.Fatal("expected OnApplyImport callback")
	}

	// Open learn panel.
	if err := tt.Click("从正文学习文风"); err != nil {
		t.Fatalf("click learn: %v", err)
	}
	tt.Frame()
	if !tt.HasText("开始提炼文风") {
		t.Fatalf("learn panel missing button: %q", tt.Texts())
	}
}
