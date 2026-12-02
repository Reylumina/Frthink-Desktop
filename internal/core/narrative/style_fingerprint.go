package narrative

import (
	"math"
	"strconv"
	"strings"
)

// StyleFingerprint is the five-dimensional linguistic summary used by style
// exemplar selection. The fields map to the iOS StyleDistiller fingerprint.
type StyleFingerprint struct {
	AverageSentenceLength  float64
	ShortSentenceRatio     float64
	DialogueRatio          float64
	AverageParagraphLength float64
}

// SummaryLine renders the same compact Chinese description as iOS. Both halves
// round away from zero, as Swift's rounded() does, so a ratio sitting exactly on
// a half percent reads the same on either client.
func (f StyleFingerprint) SummaryLine() string {
	return "句均 " + formatFloat(f.AverageSentenceLength, 1) +
		" 字｜短句(≤10字)占比 " + strconv.Itoa(int(math.Round(f.ShortSentenceRatio*100))) +
		"%｜对白占比 " + strconv.Itoa(int(math.Round(f.DialogueRatio*100))) +
		"%｜段均 " + strconv.Itoa(int(math.Round(f.AverageParagraphLength))) + " 字"
}

func formatFloat(value float64, digits int) string {
	return strconv.FormatFloat(value, 'f', digits, 64)
}

// AnalyzeStyleFingerprint measures sentence length, short sentences, dialog
// coverage and paragraph length over non-empty lines.
func AnalyzeStyleFingerprint(text string) StyleFingerprint {
	paragraphs := make([]string, 0)
	for _, raw := range strings.Split(text, "\n") {
		paragraph := strings.TrimSpace(raw)
		if paragraph != "" {
			paragraphs = append(paragraphs, paragraph)
		}
	}
	if len(paragraphs) == 0 {
		return StyleFingerprint{}
	}
	sentenceLengths := make([]int, 0)
	totalChars := 0
	dialogueChars := 0
	inQuote := false
	for _, paragraph := range paragraphs {
		runes := []rune(paragraph)
		totalChars += len(runes)
		for _, r := range runes {
			switch r {
			case '“', '「':
				inQuote = true
			case '”', '」':
				inQuote = false
			default:
				if inQuote {
					dialogueChars++
				}
			}
		}
		for _, sentence := range strings.FieldsFunc(paragraph, func(r rune) bool {
			return strings.ContainsRune("。！？!?；;", r)
		}) {
			if clean := strings.TrimSpace(sentence); clean != "" {
				sentenceLengths = append(sentenceLengths, len([]rune(clean)))
			}
		}
	}
	sentenceCount := max(1, len(sentenceLengths))
	sum := 0
	shortCount := 0
	for _, length := range sentenceLengths {
		sum += length
		if length <= 10 {
			shortCount++
		}
	}
	fingerprint := StyleFingerprint{
		AverageSentenceLength:  float64(sum) / float64(sentenceCount),
		AverageParagraphLength: float64(totalChars) / float64(len(paragraphs)),
	}
	fingerprint.ShortSentenceRatio = float64(shortCount) / float64(sentenceCount)
	if totalChars > 0 {
		fingerprint.DialogueRatio = float64(dialogueChars) / float64(totalChars)
	}
	return fingerprint
}
