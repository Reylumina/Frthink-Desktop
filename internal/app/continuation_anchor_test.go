package app

import (
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func TestContinuationAnchorMarkerMapsWindowAndSurrogates(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("锚点")
	s := a.session
	text := "第一段🙂\n第二段正文\n第三段"
	s.Editor.Set(text)

	anchor := utf16Length("第一段🙂\n第二段")
	s.Payload.ContinuationAnchor = &anchor
	byteOffset, visible := s.continuationAnchorMarker()
	if !visible || byteOffset != len("第一段🙂\n第二段") {
		t.Fatalf("marker = (%d, %v), want (%d, true)",
			byteOffset, visible, len("第一段🙂\n第二段"))
	}

	// A paged window shifts the absolute anchor onto the loaded tail.
	s.BodyWindow = &BodyWindow{StartPage: 1, StartUTF16: 100}
	s.Editor.Set("第二段正文\n第三段")
	anchor = 100 + utf16Length("第二段")
	s.Payload.ContinuationAnchor = &anchor
	byteOffset, visible = s.continuationAnchorMarker()
	if !visible || byteOffset != len("第二段") {
		t.Fatalf("paged marker = (%d, %v), want (%d, true)",
			byteOffset, visible, len("第二段"))
	}

	// An anchor on an unloaded earlier page stays invisible instead of
	// landing at the top of the loaded window.
	anchor = 99
	s.Payload.ContinuationAnchor = &anchor
	if _, visible := s.continuationAnchorMarker(); visible {
		t.Fatal("anchor before the loaded window reported visible")
	}
	anchor = 100 + utf16Length(s.Editor.String()) + 1
	s.Payload.ContinuationAnchor = &anchor
	if _, visible := s.continuationAnchorMarker(); visible {
		t.Fatal("anchor past the loaded window reported visible")
	}

	// Offsets inside a surrogate pair floor to the rune boundary.
	s.Editor.Set(text)
	anchor = 100 + utf16Length("第一段") + 1
	s.Payload.ContinuationAnchor = &anchor
	byteOffset, visible = s.continuationAnchorMarker()
	if !visible || byteOffset != len("第一段") {
		t.Fatalf("surrogate marker = (%d, %v), want (%d, true)",
			byteOffset, visible, len("第一段"))
	}

	// The cache follows editor edits: a previously invisible anchor becomes
	// visible when the text grows around it.
	s.BodyWindow = nil
	s.Editor.Set("")
	anchor = 4
	s.Payload.ContinuationAnchor = &anchor
	if _, visible := s.continuationAnchorMarker(); visible {
		t.Fatal("anchor past empty text reported visible")
	}
	s.Editor.Set("a\nb\ncd")
	byteOffset, visible = s.continuationAnchorMarker()
	if !visible || byteOffset != 4 {
		t.Fatalf("grown marker = (%d, %v), want (4, true)", byteOffset, visible)
	}
}

func TestContinuationAnchorRendersSparkAndClearsOnCancel(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1600, 900)
	newBook(t, tt)
	s := a.session
	s.Editor.Set("第一段正文。\n\n第二段正文，从这里继续。\n\n第三段。")
	cursor := len("第一段正文。\n\n第二段")
	s.EditorState.SetSelections(editor.Selection{Anchor: cursor, Head: cursor})
	tt.Frame()

	pal := deskPalette(a.cachedTheme)
	accent := color.RGBA{R: pal.Accent.R, G: pal.Accent.G, B: pal.Accent.B, A: pal.Accent.A}
	routes := []string{"/write/" + s.Project.ID, "/manuscript/" + s.Project.ID}
	for _, route := range routes {
		a.router.Replace(route)
		settlePage(tt)
		a.setContinuationAnchor(s)
		tt.Advance(50 * time.Millisecond)
		tt.Frame()

		if s.Payload.ContinuationAnchor == nil ||
			*s.Payload.ContinuationAnchor != utf16Length("第一段正文。\n\n第二段") {
			t.Fatalf("%s anchor = %v", route, s.Payload.ContinuationAnchor)
		}
		if len(s.EditorState.LineBackgrounds) != 0 {
			t.Fatalf("%s should not paint line backgrounds: %+v", route, s.EditorState.LineBackgrounds)
		}

		box, ok := manuscriptEditorBounds(tt)
		if !ok {
			t.Fatalf("%s: no manuscript editor field", route)
		}
		byteOffset, visible := s.continuationAnchorMarker()
		if !visible {
			t.Fatalf("%s: anchor marker is not visible", route)
		}
		caret, ok := s.EditorState.Rect(byteOffset)
		if !ok {
			t.Fatalf("%s: caret rect missing", route)
		}
		cx := int(box.X + box.W + Space3)
		cy := int(box.Y + caret.Y + caret.H/2)
		star := image.Rect(cx-10, cy-10, cx+10, cy+10)
		marked := cloneRGBA(tt.Image())
		if accentPixels(marked, star, accent) == 0 {
			t.Fatalf("%s: no accent spark around (%d,%d)", route, cx, cy)
		}

		s.Payload.ContinuationAnchor = nil
		a.Invalidate()
		tt.Frame()
		plain := tt.Image()
		if accentPixels(plain, star, accent) != 0 {
			t.Fatalf("%s: anchor spark still painted after cancel near (%d,%d)", route, cx, cy)
		}
		diff := diffRGBA(marked, plain)
		if diff.Empty() {
			t.Fatalf("%s: anchor marker changed no pixels", route)
		}
		if diff.Dx() < 12 || diff.Dx() > 20 || diff.Dy() < 12 || diff.Dy() > 20 {
			t.Fatalf("%s: anchor extent = %v, want an 18 DIP spark", route, diff)
		}
		if diff.Min.X < int(box.X+box.W) {
			t.Fatalf("%s: anchor marker paints over the prose column: %v", route, diff)
		}
		if diff.Min.X < cx-10 || diff.Max.X > cx+10 || diff.Min.Y < cy-10 || diff.Max.Y > cy+10 {
			t.Fatalf("%s: anchor diff %v strays from the right-margin anchor at (%d,%d)", route, diff, cx, cy)
		}
	}

	// A first-line anchor keeps its spark level with the row in the right inset.
	s.Editor.Set("开头就在这里。\n第二行。")
	s.EditorState.SetSelections(editor.Selection{Anchor: 0, Head: 0})
	tt.Frame()
	a.setContinuationAnchor(s)
	tt.Frame()
	box, ok := manuscriptEditorBounds(tt)
	if !ok {
		t.Fatal("no manuscript editor field for first-line anchor")
	}
	caret, ok := s.EditorState.Rect(0)
	if !ok {
		t.Fatal("first-line caret rect missing")
	}
	cx := int(box.X + box.W + Space3)
	cy := int(box.Y + caret.Y + caret.H/2)
	if accentPixels(tt.Image(), image.Rect(cx-10, cy-10, cx+10, cy+10), accent) == 0 {
		t.Fatal("first-line anchor spark was clipped out of the editor")
	}
}

func manuscriptEditorBounds(tt *ui.Tester) (ui.Rect, bool) {
	var best ui.Rect
	found := false
	for _, info := range tt.AccessAll() {
		if info.Role != ui.RoleTextField || info.Bounds.W <= 0 || info.Bounds.H <= 0 {
			continue
		}
		if !found || info.Bounds.H > best.H {
			best = info.Bounds
			found = true
		}
	}
	return best, found
}

func accentPixels(img *image.RGBA, r image.Rectangle, accent color.RGBA) int {
	count := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c := img.RGBAAt(x, y)
			dr := int(c.R) - int(accent.R)
			dg := int(c.G) - int(accent.G)
			db := int(c.B) - int(accent.B)
			if dr*dr+dg*dg+db*db < 2500 {
				count++
			}
		}
	}
	return count
}

func cloneRGBA(src *image.RGBA) *image.RGBA {
	dst := image.NewRGBA(src.Rect)
	copy(dst.Pix, src.Pix)
	return dst
}

func diffRGBA(a, b *image.RGBA) image.Rectangle {
	bounds := a.Bounds().Intersect(b.Bounds())
	var diff image.Rectangle
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			if a.RGBAAt(x, y) == b.RGBAAt(x, y) {
				continue
			}
			next := image.Rect(x, y, x+1, y+1)
			if diff.Empty() {
				diff = next
			} else {
				diff = diff.Union(next)
			}
		}
	}
	return diff
}
