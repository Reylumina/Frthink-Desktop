package runtime

import (
	"strings"
	"testing"
)

func TestBaselineSelectBodyRangeUnicodeTail(t *testing.T) {
	text := strings.Repeat("雨", 10)
	tests := []struct {
		name      string
		text      string
		tail      int
		wantBody  string
		wantKind  string
		wantCount int
	}{
		{
			name:     "chinese text fits despite byte length exceeding tail",
			text:     text,
			tail:     10,
			wantBody: text,
			wantKind: "full",
		},
		{
			name:      "chinese tail is measured in runes",
			text:      text,
			tail:      9,
			wantBody:  strings.Repeat("雨", 9),
			wantKind:  "tail",
			wantCount: 9,
		},
		{
			name:     "mixed unicode fits",
			text:     "a🙂雨",
			tail:     3,
			wantBody: "a🙂雨",
			wantKind: "full",
		},
		{
			name:      "mixed unicode tail",
			text:      "a🙂雨",
			tail:      2,
			wantBody:  "🙂雨",
			wantKind:  "tail",
			wantCount: 2,
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			body, bodyRange, _, _, err := SelectBodyRange(PromptInputs{
				BodyText:                 testCase.text,
				BodyPromptTailCodePoints: testCase.tail,
			})
			if err != nil {
				t.Fatalf("SelectBodyRange error = %v", err)
			}
			if body != testCase.wantBody || bodyRange.Kind != testCase.wantKind || bodyRange.Count != testCase.wantCount {
				t.Fatalf("SelectBodyRange = body %q range %+v", body, bodyRange)
			}
		})
	}
}
