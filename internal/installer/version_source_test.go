package installer

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/version"
)

// versionLiteral matches a hardcoded semantic version, which the setup program must
// never carry: it would drift from internal/version and from the mygo.json manifests.
var versionLiteral = regexp.MustCompile(`"\d+\.\d+\.\d+"`)

// The setup program's window title has to show the version being released; this
// walks the source and the render so no hardcoded version can drift from
// internal/version.
func TestTheSetupProgramShowsTheShippingVersion(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("..", "..", "cmd", "installer", "main.go"))
	if err != nil {
		t.Fatalf("read the setup command: %v", err)
	}
	if literal := versionLiteral.FindString(string(source)); literal != "" {
		t.Fatalf("cmd/installer/main.go carries the version %s", literal)
	}
	if !strings.Contains(string(source), "version.Version") {
		t.Fatalf("cmd/installer/main.go does not read the version from internal/version")
	}

	wizard := newWizard(newRecordingHost())
	tt := ui.NewTester(wizard.View, WindowWidth, WindowHeight)
	tt.Frame()
	if !tt.HasText(version.AppName + " " + version.Version) {
		t.Fatalf("the wizard shows %q, not version %s", tt.Texts(), version.Version)
	}
}
