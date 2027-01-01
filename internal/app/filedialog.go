package app

import (
	"os"
	"path/filepath"
	"strings"

	mygo "github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"frthink/internal/filedialog"
)

// fileDialogState is the writer's side of the shared picker: the dialog itself
// lives in internal/filedialog so the setup program can offer the same window.
type fileDialogState struct {
	dialog filedialog.Dialog
	accept func(string)
}

type fileDialogController struct {
	update  func(func())
	window  func() *mygo.Window
	open    *ui.Signal[bool]
	state   fileDialogState
	lastDir string
}

func newFileDialogController(a *App) *fileDialogController {
	return &fileDialogController{
		update: a.Update,
		window: a.Window,
		open:   ui.NewSignal(false),
	}
}

// openFileSaveDialog opens the native file-save dialog and runs onSave on the
// chosen path.
func (c *fileDialogController) openFileSaveDialog(title, defaultName string, onSave func(path string)) {
	c.showSaveFile(title, defaultName, []string{"json"}, func(path string) {
		if strings.TrimSpace(path) != "" {
			onSave(path)
		}
	})
}

func (c *fileDialogController) showOpenFile(title string, exts []string, accept func(string)) {
	c.showFileDialog(title, "open", "", exts, accept)
}

func (c *fileDialogController) showSaveFile(title, defaultName string, exts []string, accept func(string)) {
	c.showFileDialog(title, "save", defaultName, exts, accept)
}

// showOpenFolder uses the in-window picker; the native open dialog selects
// files, not folders.
func (c *fileDialogController) showOpenFolder(title string, accept func(string)) {
	c.openInWindowFileDialog(title, "dir", c.lastDir, "", nil, accept)
}

func (c *fileDialogController) showFileDialog(title, mode, defaultName string, exts []string, accept func(string)) {
	exts = filedialog.NormalizeExtensions(exts)
	dir := c.lastDir
	if c.window() != nil {
		go func() {
			path, ok, fallback := showNativeFileDialog(title, mode, dir, defaultName, exts)
			if fallback {
				c.update(func() {
					c.openInWindowFileDialog(title, mode, dir, defaultName, exts, accept)
				})
				return
			}
			if !ok {
				return
			}
			c.update(func() {
				c.lastDir = filepath.Dir(path)
				if accept != nil {
					accept(path)
				}
			})
		}()
		return
	}
	c.openInWindowFileDialog(title, mode, dir, defaultName, exts, accept)
}

func (c *fileDialogController) openInWindowFileDialog(title, mode, dir, defaultName string, exts []string, accept func(string)) {
	c.state = fileDialogState{
		dialog: filedialog.Dialog{
			Mode:   fileDialogMode(mode),
			Title:  title,
			Exts:   exts,
			Places: c.filePlaces(),
		},
		accept: accept,
	}
	c.state.dialog.Begin(dir, defaultName)
	c.open.Set(true)
}

func fileDialogMode(mode string) filedialog.Mode {
	switch mode {
	case "save":
		return filedialog.ModeSave
	case "dir":
		return filedialog.ModeDir
	}
	return filedialog.ModeOpen
}

// filePlaces pins the folders the sidebar offers: the platform's known folders
// that exist on this machine, without duplicates.
func (c *fileDialogController) filePlaces() []filedialog.Place {
	places := make([]filedialog.Place, 0, 4)
	seen := map[string]bool{}
	for _, place := range systemFilePlaces() {
		if place.Path == "" || seen[place.Path] {
			continue
		}
		if info, err := os.Stat(place.Path); err != nil || !info.IsDir() {
			continue
		}
		places = append(places, place)
		seen[place.Path] = true
	}
	return places
}

// view draws one frame of the picker and applies its result: closing hides the
// sheet, accepting remembers the folder and hands the path back.
func (c *fileDialogController) view() {
	c.state.dialog.View(func(path string) {
		accept := c.state.accept
		c.clear()
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			c.lastDir = path
		} else {
			c.lastDir = filepath.Dir(path)
		}
		if accept != nil {
			accept(path)
		}
	}, func() {
		c.clear()
	})
}

// clear drops the picker and its directory listing so a large listing is not
// retained after the sheet closes.
func (c *fileDialogController) clear() {
	c.open.Set(false)
	c.state = fileDialogState{}
}
