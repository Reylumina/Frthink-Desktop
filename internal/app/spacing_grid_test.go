package app

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The layout rhythm is a 4 DIP grid: every padding and gap of 4 or more is a
// multiple of 4, which is why the spacing ladder runs 4, 8, 12, 16, 20, 24, 32, 40,
// 48. Values of 1 to 3 stay allowed because they are hairlines and optical nudges
// between two text baselines, not rhythm. The check walks the package source so a
// literal that slips back in fails here rather than at review time.
func TestSpacingLiteralsStayOnTheGrid(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	offenders := make([]string, 0)
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		source, err := os.ReadFile(filepath.Join(".", name))
		if err != nil {
			t.Fatal(err)
		}
		for _, call := range spacingCalls(source) {
			for _, value := range call.values {
				if value >= 4 && value%4 != 0 {
					offenders = append(offenders, name+" "+call.method+"("+strconv.Itoa(value)+")")
				}
			}
		}
	}
	if len(offenders) > 0 {
		t.Fatalf("spacing off the 4 DIP grid: %s", strings.Join(offenders, ", "))
	}
}

type spacingCall struct {
	method string
	values []int
}

// joinChainedCalls removes the whitespace between a trailing dot and the call that
// continues the chain on the next line.
func joinChainedCalls(source string) string {
	var builder strings.Builder
	builder.Grow(len(source))
	for i := 0; i < len(source); i++ {
		if source[i] != '.' {
			builder.WriteByte(source[i])
			continue
		}
		builder.WriteByte('.')
		for i+1 < len(source) && (source[i+1] == ' ' || source[i+1] == '\t' || source[i+1] == '\n' || source[i+1] == '\r') {
			i++
		}
	}
	return builder.String()
}

// spacingCalls reads the literal arguments of Padding, Spacer and Gap without being
// confused by tokens or by numbers elsewhere on the line. A chained call split across
// lines, where the previous line ends with the dot, is joined first: without that the
// scanner would miss every literal written as `\t\tGap(10)` on its own line.
func spacingCalls(source []byte) []spacingCall {
	text := joinChainedCalls(string(source))
	calls := make([]spacingCall, 0)
	for _, method := range []string{"Padding", "Spacer", "Gap"} {
		needle := "." + method + "("
		offset := 0
		for {
			index := strings.Index(text[offset:], needle)
			if index < 0 {
				break
			}
			index += offset
			offset = index + len(needle)
			rest := text[offset:]
			end := strings.IndexByte(rest, ')')
			if end < 0 {
				break
			}
			args := rest[:end]
			if strings.TrimSpace(args) == "" {
				continue
			}
			values := make([]int, 0, 4)
			for _, part := range strings.Split(args, ",") {
				value, err := strconv.Atoi(strings.TrimSpace(part))
				if err != nil {
					continue
				}
				values = append(values, value)
			}
			if len(values) > 0 {
				calls = append(calls, spacingCall{method: method, values: values})
			}
		}
	}
	return calls
}
