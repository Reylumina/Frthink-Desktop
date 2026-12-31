// Tests reach a workspace through the sidebar's book switcher helper, keeping the action
// path in one place when its location changes.
package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// newBook starts a book and leaves its page at rest.
func newBook(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if openBookSwitcher(t, tt) {
		if err := tt.Click("新建书项目"); err != nil {
			t.Fatalf("the book switcher has no create item: %v", err)
		}
	}
	// Opening a book is a page push. The route lands on the next frame and the
	// slide starts on the one after; a test that acted sooner would aim at a
	// page still moving under the pointer.
	tt.Frame()
	tt.Frame()
	tt.Advance(16 * time.Millisecond)
	tt.Advance(springPage.Spring.SettleTime())
	tt.Frame()
}

// openBookSwitcher presses the rail's book switcher and fails unless its menu opened. The
// narrow rail has no room for the switcher and keeps a plus button, so that layout starts a
// book directly.
func openBookSwitcher(t *testing.T, tt *ui.Tester) bool {
	t.Helper()
	info, ok := tt.AccessByRole(ui.RoleMenuButton, bookSwitcherName)
	if !ok {
		if err := tt.Click("新建书项目"); err != nil {
			t.Fatalf("the narrow rail has no create action: %v", err)
		}
		return false
	}
	tt.ClickAt(ui.Point{X: info.Bounds.X + info.Bounds.W/2, Y: info.Bounds.Y + info.Bounds.H/2})
	tt.Frame()
	if !tt.HasText("新建书项目") {
		t.Fatalf("the book switcher opened no menu")
	}
	return true
}

func TestSidebarShowsAllDestinationsWithoutSession(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleMenuButton, bookSwitcherName); !ok {
		t.Fatalf("wide sidebar hid book switcher when no project is open")
	}
	for _, want := range []string{"还没有打开的书", "工作台", "书架", "创作", "阅读", "世界", "演绎", "宇宙", "设置"} {
		if !tt.HasText(want) {
			t.Fatalf("wide sidebar missing %q without session: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("创作"); err != nil {
		t.Fatalf("click 创作: %v", err)
	}
	tt.Frame()
	if a.session == nil || !isWriteRoute(a.router.Path()) {
		t.Fatalf("expected 创作 to create and open a book, got session=%v path=%q", a.session != nil, a.router.Path())
	}
}
