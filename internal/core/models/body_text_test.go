package models

import (
	"slices"
	"testing"
)

func TestNormalizeBody(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"A\nB", "A\nB"},
		{"A\n\nB", "A\nB"},
		{"A\n \n\t\nB\n", "A\nB\n"},
		{"\n\nA", "A"},
		{"  \n\t\n", ""},
		{"A\n   ", "A"},
		{"A\n   \n", "A\n"},
		{"第一段。\r\n\r\n第二段。", "第一段。\n第二段。"},
	}
	for _, tc := range cases {
		if got := NormalizeBody(tc.in).Text; got != tc.want {
			t.Errorf("NormalizeBody(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestNormalizeBodyFragment(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"\n第二段。", "\n第二段。"},
		{"\n\n第二段。", "\n第二段。"},
		{"第一段。\n\n", "第一段。\n"},
		{"第一段。\n\n第二段。", "第一段。\n第二段。"},
		{"\n", "\n"},
		{"", ""},
	}
	for _, tc := range cases {
		if got := NormalizeBodyFragment(tc.in); got != tc.want {
			t.Errorf("NormalizeBodyFragment(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestNormalizeBodyMapUTF16(t *testing.T) {
	cases := []struct {
		name string
		in   string
		text string
		raw  []int
		want []int
	}{
		{
			name: "blank line",
			in:   "A\n\nB",
			text: "A\nB",
			raw:  []int{0, 1, 2, 3, 4},
			want: []int{0, 1, 2, 2, 3},
		},
		{
			name: "dropped trailing whitespace",
			in:   "A\n   ",
			text: "A",
			raw:  []int{0, 1, 2, 5, 8},
			want: []int{0, 1, 1, 1, 1},
		},
		{
			name: "surrogate pair",
			in:   "甲\n\n😀\n\n乙",
			text: "甲\n😀\n乙",
			raw:  []int{0, 2, 3, 5, 6, 7, 8},
			want: []int{0, 2, 2, 4, 5, 5, 6},
		},
		{
			name: "trailing newline",
			in:   "A\n\nB\n",
			text: "A\nB\n",
			raw:  []int{0, 2, 3, 4, 5},
			want: []int{0, 2, 2, 3, 4},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := NormalizeBody(tc.in)
			if body.Text != tc.text {
				t.Fatalf("Text = %q, want %q", body.Text, tc.text)
			}
			got := make([]int, len(tc.raw))
			for i, offset := range tc.raw {
				got[i] = body.MapUTF16(offset)
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("MapUTF16 = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestProjectPayloadNormalizeBodyTextRemapsOffsets(t *testing.T) {
	raw := "第一章 雨\n\n第一段。\n\n第二段。\n"
	normalized := "第一章 雨\n第一段。\n第二段。\n"
	rawAnchor := UTF16Length("第一章 雨\n\n第一段。\n\n第二")
	rawScene := UTF16Length("第一章 雨\n\n")
	rawBookmark := UTF16Length("第一章 雨\n\n第一段")

	payload := NewProjectPayload()
	payload.Manuscript = raw
	payload.ContinuationAnchor = &rawAnchor
	payload.SceneBoundaryOffset = &rawScene
	payload.ReaderOffset = rawAnchor
	payload.ReaderBookmarkOffset = rawBookmark
	payload.Chapters = []Chapter{
		{ID: "c1", Title: "第一章 雨", Location: 0},
		{ID: "c2", Title: "第二段。", Location: UTF16Length("第一章 雨\n\n第一段。\n\n")},
	}
	payload.BodyAppendReceipts = []BodyAppendReceipt{{
		ID:       "r1",
		Location: UTF16Length("第一章 雨\n\n第一段。\n\n"),
		Text:     "\n\n第二段。\n\n",
	}}
	payload.LastBodyAppendUndo = &BodyAppendReceipt{
		ID:       "r2",
		Location: rawScene,
		Text:     "第一段。\n\n结束。",
	}

	body := payload.NormalizeBodyText(0)
	if body.Text != normalized || payload.Manuscript != normalized {
		t.Fatalf("manuscript = %q, want %q", payload.Manuscript, normalized)
	}
	wantAnchor := UTF16Length("第一章 雨\n第一段。\n第二")
	if *payload.ContinuationAnchor != wantAnchor || payload.ReaderOffset != wantAnchor {
		t.Fatalf("anchor/reader = %d/%d, want %d", *payload.ContinuationAnchor, payload.ReaderOffset, wantAnchor)
	}
	if got := *payload.SceneBoundaryOffset; got != UTF16Length("第一章 雨\n") {
		t.Fatalf("scene = %d", got)
	}
	if got, want := payload.ReaderBookmarkOffset, UTF16Length("第一章 雨\n第一段"); got != want {
		t.Fatalf("bookmark = %d, want %d", got, want)
	}
	if got := payload.Chapters[1].Location; got != UTF16Length("第一章 雨\n第一段。\n") {
		t.Fatalf("second chapter = %d", got)
	}
	if got := payload.BodyAppendReceipts[0].Text; got != "\n第二段。\n" {
		t.Fatalf("receipt text = %q", got)
	}
	if got := payload.LastBodyAppendUndo.Text; got != "第一段。\n结束。" {
		t.Fatalf("undo text = %q", got)
	}
}

func TestProjectPayloadNormalizeBodyTextKeepsWindowPrefix(t *testing.T) {
	const start = 100
	payload := NewProjectPayload()
	payload.Manuscript = "尾段一。\n\n尾段二。"
	anchor := start + UTF16Length("尾段一。\n\n尾")
	prefixAnchor := 42
	payload.ContinuationAnchor = &anchor
	payload.SceneBoundaryOffset = &prefixAnchor
	payload.ReaderOffset = anchor

	payload.NormalizeBodyText(start)
	if payload.Manuscript != "尾段一。\n尾段二。" {
		t.Fatalf("tail = %q", payload.Manuscript)
	}
	if *payload.ContinuationAnchor != start+UTF16Length("尾段一。\n尾") {
		t.Fatalf("anchor = %d", *payload.ContinuationAnchor)
	}
	if *payload.SceneBoundaryOffset != prefixAnchor {
		t.Fatalf("prefix offset changed to %d", *payload.SceneBoundaryOffset)
	}
}
