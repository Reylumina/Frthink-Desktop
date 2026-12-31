package writerview

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/enhance"
)

func TestRenderEnhancedToggleSelection(t *testing.T) {
	selected := ""
	tt := ui.NewTester(func() {
		ui.Row().Children(func() {
			RenderEnhancedToggle("", func(mode string) {
				selected = mode
			})
		})
	}, 480, 120)
	t.Cleanup(tt.Close)

	if err := tt.Click("增强·发散"); err != nil {
		t.Fatalf("click 增强·发散: %v", err)
	}
	if selected != string(enhance.ModeCreative) {
		t.Fatalf("selected = %q, want %q", selected, enhance.ModeCreative)
	}
	if err := tt.Click("增强·遵循"); err != nil {
		t.Fatalf("click 增强·遵循: %v", err)
	}
	if selected != string(enhance.ModeFaithful) {
		t.Fatalf("selected = %q, want %q", selected, enhance.ModeFaithful)
	}
}

func TestRenderEnhancedProgressAndNPCNotesCard(t *testing.T) {
	open := ui.NewSignal(false)
	steps := []enhance.Step{
		{ID: "lookup", Label: "事前 · 检索完成（知识库 3 条）", Status: enhance.StepDone},
		{ID: "plan", Label: "事前 · 构思场景提纲", Status: enhance.StepRunning},
		{ID: "draft", Label: "事中 · 满血文风生成初稿", Status: enhance.StepPending},
		{ID: "npc0", Label: "角色推演 · 林晚 (1/1) · 已跳过", Status: enhance.StepSkipped},
	}
	notes := []string{"沈青盘算：先试探对方来意。"}

	tt := ui.NewTester(func() {
		ui.Column().Children(func() {
			RenderEnhancedProgress(steps)
			RenderNPCNotesCard(notes, open, func() {
				open.Set(!open.Peek())
			})
		})
	}, 640, 320)
	t.Cleanup(tt.Close)

	if err := tt.Click("角色推演简报 (1)"); err != nil {
		t.Fatalf("click NPC notes toggle: %v", err)
	}
	if !open.Peek() {
		t.Fatal("expected NPC notes card to open after click")
	}
	if err := tt.Click("角色推演简报 (1)"); err != nil {
		t.Fatalf("click NPC notes toggle to collapse: %v", err)
	}
	if open.Peek() {
		t.Fatal("expected NPC notes card to collapse after second click")
	}
}

func TestRenderEnhancedResultBanner(t *testing.T) {
	tt := ui.NewTester(func() {
		ui.Column().Children(func() {
			RenderEnhancedResultBanner("评审通过，已应用润色", true)
			RenderEnhancedResultBanner("修订分偏低，保留初稿", false)
		})
	}, 640, 200)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{"已采用修订稿", "评审通过，已应用润色", "保留初稿", "修订分偏低，保留初稿"} {
		if !tt.HasText(want) {
			t.Fatalf("result banner missing %q; texts=%q", want, tt.Texts())
		}
	}
}

func TestRenderEnhancedResultWithDiffAndForbiddenHits(t *testing.T) {
	diffOpen := ui.NewSignal(false)
	tt := ui.NewTester(func() {
		RenderEnhancedResult(EnhancedResultProps{
			Note:          "存在违禁词，已保留初稿",
			Adopted:       false,
			Draft:         "他宛如雕塑一般站着。",
			Revised:       "他站着不动。",
			ForbiddenHits: []enhance.ForbiddenHit{{Word: "宛如", Kind: "exact"}},
			DiffOpen:      diffOpen,
		})
	}, 720, 320)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{"保留初稿", "违禁词命中 1", "查看初稿 / 修订对照"} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q; texts=%q", want, tt.Texts())
		}
	}
	if tt.HasText("他宛如雕塑一般站着。") {
		t.Fatal("diff preview should start collapsed")
	}
	if err := tt.Click("查看初稿 / 修订对照"); err != nil {
		t.Fatalf("click diff toggle: %v", err)
	}
	tt.Frame()
	for _, want := range []string{"收起初稿 / 修订对照", "命中词汇：宛如", "初稿", "他宛如雕塑一般站着。", "修订稿", "他站着不动。"} {
		if !tt.HasText(want) {
			t.Fatalf("expanded diff missing %q; texts=%q", want, tt.Texts())
		}
	}
}
