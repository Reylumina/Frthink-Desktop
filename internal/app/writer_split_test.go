package app

import (
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func writerSplitter(t *testing.T, tt *ui.Tester) ui.AccessInfo {
	t.Helper()
	info, ok := tt.AccessByRole(ui.RoleSplitter, "Divider")
	if !ok {
		t.Fatalf("splitter missing: %+v", tt.AccessAll())
	}
	return info
}

func writerEditorBounds(t *testing.T, tt *ui.Tester) ui.Rect {
	t.Helper()
	info, ok := tt.AccessByRole(ui.RoleTextField, "正文")
	if !ok {
		t.Fatalf("manuscript editor missing: %+v", tt.AccessAll())
	}
	return info.Bounds
}

func TestWriterSplitDragsLive(t *testing.T) {
	a, tt := newBookTester(t, 1600, 900)
	a.session.Body.Set("三阳交泰产群生，仙石胞含日月精。\n借卵化猴完大道，假他名姓配丹成。")
	tt.Frame()
	tt.Frame()

	before := writerSplitter(t, tt)
	beforeEditor := writerEditorBounds(t, tt)
	beforeChat := a.writer.writerLayout.chatPaneWidth.Peek()
	start := before.Bounds.Center()

	tt.PressButton(start, 0, 1)
	const distance = 60
	for i := 1; i <= distance; i++ {
		tt.MoveTo(ui.Point{X: start.X - float32(i), Y: start.Y})
	}

	// The pane follows the pointer while the button is still held.
	during := writerSplitter(t, tt)
	if got, want := during.Bounds.X, before.Bounds.X-distance; math.Abs(float64(got-want)) > 1 {
		t.Fatalf("handle X during drag = %.1f, want %.1f", got, want)
	}
	if got := writerEditorBounds(t, tt); math.Abs(float64(got.X-(beforeEditor.X-distance))) > 1 || math.Abs(float64(got.W-(beforeEditor.W+distance))) > 1 {
		t.Fatalf("editor did not reflow during drag: %+v -> %+v", beforeEditor, got)
	}
	if got := a.writer.writerLayout.previewWidth.Peek(); math.Abs(float64(got-520)) > 0.5 {
		t.Fatalf("desired preview width during drag = %.1f, want 520", got)
	}
	if got := a.writer.writerLayout.previewPaneWidth.Peek(); math.Abs(float64(got-520)) > 0.5 {
		t.Fatalf("laid-out preview width during drag = %.1f, want 520", got)
	}
	if got, want := a.writer.writerLayout.chatPaneWidth.Peek(), beforeChat-distance; math.Abs(float64(got-want)) > 0.5 {
		t.Fatalf("chat pane width during drag = %.1f, want %.1f", got, want)
	}

	tt.ReleaseButton(ui.Point{X: start.X - distance, Y: start.Y}, 0)
	tt.Frame()
	if got := a.writer.writerLayout.previewWidth.Peek(); math.Abs(float64(got-520)) > 0.5 {
		t.Fatalf("preview width after release = %.1f, want 520", got)
	}
	assertReactiveClean(t, tt)
}

// A live drag relayouts only the paragraphs the richtext list has mounted.
// The cost per pointer sample must stay bounded by the viewport, not by the
// number of paragraphs in the book.
func TestWriterSplitDragLayoutWorkStaysBounded(t *testing.T) {
	a, tt := newBookTester(t, 1600, 900)
	a.session.Body.Set(strings.Repeat("雨落在铁皮屋顶上，某人把灯芯压低，门外的脚步停了一息，又远了。\n", 4000))
	tt.Frame()
	tt.Frame()

	handle := writerSplitter(t, tt)
	start := handle.Bounds.Center()
	tt.PressButton(start, 0, 1)
	from := tt.Stats()
	const moves = 30
	for i := 1; i <= moves; i++ {
		tt.MoveTo(ui.Point{X: start.X - float32(i), Y: start.Y})
	}
	during := tt.Stats()

	if got := writerEditorBounds(t, tt).W; got <= 320 {
		t.Fatalf("editor width did not grow during drag: %.1f", got)
	}
	shaped := during.Shaped - from.Shaped
	if shaped <= 0 {
		t.Fatal("live drag did not shape any visible paragraphs")
	}
	if shaped > moves*100+200 {
		t.Fatalf("dragging shaped %d runs over %d moves, want only visible paragraphs", shaped, moves)
	}
	tt.ReleaseButton(ui.Point{X: start.X - moves, Y: start.Y}, 0)
	tt.Frame()
	assertReactiveClean(t, tt)
}

func TestWriterSplitKeyboardBoundsAndReset(t *testing.T) {
	a, tt := newBookTester(t, 1600, 900)
	a.session.Body.Set("正文")
	tt.Frame()
	tt.Frame()
	if err := tt.Focus("Divider"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	width := func() float64 { return float64(a.writer.writerLayout.previewPaneWidth.Peek()) }
	tt.Key(0, ui.KeyLeft)
	tt.Frame()
	if got := width(); got != 470 {
		t.Fatalf("Left moved width to %.0f, want 470", got)
	}
	for range 30 {
		tt.Key(0, ui.KeyLeft)
		tt.Frame()
	}
	if got := width(); got != 720 {
		t.Fatalf("Left past maximum = %.0f, want 720", got)
	}
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if got := width(); got != 710 {
		t.Fatalf("Right = %.0f, want 710", got)
	}

	handle := writerSplitter(t, tt)
	center := handle.Bounds.Center()
	tt.ClickAt(center)
	tt.ClickCount(handle.Bounds.Center(), 2)
	tt.Frame()
	if got := width(); got != 460 {
		t.Fatalf("double click reset to %.0f, want 460", got)
	}

	handle = writerSplitter(t, tt)
	start := handle.Bounds.Center()
	tt.Drag(start, ui.Point{X: start.X + 300, Y: start.Y})
	tt.Frame()
	if got := width(); got != 320 {
		t.Fatalf("drag past minimum = %.0f, want 320", got)
	}

	handle = writerSplitter(t, tt)
	start = handle.Bounds.Center()
	tt.Drag(start, ui.Point{X: start.X - 500, Y: start.Y})
	tt.Frame()
	if got := width(); got != 720 {
		t.Fatalf("drag past maximum = %.0f, want 720", got)
	}
	assertReactiveClean(t, tt)
}

func TestWriterSplitWindowResizeClampsWithoutLosingDesiredWidth(t *testing.T) {
	a, tt := newBookTester(t, 1600, 900)
	a.session.Body.Set("正文")
	tt.Frame()
	tt.Frame()
	if err := tt.Focus("Divider"); err != nil {
		t.Fatal(err)
	}
	for range 30 {
		tt.Key(0, ui.KeyLeft)
		tt.Frame()
	}
	if got := a.writer.writerLayout.previewWidth.Peek(); got != 720 {
		t.Fatalf("desired preview width before resize = %.1f, want 720", got)
	}
	beforeChat := a.writer.writerLayout.chatPaneWidth.Peek()

	tt.Resize(1200, 900)
	tt.Frame()
	room := float32(1200) - SidebarWidthWide - Space3 - Space1
	wantPreview := min(writerSplitMaxWidth, room-1-writerSplitChatMinWidth)
	if got := a.writer.writerLayout.previewPaneWidth.Peek(); got != wantPreview {
		t.Fatalf("clamped preview width = %.1f, want %.1f", got, wantPreview)
	}
	if got := a.writer.writerLayout.previewWidth.Peek(); got != 720 {
		t.Fatalf("desired preview width was lost on narrow resize: %.1f", got)
	}
	if got := a.writer.writerLayout.chatPaneWidth.Peek(); got != 520 {
		t.Fatalf("clamped chat width = %.1f, want 520", got)
	}
	if got := writerSplitter(t, tt).Now; got != 520 {
		t.Fatalf("accessible chat width = %.0f, want 520", got)
	}

	tt.Resize(1600, 900)
	tt.Frame()
	if got := a.writer.writerLayout.previewPaneWidth.Peek(); got != 720 {
		t.Fatalf("preview width after widening = %.1f, want 720", got)
	}
	if got := a.writer.writerLayout.chatPaneWidth.Peek(); got != beforeChat {
		t.Fatalf("chat width after widening = %.1f, want %.1f", got, beforeChat)
	}
	assertReactiveClean(t, tt)
}
