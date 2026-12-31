package models

import (
	"cmp"
	"slices"
	"strings"
	"unicode/utf8"
)

// BodyParagraphFormat identifies the stored manuscript convention: non-empty
// lines are paragraphs separated by one LF, and typography owns the gap.
const BodyParagraphFormat = 1

var newlineReplacer = strings.NewReplacer(
	"\r\n", "\n",
	"\r", "\n",
	"\u2028", "\n",
	"\u2029", "\n",
)

// NormalizeNewlines converts every line separator accepted by the plain-text
// editor to LF without changing any other character.
func NormalizeNewlines(text string) string {
	return newlineReplacer.Replace(text)
}

// BodyText is a manuscript normalized to one newline per paragraph. Its spans
// map raw UTF-16 offsets into the normalized text so anchors, chapters,
// bookmarks and append receipts survive legacy blank-line migration.
type BodyText struct {
	Text        string
	spans       []bodyTextSpan
	rawUnits    int
	outputUnits int
}

type bodyTextSpan struct {
	rawStart int
	rawEnd   int
	outStart int
	outEnd   int
}

type bodyParagraph struct {
	text     string
	units    int
	rawStart int
	rawEnd   int
}

// NormalizeBody converts text to the canonical body form: blank and
// whitespace-only lines are removed, exactly one newline separates paragraphs,
// and a final newline is kept once so editing can start the next paragraph.
func NormalizeBody(text string) BodyText {
	normalized := NormalizeNewlines(text)
	paragraphs, rawUnits := bodyParagraphs(normalized)
	if len(paragraphs) == 0 {
		return BodyText{}
	}

	keepTrailingNewline := strings.HasSuffix(normalized, "\n")
	var out strings.Builder
	out.Grow(len(normalized))
	spans := make([]bodyTextSpan, 0, len(paragraphs))
	outUnits := 0
	for i, paragraph := range paragraphs {
		outStart := outUnits
		out.WriteString(paragraph.text)
		outUnits += paragraph.units

		rawEnd := paragraph.rawEnd
		if i < len(paragraphs)-1 || keepTrailingNewline {
			out.WriteByte('\n')
			outUnits++
			rawEnd++
		}
		spans = append(spans, bodyTextSpan{
			rawStart: paragraph.rawStart,
			rawEnd:   rawEnd,
			outStart: outStart,
			outEnd:   outUnits,
		})
	}
	return BodyText{
		Text:        out.String(),
		spans:       spans,
		rawUnits:    rawUnits,
		outputUnits: outUnits,
	}
}

func bodyParagraphs(text string) ([]bodyParagraph, int) {
	paragraphs := make([]bodyParagraph, 0, strings.Count(text, "\n")+1)
	rawOffset := 0
	for line := range strings.Lines(text) {
		content, hasNewline := strings.CutSuffix(line, "\n")
		units := UTF16Length(line)
		if hasNewline {
			units--
		}
		if strings.TrimSpace(content) != "" {
			paragraphs = append(paragraphs, bodyParagraph{
				text:     content,
				units:    units,
				rawStart: rawOffset,
				rawEnd:   rawOffset + units,
			})
		}
		rawOffset += units
		if hasNewline {
			rawOffset++
		}
	}
	return paragraphs, rawOffset
}

// NormalizeBodyFragment prepares inserted text for the body convention. It
// keeps one leading newline for boundary insertions and one trailing newline
// so an insertion can end at the start of the next paragraph, while removing
// every blank line inside the fragment.
func NormalizeBodyFragment(text string) string {
	normalized := NormalizeNewlines(text)
	if normalized == "" {
		return ""
	}
	if strings.TrimSpace(normalized) == "" {
		if strings.ContainsRune(normalized, '\n') {
			return "\n"
		}
		return normalized
	}

	body := NormalizeBody(normalized).Text
	if strings.HasPrefix(normalized, "\n") && body != "" {
		return "\n" + body
	}
	return body
}

// MapUTF16 maps a raw UTF-16 offset into the normalized text. Offsets inside
// removed blank lines snap to the next paragraph; offsets at or past the end
// clamp to the normalized length.
func (b BodyText) MapUTF16(offset int) int {
	if offset <= 0 || len(b.spans) == 0 {
		return 0
	}
	if offset >= b.rawUnits {
		return b.outputUnits
	}
	index, found := slices.BinarySearchFunc(b.spans, offset, func(span bodyTextSpan, target int) int {
		return cmp.Compare(span.rawEnd, target)
	})
	if index == len(b.spans) {
		return b.outputUnits
	}
	span := b.spans[index]
	if found {
		return span.outEnd
	}
	if offset < span.rawStart {
		return span.outStart
	}
	return span.outStart + offset - span.rawStart
}

// UTF16Len is the number of UTF-16 units in the normalized text.
func (b BodyText) UTF16Len() int {
	return b.outputUnits
}

// RuneLen is the number of UTF-8 runes in the normalized text.
func (b BodyText) RuneLen() int {
	return utf8.RuneCountInString(b.Text)
}
