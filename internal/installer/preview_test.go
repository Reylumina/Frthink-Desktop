package installer

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"frthink/assets"
)

// TestSetupPreview writes the wizard's steps for design review. It is skipped
// unless FRTHINK_PREVIEW is set, so a normal run never touches the tree.
func TestWizardOpensTheFolderPicker(t *testing.T) {
	wizard := newWizard(newRecordingHost())
	tt := ui.NewTester(wizard.View, WindowWidth, WindowHeight)
	tt.Frame()
	assertReactiveClean(t, tt)
	if err := tt.Click("浏览…"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !wizard.pickerOpen {
		fatalTexts(t, tt, "the folder picker did not open")
	}
	if !tt.HasText("选择安装位置") {
		fatalTexts(t, tt, "the picker has no title")
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if wizard.pickerOpen {
		fatalTexts(t, tt, "cancel left the picker open")
	}
}

func fatalTexts(t *testing.T, tt *ui.Tester, why string) {
	t.Helper()
	t.Fatalf("%s; texts = %q", why, tt.Texts())
}

func TestSetupPreview(t *testing.T) {
	if os.Getenv("FRTHINK_PREVIEW") == "" {
		t.Skip("set FRTHINK_PREVIEW=1 to write the setup previews")
	}
	host := newRecordingHost()
	wizard := newWizard(host)
	if icon, err := ui.DecodeImage(assets.IconPNG); err == nil {
		wizard.Icon = icon
	}
	tt := ui.NewTester(wizard.View, WindowWidth, WindowHeight)
	tt.Frame()
	assertReactiveClean(t, tt)
	tt.Advance(400 * time.Millisecond)
	writeSetupPreview(t, tt, "setup-welcome.png")

	if err := tt.Click("安装"); err != nil {
		t.Fatal(err)
	}
	// One frame shows the wizard's own progress before the fake host finishes.
	wizard.Status = StatusRunning
	wizard.Progress = 0.35
	wizard.Phase = 1
	wizard.bump()
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	writeSetupPreview(t, tt, "setup-running.png")

	wizard.Status = StatusDone
	wizard.Progress = 1
	wizard.Phase = 4
	wizard.bump()
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	writeSetupPreview(t, tt, "setup-done.png")
}

func writeSetupPreview(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if err := os.MkdirAll("tmp", 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join("tmp", "preview-"+name)
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	if err := png.Encode(file, tt.Image()); err != nil {
		t.Fatal(err)
	}
}
