package app

import (
	"os"
	"path/filepath"

	"github.com/egoist/mygo/ui"

	"frthink/internal/filedialog"
)

// fileDialogState is the writer's side of the shared picker: the dialog itself
// lives in internal/filedialog so the setup program can offer the same window.
type fileDialogState struct {
	dialog filedialog.Dialog
	accept func(string)
}

func (a *App) showOpenFile(title string, exts []string, accept func(string)) {
	a.showFileDialog(title, "open", "", exts, accept)
}

func (a *App) showSaveFile(title, defaultName string, exts []string, accept func(string)) {
	a.showFileDialog(title, "save", defaultName, exts, accept)
}

// showOpenFolder uses the in-window picker; the native open dialog selects
// files, not folders.
func (a *App) showOpenFolder(title string, accept func(string)) {
	a.openInWindowFileDialog(title, "dir", a.lastFileDir, "", nil, accept)
}

func (a *App) showFileDialog(title, mode, defaultName string, exts []string, accept func(string)) {
	dir := a.lastFileDir
	if a.window != nil {
		go func() {
			path, ok, fallback := showNativeFileDialog(title, mode, dir, defaultName, exts)
			if fallback {
				a.Update(func() {
					a.openInWindowFileDialog(title, mode, dir, defaultName, exts, accept)
				})
				return
			}
			if !ok {
				return
			}
			a.Update(func() {
				a.lastFileDir = filepath.Dir(path)
				if accept != nil {
					accept(path)
				}
				a.Invalidate()
			})
		}()
		return
	}
	a.openInWindowFileDialog(title, mode, dir, defaultName, exts, accept)
}

func (a *App) openInWindowFileDialog(title, mode, dir, defaultName string, exts []string, accept func(string)) {
	a.fileDialog = fileDialogState{
		dialog: filedialog.Dialog{
			Mode:   fileDialogMode(mode),
			Title:  title,
			Exts:   exts,
			Places: a.filePlaces(),
		},
		accept: accept,
	}
	a.fileDialog.dialog.Begin(dir, defaultName)
	a.fileDialogOpen = true
	a.Invalidate()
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
func (a *App) filePlaces() []filedialog.Place {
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

// fileDialogView draws one frame of the picker and applies its result: closing
// hides the sheet, accepting remembers the folder and hands the path back.
func (a *App) fileDialogView(c *ui.Context) {
	result := a.fileDialog.dialog.View(c)
	switch {
	case result.Closed:
		a.clearFileDialog()
	case result.Accepted:
		accept := a.fileDialog.accept
		a.clearFileDialog()
		if info, err := os.Stat(result.Path); err == nil && info.IsDir() {
			a.lastFileDir = result.Path
		} else {
			a.lastFileDir = filepath.Dir(result.Path)
		}
		if accept != nil {
			accept(result.Path)
		}
		a.Invalidate()
	}
}

// clearFileDialog drops the picker and its directory listing so a large
// listing is not retained after the sheet closes.
func (a *App) clearFileDialog() {
	a.fileDialogOpen = false
	a.fileDialog = fileDialogState{}
}
