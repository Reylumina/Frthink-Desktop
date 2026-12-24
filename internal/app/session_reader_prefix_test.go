package app

import (
	"slices"
	"testing"
)

func TestLineSpanScannerTracksParagraphSpansAcrossPages(t *testing.T) {
	cases := []struct {
		name   string
		pages  []string
		refs   []readerParagraphRef
		starts []int
		endsNL bool
	}{
		{
			name:  "wide rune and line starting on next page",
			pages: []string{"甲😀\n", "乙丙\n"},
			refs: []readerParagraphRef{
				{utf16: 0, startPage: 0, endPage: 0},
				{utf16: 4, startPage: 1, endPage: 1},
			},
			starts: []int{0, 4},
			endsNL: true,
		},
		{
			name:  "paragraph spans page boundary without trailing newline",
			pages: []string{"甲", "乙\n\n丙"},
			refs: []readerParagraphRef{
				{utf16: 0, startPage: 0, endPage: 1},
				{utf16: 4, startPage: 1, endPage: 1},
			},
			starts: []int{0, 1},
			endsNL: false,
		},
		{
			name:  "leading whitespace keeps paragraph start page",
			pages: []string{"甲", "  乙\n"},
			refs: []readerParagraphRef{
				{utf16: 0, startPage: 0, endPage: 1},
			},
			starts: []int{0, 1},
			endsNL: true,
		},
		{
			name:  "empty page resolves paragraph to its content page",
			pages: []string{"", "甲"},
			refs: []readerParagraphRef{
				{utf16: 0, startPage: 1, endPage: 1},
			},
			starts: []int{0, 0},
			endsNL: false,
		},
		{
			name:   "empty prefix",
			pages:  nil,
			refs:   []readerParagraphRef{},
			starts: []int{},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			scanner := newLineSpanScanner(len(tc.pages))
			for pageIndex, page := range tc.pages {
				scanner.feed(pageIndex, page)
			}
			got := scanner.finish()
			if !slices.Equal(got.refs, tc.refs) {
				t.Fatalf("refs = %+v, want %+v", got.refs, tc.refs)
			}
			if !slices.Equal(got.pageStarts, tc.starts) {
				t.Fatalf("pageStarts = %v, want %v", got.pageStarts, tc.starts)
			}
			if got.endsNL != tc.endsNL {
				t.Fatalf("endsNL = %v, want %v", got.endsNL, tc.endsNL)
			}
		})
	}
}
