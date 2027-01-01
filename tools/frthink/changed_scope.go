package main

import (
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"frthink/internal/archcheck"
)

var configFiles = map[string]bool{
	"go.mod":        true,
	"go.sum":        true,
	".golangci.yml": true,
	"mygo.json":     true,
}

var uiPrefixes = []string{
	"internal/app/",
	"internal/kit/",
	"internal/design/",
	"internal/filedialog/",
	"internal/installer/",
}

type changedScope struct {
	goFiles       []string
	goPackages    []string
	buildPackages []string
	uiTouched     bool
	configTouched bool
}

func (s changedScope) hasGoChanges() bool {
	return len(s.goFiles) > 0 || s.configTouched
}

func gitChangedPaths(p project) ([]string, bool) {
	code, text, err := captureCombined([]string{"git", "status", "--porcelain", "-uall"}, p.root, nil)
	if err != nil || code != 0 {
		return nil, false
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	var paths []string
	for rawLine := range strings.SplitSeq(text, "\n") {
		if len(rawLine) < 4 {
			continue
		}
		entry := strings.TrimSpace(rawLine[3:])
		if strings.Contains(entry, " -> ") {
			_, after, _ := strings.Cut(entry, " -> ")
			entry = strings.TrimSpace(after)
		}
		entry = strings.Trim(entry, `"`)
		entry = strings.ReplaceAll(entry, `\`, "/")
		if entry != "" {
			paths = append(paths, entry)
		}
	}
	return paths, true
}

func pkgSpecForRel(rel string) string {
	parent := path.Dir(rel)
	if parent == "." || parent == "" {
		return "."
	}
	return "./" + parent
}

func expandDependentPackages(p project, seeds []string) ([]string, error) {
	seedSet := make(map[string]bool, len(seeds))
	for _, seed := range seeds {
		seedSet[seed] = true
	}
	if len(seedSet) == 0 {
		return nil, nil
	}
	if seedSet["./..."] {
		return []string{"./..."}, nil
	}
	imports, err := archcheck.Imports(p.root)
	if err != nil {
		return nil, err
	}
	reverseDeps := make(map[string][]string)
	for rel, fileImports := range imports {
		pkg := pkgSpecForRel(rel)
		for _, imp := range fileImports {
			if !strings.HasPrefix(imp, "frthink/") {
				continue
			}
			depPkg := "./" + strings.TrimPrefix(imp, "frthink/")
			reverseDeps[depPkg] = append(reverseDeps[depPkg], pkg)
		}
	}
	affected := make(map[string]bool, len(seedSet))
	var queue []string
	for seed := range seedSet {
		affected[seed] = true
		queue = append(queue, seed)
	}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		for _, caller := range reverseDeps[current] {
			if affected[caller] {
				continue
			}
			affected[caller] = true
			queue = append(queue, caller)
		}
	}
	out := make([]string, 0, len(affected))
	for item := range affected {
		out = append(out, item)
	}
	slices.Sort(out)
	return out, nil
}

func directoryHasGoFiles(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".go") {
			return true
		}
	}
	return false
}

func detectChangedScope(p project) (changedScope, error) {
	paths, ok := gitChangedPaths(p)
	if !ok {
		return changedScope{
			goPackages:    []string{"./..."},
			buildPackages: []string{"./..."},
			uiTouched:     true,
			configTouched: true,
		}, nil
	}
	var goFiles []string
	packages := make(map[string]bool)
	var uiTouched, configTouched bool
	for _, rel := range paths {
		if configFiles[rel] {
			configTouched = true
			uiTouched = true
		}
		if !strings.HasSuffix(rel, ".go") {
			continue
		}
		full := p.join(filepath.FromSlash(rel))
		if _, err := os.Stat(full); err == nil {
			goFiles = append(goFiles, rel)
		}
		pkg := pkgSpecForRel(rel)
		var pkgDir string
		if pkg == "." {
			pkgDir = p.root
		} else {
			pkgDir = p.join(filepath.FromSlash(strings.TrimPrefix(pkg, "./")))
		}
		if directoryHasGoFiles(pkgDir) {
			packages[pkg] = true
		}
		if pkg == "." || matchesUIPrefix(rel) {
			uiTouched = true
		}
	}

	var changedPackages, buildPackages []string
	if configTouched {
		changedPackages = []string{"./..."}
		buildPackages = []string{"./..."}
	} else {
		changedPackages = slices.Sorted(maps.Keys(packages))
		var err error
		buildPackages, err = expandDependentPackages(p, changedPackages)
		if err != nil {
			return changedScope{}, err
		}
		for _, pkg := range buildPackages {
			if pkg == "." || matchesUIPrefix(strings.TrimPrefix(pkg, "./")) {
				uiTouched = true
				break
			}
		}
	}
	slices.Sort(goFiles)
	return changedScope{
		goFiles:       goFiles,
		goPackages:    changedPackages,
		buildPackages: buildPackages,
		uiTouched:     uiTouched,
		configTouched: configTouched,
	}, nil
}

func matchesUIPrefix(rel string) bool {
	for _, prefix := range uiPrefixes {
		if strings.HasPrefix(rel, prefix) {
			return true
		}
	}
	return false
}
