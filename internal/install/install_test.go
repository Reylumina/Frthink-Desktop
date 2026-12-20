package install

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// recorder is a Host that keeps every call, so a test can assert the sequence
// without touching a desktop.
type recorder struct {
	dirs     []string
	files    map[string]string
	links    []Shortcut
	registry [][]Value
	failOn   string
}

func newRecorder() *recorder {
	return &recorder{files: map[string]string{}}
}

func (r *recorder) MkdirAll(path string) error {
	if r.failOn == "mkdir" {
		return os.ErrPermission
	}
	r.dirs = append(r.dirs, path)
	return nil
}

func (r *recorder) WriteFile(path string, data []byte) error {
	if r.failOn == "write" {
		return os.ErrPermission
	}
	r.files[path] = string(data)
	return nil
}

func (r *recorder) Exists(path string) bool {
	_, ok := r.files[path]
	return ok
}

func (r *recorder) CreateShortcut(spec Shortcut) error {
	if r.failOn == "shortcut" {
		return os.ErrNotExist
	}
	r.links = append(r.links, spec)
	return nil
}

func (r *recorder) WriteRegistry(key string, values []Value) error {
	if r.failOn == "registry" {
		return os.ErrPermission
	}
	r.registry = append(r.registry, values)
	return nil
}

func testOptions() Options {
	return Options{
		AppName:        "Frthink Desktop",
		Version:        "0.1.3",
		Publisher:      "Frthink",
		TargetDir:      `C:\Users\tester\Programs\Frthink`,
		Executable:     "Frthink.exe",
		Payload:        []byte("MZ-program"),
		StartMenuDir:   `C:\Users\tester\Start Menu\Programs`,
		DesktopDir:     `C:\Users\tester\Desktop`,
		CreateShortcut: true,
	}
}

func drain(t *testing.T, ch <-chan Progress) []Progress {
	t.Helper()
	var got []Progress
	for p := range ch {
		got = append(got, p)
	}
	return got
}

func TestInstallWritesProgramShortcutAndEntry(t *testing.T) {
	host := newRecorder()
	opt := testOptions()
	got := drain(t, Install(context.Background(), opt, host))

	if err := lastError(got); err != nil {
		t.Fatalf("install failed: %v", err)
	}
	if len(host.dirs) != 1 || host.dirs[0] != opt.TargetDir {
		t.Fatalf("dirs = %v", host.dirs)
	}
	exePath := filepath.Join(opt.TargetDir, opt.Executable)
	if host.files[exePath] != "MZ-program" {
		t.Fatalf("program not written: %v", keys(host.files))
	}
	if _, ok := host.files[filepath.Join(opt.TargetDir, "uninstall.cmd")]; !ok {
		t.Fatalf("uninstaller missing: %v", keys(host.files))
	}
	if len(host.links) != 2 {
		t.Fatalf("links = %+v", host.links)
	}
	wantPaths := []string{
		`C:\Users\tester\Desktop\Frthink Desktop.lnk`,
		`C:\Users\tester\Start Menu\Programs\Frthink Desktop.lnk`,
	}
	for i, link := range host.links {
		if link.Target != exePath || link.WorkingDir != opt.TargetDir {
			t.Fatalf("link %d = %+v", i, link)
		}
		if link.Path != wantPaths[i] {
			t.Fatalf("shortcut path %d = %s, want %s", i, link.Path, wantPaths[i])
		}
	}
	if len(host.registry) != 1 {
		t.Fatalf("registry writes = %d", len(host.registry))
	}
	if name := valueOf(host.registry[0], "DisplayName"); name != "Frthink Desktop" {
		t.Fatalf("DisplayName = %q", name)
	}
	if got := valueOf(host.registry[0], "UninstallString"); !strings.Contains(got, "uninstall.cmd") {
		t.Fatalf("UninstallString = %q", got)
	}
}

func TestInstallProgressIsMonotonicAndEndsAtOne(t *testing.T) {
	got := drain(t, Install(context.Background(), testOptions(), newRecorder()))
	if len(got) == 0 {
		t.Fatal("no progress reported")
	}
	last := -1.0
	for _, p := range got {
		if p.Fraction < last {
			t.Fatalf("progress went backwards: %v", got)
		}
		last = p.Fraction
	}
	if last != 1 {
		t.Fatalf("final fraction = %v, want 1", last)
	}
	if got[len(got)-1].Phase != PhaseDone {
		t.Fatalf("final phase = %v", got[len(got)-1].Phase)
	}
}

func TestInstallRejectsIncomplete(t *testing.T) {
	host := newRecorder()
	opt := testOptions()
	opt.Payload = nil
	got := drain(t, Install(context.Background(), opt, host))

	if err := lastError(got); err == nil || !strings.Contains(err.Error(), "安装包不完整") {
		t.Fatalf("err = %v", err)
	}
	if len(host.dirs) != 0 || len(host.files) != 0 {
		t.Fatalf("wrote before validating: %v %v", host.dirs, keys(host.files))
	}
}

func TestInstallRejectsRelativeTarget(t *testing.T) {
	opt := testOptions()
	opt.TargetDir = "Programs/Frthink"
	got := drain(t, Install(context.Background(), opt, newRecorder()))
	if err := lastError(got); err == nil || !strings.Contains(err.Error(), "绝对路径") {
		t.Fatalf("err = %v", err)
	}
}

func TestInstallStopsAtTheFailingPhase(t *testing.T) {
	host := newRecorder()
	host.failOn = "shortcut"
	got := drain(t, Install(context.Background(), testOptions(), host))
	err := lastError(got)
	if err == nil || !strings.Contains(err.Error(), "快捷方式") {
		t.Fatalf("err = %v", err)
	}
	if len(host.registry) != 0 {
		t.Fatal("registered the uninstall entry after the shortcut failed")
	}
}

func TestInstallHonoursCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	host := newRecorder()
	got := drain(t, Install(ctx, testOptions(), host))
	if len(host.files) != 0 {
		t.Fatalf("wrote after cancel: %v", keys(host.files))
	}
	if err := lastError(got); err != nil {
		t.Fatalf("canceled run reported an error: %v", err)
	}
}

func TestUninstallScriptRemovesEntryThenFiles(t *testing.T) {
	script := uninstallScript(testOptions())
	regAt := strings.Index(script, "reg delete")
	dirAt := strings.Index(script, "rmdir")
	if regAt < 0 || dirAt < 0 || regAt > dirAt {
		t.Fatalf("script order wrong:\n%s", script)
	}
	if !strings.Contains(script, "Uninstall\\Frthink Desktop") {
		t.Fatalf("script key missing:\n%s", script)
	}
	desktopAt := strings.Index(script, `C:\Users\tester\Desktop\Frthink Desktop.lnk`)
	startAt := strings.Index(script, `C:\Users\tester\Start Menu\Programs\Frthink Desktop.lnk`)
	removeAt := strings.Index(script, "rmdir")
	if desktopAt < 0 || startAt < 0 || desktopAt > removeAt || startAt > removeAt {
		t.Fatalf("uninstall script does not remove both shortcuts before the directory:\n%s", script)
	}
}

func TestInstallRejectsShortcutWithoutDirectories(t *testing.T) {
	opt := testOptions()
	opt.StartMenuDir = ""
	opt.DesktopDir = ""
	got := drain(t, Install(context.Background(), opt, newRecorder()))
	if err := lastError(got); err == nil || !strings.Contains(err.Error(), "快捷方式目录") {
		t.Fatalf("err = %v", err)
	}
}

func lastError(got []Progress) error {
	for _, p := range got {
		if p.Err != nil {
			return p.Err
		}
	}
	return nil
}

func valueOf(values []Value, name string) string {
	for _, v := range values {
		if v.Name == name {
			return v.Data
		}
	}
	return ""
}

func keys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestResolveTargetDirUsesRememberedDir(t *testing.T) {
	remembered := t.TempDir()
	if got := resolveTargetDir("Frthink", remembered); got != filepath.Clean(remembered) {
		t.Fatalf("resolveTargetDir = %q, want %q", got, remembered)
	}
	missing := filepath.Join(t.TempDir(), "removed")
	fallback := resolveTargetDir("Frthink", missing)
	if fallback == missing || !strings.HasSuffix(fallback, filepath.Join("Programs", "Frthink")) {
		t.Fatalf("fallback = %q", fallback)
	}
}
