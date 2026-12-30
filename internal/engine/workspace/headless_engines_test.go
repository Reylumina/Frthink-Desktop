package workspace

import (
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"frthink/internal/core/models"
	"frthink/internal/core/store"
)

func waitWriterIdle[T any](t *testing.T, w *CoalescedWriter[T]) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !w.Idle() {
		if time.Now().After(deadline) {
			t.Fatal("coalesced writer did not become idle")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestCoalescedWriterCoalescesAndUpdatePending(t *testing.T) {
	var w CoalescedWriter[int]
	started := make(chan struct{})
	release := make(chan struct{})
	var mu sync.Mutex
	var got []int

	w.Enqueue(1, func(prev, next int) int { return prev + next }, func(_ uint64, item int) {
		if item == 1 {
			close(started)
			<-release
		}
		mu.Lock()
		got = append(got, item)
		mu.Unlock()
	})
	<-started
	w.Enqueue(10, func(prev, next int) int { return prev + next }, func(_ uint64, item int) {
		mu.Lock()
		got = append(got, item)
		mu.Unlock()
	})
	if ok := w.UpdatePending(func(v *int) { *v += 5 }); !ok {
		t.Fatal("UpdatePending returned false when an item was pending")
	}
	close(release)
	waitWriterIdle(t, &w)

	mu.Lock()
	defer mu.Unlock()
	if len(got) != 2 || got[0] != 1 || got[1] != 15 {
		t.Fatalf("writes = %v, want [1 15]", got)
	}
}

func TestCoalescedWriterInvalidateSkipsStale(t *testing.T) {
	var w CoalescedWriter[int]
	started := make(chan struct{})
	release := make(chan struct{})
	var written atomic.Int64

	write := func(seq uint64, item int) {
		if item == 1 {
			close(started)
			<-release
		}
		if w.IsCurrent(seq) {
			written.Add(int64(item))
		}
	}
	w.Enqueue(1, nil, write)
	<-started
	w.Enqueue(2, nil, write)
	seq := w.Invalidate()
	if !w.IsCurrent(seq) {
		t.Fatal("Invalidate returned a stale sequence")
	}
	close(release)
	waitWriterIdle(t, &w)
	if written.Load() != 0 {
		t.Fatalf("written = %d, want 0", written.Load())
	}
}

func TestBodyPageCacheLRUAndRefText(t *testing.T) {
	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	ws := New(st)
	project := models.NewProject("分页缓存")
	if err := st.SaveProject(project); err != nil {
		t.Fatal(err)
	}
	text := "第一段\n" + strings.Repeat("甲", BodyPageSize) + "\n" + strings.Repeat("乙", BodyPageSize) + "\n"
	meta, err := ws.SaveBodyWindow(project.ID, text, 0, 0, 0, nil)
	if err != nil || meta == nil || meta.PageCount < 2 {
		t.Fatalf("SaveBodyWindow meta=%v err=%v", meta, err)
	}

	var cache BodyPageCache
	cache.Configure(ws, project.ID, 1)
	if _, ok := cache.Load(0); !ok {
		t.Fatal("failed to load page 0")
	}
	if _, ok := cache.Load(1); !ok {
		t.Fatal("failed to load page 1")
	}
	if cache.Len() != 1 {
		t.Fatalf("cache len = %d, want 1", cache.Len())
	}
	got, ok := cache.RefText(ReaderParagraphRef{UTF16: 0, StartPage: 0, EndPage: 0}, meta.PageStarts)
	if !ok || got != "第一段" {
		t.Fatalf("RefText = (%q, %v), want (%q, true)", got, ok, "第一段")
	}
	cache.Reset()
	if cache.Len() != 0 {
		t.Fatalf("cache len after Reset = %d, want 0", cache.Len())
	}
}

func TestBodyWindowSnapshotAndExpand(t *testing.T) {
	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	ws := New(st)
	project := models.NewProject("窗口展开")
	if err := st.SaveProject(project); err != nil {
		t.Fatal(err)
	}
	full := "开头\n" + strings.Repeat("甲", BodyPageSize) + "\n" + strings.Repeat("乙", BodyPageSize) + "\n结尾"
	meta, err := ws.SaveBodyWindow(project.ID, full, 0, 0, 0, nil)
	if err != nil || meta == nil || meta.PageCount < 2 {
		t.Fatalf("SaveBodyWindow meta=%v err=%v", meta, err)
	}
	startPage := meta.PageCount - 1
	tail, exists, err := ws.LoadBodyPage(project.ID, startPage)
	if err != nil || !exists {
		t.Fatalf("LoadBodyPage tail exists=%v err=%v", exists, err)
	}
	startUTF16 := meta.PageStarts[startPage]
	prefixText, err := ws.LoadBodyRange(project.ID, 0, startPage)
	if err != nil {
		t.Fatal(err)
	}
	window := BodyWindow{
		StartPage:            startPage,
		StartUTF16:           startUTF16,
		PrefixCharacterCount: len([]rune(prefixText)),
		TotalUTF16:           meta.UTF16Length,
		TotalCharacterCount:  meta.CharacterCount,
		PageStarts:           append([]int(nil), meta.PageStarts...),
		PageSize:             meta.PageSize,
	}
	snap, err := SnapshotManuscript(ws, project.ID, tail, &window)
	if err != nil || snap != full {
		t.Fatalf("SnapshotManuscript mismatch err=%v len=%d want=%d", err, len(snap), len(full))
	}
	cloned := window.Clone()
	cloned.PageStarts[0] = -1
	if window.PageStarts[0] == -1 {
		t.Fatal("Clone shared PageStarts backing slice")
	}
	res := ExpandBodyWindow(ws, project.ID, window, 0, tail)
	if res.ErrMsg != "" || res.Toast != "" {
		t.Fatalf("ExpandBodyWindow failed: err=%q toast=%q", res.ErrMsg, res.Toast)
	}
	if res.Text != full || res.StartPage != 0 || res.StartUTF16 != 0 || res.PrefixChars != 0 {
		t.Fatalf("unexpected expansion: startPage=%d startUTF16=%d prefixChars=%d len=%d",
			res.StartPage, res.StartUTF16, res.PrefixChars, len(res.Text))
	}
}

func TestResolveContinuationAnchorAndUTF16Helpers(t *testing.T) {
	text := "甲😀乙"
	if got := UTF16Prefix(text, 2); got != "甲" {
		t.Fatalf("UTF16Prefix(2) = %q, want 甲", got)
	}
	if got := UTF16Prefix(text, 3); got != "甲😀" {
		t.Fatalf("UTF16Prefix(3) = %q, want 甲😀", got)
	}
	if got := RuneOffsetForUTF16(text, 2); got != 1 {
		t.Fatalf("RuneOffsetForUTF16(2) = %d, want 1", got)
	}
	if off, ok := ResolveContinuationAnchor(text, 100, 103); !ok || off != 2 {
		t.Fatalf("ResolveContinuationAnchor(100, 103) = (%d, %v), want (2, true)", off, ok)
	}
	if _, ok := ResolveContinuationAnchor(text, 100, 99); ok {
		t.Fatal("expected anchor before window to be invisible")
	}
	if _, ok := ResolveContinuationAnchor(text, 100, 200); ok {
		t.Fatal("expected anchor after window to be invisible")
	}
	if h := AnchorPrefixHash("甲😀"); len(h) != 64 {
		t.Fatalf("AnchorPrefixHash length = %d, want 64", len(h))
	}
}
