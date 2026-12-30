package app

import (
	"slices"
	"testing"

	"frthink/internal/engine/workspace"
)

func TestLineSpanScannerTracksParagraphSpansAcrossPages(t *testing.T) {
	cases := []struct {
		name   string
		pages  []string
		refs   []workspace.ReaderParagraphRef
		starts []int
		endsNL bool
	}{
		{
			name:  "wide rune and line starting on next page",
			pages: []string{"甲😀\n", "乙丙\n"},
			refs: []workspace.ReaderParagraphRef{
				{UTF16: 0, StartPage: 0, EndPage: 0},
				{UTF16: 4, StartPage: 1, EndPage: 1},
			},
			starts: []int{0, 4},
			endsNL: true,
		},
		{
			name:  "paragraph spans page boundary without trailing newline",
			pages: []string{"甲", "乙\n\n丙"},
			refs: []workspace.ReaderParagraphRef{
				{UTF16: 0, StartPage: 0, EndPage: 1},
				{UTF16: 4, StartPage: 1, EndPage: 1},
			},
			starts: []int{0, 1},
			endsNL: false,
		},
		{
			name:  "leading whitespace keeps paragraph start page",
			pages: []string{"甲", "  乙\n"},
			refs: []workspace.ReaderParagraphRef{
				{UTF16: 0, StartPage: 0, EndPage: 1},
			},
			starts: []int{0, 1},
			endsNL: true,
		},
		{
			name:  "empty page resolves paragraph to its content page",
			pages: []string{"", "甲"},
			refs: []workspace.ReaderParagraphRef{
				{UTF16: 0, StartPage: 1, EndPage: 1},
			},
			starts: []int{0, 0},
			endsNL: false,
		},
		{
			name:   "empty prefix",
			pages:  nil,
			refs:   []workspace.ReaderParagraphRef{},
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
