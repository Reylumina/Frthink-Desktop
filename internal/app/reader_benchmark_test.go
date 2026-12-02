package app

import (
	"fmt"
	"strings"
	"testing"

	"frthink/internal/core/models"
	"frthink/internal/core/store"
)

// BenchmarkReaderRebuildOnAPagedBook measures the work the reader does on the UI
// thread every time the editor version changes. For a paged book the paragraph index
// is built from the whole manuscript, which means reading every earlier page, so the
// number decides whether that build can stay on the UI thread.
func BenchmarkReaderRebuildOnAPagedBook(b *testing.B) {
	st, err := store.New(b.TempDir(), nil)
	if err != nil {
		b.Fatal(err)
	}
	a := New(st)
	project := models.NewProject("大书")
	payload := models.NewProjectPayload()
	body := strings.Repeat("雨落在某城的铁皮屋顶上，某人把灯芯压低。\n", 8000)
	if err := st.SaveProject(project); err != nil {
		b.Fatal(err)
	}
	if err := st.SavePayload(project.ID, payload); err != nil {
		b.Fatal(err)
	}
	if err := st.SaveBody(project.ID, body, nil); err != nil {
		b.Fatal(err)
	}
	a.loadProject(project)
	s := a.session
	if s.BodyWindow == nil {
		b.Fatal("the benchmark book did not open as a window")
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.Editor.Set(fmt.Sprintf("雨落在某城的铁皮屋顶上。%d", i))
		s.SyncReader(a)
	}
}
