package app

import (
	"fmt"
	"strings"
	"testing"

	"frthink/internal/core/models"
	"frthink/internal/core/store"
	"frthink/internal/engine/workspace"
)

// BenchmarkReaderRebuildOnAPagedBook measures the reader sync the UI thread runs
// whenever the editor version changes. The prefix index is built once per window
// and reused; later edits only split the current window into paragraphs.
func BenchmarkReaderRebuildOnAPagedBook(b *testing.B) {
	st, err := store.New(b.TempDir(), nil)
	if err != nil {
		b.Fatal(err)
	}
	a := New(workspace.New(st))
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
	a.shelf.loadProject(project)
	s := a.session
	if s.BodyWindow == nil {
		b.Fatal("the benchmark book did not open as a window")
	}
	b.ResetTimer()
	i := 0
	for b.Loop() {
		s.Body.Set(fmt.Sprintf("雨落在某城的铁皮屋顶上。%d", i))
		s.reader.SyncReader(a)
		i++
	}
}
