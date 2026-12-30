package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestImportTranslationSourceClearsLoadFailure(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	s := a.session
	tr := s.translator
	tr.SourceLoadFailed = true

	source := filepath.Join(t.TempDir(), "source.txt")
	if err := os.WriteFile(source, []byte("第一段。\n\n第二段。"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.applyTranslationSource(s, source)

	deadline := time.Now().Add(2 * time.Second)
	for len(tr.TranslationPlan) == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	for tr.Source.Modified() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if tr.SourceLoadFailed {
		t.Fatal("SourceLoadFailed was not cleared after a successful import")
	}
	if len(tr.TranslationPlan) == 0 {
		t.Fatal("translation plan was not rebuilt")
	}
	if tr.Source.Modified() {
		t.Fatal("imported source was not saved")
	}
	saved, err := a.ws.Store().LoadSource(s.Project.ID)
	if err != nil || saved != "第一段。\n\n第二段。" {
		t.Fatalf("saved source = %q err=%v", saved, err)
	}
}
