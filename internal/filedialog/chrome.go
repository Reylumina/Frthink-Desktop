package filedialog

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
)

// The picker draws its own controls rather than reusing the application's, so
// the package stays free of the app. They follow the same token scale and the
// same hover and press feedback.
var transitionHover = ui.ElementTransition{
	Duration: 120 * time.Millisecond,
	Ease:     ui.EaseOut,
	Colors:   true,
}

func iconButton(c *ui.Context, glyph *ui.SVG, label string) ui.Element {
	p := design.For(c.Theme())
	button := ui.ButtonBase(c).Label(label).Size(design.ControlHeightSmall, design.ControlHeightSmall).
		Center().Radius(design.RadiusTight).Background(ui.Transparent).Transition(transitionHover)
	button.Children(func() {
		ui.Icon(c, glyph).Size(16, 16).TextColor(p.InkTertiary)
	})
	if button.Hovered() {
		button.Background(p.Hover)
	}
	return button
}

func quietButton(c *ui.Context, p design.Palette, label string) ui.Element {
	button := ui.Button(c, label).Height(design.ControlHeight).Padding(0, design.Space3).
		Radius(design.RadiusControl).Background(ui.Transparent).Border(1, p.Rule).
		TextColor(p.Ink).FontSize(design.TypeCaptionSize).Transition(transitionHover)
	if button.Hovered() {
		button.Background(p.Hover)
	}
	return button
}

func primaryButton(c *ui.Context, label string) ui.Element {
	button := ui.PrimaryButton(c, label).Height(design.ControlHeight).Padding(0, design.Space4).
		Radius(design.RadiusControl).FontSize(design.TypeCaptionSize).FontWeight(600)
	if button.Pressed() {
		button.Scale(0.98, 0.98)
	}
	return button
}

// previewBytes is how much of a file the preview reads: enough for a screen of
// text, small enough that a five-hundred-page manuscript never loads to show
// twelve lines.
const previewBytes = 8 << 10

// previewLines is how many lines the preview shows.
const previewLines = 12

// loadPreview fills the preview column for one file. Images show scaled, text
// shows its first lines, and everything else says why it cannot be shown.
func (d *Dialog) loadPreview(path string) {
	d.preview = preview{name: filepath.Base(path)}
	info, err := os.Stat(path)
	if err != nil {
		d.preview.err = "无法读取这个文件"
		return
	}
	if info.IsDir() {
		d.preview = preview{}
		return
	}
	if info.Size() > 32<<20 {
		d.preview.err = "文件太大，暂不预览"
		return
	}
	file, err := os.Open(path)
	if err != nil {
		d.preview.err = "无法读取这个文件"
		return
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, previewBytes))
	if err != nil {
		d.preview.err = "无法读取这个文件"
		return
	}
	if isImage(path) {
		if image, err := ui.DecodeImage(data); err == nil {
			d.preview.image = image
			return
		}
	}
	if !looksLikeText(data) {
		d.preview.err = "二进制文件，无法预览"
		return
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	lines := strings.Split(text, "\n")
	if len(lines) > previewLines {
		lines = lines[:previewLines]
	}
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " \t")
	}
	d.preview.lines = lines
}

func isImage(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp":
		return true
	}
	return false
}

// looksLikeText rejects content with NUL bytes, which is the cheap and reliable
// test for a binary file among UTF-8 and UTF-16 text.
func looksLikeText(data []byte) bool {
	if len(data) == 0 {
		return true
	}
	head := data
	if len(head) > 512 {
		head = head[:512]
	}
	if bytes.IndexByte(head, 0) >= 0 {
		return false
	}
	return true
}
