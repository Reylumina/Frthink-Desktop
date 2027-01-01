// Package filedialog is the product's own file and folder picker. It replaces
// the platform dialog so every surface that chooses a path keeps the
// application's type, spacing and theme, and so the setup program can offer the
// same folder choice without depending on the application package.
//
// The package owns the picker's state machine, its filesystem actions and its
// drawing. The caller decides when to show it and what to do with the chosen
// path.
package filedialog

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
)

// Mode is what a confirm picks.
type Mode int

const (
	// ModeOpen picks an existing file.
	ModeOpen Mode = iota
	// ModeSave picks a path, confirming an overwrite with a second press.
	ModeSave
	// ModeDir picks the directory that is open.
	ModeDir
)

// Place is a shortcut in the picker's left column, such as Desktop or a folder
// the user pinned.
type Place struct {
	Label string
	Path  string
}

// Dialog is the picker's state machine and its drawing.
type Dialog struct {
	Mode  Mode
	Title string
	Dir   string
	Name  string
	// Exts filters the list and completes a save name. Empty means every file.
	Exts []string
	// Places are the pinned shortcuts; the caller fills them, so the package
	// never guesses at the user's folders.
	Places []Place
	// Err is the current problem with the typed name or the directory.
	Err string

	entries []entry
	pending string
	preview preview

	newFolderOpen bool
	newFolderName string
	renameTarget  string
	renameDraft   string

	rev *ui.Signal[uint64]
}

type entry struct {
	name string
	dir  bool
}

type preview struct {
	name  string
	lines []string
	image ui.ImageSource
	err   string
}

// Begin opens the picker at dir with name as the initial file name and loads
// the list.
func (d *Dialog) Begin(dir, name string) {
	d.Exts = NormalizeExtensions(d.Exts)
	d.Dir = existingDirOrHome(dir)
	d.Name = name
	d.Err = ""
	d.pending = ""
	d.preview = preview{}
	d.Reload()
}

func existingDirOrHome(dir string) string {
	cur := strings.TrimSpace(dir)
	for cur != "" {
		if info, err := os.Stat(cur); err == nil && info.IsDir() {
			return cur
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	return homeDir()
}

// Reload rereads the current directory.
func (d *Dialog) Reload() {
	entries, err := os.ReadDir(d.Dir)
	if err != nil {
		d.entries = nil
		d.Err = "无法读取这个文件夹：" + err.Error()
		return
	}
	d.entries = d.entries[:0]
	d.Err = ""
	for _, item := range entries {
		name := item.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		isDir := item.IsDir()
		if !isDir && d.Mode != ModeDir && len(d.Exts) > 0 && !HasAnyExtension(name, d.Exts) {
			continue
		}
		d.entries = append(d.entries, entry{name: name, dir: isDir})
	}
	slices.SortFunc(d.entries, func(left, right entry) int {
		if left.dir != right.dir {
			if left.dir {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(left.name), strings.ToLower(right.name))
	})
}

// Navigate switches directories, clearing the typed name and the preview.
func (d *Dialog) Navigate(dir string) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		d.Err = "路径无效：" + err.Error()
		return
	}
	if info, err := os.Stat(abs); err != nil || !info.IsDir() {
		d.Err = "文件夹不存在"
		return
	}
	d.Dir = abs
	d.Name = ""
	d.pending = ""
	d.preview = preview{}
	d.Reload()
}

// Select picks a row: a directory navigates, a file fills the name and loads
// the preview.
func (d *Dialog) Select(item entry) {
	if item.dir {
		d.Navigate(filepath.Join(d.Dir, item.name))
		return
	}
	d.Name = item.name
	d.pending = ""
	d.Err = ""
	d.loadPreview(filepath.Join(d.Dir, item.name))
}

// Confirm validates the current choice and returns its path. A save onto an
// existing file needs a second confirm, so nothing is overwritten by accident.
func (d *Dialog) Confirm() (string, bool) {
	if d.Mode == ModeDir {
		return d.confirmDirectory()
	}
	name := strings.TrimSpace(d.Name)
	if name == "" {
		d.Err = "请选择一个文件或输入文件名"
		return "", false
	}
	path := d.resolveName(name)
	if d.Mode == ModeSave {
		return d.confirmSave(path)
	}
	return d.confirmOpen(path)
}

func (d *Dialog) confirmDirectory() (string, bool) {
	if d.Dir == "" {
		d.Err = "请选择一个文件夹"
		return "", false
	}
	return d.Dir, true
}

func (d *Dialog) resolveName(name string) string {
	if filepath.IsAbs(name) || d.Dir == "" {
		return name
	}
	return filepath.Join(d.Dir, name)
}

func (d *Dialog) confirmSave(path string) (string, bool) {
	if exts := NormalizeExtensions(d.Exts); len(exts) > 0 && !HasAnyExtension(path, exts) {
		path += "." + exts[0]
	}
	if info, err := os.Stat(path); err == nil && !info.IsDir() && d.pending != path {
		d.pending = path
		d.Err = "同名文件已存在，再次点保存覆盖"
		return "", false
	}
	return path, true
}

func (d *Dialog) confirmOpen(path string) (string, bool) {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		d.Err = "请选择要打开的文件"
		return "", false
	}
	return path, true
}

// CreateFolder creates a subfolder under the current directory and reloads.
func (d *Dialog) CreateFolder(name string) error {
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
		d.Err = "请输入有效的文件夹名称"
		return os.ErrInvalid
	}
	target := filepath.Join(d.Dir, name)
	if err := os.MkdirAll(target, 0o755); err != nil {
		d.Err = "创建文件夹失败：" + err.Error()
		return err
	}
	d.Err = ""
	d.newFolderOpen = false
	d.newFolderName = ""
	d.Reload()
	d.Name = name
	return nil
}

// RenameEntry renames an existing file or folder inside the current directory.
func (d *Dialog) RenameEntry(oldName, newName string) error {
	oldName = strings.TrimSpace(oldName)
	newName = strings.TrimSpace(newName)
	if oldName == "" || newName == "" || newName == "." || newName == ".." ||
		strings.ContainsAny(newName, `/\`) {
		d.Err = "请输入有效的新名称"
		return os.ErrInvalid
	}
	if oldName == newName {
		d.renameTarget = ""
		d.renameDraft = ""
		return nil
	}
	oldPath := filepath.Join(d.Dir, oldName)
	newPath := filepath.Join(d.Dir, newName)
	if _, err := os.Stat(newPath); err == nil {
		d.Err = "同名文件或文件夹已存在"
		return os.ErrExist
	}
	if err := os.Rename(oldPath, newPath); err != nil {
		d.Err = "重命名失败：" + err.Error()
		return err
	}
	d.Err = ""
	d.renameTarget = ""
	d.renameDraft = ""
	d.Reload()
	d.Name = newName
	return nil
}

// HasAnyExtension reports whether name ends with one of exts, case-insensitively.
func HasAnyExtension(name string, exts []string) bool {
	lower := strings.ToLower(name)
	for _, ext := range exts {
		ext = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(ext)), ".")
		if ext != "" && strings.HasSuffix(lower, "."+ext) {
			return true
		}
	}
	return false
}

// NormalizeExtensions trims each extension and removes the optional leading
// dot, so callers can pass either "json" or ".json" consistently.
func NormalizeExtensions(exts []string) []string {
	if len(exts) == 0 {
		return exts
	}
	out := make([]string, 0, len(exts))
	for _, ext := range exts {
		ext = strings.TrimPrefix(strings.TrimSpace(ext), ".")
		if ext != "" {
			out = append(out, ext)
		}
	}
	return out
}

func homeDir() string {
	if home, err := os.UserHomeDir(); err == nil {
		return home
	}
	return "."
}

// revSignal returns the signal that wakes the retained picker after a state
// change, creating it on first use.
func (d *Dialog) revSignal() *ui.Signal[uint64] {
	if d.rev == nil {
		d.rev = ui.NewSignal[uint64](0)
	}
	return d.rev
}

// changed asks the retained view to rebuild after a state change.
func (d *Dialog) changed() {
	rev := d.revSignal()
	rev.Set(rev.Peek() + 1)
}
