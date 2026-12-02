package ui

import "testing"

// TestJustifyText checks the display path: a wrapped paragraph fills its
// width but for the last line, and the public method reaches the layout.
func TestJustifyText(t *testing.T) {
	var n *node
	tt := NewTester(func(c *Context) {
		n = Text(c, "门外的脚步停了一息，又远了。灯罩里的火苗晃了一下，像有人隔着雾，轻轻吹了口气。").JustifyText().Width(400).node()
	}, 500, 300)
	tt.Frame()
	if n == nil || n.tl == nil {
		t.Fatal("no layout")
	}
	if !n.tl.Params.Justify {
		t.Fatal("the layout is not justified")
	}
	if len(n.tl.Lines) < 2 {
		t.Fatalf("the paragraph has %d lines, want more than one", len(n.tl.Lines))
	}
	for i, line := range n.tl.Lines {
		if i == len(n.tl.Lines)-1 {
			if line.Width >= 400 {
				t.Fatalf("the last line is %v wide, want less than 400", line.Width)
			}
			continue
		}
		if line.Width != 400 {
			t.Fatalf("line %d is %v wide, want 400", i, line.Width)
		}
	}
}
