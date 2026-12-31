package writerview

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestRenderBubbleEditDialogInteractions(t *testing.T) {
	textSig := ui.NewSignal("旧内容")
	saved := false
	closed := false

	tt := ui.NewTester(func() {
		ui.Column().Children(func() {
			panel := ui.Column()
			RenderBubbleEditDialog(panel, BubbleEditDialogProps{
				Title:   "编辑回复",
				TextSig: textSig,
				OnSave:  func() { saved = true },
				OnClose: func() { closed = true },
			})
		})
	}, 680, 520)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{"编辑回复", "保存", "取消", "关闭"} {
		if !tt.HasText(want) {
			t.Fatalf("edit dialog missing %q; texts=%q", want, tt.Texts())
		}
	}

	textSig.Set("新内容")
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("click 保存: %v", err)
	}
	if !saved {
		t.Fatal("expected OnSave fired")
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("click 取消: %v", err)
	}
	if !closed {
		t.Fatal("expected OnClose fired")
	}
}

func TestRenderBubbleTranslateDialogStates(t *testing.T) {
	copied := false
	retranslated := false
	closed := false

	// Loading state
	ttLoad := ui.NewTester(func() {
		ui.Column().Children(func() {
			RenderBubbleTranslateDialog(ui.Column(), BubbleTranslateDialogProps{
				Loading:       true,
				OnRetranslate: func() { retranslated = true },
			})
		})
	}, 680, 420)
	t.Cleanup(ttLoad.Close)
	ttLoad.Frame()
	if !ttLoad.HasText("正在翻译…") {
		t.Fatalf("expected loading text; texts=%q", ttLoad.Texts())
	}
	if ttLoad.HasText("重新翻译") {
		t.Fatalf("expected 重新翻译 hidden while loading; texts=%q", ttLoad.Texts())
	}

	// Error state
	ttErr := ui.NewTester(func() {
		ui.Column().Children(func() {
			RenderBubbleTranslateDialog(ui.Column(), BubbleTranslateDialogProps{
				ErrorText: "网络超时",
			})
		})
	}, 680, 420)
	t.Cleanup(ttErr.Close)
	ttErr.Frame()
	if !ttErr.HasText("网络超时") {
		t.Fatalf("expected error text; texts=%q", ttErr.Texts())
	}

	// Result state
	tt := ui.NewTester(func() {
		ui.Column().Children(func() {
			RenderBubbleTranslateDialog(ui.Column(), BubbleTranslateDialogProps{
				Text:          "Hello world.",
				OnRetranslate: func() { retranslated = true },
				OnCopy:        func() { copied = true },
				OnClose:       func() { closed = true },
			})
		})
	}, 680, 420)
	t.Cleanup(tt.Close)
	tt.Frame()
	if !tt.HasText("Hello world.") {
		t.Fatalf("expected translated text; texts=%q", tt.Texts())
	}
	if err := tt.Click("重新翻译"); err != nil {
		t.Fatalf("click 重新翻译: %v", err)
	}
	if !retranslated {
		t.Fatal("expected OnRetranslate fired")
	}
	if err := tt.Click("复制译文"); err != nil {
		t.Fatalf("click 复制译文: %v", err)
	}
	if !copied {
		t.Fatal("expected OnCopy fired")
	}
	if err := tt.Click("关闭"); err != nil {
		t.Fatalf("click 关闭: %v", err)
	}
	if !closed {
		t.Fatal("expected OnClose fired")
	}
}
