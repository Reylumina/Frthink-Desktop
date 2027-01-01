package app

import (
	"slices"
	"testing"
	"testing/synctest"
)

func TestBaselineCorpusActions(t *testing.T) {
	synctest.Test(t, testBaselineCorpusActions)
}

func testBaselineCorpusActions(t *testing.T) {
	app := newBaselineApp(t, newBaselineStore(t))
	corpus := app.corpus

	corpus.CreateLibrary("   ")
	libraries := corpus.CorpusLibraries()
	if len(libraries) != 1 || libraries[0].Name != "新语料库" {
		t.Fatalf("CreateLibrary = %+v", libraries)
	}
	if corpus.SelectedLibraryIndex() != 0 {
		t.Fatalf("SelectedLibraryIndex = %d, want 0", corpus.SelectedLibraryIndex())
	}

	corpus.newTitle = "  标题  "
	corpus.newText = "  语料正文  "
	corpus.newCategory = "  分类  "
	corpus.AddEntry()
	libraries = corpus.CorpusLibraries()
	if len(libraries[0].Entries) != 1 {
		t.Fatalf("AddEntry count = %d, want 1", len(libraries[0].Entries))
	}
	entry := libraries[0].Entries[0]
	if entry.Title != "标题" || entry.Text != "语料正文" || entry.Category != "分类" {
		t.Fatalf("AddEntry entry = %+v", entry)
	}
	if got := corpus.FilteredEntries(&libraries[0]); !slices.Equal(got, []int{0}) {
		t.Fatalf("FilteredEntries = %v, want [0]", got)
	}

	corpus.SelectEntry(entry.ID)
	if got := corpus.selectedSignal().Peek(); got != entry.ID {
		t.Fatalf("SelectEntry = %q, want %q", got, entry.ID)
	}

	corpus.newText = "   "
	corpus.AddEntry()
	if got := len(corpus.CorpusLibraries()[0].Entries); got != 1 {
		t.Fatalf("empty AddEntry changed count to %d", got)
	}

	corpus.DeleteEntry(libraries[0].ID, entry.ID)
	if got := len(corpus.CorpusLibraries()[0].Entries); got != 0 {
		t.Fatalf("DeleteEntry count = %d, want 0", got)
	}
	corpus.DeleteLibrary(libraries[0].ID)
	if got := len(corpus.CorpusLibraries()); got != 0 {
		t.Fatalf("DeleteLibrary count = %d, want 0", got)
	}
}
