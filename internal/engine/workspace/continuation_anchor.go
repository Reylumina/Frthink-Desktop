package workspace

import (
	"crypto/sha256"
	"encoding/hex"
	"unicode/utf16"

	"frthink/internal/core/models"
)

// ResolveContinuationAnchor maps an absolute UTF-16 manuscript anchor to the
// current manuscript window's rune offsets. An anchor outside the loaded window
// reports invisible rather than clamping onto the wrong paragraph.
func ResolveContinuationAnchor(visibleText string, windowStartUTF16, anchorUTF16 int) (runeOffset int, visible bool) {
	relative := anchorUTF16 - windowStartUTF16
	if relative < 0 || relative > models.UTF16Length(visibleText) {
		return 0, false
	}
	return RuneOffsetForUTF16(visibleText, relative), true
}

// AnchorPrefixHash returns the SHA-256 hex digest of the manuscript prefix up
// to the continuation anchor.
func AnchorPrefixHash(prefix string) string {
	sum := sha256.Sum256([]byte(prefix))
	return hex.EncodeToString(sum[:])
}

// UTF16Prefix returns the leading substring of text covering at most units
// UTF-16 code units, flooring inside a surrogate pair.
func UTF16Prefix(text string, units int) string {
	if units <= 0 || text == "" {
		return ""
	}
	cut := byteOffsetForUTF16(text, units)
	if cut >= len(text) {
		return text
	}
	return text[:cut]
}

// RuneOffsetForUTF16 converts a UTF-16 offset to a rune offset, flooring
// inside a surrogate pair.
func RuneOffsetForUTF16(text string, units int) int {
	if units <= 0 {
		return 0
	}
	used, runes := 0, 0
	for _, r := range text {
		if used >= units {
			return runes
		}
		width := utf16.RuneLen(r)
		if used+width > units {
			return runes
		}
		used += width
		runes++
	}
	return runes
}

func byteOffsetForUTF16(text string, units int) int {
	if units <= 0 {
		return 0
	}
	used := 0
	for offset, r := range text {
		if used >= units {
			return offset
		}
		width := utf16.RuneLen(r)
		if used+width > units {
			return offset
		}
		used += width
	}
	return len(text)
}
