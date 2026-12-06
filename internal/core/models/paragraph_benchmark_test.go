package models

import (
	"strings"
	"testing"
)

// BenchmarkSplitParagraphs measures the paragraph index the reader rebuilds whenever
// the editor changes. Its cost decides whether that index can be rebuilt per keystroke.
func BenchmarkSplitParagraphs(b *testing.B) {
	text := strings.Repeat("雨落在某城的铁皮屋顶上，某人把灯芯压低。\n", 8000)
	b.SetBytes(int64(len(text)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if len(SplitParagraphs(text)) == 0 {
			b.Fatal("no paragraphs")
		}
	}
}

// BenchmarkUTF16Length measures the offset conversion that the paragraph index calls
// once per line.
func BenchmarkUTF16Length(b *testing.B) {
	text := strings.Repeat("雨落在某城的铁皮屋顶上，某人把灯芯压低。\n", 8000)
	b.SetBytes(int64(len(text)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if UTF16Length(text) == 0 {
			b.Fatal("empty")
		}
	}
}
