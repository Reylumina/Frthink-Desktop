package kit_test

import (
	"fmt"
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/kit"
)

func TestLargeSelectFieldSelectionAndHighlight(t *testing.T) {
	options := make([]string, 48)
	for i := range options {
		options[i] = fmt.Sprintf("模型 %02d", i)
	}
	selected := options[4]
	changes := 0
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Padding(20), style.Width(320)).Children(func() {
			kit.LargeSelectField(&selected, options, func(v string) string { return v }, 240, 32, func() {
				changes++
			})
		})
	}, 400, 400)
	t.Cleanup(tt.Close)
	tt.Frame()
	changesBefore := changes

	if !tt.HasExactText(options[4]) {
		t.Fatalf("trigger does not show %q; texts %q", options[4], tt.Texts())
	}
	if err := tt.Click(options[4]); err != nil {
		t.Fatalf("open large select: %v", err)
	}
	tt.Advance(200 * time.Millisecond)
	tt.Frame()

	row := func(name string) ui.AccessInfo {
		t.Helper()
		info, ok := tt.AccessByRole(ui.RoleListItem, name)
		if !ok {
			t.Fatalf("no list row %q; texts %q", name, tt.Texts())
		}
		return info
	}
	selectedRow := row(options[4])
	if !selectedRow.Selected && !selectedRow.Checked {
		t.Fatalf("selected row %q = %+v, want selected", options[4], selectedRow)
	}
	nextRow := row(options[5])
	if nextRow.Selected || nextRow.Checked {
		t.Fatalf("unselected row %q = %+v", options[5], nextRow)
	}
	rowPixel := func(img *image.RGBA, r ui.Rect) [4]uint32 {
		c := img.RGBAAt(int(r.X+r.W-8), int(r.Y+r.H/2))
		return [4]uint32{uint32(c.R), uint32(c.G), uint32(c.B), uint32(c.A)}
	}
	before := tt.Image()
	selectedBefore := rowPixel(before, selectedRow.Bounds)
	nextBefore := rowPixel(before, nextRow.Bounds)

	tt.Key(0, ui.KeyDown)
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	highlighted := tt.Image()
	selectedAfter := row(options[4])
	nextHighlighted := row(options[5])
	if got := rowPixel(highlighted, nextHighlighted.Bounds); got == nextBefore {
		t.Fatalf("keyboard highlight did not paint row %q", options[5])
	}
	if got := rowPixel(highlighted, selectedAfter.Bounds); got != selectedBefore {
		t.Fatalf("keyboard highlight changed the selected row %q", options[4])
	}

	tt.Key(0, ui.KeyDown)
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	moved := tt.Image()
	nextAfter := row(options[5])
	if got := rowPixel(moved, nextAfter.Bounds); got != nextBefore {
		t.Fatalf("row %q kept its highlight after the keyboard moved on", options[5])
	}

	tt.Key(0, ui.KeyUp)
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if selected != options[5] || changes != changesBefore+1 {
		t.Fatalf("keyboard selection = %q, changes %d; want %q, %d", selected, changes, options[5], changesBefore+1)
	}
	if _, ok := tt.AccessByRole(ui.RoleList, ""); ok {
		t.Fatal("popup stayed open after choosing with Enter")
	}
	if !tt.HasExactText(options[5]) {
		t.Fatalf("trigger did not follow the new selection; texts %q", tt.Texts())
	}

	if err := tt.Click(options[5]); err != nil {
		t.Fatalf("reopen large select: %v", err)
	}
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if err := tt.Click(options[7]); err != nil {
		t.Fatalf("click list row: %v", err)
	}
	tt.Frame()
	if selected != options[7] || changes != changesBefore+2 {
		t.Fatalf("pointer selection = %q, changes %d; want %q, %d", selected, changes, options[7], changesBefore+2)
	}
	assertReactiveClean(t, tt)
}
