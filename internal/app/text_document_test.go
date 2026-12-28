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

func TestParagraphTextTracksLinesAndEdits(t *testing.T) {
	d := newTextDocument("一\n\n二\n")
	for index, want := range []string{"一", "", "二", ""} {
		got, ok := d.paragraphText(index)
		if !ok || got != want {
			t.Fatalf("paragraphText(%d) = %q, %v; want %q", index, got, ok, want)
		}
	}
	if _, ok := d.paragraphText(4); ok {
		t.Fatal("paragraphText past the end returned a paragraph")
	}
	d.Load("单独")
	if got, ok := d.paragraphText(0); !ok || got != "单独" {
		t.Fatalf("paragraphText after Load = %q, %v", got, ok)
	}
}
