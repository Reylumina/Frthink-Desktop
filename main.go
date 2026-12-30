// Command frthink is the desktop port of Frthink. The window is native
// MyGo UI; no webview and no frontend build are involved.
package main

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime/debug"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"frthink/assets"
	"frthink/internal/app"
	"frthink/internal/core/store"
	"frthink/internal/design"
	"frthink/internal/engine/workspace"
	"frthink/internal/kit"
	"frthink/internal/version"
)

const (
	appName    = version.AppName
	appVersion = version.Version
)

// windowSizeFor fits the default window inside a work area expressed in DIPs.
func windowSizeFor(workWidth, workHeight int) (width, height int) {
	width, height = 1440, 900
	if workWidth > 0 {
		if available := workWidth - 24; available > 0 && width > available {
			width = available
		}
	}
	if workHeight > 0 {
		if available := workHeight - 24; available > 0 && height > available {
			height = available
		}
	}
	return width, height
}

// windowBoundsFor centers the default window in a display work area. The work
// area is in DIPs and its origin may be negative on a monitor left of or above
// the primary one.
func windowBoundsFor(work mygo.Rectangle) mygo.Rectangle {
	if work.Width <= 0 || work.Height <= 0 {
		return mygo.Rectangle{Width: 1440, Height: 900}
	}
	width, height := windowSizeFor(work.Width, work.Height)
	return mygo.Rectangle{
		X:      work.X + (work.Width-width)/2,
		Y:      work.Y + (work.Height-height)/2,
		Width:  width,
		Height: height,
	}
}

// launchDisplay is the display under the pointer, with the primary display as
// the fallback when the pointer cannot be mapped to one.
func launchDisplay() mygo.Display {
	display := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
	if display.WorkArea.Width <= 0 || display.WorkArea.Height <= 0 {
		return mygo.Screen.PrimaryDisplay()
	}
	return display
}

// windowStateFile keeps MyGo's window state beside the app's data, so the
// release and debug executables share the same remembered position.
type windowStateFile struct {
	path string
}

func (s windowStateFile) LoadWindowStates() (map[string]mygo.WindowState, error) {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var states map[string]mygo.WindowState
	if err := json.Unmarshal(data, &states); err != nil {
		return nil, err
	}
	return states, nil
}

func (s windowStateFile) SaveWindowStates(states map[string]mygo.WindowState) error {
	data, err := json.MarshalIndent(states, "", "  ")
	if err != nil {
		return err
	}
	return store.WriteFileAtomic(s.path, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
}

func main() {
	// Keep Go heap growth bounded for a lightweight desktop footprint.
	debug.SetMemoryLimit(256 << 20)
	root, err := store.DefaultRoot()
	if err != nil {
		slog.Error("resolve data directory", "err", err)
		os.Exit(1)
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		slog.Error("create data directory", "root", root, "err", err)
		os.Exit(1)
	}
	if code := run(root); code != 0 {
		os.Exit(code)
	}
}

func run(root string) int {
	defer func() {
		if r := recover(); r != nil {
			if writeErr := workspace.WriteCrashReport(root, r, debug.Stack()); writeErr != nil {
				slog.Error("write crash report", "root", root, "err", writeErr)
			}
			panic(r)
		}
	}()
	st, err := store.New(root, nil)
	if err != nil {
		slog.Error("open data store", "root", root, "err", err)
		return 1
	}
	mygo.App.SetName(appName)
	mygo.App.SetVersion(appVersion)
	// The key must exist before app.New reads encrypted shared sources or
	// settings; otherwise a first frame would see an empty library and the
	// next save could overwrite the real file.
	cipher := loadCipher(root)
	if cipher == nil {
		slog.Error("无法初始化书稿密钥，已停止启动以免写入明文")
		return 1
	}
	st.Cipher = cipher
	application := app.New(workspace.New(st))
	mygo.App.SetWindowStateStore(windowStateFile{path: filepath.Join(root, "window-state.json")})

	mygo.App.WhenReady(func() {
		// Open on the display under the pointer, then let StateKey restore the
		// last position and size on subsequent launches.
		bounds := windowBoundsFor(launchDisplay().WorkArea)
		if icon, err := ui.DecodeBitmapScaled(assets.IconPNG, 256); err == nil {
			application.SetIcon(icon)
		}
		themeName := application.ThemeName()
		lightShell := design.PaletteFor(themeName, false).Shell
		darkShell := design.PaletteFor(themeName, true).Shell
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:             version.AppName,
			Position:          &mygo.Point{X: bounds.X, Y: bounds.Y},
			Width:             bounds.Width,
			Height:            bounds.Height,
			MinWidth:          480,
			MinHeight:         360,
			StateKey:          "main",
			TitleBarStyle:     mygo.TitleBarHidden,
			TitleBarHeight:    int(kit.WindowTitleBarHeight),
			HideWindowButtons: true,
			Vibrancy:          mygo.VibrancyGlass,
			BackgroundColor:   fmt.Sprintf("light-dark(#%02X%02X%02X, #%02X%02X%02X)", lightShell.R, lightShell.G, lightShell.B, darkShell.R, darkShell.G, darkShell.B),
			Content:           ui.View(application.View),
		})
		if err := win.SetIcon(assets.IconPNG); err != nil {
			slog.Warn("set window icon", "err", err)
		}
		application.SetWindow(win)
		application.StartPCCoreIfEnabled()
		application.StartAutoUpdateCheck()
		win.OnClose(func(_ *mygo.CloseEvent) {
			application.Close()
		})
		mygo.App.SetMenu(buildMenu(application))
	})
	if err := mygo.App.Run(); err != nil {
		slog.Error("run application", "err", err)
		return 1
	}
	return 0
}

func buildMenu(a *app.App) *mygo.Menu {
	return mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu},
		{Label: "文件", Submenu: []*mygo.MenuItem{
			{Label: "新建书项目", Accelerator: "CmdOrCtrl+N", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.NewProject("")
			}},
			{Label: "导入书项目存档…", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.ImportArchive()
			}},
			{Label: "导入全量存档…", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.ImportFullBackup()
			}},
			{Label: "导出当前书…", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.ExportCurrentProject()
			}},
			{Label: "导出全量存档…", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.ExportFullBackup()
			}},
			{Label: "关闭书项目", Accelerator: "CmdOrCtrl+W", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.CloseProject()
			}},
			mygo.Separator(),
			{Label: "设置", Accelerator: "CmdOrCtrl+,", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.ShowSettings()
			}},
			mygo.Separator(),
			{Role: mygo.RoleQuit},
		}},
		{Role: mygo.RoleEditMenu},
		{Role: mygo.RoleViewMenu},
		{Role: mygo.RoleWindowMenu},
	})
}

// loadCipher keeps the payload key in the OS credential store. If the
// store is unavailable (some Linux sessions without a keyring), it falls
// back to a per-user key file with mode 0600. The key file belongs to the
// data directory and outranks the credential: the credential is per user,
// not per data directory, so a second store root or an app identity from a
// previous build name must not re-key books that already exist here. When
// the two disagree, the file key is written back to the credential.
func loadCipher(root string) *store.Cipher {
	if fileKey, ok := readKeyFile(root); ok {
		key, err := mygo.Secrets.Get("frthink.payload-key")
		if err != nil || !bytes.Equal(key, fileKey) {
			if setErr := mygo.Secrets.Set("frthink.payload-key", fileKey); setErr != nil {
				slog.Warn("sync payload key to credential store", "err", setErr)
			}
		}
		return cipherFrom(fileKey)
	}
	key, err := mygo.Secrets.Get("frthink.payload-key")
	switch {
	case err == nil && len(key) == 32:
		if writeErr := writeKeyFile(root, key); writeErr != nil {
			slog.Warn("write payload key file", "err", writeErr)
		}
		return cipherFrom(key)
	case errors.Is(err, mygo.ErrSecretNotFound):
		return generatePayloadCipher(root, true)
	case err != nil:
		slog.Warn("read payload key from credential store", "err", err)
		// Never generate a new key over an unreadable keyring: a transient
		// keyring failure would write a replacement .payload-key that shadows
		// the real key on future launches.
		return nil
	default:
		// Keyring succeeded without error but returned a non-32-byte value.
		return generatePayloadCipher(root, false)
	}
}

func generatePayloadCipher(root string, storeInCredential bool) *store.Cipher {
	key := make([]byte, 32)
	if _, readErr := rand.Read(key); readErr != nil {
		slog.Warn("generate payload key", "err", readErr)
		return nil
	}
	if storeInCredential {
		if setErr := mygo.Secrets.Set("frthink.payload-key", key); setErr != nil {
			slog.Warn("store payload key in credential store", "err", setErr)
		}
	}
	// Keep a recovery copy: a keyring that is temporarily unavailable
	// must not cause a new key to be generated over existing books.
	if writeErr := writeKeyFile(root, key); writeErr != nil {
		slog.Warn("write payload key file", "err", writeErr)
		return nil
	}
	return cipherFrom(key)
}

func cipherFrom(key []byte) *store.Cipher {
	cipher, err := store.NewCipher(key)
	if err != nil {
		slog.Warn("parse payload key", "err", err)
		return nil
	}
	return cipher
}

func readKeyFile(root string) ([]byte, bool) {
	data, err := os.ReadFile(filepath.Join(root, ".payload-key"))
	if err == nil && len(data) == 32 {
		return data, true
	}
	return nil, false
}

func writeKeyFile(root string, key []byte) error {
	return os.WriteFile(filepath.Join(root, ".payload-key"), key, 0o600)
}
