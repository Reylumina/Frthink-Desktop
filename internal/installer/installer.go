// Package installer holds the setup window: a three-step wizard over the work
// in internal/install. It owns no filesystem logic, so the window can be driven
// headlessly and the installation itself tested without a desktop.
package installer

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"frthink/internal/filedialog"
	"frthink/internal/install"
	"frthink/internal/kit"
)

// The wizard presses, hovers and settles at the same speed as the application
// window: it reuses the shared tokens instead of carrying a second set.
var (
	motionPress   = kit.MotionPress
	motionHover   = kit.MotionHover
	motionSurface = kit.MotionSurface
)

// Status is the wizard's step.
type Status int

const (
	// StatusWelcome asks where to install.
	StatusWelcome Status = iota
	// StatusRunning reports progress and offers a cancel.
	StatusRunning
	// StatusDone reports success and offers to start the program.
	StatusDone
	// StatusFailed reports what stopped the installation.
	StatusFailed
)

// DefaultInstallDir is where a per-user install goes when the wizard opens.
func DefaultInstallDir(appName string) string { return install.DefaultTargetDir(appName) }

// Installer is the setup window's state. Construct it with New, drive it with
// Start or Quit, and render it with View.
type Installer struct {
	// AppName, Version and Publisher come from the build.
	AppName   string
	Version   string
	Publisher string
	// Executable is the program's file name inside the install directory.
	Executable string
	// Payload is the program to install.
	Payload []byte
	// DefaultDir is the suggested install directory.
	DefaultDir string
	// StartMenuDir is where the shortcut goes; empty disables the option.
	StartMenuDir string
	// Host is the machine. Leave nil for the real one.
	Host install.Host
	// Launch opens the program once it is installed; replace it in tests.
	Launch func(path string) error
	// Close asks the window to shut down. The wizard never ends the process
	// itself, so a headless run can finish a step without killing the test.
	Close func()
	// Update schedules UI updates from background goroutines.
	Update func(func())
	// Closed records that the wizard asked to close.
	Closed bool

	// TargetDir, CreateShortcut and StartWhenDone are the user's choices.
	TargetDir      string
	CreateShortcut bool
	StartWhenDone  bool

	// Status, Progress, Phase and Err describe the run.
	Status   Status
	Progress float64
	Phase    install.Phase
	Err      string

	cancel context.CancelFunc
	events <-chan install.Progress

	// picker is the shared folder chooser, opened from the location field.
	picker         filedialog.Dialog
	pickerOpen     bool
	browsing       bool
	createdTempDir string
}

// New returns a wizard that has not started.
func New(appName, version, publisher, executable string, payload []byte, defaultDir string) *Installer {
	return &Installer{
		AppName:        appName,
		Version:        version,
		Publisher:      publisher,
		Executable:     executable,
		Payload:        payload,
		DefaultDir:     defaultDir,
		TargetDir:      defaultDir,
		StartMenuDir:   install.StartMenuPrograms(),
		CreateShortcut: install.StartMenuPrograms() != "",
		StartWhenDone:  true,
		Launch:         launch,
	}
}

// launch starts the installed program without inheriting the installer's
// console or waiting for it.
func launch(path string) error {
	cmd := exec.Command(path)
	cmd.Dir = filepath.Dir(path)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = nil, nil, nil
	return cmd.Start()
}

// cleanupCreatedDir removes an empty app-name directory that was pre-created
// when previewing a new install location, if installation did not complete.
func (in *Installer) cleanupCreatedDir() {
	if in.createdTempDir == "" {
		return
	}
	_ = os.Remove(in.createdTempDir)
	in.createdTempDir = ""
}

// applyChosenLocation appends AppName when the chosen folder is not already
// named AppName, pre-creates the empty folder at the new location, and cleans
// up any previously pre-created empty folder.
func (in *Installer) applyChosenLocation(chosen string) {
	chosen = strings.TrimSpace(chosen)
	if chosen == "" {
		return
	}
	if in.AppName != "" && !strings.EqualFold(filepath.Base(chosen), in.AppName) {
		chosen = filepath.Join(chosen, in.AppName)
	}
	if in.createdTempDir != chosen {
		in.cleanupCreatedDir()
	}
	if _, err := os.Stat(chosen); os.IsNotExist(err) {
		if os.MkdirAll(chosen, 0o755) == nil {
			in.createdTempDir = chosen
		}
	}
	in.TargetDir = chosen
}

func (in *Installer) openFallbackPicker() {
	in.picker = filedialog.Dialog{
		Mode:   filedialog.ModeDir,
		Title:  "选择安装位置",
		Places: installerPlaces(in.DefaultDir),
	}
	in.picker.Begin(in.TargetDir, "")
	in.pickerOpen = true
}

// requestClose ends the wizard, through the window hook when there is one.
func (in *Installer) requestClose() {
	if in.Status != StatusDone {
		in.cleanupCreatedDir()
	}
	if in.Close != nil {
		in.Close()
		return
	}
	in.Closed = true
}

// Start begins the installation with the current choices.
func (in *Installer) Start() {
	if in.Status == StatusRunning {
		return
	}
	host := in.Host
	if host == nil {
		host = install.OSHost{}
	}
	ctx, cancel := context.WithCancel(context.Background())
	in.cancel = cancel
	in.Status = StatusRunning
	in.Progress = 0
	in.Phase = install.PhasePrepare
	in.Err = ""
	opt := install.Options{
		AppName:        in.AppName,
		Version:        in.Version,
		Publisher:      in.Publisher,
		TargetDir:      in.TargetDir,
		Executable:     in.Executable,
		Payload:        in.Payload,
		StartMenuDir:   in.StartMenuDir,
		CreateShortcut: in.CreateShortcut && in.StartMenuDir != "",
	}
	in.events = install.Install(ctx, opt, host)
}

// Quit stops the running installation.
func (in *Installer) Quit() {
	if in.cancel != nil {
		in.cancel()
		in.cancel = nil
	}
}

// RunSilent runs the installation without a window and waits for it to end.
// Completion leaves StatusDone; a failure leaves StatusFailed and Err set so
// the caller can fall back to the wizard.
func (in *Installer) RunSilent() {
	in.Start()
	for in.Status == StatusRunning {
		in.Pump()
		if in.Status == StatusRunning {
			if in.events == nil {
				in.Status = StatusFailed
				if in.Err == "" {
					in.Err = "安装未完成"
				}
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	in.Pump()
}

// Pump drains the reports that arrived since the last frame. The window calls
// it once per frame, which keeps every state change on the UI thread.
func (in *Installer) Pump() {
	if in.events == nil {
		return
	}
	for {
		select {
		case p, ok := <-in.events:
			if !ok {
				in.events = nil
				return
			}
			in.Progress = p.Fraction
			if p.Err != nil {
				in.Err = p.Err.Error()
				in.Status = StatusFailed
				in.events = nil
				return
			}
			in.Phase = p.Phase
			if p.Phase == install.PhaseDone {
				in.Status = StatusDone
				in.Progress = 1
				in.createdTempDir = ""
			}
		default:
			return
		}
	}
}

// InstalledPath is the program's path once installed.
func (in *Installer) InstalledPath() string {
	return filepath.Join(in.TargetDir, in.Executable)
}

// View renders the current step.
