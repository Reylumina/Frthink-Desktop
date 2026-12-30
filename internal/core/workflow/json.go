package workflow

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/url"
	"strings"

	"frthink/internal/core/prompts"
)

// StripJSONFence removes the Markdown code fence models put around JSON.
func StripJSONFence(raw string) string {
	raw = strings.TrimSpace(raw)
	raw, ok := strings.CutPrefix(raw, "```")
	if !ok {
		return raw
	}
	if newline := strings.IndexByte(raw, '\n'); newline >= 0 {
		raw = raw[newline+1:]
	} else {
		return ""
	}
	if end := strings.LastIndex(raw, "```"); end >= 0 {
		raw = raw[:end]
	}
	return strings.TrimSpace(raw)
}

// ExtractFirstJSONObject returns the first balanced JSON object in raw,
// ignoring braces inside strings, so prose or a fence around the reply does
// not break the scan.
func ExtractFirstJSONObject(raw string) (string, bool) {
	start := strings.IndexByte(raw, '{')
	if start < 0 {
		return "", false
	}
	depth := 0
	inString := false
	escaped := false
	for i := start; i < len(raw); i++ {
		ch := raw[i]
		if inString {
			switch {
			case escaped:
				escaped = false
			case ch == '\\':
				escaped = true
			case ch == '"':
				inString = false
			}
			continue
		}
		switch ch {
		case '"':
			inString = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return raw[start : i+1], true
			}
		}
	}
	return "", false
}

// IsNoAdditions reports whether text contains the model sentinel indicating
// that no new facts or rules should be added.
func IsNoAdditions(text string) bool {
	return strings.Contains(strings.ToUpper(text), prompts.NoAdditionsMarker)
}

// SHA256Hex hashes text without copying it into a byte slice first.
func SHA256Hex(text string) string {
	digest := sha256.New()
	_, _ = io.WriteString(digest, text)
	var sum [sha256.Size]byte
	digest.Sum(sum[:0])
	var out [sha256.Size * 2]byte
	hex.Encode(out[:], sum[:])
	return string(out[:])
}

// IsLoopbackBaseURL reports whether raw points to the local machine, where
// providers commonly accept requests without an API key.
func IsLoopbackBaseURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "127.0.0.1" || host == "localhost" || host == "::1"
}
