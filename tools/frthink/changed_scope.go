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
	reverseDeps := reversePackageDependencies(imports)
	affected := reachablePackages(seedSet, reverseDeps)
	return slices.Sorted(maps.Keys(affected)), nil
}

func reversePackageDependencies(imports map[string][]string) map[string][]string {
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
	return reverseDeps
}

func reachablePackages(seeds map[string]bool, reverseDeps map[string][]string) map[string]bool {
	affected := maps.Clone(seeds)
	queue := slices.Sorted(maps.Keys(seeds))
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
	return affected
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
	state := changedPathState{project: p, packages: make(map[string]bool)}
	for _, rel := range paths {
		state.visit(rel)
	}
	return state.scope()
}

type changedPathState struct {
	project       project
	goFiles       []string
	packages      map[string]bool
	uiTouched     bool
	configTouched bool
}

func (s *changedPathState) visit(rel string) {
	if configFiles[rel] {
		s.configTouched = true
		s.uiTouched = true
	}
	if !strings.HasSuffix(rel, ".go") {
		return
	}
	if _, err := os.Stat(s.project.join(filepath.FromSlash(rel))); err == nil {
		s.goFiles = append(s.goFiles, rel)
	}
	pkg := pkgSpecForRel(rel)
	if directoryHasGoFiles(changedPackageDir(s.project, pkg)) {
		s.packages[pkg] = true
	}
	if pkg == "." || matchesUIPrefix(rel) {
		s.uiTouched = true
	}
}

func changedPackageDir(p project, pkg string) string {
	if pkg == "." {
		return p.root
	}
	return p.join(filepath.FromSlash(strings.TrimPrefix(pkg, "./")))
}

func (s *changedPathState) scope() (changedScope, error) {
	var changedPackages, buildPackages []string
	if s.configTouched {
		changedPackages = []string{"./..."}
		buildPackages = []string{"./..."}
	} else {
		changedPackages = slices.Sorted(maps.Keys(s.packages))
		var err error
		buildPackages, err = expandDependentPackages(s.project, changedPackages)
		if err != nil {
			return changedScope{}, err
		}
		if packagesTouchUI(buildPackages) {
			s.uiTouched = true
		}
	}
	slices.Sort(s.goFiles)
	return changedScope{
		goFiles:       s.goFiles,
		goPackages:    changedPackages,
		buildPackages: buildPackages,
		uiTouched:     s.uiTouched,
		configTouched: s.configTouched,
	}, nil
}

func packagesTouchUI(packages []string) bool {
	for _, pkg := range packages {
		if pkg == "." || matchesUIPrefix(strings.TrimPrefix(pkg, "./")) {
			return true
		}
	}
	return false
}

func matchesUIPrefix(rel string) bool {
	for _, prefix := range uiPrefixes {
		if strings.HasPrefix(rel, prefix) {
			return true
		}
	}
	return false
}
