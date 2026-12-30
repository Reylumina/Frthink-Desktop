package app

import (
	"strings"
	"testing"

	"frthink/internal/core/models"
	"frthink/internal/core/store"
	"frthink/internal/engine/workspace"
)

// The writer header, the chapter list and the continuation anchor read the window
// length every frame, so the cached value has to follow every text change rather than
// only the first one.
func TestWindowUnitsFollowTheEditorVersion(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("字数")
	s := a.session

	s.Body.Set("雨落在铁皮屋顶上。")
	if got := s.windowUTF16(); got != 9 {
		t.Fatalf("first length = %d", got)
	}
	s.Body.Set("雨停")
	if got := s.windowUTF16(); got != 2 {
		t.Fatalf("after shrinking the text = %d, want 2", got)
	}
	s.Body.Set("雨停了，风也停了。😀")
	if got := s.windowUTF16(); got != 11 {
		t.Fatalf("after a surrogate pair = %d, want 11", got)
	}
	if first, second := s.windowUTF16(), s.windowUTF16(); first != second {
		t.Fatalf("the cached value changed without an edit: %d then %d", first, second)
	}
}

// BenchmarkWindowUnits measures the per-frame cost the sidebar and the writer header
// pay for the window length, against counting it from the text every time.
func BenchmarkWindowUnits(b *testing.B) {
	st, err := store.New(b.TempDir(), nil)
	if err != nil {
		b.Fatal(err)
	}
	a := New(workspace.New(st))
	project, err := st.CreateProject("字数")
	if err != nil {
		b.Fatal(err)
	}
	a.shelf.loadProject(project)
	s := a.session
	s.Body.Set(strings.Repeat("雨落在某城的铁皮屋顶上，某人把灯芯压低。\n", 8000))

	b.Run("cached", func(b *testing.B) {
		for b.Loop() {
			if s.windowUTF16() == 0 {
				b.Fatal("empty")
			}
		}
	})
	b.Run("counted", func(b *testing.B) {
		for b.Loop() {
			if models.UTF16Length(s.Body.String()) == 0 {
				b.Fatal("empty")
			}
		}
	})
}
