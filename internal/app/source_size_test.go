package app

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// sourceLineLimit is the size a file may reach before it gets split. A file
// that has to be scrolled in pieces hides its own duplication, which is how the
// previous round left three files over the line while the documents said they
// were under it.
const sourceLineLimit = 500

// TestSourceFilesStayUnderFiveHundredLines walks the repository from the app
// package and fails on a production file that grew past the limit. It counts
// every line, because the rule is about how much a reader holds at once.
func TestSourceFilesStayUnderFiveHundredLines(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	skip := map[string]bool{"third_party": true, "dist": true, "tmp": true, "assets": true, ".git": true}
	oversized := make([]string, 0)
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if skip[entry.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		source, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		lines := strings.Count(string(source), "\n")
		if lines > sourceLineLimit {
			relative, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			oversized = append(oversized, relative+" ("+strconv.Itoa(lines)+")")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(oversized)
	if len(oversized) > 0 {
		t.Fatalf("split these files: %s", strings.Join(oversized, ", "))
	}
}
