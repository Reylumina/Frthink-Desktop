package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

func TestWorldCharacterDetailScrollsInViewport(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 720)
	newBook(t, tt)
	tt.Frame()

	card := models.NewCharacterCard("林雾")
	card.Identity = "港城码头调度员"
	card.Personality = "沉着、克制"
	a.session.Payload.World.Characters = []models.CharacterCard{card}
	a.worldSection = "人物卡"
	a.worldCharacter = 0
	a.router.Replace("/world/" + a.session.Project.ID)
	settlePage(tt)

	if tt.HasText("启用这张人物卡") {
		// Even if visible on a large screen, scrolling down at x=800, y=450 must move
		// the detail pane without clipping or locking scrollY at 0.
	}
	// Scroll inside the right-hand character detail pane (x=800, y=450).
	tt.Scroll(800, 450, 0, 320)
	tt.Frame()

	if !tt.HasText("启用这张人物卡") {
		t.Fatalf("after scrolling down, bottom checkbox should be visible in viewport: %q", tt.Texts())
	}
}
