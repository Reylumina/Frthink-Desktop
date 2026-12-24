//go:build windows

package install

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestOSHostCreatesAReadableShortcut checks the shortcut against the shell
// itself: the .lnk is written through WScript.Shell and read back through
// WScript.Shell, so a quoting mistake cannot pass.
func TestOSHostCreatesAReadableShortcut(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "Frthink.exe")
	if err := os.WriteFile(target, []byte("MZ"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "Frthink Desktop.lnk")
	spec := Shortcut{
		Path: link, Target: target, Description: "Frthink Desktop", Icon: target,
		WorkingDir: dir,
	}

	if err := (OSHost{}).CreateShortcut(spec); err != nil {
		t.Skipf("this machine cannot create shortcuts: %v", err)
	}
	if _, err := os.Stat(link); err != nil {
		t.Fatalf("shortcut missing: %v", err)
	}

	script := "$s = (New-Object -ComObject WScript.Shell).CreateShortcut(" + powershellQuote(link) + "); $s.TargetPath"
	out, err := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", script).CombinedOutput()
	if err != nil {
		t.Fatalf("reading the shortcut back failed: %v: %s", err, out)
	}
	got := strings.TrimSpace(string(out))
	if !strings.EqualFold(filepath.Clean(got), filepath.Clean(target)) {
		t.Fatalf("target = %q, want %q", got, target)
	}
	script = "$s = (New-Object -ComObject WScript.Shell).CreateShortcut(" + powershellQuote(link) + "); $s.WorkingDirectory"
	out, err = exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", script).CombinedOutput()
	if err != nil {
		t.Fatalf("reading the shortcut working directory failed: %v: %s", err, out)
	}
	if got := strings.TrimSpace(string(out)); !strings.EqualFold(filepath.Clean(got), filepath.Clean(dir)) {
		t.Fatalf("working directory = %q, want %q", got, dir)
	}
}

// TestOSHostWritesRegistryValues uses a key of its own and removes it again, so
// the assertion does not depend on, or disturb, any other entry.
func TestOSHostWritesRegistryValues(t *testing.T) {
	key := `HKCU\Software\FrthinkDesktopInstallerTest\Entry`
	t.Cleanup(func() {
		_ = exec.Command("reg", "delete", `HKCU\Software\FrthinkDesktopInstallerTest`, "/f").Run()
	})
	values := []Value{
		{Name: "DisplayName", Data: "Frthink Desktop"},
		{Name: "NoModify", Data: "1", DWORD: true},
	}
	if err := (OSHost{}).WriteRegistry(key, values); err != nil {
		t.Skipf("this machine cannot write the registry: %v", err)
	}

	out, err := exec.Command("reg", "query", key, "/v", "DisplayName").CombinedOutput()
	if err != nil {
		t.Fatalf("query failed: %v: %s", err, out)
	}
	if !strings.Contains(string(out), "Frthink Desktop") {
		t.Fatalf("DisplayName not stored: %s", out)
	}
	out, err = exec.Command("reg", "query", key, "/v", "NoModify").CombinedOutput()
	if err != nil {
		t.Fatalf("query failed: %v: %s", err, out)
	}
	if !strings.Contains(string(out), "REG_DWORD") {
		t.Fatalf("NoModify is not a DWORD: %s", out)
	}
	if err := (OSHost{}).WriteRegistry(key, []Value{{Name: "InstallLocation", Data: `D:\Custom\Frthink`}}); err != nil {
		t.Fatal(err)
	}
	if got := readRegistryString(key, "InstallLocation"); got != `D:\Custom\Frthink` {
		t.Fatalf("readRegistryString = %q, want %q", got, `D:\Custom\Frthink`)
	}
}

// TestDefaultsResolveToTheUserProfile keeps the two default paths inside the
// current user's folders.
func TestDefaultsResolveToTheUserProfile(t *testing.T) {
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		t.Skip("no LOCALAPPDATA")
	}
	if got := resolveTargetDir("Frthink", ""); !strings.HasPrefix(got, local) {
		t.Fatalf("install dir = %q, want below %q", got, local)
	}
	appData := os.Getenv("APPDATA")
	if appData == "" {
		t.Skip("no APPDATA")
	}
	if got := StartMenuPrograms(); !strings.HasPrefix(got, appData) {
		t.Fatalf("start menu = %q, want below %q", got, appData)
	}
	desktop := DesktopDir()
	if desktop == "" || !filepath.IsAbs(desktop) {
		t.Fatalf("desktop = %q, want an absolute known-folder path", desktop)
	}
}
