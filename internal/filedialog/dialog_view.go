package filedialog

import (
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
	"frthink/internal/kit"
)

// View builds the file picker and reports the path the author chose.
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
