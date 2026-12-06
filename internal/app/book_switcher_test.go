// Tests reach a workspace through the sidebar's book switcher, because the rail no longer
// carries a full-width create button. Keeping the path in one helper means a future change
// to where the action lives is one edit rather than fifty.
package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// newBook starts a book from the switcher menu and waits for the first frame of it.
func newBook(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if !openBookSwitcher(t, tt) {
		tt.Frame()
		return
	}
	if err := tt.ChooseMenuItem("新建书项目"); err != nil {
		t.Fatalf("the book switcher has no create item: %v", err)
	}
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
