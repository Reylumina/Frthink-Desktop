package narrative

import (
	"encoding/json"
	"strings"
)

// ExtractFirstJSONObject returns the first balanced JSON object in a model
// reply, skipping prose or fenced examples that are not an object.
func ExtractFirstJSONObject(raw string) (string, bool) {
	searchFrom := 0
	for attempts := 0; attempts < 64; attempts++ {
		offset := strings.IndexByte(raw[searchFrom:], '{')
		if offset < 0 {
			return "", false
		}
		start := searchFrom + offset
		candidate, ok := balancedJSONSlice(raw, start)
		if ok {
			var object map[string]any
			if err := json.Unmarshal([]byte(candidate), &object); err == nil {
				return candidate, true
			}
		}
		searchFrom = start + 1
	}
	return "", false
}

func balancedJSONSlice(raw string, start int) (string, bool) {
	var expected []byte
	inString := false
	escaped := false
	for i := start; i < len(raw); i++ {
		character := raw[i]
		if inString {
			switch {
			case escaped:
				escaped = false
			case character == '\\':
				escaped = true
			case character == '"':
				inString = false
			}
			continue
		}
		switch character {
		case '"':
			inString = true
		case '{':
			expected = append(expected, '}')
		case '[':
			expected = append(expected, ']')
		case '}', ']':
			if len(expected) == 0 || expected[len(expected)-1] != character {
				return "", false
			}
			expected = expected[:len(expected)-1]
			if len(expected) == 0 {
				return raw[start : i+1], true
			}
		}
	}
	return "", false
}
