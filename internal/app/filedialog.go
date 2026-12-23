package app

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/filedialog"
)

// fileDialogState is the writer's side of the shared picker: the dialog itself
// lives in internal/filedialog so the setup program can offer the same window.
type fileDialogState struct {
	dialog filedialog.Dialog
	accept func(string)
}

type fileDialogUIState struct {
	fileDialogOpen *ui.Signal[bool]
	fileDialog     fileDialogState
	lastFileDir    string
}

// openFileSaveDialog opens the native file-save dialog and runs onSave on the
// chosen path.
func (a *App) openFileSaveDialog(title, defaultName string, onSave func(path string)) {
	a.showSaveFile(title, defaultName, []string{"json"}, func(path string) {
		if strings.TrimSpace(path) != "" {
			onSave(path)
		}
	})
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
	exts = filedialog.NormalizeExtensions(exts)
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
	writeSignal(a, a.fileDialogOpen, true)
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
func (a *App) fileDialogView() {
	a.fileDialog.dialog.View(func(path string) {
		accept := a.fileDialog.accept
		a.clearFileDialog()
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			a.lastFileDir = path
		} else {
			a.lastFileDir = filepath.Dir(path)
		}
		if accept != nil {
			accept(path)
		}
		a.Invalidate()
	}, func() {
		a.clearFileDialog()
	})
}

// clearFileDialog drops the picker and its directory listing so a large
// listing is not retained after the sheet closes.
func (a *App) clearFileDialog() {
	writeSignal(a, a.fileDialogOpen, false)
	a.fileDialog = fileDialogState{}
}
