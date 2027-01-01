package app

import (
	"testing"

	"frthink/internal/core/models"
)

func TestSyncFromBodyFailureBumpsTranslationRevision(t *testing.T) {
	app := newBaselineApp(t, newBaselineStore(t))
	session := NewSession(
		models.Project{ID: "../invalid-project"},
		models.ProjectPayload{Manuscript: "正文"},
		"",
		nil,
	)
	t.Cleanup(session.stopSaveTimer)
	controller := &translationPageController{
		host:       app,
		session:    session,
		translator: session.translator,
	}

	before := session.translator.revSignal().Peek()
	controller.SyncFromBody()
	if !session.translator.SourceLoadFailed {
		t.Fatal("SyncFromBody did not mark the failed source load")
	}
	if got := session.translator.revSignal().Peek(); got <= before {
		t.Fatalf("translation revision = %d, want > %d", got, before)
	}
}
