package filedialog

import (
	"path/filepath"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
	"frthink/internal/kit"
)

// View builds the picker. onAccept receives the path the author confirmed and
// onClose runs when the picker is dismissed; either callback may be nil.
func (d *Dialog) View(onAccept func(string), onClose func()) {
	c := ui.Current()
	installDesign(c)
	rev := d.revSignal()
	ui.Dynamic(func() {
		rev.Get()
		d.viewBody(c, onAccept, onClose)
	})
}

// installDesign installs the desk palette for both appearances so a live
// system theme switch reaches the picker without reopening it.
func installDesign(c *ui.Context) {
	current := ui.Untrack(c.Theme)
	if current.Font == design.FontFamily && current.Radius == design.RadiusControl {
		return
	}
	base := *current
	light := base
	light.Dark = false
	design.ApplyTheme(&light, design.For(&light))
	dark := base
	dark.Dark = true
	design.ApplyTheme(&dark, design.For(&dark))
	c.SetThemes(&light, &dark)
}

func (d *Dialog) viewBody(c *ui.Context, onAccept func(string), onClose func()) {
	p := design.For(c.Theme())
	layout := dialogLayout(c)
	confirm := func() { d.accept(onAccept) }
	dismiss := func() {
		if onClose != nil {
			onClose()
		}
	}
	// Concrete width and height keep the picker from collapsing inside ui.Modal,
	// which auto-sizes to its child.
	ui.Column().Style(s.Width(layout.width), s.Height(layout.height), s.Gap(design.Space3)).Children(func() {
		d.viewHeader(dismiss)
		d.viewPanes(p, layout.narrow, onAccept)
		d.viewError(p)
		// The name field and the buttons sit at the foot of the window, because the
		// panes above grow to fill whatever height the host window has.
		d.viewFooter(p, confirm, dismiss)
	})
}

type dialogSize struct {
	width  float32
	height float32
	narrow bool
}

func dialogLayout(c *ui.Context) dialogSize {
	size := c.Size()
	width := float32(820)
	if current := size.Get().Width; current > 0 && current < width+120 {
		width = current - 72
	}
	if width < 420 {
		width = 420
	}
	height := float32(520)
	if current := size.Get().Height; current > 0 && current < height {
		height = current - 64
	}
	if height < 320 {
		height = 320
	}
	return dialogSize{width: width, height: height, narrow: width < 640}
}

func (d *Dialog) accept(onAccept func(string)) {
	if path, ok := d.Confirm(); ok {
		if onAccept != nil {
			onAccept(path)
		}
		return
	}
	d.changed()
}

func (d *Dialog) viewHeader(dismiss func()) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
		ui.Text(d.Title).Style(
			s.FontSize(design.TypeUISize),
			s.FontWeight(600),
			s.LineHeight(design.TypeUILine),
			s.Grow(1),
		)
		kit.IconButton(iconClose, "关闭").OnClick(dismiss)
	})
}

func (d *Dialog) viewPanes(p design.Palette, narrow bool, onAccept func(string)) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Grow(1),
		s.MinHeight(0),
		s.Gap(design.Space3),
		s.Align(s.Stretch),
	).Children(func() {
		d.placeColumn(p, narrow)
		ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(p.Rule))
		d.listColumn(p, onAccept)
		if narrow {
			return
		}
		ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(p.Rule))
		d.previewColumn(p)
	})
}

func (d *Dialog) viewError(p design.Palette) {
	if d.Err == "" {
		return
	}
	ui.Text(d.Err).Style(
		s.FontSize(design.TypeCaptionSize),
		s.LineHeight(design.TypeCaptionLine),
		s.TextColor(p.Danger),
		s.MaxLines(2),
	)
}

func (d *Dialog) viewFooter(p design.Palette, confirm, dismiss func()) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(design.Space2), s.Align(s.Center)).Children(func() {
		if d.Mode == ModeDir {
			ui.Text(d.Dir).Style(
				s.FontSize(design.TypeSmallSize),
				s.Grow(1),
				s.MaxLines(1),
				s.TextColor(p.InkMuted),
			)
		} else {
			field := kit.CompactTextInput(&d.Name, confirm).Placeholder("文件名").Style(s.Grow(1))
			field.AutoFocus()
		}
		kit.QuietButton("取消").OnClick(dismiss)
		kit.PrimaryButtonHeight(d.confirmLabel(), design.ControlHeight).OnClick(confirm)
	})
}

func (d *Dialog) confirmLabel() string {
	switch d.Mode {
	case ModeSave:
		return "保存"
	case ModeDir:
		return "选择此文件夹"
	default:
	}
	return "打开"
}

func (d *Dialog) placeColumn(p design.Palette, narrow bool) {
	width := float32(140)
	if narrow {
		width = 104
	}
	ui.ScrollView().Style(s.Width(width), s.Height(s.Fill), s.MinHeight(0)).Scrollbars(false).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
			ui.For(d.Places, func(place Place) string { return place.Path }, func(place Place) {
				rowStyle := s.Of(
					s.Width(s.Fill),
					s.Height(design.ControlHeightSmall),
					s.Padding(0, design.Space2),
					s.Gap(design.Space1),
					s.Radius(design.RadiusTight),
					s.Cursor(s.CursorPointer),
					s.Justify(s.Start),
					s.Hover(s.Background(p.Hover)),
					kit.MotionHover,
				)
				if place.Path == d.Dir {
					rowStyle = s.Of(rowStyle, s.Background(p.Hover))
				}
				row := ui.ButtonBase().Label(place.Label).Style(rowStyle)
				row.Children(func() {
					ui.Icon(iconFolder).Style(s.Width(14), s.Height(14), s.TextColor(p.InkTertiary))
					ui.Text(place.Label).Style(s.FontSize(design.TypeCaptionSize), s.TextColor(p.Ink), s.MaxLines(1))
				})
				row.OnClick(func() {
					d.Navigate(place.Path)
					d.changed()
				})
			})
		})
	})
}

func (d *Dialog) listColumn(p design.Palette, onAccept func(string)) {
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(design.Space2)).Children(func() {
		d.listToolbar(p)
		if d.newFolderOpen {
			create := func() {
				_ = d.CreateFolder(d.newFolderName)
				d.changed()
			}
			inlineInputBar(&d.newFolderName, "新文件夹名称", "创建", create, func() {
				d.newFolderOpen = false
				d.changed()
			})
		}
		if d.renameTarget != "" {
			rename := func() {
				_ = d.RenameEntry(d.renameTarget, d.renameDraft)
				d.changed()
			}
			inlineInputBar(&d.renameDraft, "新名称", "确定", rename, func() {
				d.renameTarget = ""
				d.changed()
			})
		}
		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).KeepScrollbars(true).Children(func() {
			ui.Column().Style(s.Gap(2)).Children(func() {
				if len(d.entries) == 0 && d.Err == "" {
					ui.Text("这个文件夹里没有可选文件").Style(
						s.FontSize(design.TypeCaptionSize),
						s.TextColor(p.InkTertiary),
						s.Padding(design.Space2, design.Space1),
					)
				}
				ui.For(d.entries, func(item entry) string { return item.name }, func(item entry) {
					d.fileEntryRow(p, item, onAccept)
				})
			})
		})
	})
}

func (d *Dialog) listToolbar(p design.Palette) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(design.Space1), s.Align(s.Center)).Children(func() {
		up := kit.IconButton(iconUp, "上一级")
		if filepath.Dir(d.Dir) == d.Dir {
			up.Disabled(true)
		} else {
			up.OnClick(func() {
				parent := filepath.Dir(d.Dir)
				d.Navigate(parent)
				d.changed()
			})
		}
		ui.Text(d.Dir).Style(
			s.FontSize(design.TypeCaptionSize),
			s.TextColor(p.InkTertiary),
			s.MaxLines(1),
			s.Grow(1),
		)
		kit.QuietButton("新建文件夹").OnClick(func() {
			d.newFolderOpen = !d.newFolderOpen
			d.renameTarget = ""
			if d.newFolderOpen && d.newFolderName == "" {
				d.newFolderName = "新建文件夹"
			}
			d.changed()
		})
		if d.Name != "" && !strings.ContainsAny(d.Name, `/\`) {
			kit.QuietButton("重命名").OnClick(func() {
				d.renameTarget = d.Name
				d.renameDraft = d.Name
				d.newFolderOpen = false
				d.changed()
			})
		}
	})
}

func inlineInputBar(draft *string, placeholder, confirmLabel string, onConfirm, onCancel func()) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(design.Space2), s.Align(s.Center)).Children(func() {
		kit.CompactTextInput(draft, onConfirm).Placeholder(placeholder).Style(s.Grow(1))
		kit.PrimaryButtonHeight(confirmLabel, design.ControlHeight).OnClick(onConfirm)
		kit.QuietButton("取消").OnClick(onCancel)
	})
}

func (d *Dialog) fileEntryRow(p design.Palette, item entry, onAccept func(string)) {
	row := ui.ButtonBase().Label(item.name).Style(fileEntryRowStyle(p, d.Name == item.name))
	row.Children(func() {
		if item.dir {
			ui.Icon(iconFolder).Style(s.Width(15), s.Height(15), s.TextColor(p.Accent))
		} else {
			ui.Icon(iconFile).Style(s.Width(15), s.Height(15), s.TextColor(p.InkTertiary))
		}
		ui.Text(item.name).Style(s.FontSize(design.TypeCaptionSize), s.TextColor(p.Ink), s.MaxLines(1))
	})
	row.OnClick(func() {
		d.Select(item)
		d.changed()
	})
	row.OnPointer(func(ev ui.PointerEvent) {
		d.handleEntryPointer(ev, item, onAccept)
	})
}

func fileEntryRowStyle(p design.Palette, selected bool) s.Attr {
	rowStyle := s.Of(
		s.Width(s.Fill),
		s.Height(design.ControlHeight),
		s.Padding(0, design.Space2),
		s.Gap(design.Space2),
		s.Radius(design.RadiusTight),
		s.Justify(s.Start),
		s.Hover(s.Background(p.Hover)),
		kit.MotionHover,
	)
	if selected {
		rowStyle = s.Of(rowStyle, s.Background(p.Hover))
	}
	return rowStyle
}

func (d *Dialog) handleEntryPointer(ev ui.PointerEvent, item entry, onAccept func(string)) {
	if ev.Kind != ui.PointerPress || ev.Clicks != 2 {
		return
	}
	d.Select(item)
	if item.dir {
		d.changed()
		return
	}
	// A double click on a file confirms it, as the platform dialogs do.
	if path, ok := d.Confirm(); ok {
		if onAccept != nil {
			onAccept(path)
		}
		return
	}
	d.changed()
}

func (d *Dialog) previewColumn(p design.Palette) {
	ui.Column().Style(s.Width(240), s.Gap(design.Space2)).Children(func() {
		ui.Text("预览").Style(s.FontSize(design.TypeCaptionSize), s.TextColor(p.InkTertiary))
		if d.preview.image != nil {
			image := d.preview.image
			ui.Image(func() ui.ImageSource { return image }).
				Fit(ui.Contain).
				Style(s.Width(s.Fill), s.Height(160), s.Radius(design.RadiusControl))
			return
		}
		if d.preview.name == "" {
			ui.Text("选择一个文件查看内容").Style(
				s.FontSize(design.TypeCaptionSize),
				s.LineHeight(design.TypeCaptionLine),
				s.TextColor(p.InkTertiary),
			)
			return
		}
		if d.preview.err != "" {
			ui.Text(d.preview.err).Style(
				s.FontSize(design.TypeCaptionSize),
				s.LineHeight(design.TypeCaptionLine),
				s.TextColor(p.InkTertiary),
				s.MaxLines(3),
			)
			return
		}
		ui.Text(d.preview.name).Style(s.FontSize(design.TypeCaptionSize), s.FontWeight(500), s.MaxLines(1))
		ui.Column().Style(s.Gap(2)).Children(func() {
			for _, line := range d.preview.lines {
				ui.Text(line).Style(
					s.FontSize(design.TypeCaptionSize),
					s.LineHeight(design.TypeCaptionLine),
					s.TextColor(p.InkMuted),
					s.MaxLines(1),
				)
			}
		})
	})
}
