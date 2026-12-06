// Package installer holds the setup window: a three-step wizard over the work
// in internal/install. It owns no filesystem logic, so the window can be driven
// headlessly and the installation itself tested without a desktop.
package installer

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
	"frthink/internal/filedialog"
	"frthink/internal/install"
)

var (
	motionPress = ui.ElementTransition{
		Animation: &ui.Animation{Spring: ui.SpringOptions{Duration: 160 * time.Millisecond, Bounce: 0.16}},
		Colors:    true,
		Shadows:   true,
		Position:  true,
		Size:      true,
	}
	motionHover = ui.ElementTransition{
		Duration: 120 * time.Millisecond,
		Ease:     ui.EaseOut,
		Colors:   true,
	}
	motionSurface = ui.ElementTransition{
		Duration: 160 * time.Millisecond,
		Ease:     ui.EaseOut,
		Colors:   true,
		Shadows:  true,
		Position: true,
		Size:     true,
	}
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

func isEmptyDir(dir string) bool {
	entries, err := os.ReadDir(dir)
	return err == nil && len(entries) == 0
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
func (in *Installer) View(c *ui.Context) {
	in.Pump()
	if in.Status == StatusRunning || in.events != nil {
		c.AnimationFrame()
	}
	// The setup program shares the application's palette, so the wizard does not
	// look like a different product. The stock theme is replaced before any
	theme := *c.Theme()
	design.ApplyTheme(&theme, design.For(&theme))
	c.SetTheme(&theme)
	p := design.For(&theme)
	ui.Column(c).Fill().Background(p.Paper).Padding(design.Space8, design.Space10).
		Gap(design.Space5).Children(func() {
		ui.Column(c).FillWidth().Gap(design.Space2).Children(func() {
			ui.Text(c, productTitle(in.AppName, in.Version)).FontSize(design.TypeSubtitleSize).
				LineHeight(design.TypeSubtitleLine).FontWeight(600)
			ui.Text(c, in.subtitle()).FontSize(design.TypeSmallSize).
				LineHeight(design.TypeSmallLine).TextColor(p.InkMuted)
		})
		switch in.Status {
		case StatusRunning:
			in.runningStep(c, p)
		case StatusDone:
			in.doneStep(c, p)
		case StatusFailed:
			in.failedStep(c, p)
		default:
			in.welcomeStep(c, p)
		}
	})
	ui.Modal(c, &in.pickerOpen, func() {
		result := in.picker.View(c)
		switch {
		case result.Closed:
			in.pickerOpen = false
		case result.Accepted:
			in.applyChosenLocation(result.Path)
			in.pickerOpen = false
		}
	})
}

func productTitle(name, version string) string {
	if version == "" {
		return name
	}
	return name + " " + version
}

func (in *Installer) subtitle() string {
	switch in.Status {
	case StatusRunning:
		return "正在安装，请稍候。"
	case StatusDone:
		return "安装完成。"
	case StatusFailed:
		return "安装没有完成。"
	}
	return "选择安装位置，然后开始安装。"
}

func (in *Installer) welcomeStep(c *ui.Context, p design.Palette) {
	ui.Column(c).FillWidth().Padding(design.Space4).Gap(design.Space3).
		Background(p.Sheet).Radius(design.RadiusSheet).Border(1, p.Rule.Alpha(0.7)).
		Transition(motionSurface).Children(func() {
		ui.Text(c, "安装位置").FontSize(design.TypeSmallSize).FontWeight(600).TextColor(p.Ink)
		ui.TextInput(c, &in.TargetDir).FillWidth().Height(design.ControlHeightLarge).
			Padding(0, design.Space3).Radius(design.RadiusControl).Background(p.Field).
			Border(1, p.Rule).Transition(motionHover)
		ui.Row(c).FillWidth().Gap(design.Space3).AlignItems(ui.Center).Children(func() {
			if btn := textAction(c, p, "浏览…").Disabled(in.browsing); btn.Clicked() {
				if in.Update != nil {
					in.browsing = true
					go func() {
						path, ok, fallback := pickFolderNative("选择安装位置")
						in.Update(func() {
							in.browsing = false
							switch {
							case ok:
								in.applyChosenLocation(path)
							case fallback:
								in.openFallbackPicker()
							}
						})
					}()
				} else {
					in.openFallbackPicker()
				}
			}
			if textAction(c, p, "恢复默认位置").Clicked() {
				in.cleanupCreatedDir()
				in.TargetDir = in.DefaultDir
			}
		})
		if in.StartMenuDir != "" {
			ui.Box(c).FillWidth().Height(1).Background(p.Rule)
			ui.Row(c).Gap(design.Space2).AlignItems(ui.Center).Children(func() {
				ui.Switch(c, &in.CreateShortcut).Cursor(ui.CursorPointer)
				ui.Text(c, "创建开始菜单快捷方式").FontSize(design.TypeSmallSize).
					LineHeight(design.TypeSmallLine).TextColor(p.Ink)
			})
		}
	})
	ui.Spacer(c).Grow(1)
	ui.Row(c).FillWidth().Gap(design.Space2).Justify(ui.End).AlignItems(ui.Center).Children(func() {
		if quietButton(c, p, "退出安装").Clicked() {
			in.requestClose()
		}
		if primaryButton(c, "安装").Clicked() {
			in.Start()
		}
	})
}

func (in *Installer) runningStep(c *ui.Context, p design.Palette) {
	ui.Progress(c, in.Progress).FillWidth()
	ui.Column(c).FillWidth().Gap(design.Space1).Children(func() {
		for _, phase := range []install.Phase{
			install.PhasePrepare, install.PhaseWrite, install.PhaseShortcut, install.PhaseRegister,
		} {
			mark := "·"
			color := p.InkTertiary
			switch {
			case phase < in.Phase:
				mark = "✓"
				color = p.Success
			case phase == in.Phase:
				mark = "›"
				color = p.Ink
			}
			ui.Row(c).Gap(design.Space2).AlignItems(ui.Center).Children(func() {
				ui.Text(c, mark).FontSize(design.TypeSmallSize).TextColor(color).Width(12)
				ui.Text(c, install.PhaseLabel(phase)).FontSize(design.TypeSmallSize).
					LineHeight(design.TypeSmallLine).TextColor(color)
			})
		}
	})
	ui.Spacer(c).Grow(1)
	ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
		if quietButton(c, p, "取消安装").Clicked() {
			in.Quit()
			in.Status = StatusWelcome
		}
	})
}

func (in *Installer) doneStep(c *ui.Context, p design.Palette) {
	ui.Text(c, "程序已安装到 "+in.TargetDir).FontSize(design.TypeSmallSize).
		LineHeight(design.TypeSmallLine).TextColor(p.InkMuted)
	ui.Row(c).Gap(design.Space2).AlignItems(ui.Center).Children(func() {
		ui.Switch(c, &in.StartWhenDone)
		ui.Text(c, "完成后启动 "+in.AppName).FontSize(design.TypeSmallSize).TextColor(p.InkMuted)
	})
	ui.Spacer(c).Grow(1)
	ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
		if primaryButton(c, "完成").Clicked() {
			if in.StartWhenDone && in.Launch != nil {
				target := in.InstalledPath()
				if in.Update != nil {
					go func() { _ = in.Launch(target) }()
				} else {
					_ = in.Launch(target)
				}
			}
			in.requestClose()
		}
	})
}

func (in *Installer) failedStep(c *ui.Context, p design.Palette) {
	ui.Text(c, in.Err).FontSize(design.TypeSmallSize).LineHeight(design.TypeBodyLine).TextColor(p.Danger)
	ui.Text(c, "可以修改安装位置后重试；已经写入的文件会留在原处。").
		FontSize(design.TypeCaptionSize).LineHeight(design.TypeCaptionLine).TextColor(p.InkTertiary)
	ui.Spacer(c).Grow(1)
	ui.Row(c).FillWidth().Gap(design.Space2).Justify(ui.End).Children(func() {
		if quietButton(c, p, "返回").Clicked() {
			in.Status = StatusWelcome
			in.Err = ""
		}
		if primaryButton(c, "重试").Clicked() {
			in.Start()
		}
	})
}

func primaryButton(c *ui.Context, label string) ui.Element {
	button := ui.PrimaryButton(c, label).Cursor(ui.CursorPointer).Height(design.ControlHeightLarge).
		Padding(0, design.Space4).Radius(design.RadiusControl).
		FontSize(design.TypeUISize).FontWeight(600).Transition(motionPress)
	if button.Pressed() {
		button.Scale(0.97, 0.97)
	}
	return button
}

func quietButton(c *ui.Context, p design.Palette, label string) ui.Element {
	button := ui.Button(c, label).Cursor(ui.CursorPointer).Height(design.ControlHeightLarge).
		Padding(0, design.Space3).Radius(design.RadiusControl).
		Background(ui.Transparent).Border(1, p.Rule).TextColor(p.Ink).
		FontSize(design.TypeSmallSize).Transition(motionPress)
	if button.Hovered() {
		button.Background(p.Hover)
	}
	if button.Pressed() {
		button.Scale(0.97, 0.97)
	}
	return button
}

func textAction(c *ui.Context, p design.Palette, label string) ui.Element {
	button := ui.Button(c, label).Cursor(ui.CursorPointer).Height(design.ControlHeightSmall).
		Padding(0, design.Space2).Radius(design.RadiusTight).
		Background(ui.Transparent).Border(0, ui.Transparent).
		TextColor(p.InkMuted).FontSize(design.TypeCaptionSize).Transition(motionPress)
	if button.Hovered() {
		button.Background(p.Hover).TextColor(p.Accent)
	}
	if button.Pressed() {
		button.Scale(0.97, 0.97)
	}
	return button
}

func installerPlaces(defaultDir string) []filedialog.Place {
	var places []filedialog.Place
	seen := map[string]bool{}
	add := func(label, path string) {
		if path == "" || seen[path] {
			return
		}
		if info, err := os.Stat(path); err != nil || !info.IsDir() {
			return
		}
		seen[path] = true
		places = append(places, filedialog.Place{Label: label, Path: path})
	}
	if home, err := os.UserHomeDir(); err == nil {
		add("主目录", home)
		add("桌面", filepath.Join(home, "Desktop"))
	}
	if defaultDir != "" {
		add("默认上级", filepath.Dir(defaultDir))
	}
	if runtime.GOOS == "windows" {
		for drive := byte('C'); drive <= 'Z'; drive++ {
			root := string(drive) + `:\`
			add(string(drive)+": 盘", root)
		}
	} else {
		add("根目录", "/")
	}
	return places
}
