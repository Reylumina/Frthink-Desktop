package readerview

import "testing"

func TestIndentNormalizesLinesAndSkipsMarkdown(t *testing.T) {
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
			if got := Indent(tc.in); got != tc.want {
				t.Fatalf("Indent(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
