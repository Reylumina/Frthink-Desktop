package app

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The type scale is 12, 13, 14, 16, 20 and 28. Six steps cover the product,
// and no UI text sits below the 12 pt caption floor. A literal size outside it
// is how a page drifts away from the scale one line at a time, so this walks
// the package source and fails on any literal that is not on the ladder; named
// sizes and computed ones are what the pages are meant to use.
func TestFontSizesStayOnTheTypeScale(t *testing.T) {
	allowed := map[string]bool{"12": true, "13": true, "14": true, "16": true, "20": true, "28": true}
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
		for _, call := range fontSizeLiterals(string(source)) {
			if !allowed[call] {
				offenders = append(offenders, name+" FontSize("+call+")")
			}
		}
	}
	if len(offenders) > 0 {
		t.Fatalf("font sizes off the type scale: %s", strings.Join(offenders, ", "))
	}
}

// fontSizeLiterals returns the literal arguments of FontSize calls. A chained call split
// across lines is joined first, the same way the spacing check does it.
func fontSizeLiterals(source string) []string {
	text := joinChainedCalls(source)
	values := make([]string, 0)
	for _, call := range strings.Split(text, ".FontSize(") {
		end := strings.IndexByte(call, ')')
		if end < 0 {
			continue
		}
		argument := strings.TrimSpace(call[:end])
		if _, err := strconv.Atoi(argument); err == nil {
			values = append(values, argument)
		}
	}
	return values
}
