package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// A card is a button, and a button lays its children out in a row. The cover therefore
// took almost the whole card and the title beside it was squeezed to a sliver a few
// DIP wide. The fix stacks the cover over the text; this measures that the text really
// has its own row under the cover. The title is printed on the cover now, so only the
// size-and-date line sits below: one caption row plus the card padding, not two rows.
func TestAShelfCardStacksItsTextUnderTheCover(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("测量用书")
	a.router.Replace("/library")
	tt := ui.NewTester(a.View, 1280, 820)
	tt.Frame()

	var card *ui.AccessInfo
	for _, info := range tt.AccessAll() {
		if info.Name != "测量用书" || info.Role != ui.RoleButton {
			continue
		}
		if width := info.Bounds.W; width >= shelfCardWidth-1 && width <= shelfCardWidth+1 {
			found := info
			card = &found
		}
	}
	if card == nil {
		t.Fatalf("no shelf card was drawn: %v", tt.Texts())
	}
	taller := card.Bounds.H - shelfCoverHeight
	if taller < 32 {
		t.Fatalf("the card is %0.1f DIP tall, so the text has %0.1f DIP under the %0.0f-DIP cover",
			card.Bounds.H, taller, shelfCoverHeight)
	}
}
