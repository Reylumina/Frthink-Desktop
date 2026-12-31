package app

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// transitionArg matches the argument of a Transition call, whatever it names; an
// inline animation literal is as much a page's own invention as a stray duration.
var transitionArg = regexp.MustCompile(`\bTransition\(([^()]*)\)`)

// TestMotionComesFromTheTokens walks the package and fails on a duration written
// where a page builds a control, and on a Transition that names something other
// than the shared animations. Both are the same rule the palette and the type
// scale follow: a page composes tokens, it does not invent them.
func TestMotionComesFromTheTokens(t *testing.T) {
	allowed := map[string]bool{
		"motionHover": true, "motionPress": true, "motionSurface": true,
		"motionSwitch": true, "motionOverlay": true, "motionTabSwap": true,
		"motionCollapse": true, "springSheet": true,
		"springPage": true, "railAnchorMotion": true,
	}
	durationFree := map[string]bool{"tokens.go": true, "settings_save.go": true, "generation_stats.go": true}
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	problems := make([]string, 0)
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		source, err := os.ReadFile(filepath.Join(".", name))
		if err != nil {
			t.Fatal(err)
		}
		text := string(source)
		if !durationFree[name] && strings.Contains(text, "time.Millisecond") {
			problems = append(problems, name+" writes a duration")
		}
		for _, match := range transitionArg.FindAllStringSubmatch(text, -1) {
			arg := match[1]
			if allowed[arg] {
				continue
			}
			// A composite transition is allowed when the motion inside it is one of
			// the shared animations; it must not bring a duration of its own.
			named := false
			for name := range allowed {
				if strings.Contains(arg, name) {
					named = true
					break
				}
			}
			if named && !strings.Contains(arg, "time.Millisecond") {
				continue
			}
			problems = append(problems, name+" transitions with "+strings.TrimSpace(arg))
		}
	}
	if len(problems) > 0 {
		t.Fatalf("motion outside the tokens: %s", strings.Join(problems, "; "))
	}
}
