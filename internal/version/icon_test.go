package version

import (
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// The icon is what the taskbar, the Start menu shortcut and the setup program show, and
// each manifest names it by a path relative to its own directory. A rename that swaps
// the artwork in one manifest and not the other ships a product with two marks, so this
// checks that both resolve to one square 1024 px image.
func TestTheManifestsPointAtTheSameShippingIcon(t *testing.T) {
	type manifest struct {
		dir  string
		icon string
	}
	marks := make([]manifest, 0, 2)
	for _, path := range []string{
		filepath.Join("..", "..", "mygo.json"),
		filepath.Join("..", "..", "cmd", "installer", "mygo.json"),
	} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		var parsed struct {
			Icon string `json:"icon"`
		}
		if err := json.Unmarshal(data, &parsed); err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		if parsed.Icon == "" {
			t.Fatalf("%s names no icon", path)
		}
		marks = append(marks, manifest{dir: filepath.Dir(path), icon: parsed.Icon})
	}
	resolved := make([]string, 0, len(marks))
	for _, mark := range marks {
		absolute, err := filepath.Abs(filepath.Join(mark.dir, filepath.FromSlash(mark.icon)))
		if err != nil {
			t.Fatalf("resolve %s: %v", mark.icon, err)
		}
		resolved = append(resolved, absolute)
		file, err := os.Open(absolute)
		if err != nil {
			t.Fatalf("open %s: %v", absolute, err)
		}
		config, err := png.DecodeConfig(file)
		if closeErr := file.Close(); closeErr != nil {
			t.Fatalf("close %s: %v", absolute, closeErr)
		}
		if err != nil {
			t.Fatalf("decode %s: %v", absolute, err)
		}
		if config.Width != 1024 || config.Height != 1024 {
			t.Fatalf("%s is %dx%d, want a square 1024 mark", absolute, config.Width, config.Height)
		}
	}
	if resolved[0] != resolved[1] {
		t.Fatalf("the two manifests name different icons: %s and %s", resolved[0], resolved[1])
	}
}
