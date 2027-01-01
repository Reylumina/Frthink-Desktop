package distill

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"frthink/internal/textutil"
)

// WorkspaceProtocolV1 is the v0.8.405 PC Core heavy distillation workspace protocol.
const WorkspaceProtocolV1 = "distill-edit-v1"

// HeavyVolumeMark records one detected volume heading and its starting code point.
type HeavyVolumeMark struct {
	StartCP int    `json:"startCp"`
	Title   string `json:"title"`
}

var (
	reVolChinese = regexp.MustCompile(`^第[零〇一二三四五六七八九十百千万亿两0-9０１２３４５６７８９]+卷(?:[ \t\x{3000}:：、.．·\-—]+\S.*)?$`)
	reVolShort   = regexp.MustCompile(`^卷[零〇一二三四五六七八九十百千万亿两0-9０１２３４５６７８９]+(?:[ \t\x{3000}:：、.．·\-—]+\S.*)?$`)
	reVolEnglish = regexp.MustCompile(`(?i)^(?:volume|book)[ \t]+\S.*$`)
)

// DetectVolumes scans body line-by-line for Chinese and English volume headings
// (e.g. "第一卷 起风", "卷一", "Volume 1", "Book II").
func DetectVolumes(body string) []HeavyVolumeMark {
	var marks []HeavyVolumeMark
	cp := 0
	for line := range strings.SplitSeq(body, "\n") {
		trimmed := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "#"))
		trimmed = strings.TrimSpace(trimmed)
		if trimmed != "" && utf8.RuneCountInString(trimmed) <= 80 {
			if reVolChinese.MatchString(trimmed) || reVolShort.MatchString(trimmed) || reVolEnglish.MatchString(trimmed) {
				marks = append(marks, HeavyVolumeMark{
					StartCP: cp,
					Title:   trimmed,
				})
			}
		}
		cp += utf8.RuneCountInString(line) + 1
	}
	return marks
}

// BuildHeavyPrompt appends the v0.8.405 heavy distillation instruction blocks
// (first 4000 runes without trimming when non-blank) to body.
func BuildHeavyPrompt(body, distillInstruction, globalPersona string) string {
	var b strings.Builder
	b.WriteString(body)
	if strings.TrimSpace(distillInstruction) != "" {
		b.WriteString("\n【本书蒸馏指令】\n")
		b.WriteString(textutil.HeadRunes(distillInstruction, MaxInstructionRunes))
		b.WriteString("\n")
	}
	if strings.TrimSpace(globalPersona) != "" {
		b.WriteString("\n【全局人设与分析视角】\n")
		b.WriteString(textutil.HeadRunes(globalPersona, MaxInstructionRunes))
		b.WriteString("\n")
	}
	return b.String()
}
