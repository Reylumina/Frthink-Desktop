// Package installer holds the setup window: an installer wizard over the work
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

	"github.com/egoist/mygo/ui"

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

// The setup window's size in DIPs. The compact height keeps the single
// decision card on screen without the empty band a standard wizard carries.
const (
	WindowWidth     = 720
	WindowHeight    = 440
	MinWindowWidth  = 640
	MinWindowHeight = 440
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
func DefaultInstallDir(appName string) string {
	return install.DefaultTargetDir(appName)
}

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
	// DesktopDir is the current user's Desktop; empty disables the option.
	DesktopDir string
	// Host is the machine. Leave nil for the real one.
	Host install.Host
	// Launch opens the program once it is installed; replace it in tests.
	Launch func(path string) error
	// Icon is the product mark drawn in the custom title bar.
	Icon ui.ImageSource
	// Minimize, ToggleMaximize and IsMaximized bind the custom title-bar
	// controls to the real window.
	Minimize       func()
	ToggleMaximize func()
	IsMaximized    func() bool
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
	// LaunchErr records why starting the installed program failed.
	LaunchErr string

	cancel context.CancelFunc
	events <-chan install.Progress

	// picker is the shared folder chooser, opened from the location field.
	picker           filedialog.Dialog
	pickerOpen       bool
	pickerOpenSignal *ui.Signal[bool]
	browsing         bool
	createdDir       string

	rev *ui.Signal[uint64]
}

// pickerSignal returns the folder picker's open signal, creating it on first
// use so zero-value test installers still have a persistent signal.
func (wizard *Installer) pickerSignal() *ui.Signal[bool] {
	if wizard.pickerOpenSignal == nil {
		wizard.pickerOpenSignal = ui.NewSignal(wizard.pickerOpen)
	}
	return wizard.pickerOpenSignal
}

// setPickerOpen keeps pickerOpen and the retained dialog signal in sync.
func (wizard *Installer) setPickerOpen(open bool) {
	wizard.pickerOpen = open
	wizard.pickerSignal().Set(open)
}

// ensureRev returns the signal that wakes the retained wizard after a state
// change, creating it on first use.
func (wizard *Installer) ensureRev() *ui.Signal[uint64] {
	if wizard.rev == nil {
		wizard.rev = ui.NewSignal[uint64](0)
	}
	return wizard.rev
}

// bump asks the retained view to rebuild after a state change.
func (wizard *Installer) bump() {
	if wizard.rev == nil {
		return
	}
	wizard.rev.Set(wizard.rev.Peek() + 1)
}

// New returns a wizard that has not started.
func New(appName, version, publisher, executable string, payload []byte, defaultDir string) *Installer {
	startMenuDir := install.StartMenuPrograms()
	desktopDir := install.DesktopDir()
	return &Installer{
		AppName:        appName,
		Version:        version,
		Publisher:      publisher,
		Executable:     executable,
		Payload:        payload,
		DefaultDir:     defaultDir,
		TargetDir:      defaultDir,
		StartMenuDir:   startMenuDir,
		DesktopDir:     desktopDir,
		CreateShortcut: startMenuDir != "" || desktopDir != "",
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
func (wizard *Installer) cleanupCreatedDir() {
	if wizard.createdDir == "" {
		return
	}
	_ = os.Remove(wizard.createdDir)
	wizard.createdDir = ""
}

// applyChosenLocation appends AppName when the chosen folder is not already
// named AppName, pre-creates the empty folder at the new location, and cleans
// up any previously pre-created empty folder.
func (wizard *Installer) applyChosenLocation(chosen string) {
	chosen = strings.TrimSpace(chosen)
	if chosen == "" {
		return
	}
	if wizard.AppName != "" && !strings.EqualFold(filepath.Base(chosen), wizard.AppName) {
		chosen = filepath.Join(chosen, wizard.AppName)
	}
	if wizard.createdDir != chosen {
		wizard.cleanupCreatedDir()
	}
	if _, err := os.Stat(chosen); os.IsNotExist(err) {
		if os.MkdirAll(chosen, 0o755) == nil {
			wizard.createdDir = chosen
		}
	}
	wizard.TargetDir = chosen
	wizard.bump()
}

func (wizard *Installer) openFallbackPicker() {
	wizard.picker = filedialog.Dialog{
		Mode:   filedialog.ModeDir,
		Title:  "选择安装位置",
		Places: folderPlaces(wizard.DefaultDir),
	}
	wizard.picker.Begin(wizard.TargetDir, "")
	wizard.setPickerOpen(true)
	wizard.bump()
}

// requestClose ends the wizard, through the window hook when there is one.
func (wizard *Installer) requestClose() {
	if wizard.Status != StatusDone {
		wizard.cleanupCreatedDir()
	}
	if wizard.Close != nil {
		wizard.Close()
		return
	}
	wizard.Closed = true
}

// Start begins the installation with the current choices.
func (wizard *Installer) Start() {
	if wizard.Status == StatusRunning {
		return
	}
	host := wizard.Host
	if host == nil {
		host = install.OSHost{}
	}
	ctx, cancel := context.WithCancel(context.Background())
	wizard.cancel = cancel
	wizard.Status = StatusRunning
	wizard.Progress = 0
	wizard.Phase = install.PhasePrepare
	wizard.Err = ""
	wizard.LaunchErr = ""
	options := install.Options{
		AppName:        wizard.AppName,
		Version:        wizard.Version,
		Publisher:      wizard.Publisher,
		TargetDir:      wizard.TargetDir,
		Executable:     wizard.Executable,
		Payload:        wizard.Payload,
		StartMenuDir:   wizard.StartMenuDir,
		DesktopDir:     wizard.DesktopDir,
		CreateShortcut: wizard.CreateShortcut && (wizard.StartMenuDir != "" || wizard.DesktopDir != ""),
	}
	wizard.events = install.Install(ctx, options, host)
	wizard.bump()
}

// Quit stops the running installation.
func (wizard *Installer) Quit() {
	if wizard.cancel != nil {
		wizard.cancel()
		wizard.cancel = nil
	}
}

// RunSilent runs the installation without a window and waits for it to end.
// Completion leaves StatusDone; a failure leaves StatusFailed and Err set so
// the caller can fall back to the wizard.
func (wizard *Installer) RunSilent() {
	wizard.Start()
	for wizard.Status == StatusRunning {
		wizard.Pump()
		if wizard.Status == StatusRunning {
			if wizard.events == nil {
				wizard.Status = StatusFailed
				if wizard.Err == "" {
					wizard.Err = "安装未完成"
				}
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	wizard.Pump()
}

// Pump drains the reports that arrived since the last frame. The window calls
// it once per frame, which keeps every state change on the UI thread.
func (wizard *Installer) Pump() {
	if wizard.events == nil {
		return
	}
	for {
		select {
		case p, ok := <-wizard.events:
			if !ok {
				wizard.events = nil
				return
			}
			wizard.Progress = p.Fraction
			if p.Err != nil {
				wizard.Err = p.Err.Error()
				wizard.Status = StatusFailed
				wizard.events = nil
				return
			}
			wizard.Phase = p.Phase
			if p.Phase == install.PhaseDone {
				wizard.Status = StatusDone
				wizard.Progress = 1
				wizard.createdDir = ""
			}
		default:
			return
		}
	}
}

// InstalledPath is the program's path once installed.
func (wizard *Installer) InstalledPath() string {
	return filepath.Join(wizard.TargetDir, wizard.Executable)
}

// finish starts the installed program before closing the setup process. The
// launch must stay synchronous: closing first can end the process before the
// child is created.
func (wizard *Installer) finish() {
	if wizard.StartWhenDone && wizard.Launch != nil {
		if err := wizard.Launch(wizard.InstalledPath()); err != nil {
			wizard.LaunchErr = "启动失败：" + err.Error()
			wizard.bump()
			return
		}
	}
	wizard.requestClose()
}
