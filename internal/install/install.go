// Package install holds the installer's work: copying the program, creating a
// shortcut and registering an uninstall entry. It knows nothing about windows
// or widgets, and it reaches the machine through Host, so a test can run the
// whole sequence against a recorder instead of touching a real desktop.
package install

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
)

// Value is one registry value the installer writes.
type Value struct {
	Name  string
	Data  string
	DWORD bool
}

// Shortcut describes a Desktop or Start menu entry.
type Shortcut struct {
	Path        string
	Target      string
	Arguments   string
	Description string
	Icon        string
	WorkingDir  string
}

// Host is everything the installer needs from the machine. The Windows
// implementation writes shortcuts through WScript.Shell and registry values
// through advapi32; tests substitute a recorder.
type Host interface {
	MkdirAll(path string) error
	WriteFile(path string, data []byte) error
	Exists(path string) bool
	CreateShortcut(spec Shortcut) error
	WriteRegistry(key string, values []Value) error
}

// Options is one installation run.
type Options struct {
	// AppName, Version and Publisher name the product in the shortcut, the
	// uninstall entry and the window title.
	AppName   string
	Version   string
	Publisher string
	// TargetDir is the absolute install directory.
	TargetDir string
	// Executable is the program's file name inside TargetDir, such as
	// "Frthink.exe".
	Executable string
	// Payload is the program itself.
	Payload []byte
	// StartMenuDir is the absolute folder the shortcut goes into, such as
	// %APPDATA%\Microsoft\Windows\Start Menu\Programs. The caller resolves
	// it, so this package stays free of environment lookups.
	StartMenuDir string
	// DesktopDir is the current user's Desktop folder. Empty skips that entry.
	DesktopDir string
	// CreateShortcut adds the Desktop and Start menu entries when set.
	CreateShortcut bool
	// UninstallKey is the registry key below HKCU, relative to
	// Software\Microsoft\Windows\CurrentVersion\Uninstall.
	UninstallKey string
}

// Phase is the coarse stage of an installation, used for the checklist the
// window shows.
type Phase int

// The coarse stages of an installation, in the order the checklist shows them.
const (
	PhasePrepare Phase = iota
	PhaseWrite
	PhaseShortcut
	PhaseRegister
	PhaseDone
)

// PhaseLabel is the zh-CN label for a phase.
func PhaseLabel(p Phase) string {
	switch p {
	case PhasePrepare:
		return "准备安装目录"
	case PhaseWrite:
		return "写入程序文件"
	case PhaseShortcut:
		return "创建快捷方式"
	case PhaseRegister:
		return "登记卸载信息"
	case PhaseDone:
		return "安装完成"
	}
	return ""
}

// Progress is one report from Install. Fraction runs from 0 to 1 across the
// whole run; a report with Err set ends the run.
type Progress struct {
	Phase    Phase
	Fraction float64
	Err      error
}

// Install runs the installation and reports through the returned channel, which
// is closed after the final report. A canceled context stops the run at the
// next checkpoint (the report before each phase) and leaves a partially written
// directory behind rather than pretending to have succeeded.
func Install(ctx context.Context, opt Options, host Host) <-chan Progress {
	out := make(chan Progress, 16)
	go func() {
		defer close(out)
		report := func(p Phase, f float64) bool {
			// Check the context before offering the report: a buffered send and
			// a canceled context are both ready, and Go picks either one, so
			// relying on the select alone would let a canceled run continue.
			if ctx.Err() != nil {
				return false
			}
			select {
			case out <- Progress{Phase: p, Fraction: f}:
				return true
			case <-ctx.Done():
				return false
			}
		}
		fail := func(p Phase, err error) {
			select {
			case out <- Progress{Phase: p, Err: err}:
			case <-ctx.Done():
			}
		}

		if err := validateOptions(opt); err != nil {
			fail(PhasePrepare, err)
			return
		}
		if !report(PhasePrepare, 0.05) {
			return
		}
		if err := host.MkdirAll(opt.TargetDir); err != nil {
			fail(PhasePrepare, fmt.Errorf("创建安装目录失败：%w", err))
			return
		}

		exePath := filepath.Join(opt.TargetDir, opt.Executable)
		if err := host.WriteFile(exePath, opt.Payload); err != nil {
			fail(PhaseWrite, fmt.Errorf("写入程序失败：%w", err))
			return
		}
		uninstaller := filepath.Join(opt.TargetDir, "uninstall.cmd")
		if err := host.WriteFile(uninstaller, []byte(uninstallScript(opt))); err != nil {
			fail(PhaseWrite, fmt.Errorf("写入卸载脚本失败：%w", err))
			return
		}
		if !report(PhaseWrite, 0.60) {
			return
		}

		if opt.CreateShortcut {
			for _, shortcut := range shortcutSpecs(opt, exePath) {
				if err := host.CreateShortcut(shortcut); err != nil {
					fail(PhaseShortcut, fmt.Errorf("创建快捷方式失败：%w", err))
					return
				}
			}
		}
		if !report(PhaseShortcut, 0.75) {
			return
		}

		if err := host.WriteRegistry(opt.registryKey(), uninstallValues(opt, exePath)); err != nil {
			fail(PhaseRegister, fmt.Errorf("写注册表失败：%w", err))
			return
		}
		if !report(PhaseRegister, 0.92) {
			return
		}
		report(PhaseDone, 1)
	}()
	return out
}

// validateOptions rejects a run that cannot succeed before anything touches the disk.
func validateOptions(opt Options) error {
	switch {
	case strings.TrimSpace(opt.TargetDir) == "":
		return fmt.Errorf("没有选择安装位置")
	case !filepath.IsAbs(opt.TargetDir):
		return fmt.Errorf("安装位置必须是绝对路径：%s", opt.TargetDir)
	case strings.TrimSpace(opt.Executable) == "":
		return fmt.Errorf("安装包缺少程序名")
	case len(opt.Payload) == 0:
		return fmt.Errorf("安装包不完整：没有可安装的程序")
	case opt.CreateShortcut && strings.TrimSpace(opt.StartMenuDir) == "" && strings.TrimSpace(opt.DesktopDir) == "":
		return fmt.Errorf("没有可用的快捷方式目录")
	}
	return nil
}

func shortcutSpecs(opt Options, exePath string) []Shortcut {
	name := opt.AppName + ".lnk"
	dirs := []string{opt.DesktopDir, opt.StartMenuDir}
	specs := make([]Shortcut, 0, len(dirs))
	for _, dir := range dirs {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			continue
		}
		specs = append(specs, Shortcut{
			Path:        filepath.Join(dir, name),
			Target:      exePath,
			Description: opt.AppName,
			Icon:        exePath,
			WorkingDir:  opt.TargetDir,
		})
	}
	return specs
}

func (o Options) registryKey() string {
	key := strings.TrimSpace(o.UninstallKey)
	if key == "" {
		key = o.AppName
	}
	return `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\` + key
}

func uninstallValues(opt Options, exePath string) []Value {
	uninstaller := filepath.Join(opt.TargetDir, "uninstall.cmd")
	return []Value{
		{Name: "DisplayName", Data: opt.AppName},
		{Name: "DisplayVersion", Data: opt.Version},
		{Name: "Publisher", Data: opt.Publisher},
		{Name: "InstallLocation", Data: opt.TargetDir},
		{Name: "DisplayIcon", Data: exePath},
		{Name: "UninstallString", Data: `"` + uninstaller + `"`},
		{Name: "NoModify", Data: "1", DWORD: true},
		{Name: "NoRepair", Data: "1", DWORD: true},
	}
}

// uninstallScript removes the entry first and the files second: a run that
// cannot delete a locked program still disappears from the app list.
func uninstallScript(opt Options) string {
	lines := []string{
		"@echo off",
		"reg delete \"" + opt.registryKey() + "\" /f >nul 2>nul",
	}
	for _, dir := range []string{opt.DesktopDir, opt.StartMenuDir} {
		if strings.TrimSpace(dir) == "" {
			continue
		}
		lines = append(lines, "del /f /q \""+filepath.Join(dir, opt.AppName+".lnk")+"\" >nul 2>nul")
	}
	lines = append(lines, "rmdir /s /q \""+opt.TargetDir+"\"")
	return strings.Join(lines, "\r\n") + "\r\n"
}
