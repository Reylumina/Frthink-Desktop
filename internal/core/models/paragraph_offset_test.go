package models

import (
	"testing"
	"unicode/utf16"
)

// The paragraph index has to keep the offsets the previous quadratic implementation
// produced, because saved reader offsets, chapter locations and bookmarks are all
// compared against them. This test reimplements that conversion from the text prefix
// and checks the index against it on input that exercises the awkward cases.
func TestSplitParagraphsKeepsTheReferenceOffsets(t *testing.T) {
	cases := []string{
		"",
		"单行没有换行",
		"第一段\n第二段\n第三段",
		"第一段\n\n第二段\n   \n第三段\n",
		"  前导空格\n尾部空格  \n\n",
		"\n\n\n",
		"含表情 😀 的一段\n下一段 👨‍👩‍👧 组合\n",
		"CRLF 行\r\n第二行\r\n",
		"最后一行没有换行符",
	}
	for _, text := range cases {
		got := SplitParagraphs(text)
		want := referenceParagraphs(text)
		if len(got) != len(want) {
			t.Fatalf("%q: %d paragraphs, want %d", text, len(got), len(want))
		}
		for i := range want {
			if got[i].Text != want[i].Text || got[i].UTF16 != want[i].UTF16 {
				t.Fatalf("%q paragraph %d = %+v, want %+v", text, i, got[i], want[i])
			}
		}
	}
}

// referenceParagraphs is the calculation SplitParagraphs used before it accumulated the
// offset: convert the whole prefix on every line.
func referenceParagraphs(text string) []Paragraph {
	if text == "" {
		return []Paragraph{}
	}
	paragraphs := make([]Paragraph, 0)
	for start := 0; start < len(text); {
		lineEnd := indexByte(text[start:], '\n')
		if lineEnd < 0 {
			lineEnd = len(text)
		} else {
			lineEnd += start
		}
		line := trimSpace(text[start:lineEnd])
		if line != "" {
			paragraphs = append(paragraphs, Paragraph{Text: line, UTF16: len(utf16.Encode([]rune(text[:start])))})
		}
		if lineEnd >= len(text) {
			break
		}
		start = lineEnd + 1
	}
	return paragraphs
}

func indexByte(text string, b byte) int {
	for i := 0; i < len(text); i++ {
		if text[i] == b {
			return i
		}
	}
	return -1
}

func trimSpace(text string) string {
	start, end := 0, len(text)
	for start < end && isSpace(text[start]) {
		start++
	}
	for end > start && isSpace(text[end-1]) {
		end--
	}
	return text[start:end]
}

func isSpace(b byte) bool {
	switch b {
	case ' ', '\t', '\n', '\v', '\f', '\r':
		return true
	}
	return false
}

// UTF16Length counts a surrogate pair as two units, which is the whole reason the
// offset is measured in UTF-16 rather than runes.
func TestUTF16LengthCountsSurrogatePairs(t *testing.T) {
	cases := map[string]int{
		"":         0,
		"abc":      3,
		"雨":        1,
		"😀":        2,
		"a😀b":      4,
		"👨‍👩‍👧":    8,
		"\xff\xfe": 2,
	}
	for text, want := range cases {
		if got := UTF16Length(text); got != want {
			t.Fatalf("UTF16Length(%q) = %d, want %d", text, got, want)
		}
	}
}
