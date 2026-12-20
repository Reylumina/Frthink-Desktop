package install

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// OSHost is the real machine. Shortcuts are written through WScript.Shell from
// a hidden PowerShell process; registry values go through the Win32 advapi32
// calls in registry_windows.go, while uninstall.cmd removes the uninstall key
// with reg.exe.
type OSHost struct{}

// MkdirAll creates the program's directory.
func (OSHost) MkdirAll(path string) error { return os.MkdirAll(path, 0o755) }

// WriteFile writes a program file with the permissions a per-user install
// needs: the user can replace it, nobody else depends on it.
func (OSHost) WriteFile(path string, data []byte) error {
	return os.WriteFile(path, data, 0o755)
}

// Exists reports whether a path is already there.
func (OSHost) Exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// CreateShortcut writes a .lnk through WScript.Shell.
func (OSHost) CreateShortcut(spec Shortcut) error {
	if err := os.MkdirAll(filepath.Dir(spec.Path), 0o755); err != nil {
		return err
	}
	script := strings.Join([]string{
		"$shell = New-Object -ComObject WScript.Shell",
		"$link = $shell.CreateShortcut(" + psQuote(spec.Path) + ")",
		"$link.TargetPath = " + psQuote(spec.Target),
		"$link.Arguments = " + psQuote(spec.Arguments),
		"$link.WorkingDirectory = " + psQuote(spec.WorkingDir),
		"$link.Description = " + psQuote(spec.Description),
		"$link.IconLocation = " + psQuote(spec.Icon),
		"$link.Save()",
	}, "; ")
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", script)
	hideWindow(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// psQuote renders a Go string as a PowerShell single-quoted literal.
func psQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// DefaultTargetDir returns the remembered install location when a previous
// installation still exists on disk, or the per-user Programs directory.
func DefaultTargetDir(appName string) string {
	return resolveTargetDir(appName, readRememberedDir(appName))
}

func resolveTargetDir(appName, remembered string) string {
	if dir := strings.TrimSpace(remembered); dir != "" && filepath.IsAbs(dir) {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return filepath.Clean(dir)
		}
	}
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "Programs", appName)
}

func readRememberedDir(appName string) string {
	if runtime.GOOS != "windows" || strings.TrimSpace(appName) == "" {
		return ""
	}
	return readRegistryString(Options{AppName: appName}.registryKey(), "InstallLocation")
}

// StartMenuPrograms is the current user's Start menu folder.
func StartMenuPrograms() string {
	if dir := windowsStartMenuPrograms(); dir != "" {
		return dir
	}
	base := os.Getenv("APPDATA")
	if base == "" {
		return ""
	}
	return filepath.Join(base, "Microsoft", "Windows", "Start Menu", "Programs")
}

// DesktopDir is the current user's Desktop folder.
func DesktopDir() string {
	if dir := windowsDesktopDir(); dir != "" {
		return dir
	}
	if runtime.GOOS != "windows" {
		return ""
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, "Desktop")
}
