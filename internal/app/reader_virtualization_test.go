package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/core/store"
	"frthink/internal/engine/workspace"
	"frthink/internal/textutil"
)

func TestPagedReaderVirtualizesPrefixAndMatchesWholeBookParagraphs(t *testing.T) {
	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	a := New(workspace.New(st))
	project := models.NewProject("分页阅读")
	payload := models.NewProjectPayload()
	body := "第一章 开篇\n" +
		"首页唯一关键词。\n" +
		strings.Repeat("甲", 70_000) + "\n" +
		strings.Repeat("乙", 100_000) + "\n" +
		"尾段。\n"
	if err := st.SaveProject(project); err != nil {
		t.Fatal(err)
	}
	if err := st.SavePayload(project.ID, payload); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveBody(project.ID, body, models.ScanChapters(body)); err != nil {
		t.Fatal(err)
	}
	a.loadProject(project)
	s := a.session
	if s.BodyWindow == nil || s.BodyWindow.StartPage <= 0 {
		t.Fatalf("book did not open as a paged window: %+v", s.BodyWindow)
	}
	a.router.Replace("/read/" + project.ID)
	tester := ui.NewTester(a.View, 1100, 800)
	tester.Frame()

	want := models.SplitParagraphs(body)
	r := s.reader
	if got := r.readerParagraphCount(); got != len(want) {
		t.Fatalf("virtual paragraph count = %d, want %d", got, len(want))
	}
	if len(r.readerPrefixRefs) == 0 || len(r.ReaderParagraphs) >= len(want) {
		t.Fatalf("prefix was materialized: refs=%d window=%d whole=%d",
			len(r.readerPrefixRefs), len(r.ReaderParagraphs), len(want))
	}
	for i := range want {
		got, ok := r.readerParagraphAt(i)
		if !ok {
			t.Fatalf("paragraph %d was not resolved", i)
		}
		if got.UTF16 != want[i].UTF16 || got.Text != want[i].Text {
			t.Fatalf("paragraph %d = (%d, %q...), want (%d, %q...)", i,
				got.UTF16, textutil.Preview(got.Text, 24), want[i].UTF16, textutil.Preview(want[i].Text, 24))
		}
	}
	if len(r.readerPages.entries) > pageCacheEntries {
		t.Fatalf("page cache kept %d pages, budget %d", len(r.readerPages.entries), pageCacheEntries)
	}

	r.SetReaderQuery("首页唯一关键词")
	if len(r.ReaderMatches) != 1 || r.ReaderMatches[0] >= len(r.readerPrefixRefs) {
		t.Fatalf("prefix search matches = %v, prefix refs = %d", r.ReaderMatches, len(r.readerPrefixRefs))
	}
	last := len(want) - 1
	if got := r.readerIndexForOffset(want[last].UTF16); got != last {
		t.Fatalf("index for last offset = %d, want %d", got, last)
	}

	r.releaseReaderCache()
	if len(r.ReaderParagraphs) != 0 || len(r.readerPrefixRefs) != 0 || len(r.readerPages.entries) != 0 {
		t.Fatalf("release left reader cache behind: window=%d refs=%d pages=%d",
			len(r.ReaderParagraphs), len(r.readerPrefixRefs), len(r.readerPages.entries))
	}
}
