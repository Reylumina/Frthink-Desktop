package models

import (
	"fmt"
	"strings"
	"testing"
)

// BenchmarkScanChapters measures the chapter scan that runs on every save and whenever
// the chapter list is rebuilt. Each heading records its offset, so the cost of that
// conversion decides whether the scan can stay on the UI thread.
func BenchmarkScanChapters(b *testing.B) {
	var builder strings.Builder
	for i := 1; i <= 400; i++ {
		fmt.Fprintf(&builder, "第%d章 雨夜\n", i)
		for line := 0; line < 8; line++ {
			builder.WriteString("雨落在某城的铁皮屋顶上，某人把灯芯压低，听见楼下有人走动。\n")
		}
	}
	text := builder.String()
	b.SetBytes(int64(len(text)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if len(ScanChapters(text)) != 400 {
			b.Fatal("chapter count changed")
		}
	}
}

// The chapter offsets must stay identical to converting the text prefix at every
// heading, because jumping to a chapter and the reader bookmark compare against them.
func TestScanChaptersKeepsTheReferenceOffsets(t *testing.T) {
	text := "第1章 雨夜\n第一段正文。\n\n第2章 灯芯\n第二段 😀 正文\r\n第3章 尾声\n"
	want := make([]Chapter, 0)
	for start := 0; start < len(text); {
		lineEnd := strings.IndexByte(text[start:], '\n')
		if lineEnd < 0 {
			lineEnd = len(text)
		} else {
			lineEnd += start
		}
		line := strings.TrimSpace(text[start:lineEnd])
		if IsChapterHeading(line) {
			want = append(want, Chapter{Title: line, Location: UTF16Length(text[:start])})
		}
		if lineEnd >= len(text) {
			break
		}
		start = lineEnd + 1
	}
	got := ScanChapters(text)
	if len(got) != len(want) || len(want) == 0 {
		t.Fatalf("%d chapters, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i].Title != want[i].Title || got[i].Location != want[i].Location {
			t.Fatalf("chapter %d = %q at %d, want %q at %d", i, got[i].Title, got[i].Location, want[i].Title, want[i].Location)
		}
		if got[i].ID == "" {
			t.Fatalf("chapter %d has no id", i)
		}
	}
}
