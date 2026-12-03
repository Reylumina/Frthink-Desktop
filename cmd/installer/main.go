// Command installer is the setup program for Frthink. It ships the
// application binary inside itself and installs it per user, with a Start menu
// entry and an uninstall entry, so the release no longer depends on a
// platform-drawn installer wizard.
package main

import (
	"embed"
	"io/fs"
	"log"
	"os"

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
			Width:           520,
			Height:          460,
			MinWidth:        460,
			MinHeight:       420,
			BackgroundColor: "light-dark(#FBF9F4, #1B1815)",
			Content:         ui.View(wizard.View),
		})
		wizard.Close = func() {
			// Closing the window is the app's own path out, so the process ends
			// the same way a user would expect from the title bar.
			os.Exit(0)
		}
		win.OnClose(func(*mygo.CloseEvent) { os.Exit(0) })
	})
	if err := mygo.App.Run(); err != nil {
		log.Println(err)
	}
}
