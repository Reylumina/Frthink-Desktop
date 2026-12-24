// Command installer is the setup program for Frthink. It ships the
// application binary inside itself and installs it per user, with Desktop and
// Start menu shortcuts and an uninstall entry, so releases do not need a
// platform-drawn installer wizard.
package main

import (
	"bytes"
	"compress/gzip"
	"embed"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"frthink/assets"
	"frthink/internal/design"
	"frthink/internal/install"
	"frthink/internal/installer"
	"frthink/internal/kit"
	"frthink/internal/version"
)

const (
	appName    = version.AppName
	appVersion = version.Version
	publisher  = version.Publisher
	exeName    = version.Executable
)

// payloadFS carries the program. The build script compresses the built
// executable into payload/app.exe.gz before compiling this command; a checkout
// without a payload still builds, and the window then reports that the setup
// package is incomplete instead of installing nothing.
//
//go:embed all:payload
var payloadFS embed.FS

func loadPayload() []byte {
	if gz, err := fs.ReadFile(payloadFS, "payload/app.exe.gz"); err == nil {
		r, err := gzip.NewReader(bytes.NewReader(gz))
		if err != nil {
			return nil
		}
		defer func() { _ = r.Close() }()
		data, err := io.ReadAll(r)
		if err != nil {
			return nil
		}
		return data
	}
	data, err := fs.ReadFile(payloadFS, "payload/app.exe")
	if err != nil {
		return nil
	}
	return data
}

func main() {
	args := os.Args[1:]
	wizard := installer.New(appName, appVersion, publisher, exeName, loadPayload(),
		installer.DefaultInstallDir(appName))
	if silentRequested(args) {
		if pid := waitPID(args); pid > 0 {
			if !install.WaitForProcessExit(pid, 30*time.Second) {
				slog.Warn("previous process did not exit before timeout", "pid", pid)
			}
		}
		wizard.RunSilent()
		if wizard.Status == installer.StatusDone {
			if wizard.StartWhenDone && wizard.Launch != nil {
				_ = wizard.Launch(wizard.InstalledPath())
			}
			return
		}
		// A silent run that failed falls through to the wizard so the author
		// sees the reason and can retry or choose another folder.
	}
	showWizard(wizard)
}

func showWizard(wizard *installer.Installer) {
	mygo.App.SetName(appName + " 安装程序")
	mygo.App.SetVersion(appVersion)
	mygo.App.WhenReady(func() {
		lightShell := design.Light().Shell
		darkShell := design.Dark().Shell
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:             appName + " 安装程序",
			Width:             installer.WindowWidth,
			Height:            installer.WindowHeight,
			MinWidth:          installer.MinWindowWidth,
			MinHeight:         installer.MinWindowHeight,
			TitleBarStyle:     mygo.TitleBarHidden,
			TitleBarHeight:    int(kit.WindowTitleBarHeight),
			HideWindowButtons: true,
			BackgroundColor: fmt.Sprintf("light-dark(#%02X%02X%02X, #%02X%02X%02X)",
				lightShell.R, lightShell.G, lightShell.B, darkShell.R, darkShell.G, darkShell.B),
			Content: ui.View(wizard.View),
		})
		wizard.Minimize = win.Minimize
		wizard.ToggleMaximize = win.ToggleMaximize
		wizard.IsMaximized = win.IsMaximized
		wizard.Update = win.Update
		wizard.Close = win.Close
		if icon, err := ui.DecodeBitmapScaled(assets.IconPNG, 256); err == nil {
			wizard.Icon = icon
		}
		if err := win.SetIcon(assets.IconPNG); err != nil {
			slog.Warn("set window icon", "err", err)
		}
		win.OnClose(func(*mygo.CloseEvent) { mygo.App.Quit() })
	})
	if err := mygo.App.Run(); err != nil {
		slog.Error("run installer", "err", err)
	}
}

func silentRequested(args []string) bool {
	for _, arg := range args {
		switch strings.ToLower(strings.TrimSpace(arg)) {
		case "/s", "-s", "--silent", "/silent", "/quiet", "--quiet":
			return true
		}
	}
	return false
}

func waitPID(args []string) int {
	for i, raw := range args {
		arg := strings.TrimSpace(raw)
		if value, ok := strings.CutPrefix(arg, "--wait-pid="); ok {
			pid, _ := strconv.Atoi(value)
			return pid
		}
		if arg == "--wait-pid" && i+1 < len(args) {
			pid, _ := strconv.Atoi(strings.TrimSpace(args[i+1]))
			return pid
		}
	}
	return 0
}
