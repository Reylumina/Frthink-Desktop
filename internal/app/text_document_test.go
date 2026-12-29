package app

import (
	"slices"
	"testing"
)

func TestUTF16PrefixTracksRunesAndEdits(t *testing.T) {
	d := newTextDocument("a😀中b𠀀c")
	want := []int{0, 1, 3, 4, 5, 7, 8, 8}
	for i, w := range want {
		if got := d.UTF16Prefix(i); got != w {
			t.Fatalf("UTF16Prefix(%d) = %d, want %d", i, got, w)
		}
	}
	for i := range slices.Backward(want) {
		if got := d.UTF16Prefix(i); got != want[i] {
			t.Fatalf("descending UTF16Prefix(%d) = %d, want %d", i, got, want[i])
		}
	}
	d.Insert("插入", 0, "😀")
	if got := d.UTF16Prefix(2); got != 3 {
		t.Fatalf("UTF16Prefix after edit = %d, want 3", got)
	}
}

func TestBodyDocumentParagraphBreakAndPaste(t *testing.T) {
	d := newBodyDocument("第一段。\n第二段。")
	if got := d.String(); got != "第一段。\n第二段。" {
		t.Fatalf("initial body = %q", got)
	}

	end := d.Len()
	d.SetSelection(end, end)
	if !d.InsertParagraphBreak() {
		t.Fatal("end-of-body paragraph break was not handled")
	}
	if got := d.String(); got != "第一段。\n第二段。\n" {
		t.Fatalf("body after paragraph break = %q", got)
	}
	if !d.InsertParagraphBreak() {
		t.Fatal("repeated paragraph break was not consumed")
	}
	if got := d.String(); got != "第一段。\n第二段。\n" {
		t.Fatalf("repeated Enter created a blank paragraph: %q", got)
	}

	d.SetSelection(0, 0)
	d.InsertParagraphBreak()
	if got := d.String(); got != "第一段。\n第二段。\n" {
		t.Fatalf("Enter at document start changed the body: %q", got)
	}

	d.Set("第一段第二段。")
	d.SetSelection(3, 3)
	d.InsertParagraphBreak()
	if got := d.String(); got != "第一段\n第二段。" {
		t.Fatalf("mid-paragraph Enter = %q", got)
	}

	d.Set("第一段。\n")
	d.SetSelection(d.Len(), d.Len())
	if got := d.normalizePasted("\n\n第二段。\r\n\r\n第三段。\n"); got != "第二段。\n第三段。\n" {
		t.Fatalf("normalized paste = %q", got)
	}
}
