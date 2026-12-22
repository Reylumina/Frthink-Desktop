package filedialog

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestPickerPreview writes the dialog for design review. It is skipped unless
// FRTHINK_PREVIEW is set, so a normal run never touches the tree.
func TestPickerPreview(t *testing.T) {
	if os.Getenv("FRTHINK_PREVIEW") == "" {
		t.Skip("set FRTHINK_PREVIEW=1 to write the picker preview")
	}
	dir := t.TempDir()
	writeFile(t, dir, "第三章 灯与钥匙.txt", "雨落在某城的铁皮屋顶上。某人把灯芯压低，听见门外有人停下。\n他没有回头，只把桌上的铜钥匙收进掌心。\n“谁？”他问。\n没有人应。檐下的水一滴一滴落在石阶上。\n")
	writeFile(t, dir, "第四章 某门.txt", "封了七年的某门，锁孔里有新磨的铜光。\n")
	writeFile(t, dir, "notes.md", "# 笔记\n")
	if err := os.MkdirAll(filepath.Join(dir, "旧稿"), 0o755); err != nil {
		t.Fatal(err)
	}

	d := Dialog{
		Mode:   ModeOpen,
		Title:  "导入正文",
		Exts:   []string{"txt"},
		Places: []Place{{Label: "主目录", Path: dir}, {Label: "文档", Path: dir}},
	}
	d.Begin(dir, "")
	for _, item := range d.entries {
		if !item.dir && item.name == "第三章 灯与钥匙.txt" {
			d.Select(item)
		}
	}
	tt := ui.NewTester(func() {
		d.View(nil, nil)
	}, 960, 520)
	tt.Frame()
	assertReactiveClean(t, tt)

	if err := os.MkdirAll("tmp", 0o755); err != nil {
		t.Fatal(err)
	}
	file, err := os.Create(filepath.Join("tmp", "preview-picker.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	if err := png.Encode(file, tt.Image()); err != nil {
		t.Fatal(err)
	}
}
