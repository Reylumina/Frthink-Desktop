package kit_test

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/kit"
)

func TestSearchFieldsRenderAndSyncCleanly(t *testing.T) {
	query := ui.NewSignal("")
	sig := ui.NewSignal("")
	submitted := 0

	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(320), style.Gap(8)).Children(func() {
			kit.SearchField(query, "搜索书名").AutoFocus()
			kit.SearchField(sig, "搜索章节", func() { submitted++ })
		})
	}, 360, 100)
	t.Cleanup(tt.Close)
	tt.Frame()
	assertReactiveClean(t, tt)

	tt.Type("夜航")
	tt.Frame()
	if got := query.Peek(); got != "夜航" {
		t.Fatalf("query = %q, want %q", got, "夜航")
	}
	assertReactiveClean(t, tt)

	if err := tt.Focus("搜索章节"); err != nil {
		t.Fatalf("focus bound search field: %v", err)
	}
	tt.Type("雨夜")
	tt.Frame()
	if got := sig.Peek(); got != "雨夜" {
		t.Fatalf("bound signal = %q, want %q", got, "雨夜")
	}
	assertReactiveClean(t, tt)

	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if submitted != 1 {
		t.Fatalf("onSubmit ran %d times, want 1", submitted)
	}
	assertReactiveClean(t, tt)
}
