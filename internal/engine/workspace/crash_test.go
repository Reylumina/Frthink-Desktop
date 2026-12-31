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

func TestServiceReadAndClearCrashReport(t *testing.T) {
	svc, st := newTestService(t)

	got, err := svc.ReadCrashReport()
	if err != nil || got != "" {
		t.Fatalf("absent ReadCrashReport = (%q, %v), want (\"\", nil)", got, err)
	}
	if err := svc.ClearCrashReport(); err != nil {
		t.Fatalf("absent ClearCrashReport = %v, want nil", err)
	}

	if err := WriteCrashReport(st.Root, "test panic", []byte("stack line")); err != nil {
		t.Fatalf("WriteCrashReport: %v", err)
	}
	got, err = svc.ReadCrashReport()
	if err != nil {
		t.Fatalf("ReadCrashReport: %v", err)
	}
	if !strings.Contains(got, "panic: test panic") || !strings.Contains(got, "stack line") {
		t.Fatalf("unexpected crash report: %q", got)
	}

	if err := svc.ClearCrashReport(); err != nil {
		t.Fatalf("ClearCrashReport: %v", err)
	}
	got, err = svc.ReadCrashReport()
	if err != nil || got != "" {
		t.Fatalf("after clear ReadCrashReport = (%q, %v), want (\"\", nil)", got, err)
	}
}
