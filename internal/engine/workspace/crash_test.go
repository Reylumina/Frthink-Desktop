package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteCrashReport(t *testing.T) {
	root := t.TempDir()
	stack := []byte("goroutine 1 [running]:\nmain.main()\n\tmain.go:10")
	if err := WriteCrashReport(root, "boom: nil pointer", stack); err != nil {
		t.Fatalf("WriteCrashReport failed: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(root, CrashReportFile))
	if err != nil {
		t.Fatalf("read crash report: %v", err)
	}
	content := string(data)
	for _, want := range []string{"timestamp:", "panic: boom: nil pointer", "stack:", "goroutine 1 [running]:"} {
		if !strings.Contains(content, want) {
			t.Fatalf("crash report missing %q:\n%s", want, content)
		}
	}
}

func TestWriteCrashReportEmptyRoot(t *testing.T) {
	if err := WriteCrashReport("  ", "oops", nil); err == nil {
		t.Fatal("expected error for empty root")
	}
}
