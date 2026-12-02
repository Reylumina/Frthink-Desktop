package narrative

import (
	"fmt"
	"strings"
	"testing"
)

// scoringInputs builds the shape the lexical recall scores: many candidate excerpts and
// a handful of cleaned query terms.
func scoringInputs() ([]bm25Candidate, []string) {
	terms := []string{"雨声", "铁皮屋顶", "某人", "灯芯", "某城", "风", "门缝", "铜钱", "某门", "雨夜"}
	candidates := make([]bm25Candidate, 0, 400)
	for i := 0; i < 400; i++ {
		text := fmt.Sprintf("雨落在某城的铁皮屋顶上，某人把灯芯压低，听见某门有风穿过门缝，铜钱在桌上滚了一圈%d。", i)
		tokens := strings.FieldsFunc(text, func(r rune) bool { return r == '，' || r == '。' })
		candidates = append(candidates, bm25Candidate{globalIndex: i, text: text, tokens: tokens})
	}
	return candidates, terms
}

// BenchmarkBM25ScoreExcerpts measures the scoring pass over candidates.
func BenchmarkBM25ScoreExcerpts(b *testing.B) {
	candidates, terms := scoringInputs()
	globalDF := map[string]int{"雨声": 4, "某人": 9}
	uniqueQuery := []string{"雨声", "某人"}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if len(bm25ScoreExcerpts(candidates, uniqueQuery, terms, globalDF, 400, 8)) == 0 {
			b.Fatal("nothing scored")
		}
	}
}
