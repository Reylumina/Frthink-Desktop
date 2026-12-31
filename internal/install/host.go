package install

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	atomicWriteAttempts  = 10
	atomicWriteBaseDelay = 50 * time.Millisecond
	atomicWriteMaxDelay  = time.Second
)

// OSHost is the real machine. Shortcuts are written through WScript.Shell from
// a hidden PowerShell process; registry values go through the Win32 advapi32
// calls in registry_windows.go, while uninstall.cmd removes the uninstall key
// with reg.exe.
type OSHost struct{}

// MkdirAll creates the program's directory.
func (OSHost) MkdirAll(path string) error {
	return os.MkdirAll(path, 0o755)
}

// WriteFile writes a program file with the permissions a per-user install
// needs. The replacement is staged beside the target and renamed into place so
// a failed update never truncates a working executable.
func (OSHost) WriteFile(path string, data []byte) error {
	return writeFileAtomic(path, data, os.Rename, time.Sleep)
}

// writeFileAtomic writes data to a sibling temporary file and renames it over
// path. Windows may briefly return a sharing or access-denied error while the
// previous executable exits or an antivirus scanner reads it, so rename is
// retried with bounded backoff while the original file stays untouched.
func writeFileAtomic(path string, data []byte, renameFn func(oldpath, newpath string) error, sleepFn func(time.Duration)) error {
	if renameFn == nil {
		renameFn = os.Rename
	}
	if sleepFn == nil {
		sleepFn = time.Sleep
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".frthink-tmp-*")
	if err != nil {
		return fmt.Errorf("创建临时文件失败：%w", err)
	}
	tmpPath := tmp.Name()
	renamed := false
	defer func() {
		_ = tmp.Close()
		if !renamed {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		return fmt.Errorf("写入临时文件失败：%w", err)
	}
	if err := tmp.Chmod(0o755); err != nil {
		return fmt.Errorf("设置临时文件权限失败：%w", err)
	}
	if err := tmp.Sync(); err != nil {
		return fmt.Errorf("同步临时文件失败：%w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("关闭临时文件失败：%w", err)
	}
	for attempt := range atomicWriteAttempts {
		renameErr := renameFn(tmpPath, path)
		if renameErr == nil {
			renamed = true
			return nil
		}
		if attempt == atomicWriteAttempts-1 {
			return fmt.Errorf("替换 %s 失败：%w", filepath.Base(path), renameErr)
		}
		sleepFn(min(atomicWriteBaseDelay<<attempt, atomicWriteMaxDelay))
	}
	return nil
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
		"$link = $shell.CreateShortcut(" + powershellQuote(spec.Path) + ")",
		"$link.TargetPath = " + powershellQuote(spec.Target),
		"$link.Arguments = " + powershellQuote(spec.Arguments),
		"$link.WorkingDirectory = " + powershellQuote(spec.WorkingDir),
		"$link.Description = " + powershellQuote(spec.Description),
		"$link.IconLocation = " + powershellQuote(spec.Icon),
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

// powershellQuote renders a Go string as a PowerShell single-quoted literal.
func powershellQuote(s string) string {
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
