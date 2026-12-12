// Tests reach a workspace through the sidebar's book switcher, because the rail no longer
// carries a full-width create button. Keeping the path in one helper means a future change
// to where the action lives is one edit rather than fifty.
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
		if err := tt.ChooseMenuItem("新建书项目"); err != nil {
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
	tt.ClickAt(info.Bounds.X+info.Bounds.W/2, info.Bounds.Y+info.Bounds.H/2)
	tt.Frame()
	if len(tt.Menu()) == 0 {
		t.Fatalf("the book switcher opened no menu")
	}
	return true
}
