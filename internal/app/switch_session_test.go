package app

import (
	"slices"
	"testing"
)

// Switching books has to cancel the reply and the translation of the book being left,
// Without it both keep pulling from the network while every delta is dropped by the
// session guards.
func TestOpeningAnotherBookStopsThePreviousRun(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("甲")
	first := a.session
	canceled := false
	first.Streaming = true
	first.StreamCancel = func() { canceled = true }
	first.translator.TranslationRunning = true
	first.translator.translationRun = 7

	second, err := a.ws.Store().CreateProject("乙")
	if err != nil {
		t.Fatal(err)
	}
	a.shelf.OpenProject(second)
	if a.session == nil || a.session.Project.ID != second.ID {
		t.Fatalf("the second book did not open: %+v", a.session)
	}

	if !canceled || first.Streaming {
		t.Fatalf("the previous reply was not canceled: canceled=%v streaming=%v", canceled, first.Streaming)
	}
	if first.translator.TranslationRunning {
		t.Fatalf("the previous translation kept running")
	}
	if ran := first.translator.translationRun; ran != 8 {
		t.Fatalf("the translation run counter is %d, want it advanced once", ran)
	}
	// Leaving the book was the author's own action, so it raises no stop message.
	if slices.Contains(a.pendingToasts, "已停止翻译") {
		t.Fatalf("switching books announced a translation stop")
	}
}

// A batch the author stopped on purpose still reports its stop, so the silence above
// cannot come from dropping the message everywhere.
func TestStoppingATranslationAnnouncesIt(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("丙")
	s := a.session
	stopped := false
	s.translator.TranslationRunning = true
	s.translator.translationStop = func() { stopped = true }

	s.translator.StopTranslation(a)

	if !stopped || s.translator.TranslationRunning {
		t.Fatalf("the translation was not stopped: stopped=%v running=%v", stopped, s.translator.TranslationRunning)
	}
	if !slices.Contains(a.pendingToasts, "已停止翻译") {
		t.Fatalf("no stop message was shown")
	}
}
