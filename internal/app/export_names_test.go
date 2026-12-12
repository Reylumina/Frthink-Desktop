package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExportNamesCarryStampAndExtension(t *testing.T) {
	project := projectExportName("测试/书", "json")
	if strings.Contains(project, "/") || !strings.HasPrefix(project, "Frthink-测试-书-") {
		t.Fatalf("project export name = %q", project)
	}
	if !strings.HasSuffix(project, ".json") || !strings.Contains(project, "-20") {
		t.Fatalf("project export name = %q", project)
	}
	if got := exportName("书", "20261211-1530", "json"); got != "Frthink-书-20261211-1530.json" {
		t.Fatalf("exportName = %q", got)
	}
}

// Two books with the same title never overwrite each other in a batch export.
func TestUniqueExportPathAppendsANumber(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "书.json")
	if err := os.WriteFile(first, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	second := uniqueExportPath(dir, "书.json")
	if second != filepath.Join(dir, "书-2.json") {
		t.Fatalf("second path = %q", second)
	}
	if err := os.WriteFile(second, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if third := uniqueExportPath(dir, "书.json"); third != filepath.Join(dir, "书-3.json") {
		t.Fatalf("third path = %q", third)
	}
}
