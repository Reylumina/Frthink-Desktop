// Command installer is the setup program for Frthink. It ships the
// application binary inside itself and installs it per user, with a Start menu
// entry and an uninstall entry, so the release no longer depends on a
// platform-drawn installer wizard.
package main

import (
	"bytes"
	"compress/gzip"
	"embed"
	"io"
	"io/fs"
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"frthink/internal/installer"
	"frthink/internal/version"
)

const (
	appName    = version.AppName
	appVersion = version.Version
	publisher  = version.Publisher
	exeName    = version.Executable
)

// payloadFS carries the program. The release script copies the built
// executable to payload/app.exe before compiling this command; a checkout
// without it still builds, and the window then reports that the setup package
// is incomplete instead of installing nothing.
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
	wizard := installer.New(appName, appVersion, publisher, exeName, loadPayload(),
		installer.DefaultInstallDir(appName))

	mygo.App.SetName(appName + " 安装程序")
	mygo.App.SetVersion(appVersion)
	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:           appName + " 安装程序",
			Width:           720,
			Height:          560,
			MinWidth:        640,
			MinHeight:       480,
			BackgroundColor: "light-dark(#FBF9F4, #1B1815)",
			Content:         ui.View(wizard.View),
		})
		wizard.Update = win.Update
		wizard.Close = func() {
			win.Close()
		}
		win.OnClose(func(*mygo.CloseEvent) { mygo.App.Quit() })
	})
	if err := mygo.App.Run(); err != nil {
		log.Println(err)
	}
}
