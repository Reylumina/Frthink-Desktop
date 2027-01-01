package archcheck

import (
	"slices"
	"strings"
)

type boundaryRule struct {
	name            string
	label           string
	roots           []string
	directOnly      bool
	subpackagesOnly bool
	denyExact       map[string]bool
	denyPrefixes    []string
}

func (r boundaryRule) denies(imp string) bool {
	if r.denyExact[imp] {
		return true
	}
	for _, prefix := range r.denyPrefixes {
		if imp == prefix || strings.HasPrefix(imp, prefix+"/") {
			return true
		}
	}
	return false
}

func (r boundaryRule) matches(rel string) bool {
	for _, root := range r.roots {
		if rel == root || !strings.HasPrefix(rel, root+"/") {
			continue
		}
		rest := strings.TrimPrefix(rel, root+"/")
		if r.subpackagesOnly {
			if strings.Contains(rest, "/") {
				return true
			}
			continue
		}
		if r.directOnly {
			if !strings.Contains(rest, "/") {
				return true
			}
			continue
		}
		return true
	}
	return false
}

var boundaryRules = []boundaryRule{
	{
		name:  "core-no-ui",
		label: "core/engine package",
		roots: []string{"internal/core", "internal/engine"},
		denyPrefixes: []string{
			"github.com/egoist/mygo",
			"frthink/internal/app",
			"frthink/internal/kit",
			"frthink/internal/design",
			"frthink/internal/filedialog",
		},
	},
	{
		name:       "app-no-direct-core-io",
		label:      "app package",
		roots:      []string{"internal/app"},
		directOnly: true,
		denyPrefixes: []string{
			"frthink/internal/core/llm",
			"frthink/internal/core/pccore",
			"frthink/internal/core/archive",
			"frthink/internal/core/backup",
			"frthink/internal/core/store",
		},
	},
	{
		name:            "subviews-pure",
		label:           "view subpackage",
		roots:           []string{"internal/app"},
		subpackagesOnly: true,
		denyExact:       map[string]bool{"frthink/internal/app": true},
		denyPrefixes: []string{
			"frthink/internal/core/llm",
			"frthink/internal/core/store",
			"frthink/internal/core/pccore",
			"frthink/internal/core/archive",
			"frthink/internal/core/backup",
		},
	},
	{
		name:  "kit-design-pure",
		label: "shared UI layer",
		roots: []string{"internal/kit", "internal/design"},
		denyPrefixes: []string{
			"frthink/internal/app",
			"frthink/internal/core/llm",
			"frthink/internal/core/store",
			"frthink/internal/core/pccore",
			"frthink/internal/core/archive",
			"frthink/internal/core/backup",
			"frthink/internal/core/prompts",
		},
	},
}

func checkBoundaries(imports map[string][]string) []string {
	var errors []string
	files := make([]string, 0, len(imports))
	for file := range imports {
		files = append(files, file)
	}
	slices.Sort(files)

	for _, rule := range boundaryRules {
		for _, file := range files {
			if !rule.matches(file) {
				continue
			}
			for _, imp := range imports[file] {
				if rule.denies(imp) {
					errors = append(errors, file+": "+rule.label+" must not import "+imp)
				}
			}
		}
	}
	return errors
}
