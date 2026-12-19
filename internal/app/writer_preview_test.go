package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// On a wide window the manuscript sits beside the conversation, because reading
// what came before while writing what comes next is the task. On a narrow one
// there is no room, and the column would squeeze the prose it is meant to serve.
func TestWidePreviewBesideChat(t *testing.T) {
	a := newTestApp(t)
	wide := ui.NewTester(a.View, 1600, 900)
	newBook(t, wide)
	a.session.Editor.Set("三阳交泰产群生，仙石胞含日月精。\n\n借卵化猴完大道，假他名姓配丹成。")
	wide.Frame()

	if !wide.HasText("收起") {
		t.Fatalf("a 1600 pt window has no manuscript column: %q", wide.Texts())
	}
	if wide.HasText("打开") {
		t.Fatal("preview column should not show the removed 打开 action")
	}

	b := newTestApp(t)
	narrow := ui.NewTester(b.View, 900, 760)
	newBook(t, narrow)
	narrow.Frame()
	if narrow.HasText("收起") {
		t.Fatal("a 900 pt window kept the manuscript column")
	}
}

func TestWidePreviewHeaderStaysInTopBar(t *testing.T) {
	a := newTestApp(t)
	wide := ui.NewTester(a.View, 1600, 900)
	newBook(t, wide)
	a.session.Editor.Set("正文内容")
	wide.Frame()

	collapse := accessWithRoleAndName(wide, ui.RoleButton, "收起")
	if len(collapse) != 1 {
		t.Fatalf("collapse buttons = %d, want 1", len(collapse))
	}
	b := collapse[0].Bounds
	if b.X < 1000 || b.Y > 60 {
		t.Fatalf("split header collapse button is outside the top bar: %+v", b)
	}
}

func TestReaderIndentNormalizesLinesAndSkipsMarkdown(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"plain", "第一段正文。", "\u3000\u3000第一段正文。"},
		{"half-indent", "\u3000半缩进正文。", "\u3000\u3000半缩进正文。"},
		{"ascii-spaces", "  两个英文空格。", "\u3000\u3000两个英文空格。"},
		{"heading", "# 第一章", "# 第一章"},
		{"blockquote", "> 引用段落", "> 引用段落"},
		{"bullet", "- 列表项", "- 列表项"},
		{"ordered", "1. 编号项", "1. 编号项"},
		{"multiline", "第一行\n  第二行\n\n# 小节\n第三行", "\u3000\u3000第一行\n\u3000\u3000第二行\n\n# 小节\n\u3000\u3000第三行"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := readerIndent(tc.in); got != tc.want {
				t.Fatalf("readerIndent(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
