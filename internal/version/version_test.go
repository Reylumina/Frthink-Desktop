package version

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestMyGoConfigsMatchTheVersion keeps the build files and the Go constants
// from drifting: the window title, the executable's resources and the
// uninstall entry all come from different places, and a release that bumps some
// of them ships a product that disagrees with itself.
func TestMyGoConfigsMatchTheVersion(t *testing.T) {
	for _, config := range []string{
		filepath.Join("..", "..", "mygo.json"),
		filepath.Join("..", "..", "cmd", "installer", "mygo.json"),
	} {
		data, err := os.ReadFile(config)
		if err != nil {
			t.Fatalf("read %s: %v", config, err)
		}
		var parsed struct {
			Name        string `json:"name"`
			DisplayName string `json:"displayName"`
			Version     string `json:"version"`
			Publisher   string `json:"publisher"`
			Windows     struct {
				DisplayName string `json:"displayName"`
			} `json:"windows"`
		}
		if err := json.Unmarshal(data, &parsed); err != nil {
			t.Fatalf("parse %s: %v", config, err)
		}
		if parsed.Version != Version {
			t.Errorf("%s version = %q, want %q", config, parsed.Version, Version)
		}
		if parsed.Publisher != Publisher {
			t.Errorf("%s publisher = %q, want %q", config, parsed.Publisher, Publisher)
		}
		// The product name lives in the window title, the Start menu shortcut and
		// the uninstall entry; the manifest is what the build and the shortcut read.
		if !strings.Contains(parsed.Name, AppName) {
			t.Errorf("%s name = %q, want it to carry %q", config, parsed.Name, AppName)
		}
		if parsed.Windows.DisplayName != "" && !strings.Contains(parsed.Windows.DisplayName, AppName) {
			t.Errorf("%s display name = %q, want it to carry %q", config, parsed.Windows.DisplayName, AppName)
		}
	}
}

// TestVersionLooksSemantic stops a release from shipping a version that no
// package manager can order.
func TestVersionLooksSemantic(t *testing.T) {
	parts := 0
	for _, r := range Version {
		switch {
		case r == '.':
			parts++
		case r < '0' || r > '9':
			t.Fatalf("version %q has a non-numeric segment", Version)
		}
	}
	if parts != 2 {
		t.Fatalf("version %q is not major.minor.patch", Version)
	}
}
