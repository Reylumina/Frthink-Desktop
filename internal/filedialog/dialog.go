// Package filedialog is the product's own file and folder picker. It replaces
// the platform dialog so every surface that chooses a path keeps the
// application's type, spacing and theme, and so the setup program can offer the
// same folder choice without depending on the application package.
//
// The package owns the picker's state machine only: which directory is open,
// what the list holds, what the preview shows, and what a confirm means. The
// caller decides when to show it and what to do with the chosen path.
package filedialog

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
	"frthink/internal/kit"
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

// Result is what one frame of the picker reports.
type Result struct {
	// Closed is set when the user dismissed the picker.
	Closed bool
	// Accepted is set with Path when the user confirmed a choice.
	Accepted bool
	Path     string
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
	// accepted holds a choice made inside a row (a double click on a file);
	// View reports it at the end of the frame.
	accepted string

	newFolderOpen bool
	newFolderName string
	renameTarget  string
	renameDraft   string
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
	sort.Slice(d.entries, func(i, j int) bool {
		if d.entries[i].dir != d.entries[j].dir {
			return d.entries[i].dir
		}
		return strings.ToLower(d.entries[i].name) < strings.ToLower(d.entries[j].name)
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
		if d.Dir == "" {
			d.Err = "请选择一个文件夹"
			return "", false
		}
		return d.Dir, true
	}
	name := strings.TrimSpace(d.Name)
	if name == "" {
		d.Err = "请选择一个文件或输入文件名"
		return "", false
	}
	path := name
	if !filepath.IsAbs(path) && !strings.ContainsAny(path, `/\`) {
		path = filepath.Join(d.Dir, path)
	}
	if d.Mode == ModeSave {
		if len(d.Exts) > 0 && !HasAnyExtension(path, d.Exts) {
			path += "." + d.Exts[0]
		}
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			if d.pending != path {
				d.pending = path
				d.Err = "同名文件已存在，再次点保存覆盖"
				return "", false
			}
		}
		return path, true
	}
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
	if oldName == "" || newName == "" || newName == "." || newName == ".." || strings.ContainsAny(newName, `/\`) {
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
		if strings.HasSuffix(lower, "."+strings.ToLower(ext)) {
			return true
		}
	}
	return false
}

func homeDir() string {
	if home, err := os.UserHomeDir(); err == nil {
		return home
	}
	return "."
}

// View draws one frame and reports the user's choice, if any.
func (d *Dialog) View(c *ui.Context) Result {
	// The picker is used by the setup program too, which does not go through the
	// application's frame, so it installs the shared theme itself. Applying it
	// twice is harmless: the palette is derived from the theme's dark flag only.
	theme := *c.Theme()
	design.ApplyTheme(&theme, design.For(&theme))
	c.SetTheme(&theme)
	p := design.For(&theme)
	width := float32(820)
	if w, _ := c.Size(); w > 0 && w < width+120 {
		width = w - 72
	}
	if width < 420 {
		width = 420
	}
	height := float32(520)
	if _, h := c.Size(); h > 0 && h < height {
		height = h - 64
	}
	if height < 320 {
		height = 320
	}
	var result Result
	narrow := width < 640
	// Concrete width and height keep the picker from collapsing inside ui.Modal,
	// which auto-sizes to its child.
	ui.Column(c).Width(width).Height(height).Gap(design.Space3).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, d.Title).FontSize(design.TypeUISize).FontWeight(600).
				LineHeight(design.TypeUILine).Grow(1)
			if kit.IconButton(c, iconClose, "关闭").Clicked() {
				result.Closed = true
			}
		})

		ui.Row(c).FillWidth().Grow(1).MinHeight(0).Gap(design.Space3).AlignItems(ui.Stretch).Children(func() {
			d.placeColumn(c, p, narrow)
			ui.Box(c).Width(1).FillHeight().Background(p.Rule)
			d.listColumn(c, p)
			if narrow {
				return
			}
			ui.Box(c).Width(1).FillHeight().Background(p.Rule)
			d.previewColumn(c, p)
		})

		if d.Err != "" {
			ui.Text(c, d.Err).FontSize(design.TypeCaptionSize).
				LineHeight(design.TypeCaptionLine).TextColor(p.Danger).MaxLines(2)
		}
		if d.accepted != "" {
			result.Accepted, result.Path = true, d.accepted
			d.accepted = ""
		}

		// The name field and the buttons sit at the foot of the window, because the
		// panes above grow to fill whatever height the host window has.
		ui.Row(c).FillWidth().Gap(design.Space2).AlignItems(ui.Center).Children(func() {
			if d.Mode == ModeDir {
				ui.Text(c, d.Dir).FontSize(design.TypeSmallSize).Grow(1).MaxLines(1).
					TextColor(p.InkMuted)
			} else {
				field := kit.CompactTextInput(c, &d.Name).Placeholder("文件名").Grow(1).
					OnSubmit(func() {
						if path, ok := d.Confirm(); ok {
							result.Accepted, result.Path = true, path
						}
					})
				field.AutoFocus()
			}
			if kit.QuietButton(c, "取消").Clicked() {
				result.Closed = true
			}
			if kit.PrimaryButtonHeight(c, d.confirmLabel(), design.ControlHeight).Clicked() {
				if path, ok := d.Confirm(); ok {
					result.Accepted, result.Path = true, path
				}
			}
		})
	})
	return result
}

func (d *Dialog) confirmLabel() string {
	switch d.Mode {
	case ModeSave:
		return "保存"
	case ModeDir:
		return "选择此文件夹"
	}
	return "打开"
}

func (d *Dialog) placeColumn(c *ui.Context, p design.Palette, narrow bool) {
	width := float32(140)
	if narrow {
		width = 104
	}
	ui.Scroll(c).Width(width).FillHeight().MinHeight(0).Scrollbars(false).Children(func() {
		ui.Column(c).FillWidth().Gap(2).Children(func() {
			for _, place := range d.Places {
				active := place.Path == d.Dir
				row := ui.ButtonBase(c).Label(place.Label).FillWidth().Height(design.ControlHeightSmall).
					Padding(0, design.Space2).Gap(design.Space1).Radius(design.RadiusTight).
					Cursor(ui.CursorPointer).Justify(ui.Start).Transition(kit.MotionHover)
				if active {
					row.Background(p.Hover)
				}
				row.Children(func() {
					ui.Icon(c, iconFolder).Size(14, 14).TextColor(p.InkTertiary)
					ui.Text(c, place.Label).FontSize(design.TypeCaptionSize).TextColor(p.Ink).MaxLines(1)
				})
				if row.Clicked() {
					d.Navigate(place.Path)
				}
			}
		})
	})
}

func (d *Dialog) listColumn(c *ui.Context, p design.Palette) {
	ui.Column(c).Grow(1).MinWidth(0).Gap(design.Space2).Children(func() {
		ui.Row(c).FillWidth().Gap(design.Space1).AlignItems(ui.Center).Children(func() {
			up := kit.IconButton(c, iconUp, "上一级")
			if filepath.Dir(d.Dir) == d.Dir {
				up.Disabled(true)
			} else if up.Clicked() {
				d.Navigate(filepath.Dir(d.Dir))
			}
			ui.Text(c, d.Dir).FontSize(design.TypeCaptionSize).TextColor(p.InkTertiary).
				MaxLines(1).Grow(1)
			if kit.QuietButton(c, "新建文件夹").Clicked() {
				d.newFolderOpen = !d.newFolderOpen
				d.renameTarget = ""
				if d.newFolderOpen && d.newFolderName == "" {
					d.newFolderName = "新建文件夹"
				}
			}
			if d.Name != "" && !strings.ContainsAny(d.Name, `/\`) {
				if kit.QuietButton(c, "重命名").Clicked() {
					d.renameTarget = d.Name
					d.renameDraft = d.Name
					d.newFolderOpen = false
				}
			}
		})
		if d.newFolderOpen {
			ui.Row(c).FillWidth().Gap(design.Space2).AlignItems(ui.Center).Children(func() {
				kit.CompactTextInput(c, &d.newFolderName).Placeholder("新文件夹名称").Grow(1).
					OnSubmit(func() { _ = d.CreateFolder(d.newFolderName) })
				if kit.PrimaryButtonHeight(c, "创建", design.ControlHeight).Clicked() {
					_ = d.CreateFolder(d.newFolderName)
				}
				if kit.QuietButton(c, "取消").Clicked() {
					d.newFolderOpen = false
				}
			})
		}
		if d.renameTarget != "" {
			ui.Row(c).FillWidth().Gap(design.Space2).AlignItems(ui.Center).Children(func() {
				kit.CompactTextInput(c, &d.renameDraft).Placeholder("新名称").Grow(1).
					OnSubmit(func() { _ = d.RenameEntry(d.renameTarget, d.renameDraft) })
				if kit.PrimaryButtonHeight(c, "确定", design.ControlHeight).Clicked() {
					_ = d.RenameEntry(d.renameTarget, d.renameDraft)
				}
				if kit.QuietButton(c, "取消").Clicked() {
					d.renameTarget = ""
				}
			})
		}
		ui.Scroll(c).Grow(1).MinHeight(0).KeepScrollbars(true).Children(func() {
			ui.Column(c).Gap(2).Children(func() {
				if len(d.entries) == 0 && d.Err == "" {
					ui.Text(c, "这个文件夹里没有可选文件").FontSize(design.TypeCaptionSize).
						TextColor(p.InkTertiary).Padding(design.Space2, design.Space1)
				}
				for _, item := range d.entries {
					selected := d.Name == item.name
					row := ui.ButtonBase(c).Label(item.name).FillWidth().
						Height(design.ControlHeight).Padding(0, design.Space2).
						Gap(design.Space2).Radius(design.RadiusTight).
						Justify(ui.Start).Transition(kit.MotionHover)
					if selected {
						row.Background(p.Hover)
					}
					row.Children(func() {
						if item.dir {
							ui.Icon(c, iconFolder).Size(15, 15).TextColor(p.Accent)
						} else {
							ui.Icon(c, iconFile).Size(15, 15).TextColor(p.InkTertiary)
						}
						ui.Text(c, item.name).FontSize(design.TypeCaptionSize).
							TextColor(p.Ink).MaxLines(1)
					})
					if row.DoubleClicked() {
						d.Select(item)
						if !item.dir {
							// A double click on a file confirms it, as the
							// platform dialogs do.
							if path, ok := d.Confirm(); ok {
								d.finish(path)
								return
							}
						}
					} else if row.Clicked() {
						d.Select(item)
					}
				}
			})
		})
	})
}

// finish is the picker's own shortcut for a double click: it records the
// accepted path where the caller reads it next frame.
func (d *Dialog) finish(path string) {
	d.Name = path
	d.Err = ""
}

func (d *Dialog) previewColumn(c *ui.Context, p design.Palette) {
	ui.Column(c).Width(240).Gap(design.Space2).Children(func() {
		ui.Text(c, "预览").FontSize(design.TypeCaptionSize).TextColor(p.InkTertiary)
		if d.preview.image != nil {
			ui.Image(c, d.preview.image).FillWidth().Height(160).Fit(ui.Contain).
				Radius(design.RadiusControl)
			return
		}
		if d.preview.name == "" {
			ui.Text(c, "选择一个文件查看内容").FontSize(design.TypeCaptionSize).
				LineHeight(design.TypeCaptionLine).TextColor(p.InkTertiary)
			return
		}
		if d.preview.err != "" {
			ui.Text(c, d.preview.err).FontSize(design.TypeCaptionSize).
				LineHeight(design.TypeCaptionLine).TextColor(p.InkTertiary).MaxLines(3)
			return
		}
		ui.Text(c, d.preview.name).FontSize(design.TypeCaptionSize).FontWeight(500).MaxLines(1)
		ui.Column(c).Gap(2).Children(func() {
			for _, line := range d.preview.lines {
				ui.Text(c, line).FontSize(design.TypeCaptionSize).
					LineHeight(design.TypeCaptionLine).TextColor(p.InkMuted).MaxLines(1)
			}
		})
	})
}
