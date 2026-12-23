package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// syncSignal writes a persisted setting through an existing signal without
// swapping the handle elements may already follow.
func TestSyncSignalKeepsItsPointer(t *testing.T) {
	a := newTestApp(t)
	var slot *ui.Signal[string]
	syncSignal(a, &slot, "ignored")
	if slot != nil {
		t.Fatal("syncSignal allocated a nil signal slot")
	}
	first := ui.NewSignal("")
	slot = first
	syncSignal(a, &slot, "a")
	if slot != first || first.Peek() != "a" {
		t.Fatalf("syncSignal = %p (%q), want the existing pointer with a", slot, first.Peek())
	}
	syncSignal(a, &slot, "b")
	if slot != first || first.Peek() != "b" {
		t.Fatal("syncSignal replaced the existing signal pointer")
	}
}

// Pure-UI selection signals are stable single-source handles: repeated getters
// return the same pointer and setters update that signal in place.
func TestSelectionSignalsKeepStableIdentity(t *testing.T) {
	a := newTestApp(t)
	character := a.worldCharacterSignal()
	a.setWorldCharacter(4)
	if got := a.worldCharacterSignal(); got != character || character.Peek() != 4 {
		t.Fatalf("worldCharacter signal = %p (%d), want the existing pointer with 4", got, character.Peek())
	}

	event := a.worldEventSignal()
	a.setWorldEvent(2)
	if got := a.worldEventSignal(); got != event || event.Peek() != 2 {
		t.Fatalf("worldEvent signal = %p (%d), want the existing pointer with 2", got, event.Peek())
	}

	tab := a.settingsTabSignal()
	a.applySettingsTab(settingsTabArchive)
	if got := a.settingsTabSignal(); got != tab || tab.Peek() != settingsTabArchive {
		t.Fatalf("settings tab signal = %p (%d), want the existing pointer", got, tab.Peek())
	}
}
