package editor

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestJustifiedRowsFillTheMeasure checks that a wrapped prose line sets
// every row but its last to the text width, as a printed paragraph does,
// and leaves the last row ragged.
func TestJustifiedRowsFillTheMeasure(t *testing.T) {
	const prose = "门外的脚步停了一息，又远了。灯罩里的火苗晃了一下，像有人隔着雾，轻轻吹了口气。雨落在旧城的铁皮屋顶上，林昭把灯芯压低，听见门外有人停下。"
	st := &State{
		Buffer:      NewBuffer(prose),
		SoftWrap:    true,
		JustifyText: true,
		Font:        ui.Font{Size: 18, LineHeight: 1.8},
		LineHeight:  1.8,
	}
	tt := ui.NewTester(func(c *ui.Context) {
		View(c, st).Fill()
	}, 420, 320)
	tt.Frame()

	l := st.ed.view.line(0)
	if len(l.rows) < 2 {
		t.Fatalf("the line has %d rows, want more than one", len(l.rows))
	}
	wrap := st.ed.view.wrapWidth
	for i, row := range l.rows {
		last := i == len(l.rows)-1
		if last {
			if row.width >= wrap {
				t.Fatalf("last row is %.1f wide, want less than %.1f", row.width, wrap)
			}
			continue
		}
		if row.width != wrap {
			t.Fatalf("row %d is %.1f wide, want the measure %.1f", i, row.width, wrap)
		}
		if len(row.pieces) != 1 || row.pieces[0].l == nil || !row.pieces[0].l.Params.JustifyLast {
			t.Fatalf("row %d is not shaped as a justified row", i)
		}
		if x := st.ed.view.xOf(l, &l.rows[i], row.to); x < wrap-1 {
			t.Fatalf("the caret at the end of row %d is at %.1f, want the measure %.1f", i, x, wrap)
		}
	}
}
