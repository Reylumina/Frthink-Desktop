package models

import (
	"regexp"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

const (
	chNum      = `[零〇一二三四五六七八九十百千万亿两0-9０１２３４５６７８９]+`
	chUnit     = `[章节回卷部篇集幕]`
	chTitleSep = `[ \t\x{3000}:：、.．·\-—]+`
	chTitle    = `\S[^，,。！？!?；;]{0,48}`
)

// Chapter heading patterns aligned with Android v0.8.405 (spec/04-prompts.md §12 P62).
var (
	chapterPatternCN = regexp.MustCompile(
		`^(?:` +
			`第` + chNum + chUnit + `(?:` + chTitleSep + chTitle + `)?|` +
			`(?:序章|楔子|引子|尾声|后记|终章)(?:` + chTitleSep + chTitle + `)?|` +
			`番外(?:篇)?(?:` + chNum + `)?(?:` + chTitleSep + chTitle + `)?` +
			`)$`,
	)
	chapterPatternEN = regexp.MustCompile(
		`(?i)^(?:` +
			`chapter[ \t]+(?:\d+|[ivxlcdm]+|(?:one|two|three|four|five|six|seven|eight|nine|ten|eleven|twelve|thirteen|fourteen|fifteen|sixteen|seventeen|eighteen|nineteen|twenty|thirty|forty|fifty|sixty|seventy|eighty|ninety|hundred|thousand))(?:[ \t:：.\-—]+\S[^.!?;]{0,72})?|` +
			`(?:prologue|epilogue)(?:[ \t:：.\-—]+\S[^.!?;]{0,72})?` +
			`)$`,
	)
	chapterPatternMD = regexp.MustCompile(`^(#{1,6})[ \t]+(.+?)(?:[ \t]+#+)?[ \t]*$`)
)

// IsChapterHeading reports whether line is a chapter-title line. Both the
// scanner and the writer use the same rule, so the contents rail and the
// manuscript agree on what a heading is.
func IsChapterHeading(line string) bool {
	line = strings.TrimSpace(line)
	if line == "" || utf8.RuneCountInString(line) > 80 {
		return false
	}
	return chapterPatternCN.MatchString(line) ||
		chapterPatternEN.MatchString(line) ||
		chapterPatternMD.MatchString(line)
}

// forEachLine visits every trimmed non-empty line in text along with the
// UTF-16 offset of the raw line start (including indentation).
func forEachLine(text string, fn func(line string, utf16Offset int)) {
	offset := 0
	for line := range strings.Lines(text) {
		content, _ := strings.CutSuffix(line, "\n")
		if trimmed := strings.TrimSpace(content); trimmed != "" {
			fn(trimmed, offset)
		}
		offset += UTF16Length(line)
	}
}

// ScanChapters returns the headings of a manuscript with UTF-16 offsets.
// The offset points at the start of the raw line, including indentation.
func ScanChapters(text string) []Chapter {
	if text == "" {
		return []Chapter{}
	}
	chapters := make([]Chapter, 0)
	forEachLine(text, func(line string, offset int) {
		if IsChapterHeading(line) {
			chapters = append(chapters, Chapter{
				ID:       NewID(),
				Title:    line,
				Location: offset,
			})
		}
	})
	return chapters
}

// Paragraph is one non-empty manuscript line and its UTF-16 offset.
type Paragraph struct {
	Text  string
	UTF16 int
}

// SplitParagraphs turns stored or legacy manuscript text into reader rows. Blank
// lines are ignored; each remaining line keeps its own row so a 500k-character
// book can be virtualized by ui.List.
func SplitParagraphs(text string) []Paragraph {
	if text == "" {
		return []Paragraph{}
	}
	paragraphs := make([]Paragraph, 0, strings.Count(text, "\n")+1)
	forEachLine(text, func(line string, offset int) {
		paragraphs = append(paragraphs, Paragraph{
			Text:  line,
			UTF16: offset,
		})
	})
	return paragraphs
}

// UTF16Length counts UTF-16 code units, matching the offsets stored by the
// Android client. It counts in place without allocating.
func UTF16Length(text string) int {
	units := 0
	for _, r := range text {
		units += utf16.RuneLen(r)
	}
	return units
}
