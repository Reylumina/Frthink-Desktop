package app

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Every line height comes from the type scale, so a page cannot quietly pick its own
// leading and drift away from the body band the reader uses.
func TestLineHeightsComeFromTheScale(t *testing.T) {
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
		for _, call := range lineHeightLiterals(string(source)) {
			offenders = append(offenders, name+" LineHeight("+call+")")
		}
	}
	if len(offenders) > 0 {
		t.Fatalf("literal line heights, use the type scale instead: %s", strings.Join(offenders, ", "))
	}
}

// lineHeightLiterals returns the literal arguments of LineHeight calls, with chained calls
// joined first so a call written on its own line is seen.
func lineHeightLiterals(source string) []string {
	text := joinChainedCalls(source)
	values := make([]string, 0)
	for _, call := range strings.Split(text, ".LineHeight(") {
		end := strings.IndexByte(call, ')')
		if end < 0 {
			continue
		}
		argument := strings.TrimSpace(call[:end])
		if _, err := strconv.ParseFloat(argument, 64); err == nil {
			values = append(values, argument)
		}
	}
	return values
}
