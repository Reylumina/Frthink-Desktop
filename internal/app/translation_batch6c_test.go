package app

import (
	"testing"

	"frthink/internal/core/models"
)

func TestLegacyTranslationMetaMigratesAndPersists(t *testing.T) {
	a := newTestApp(t)
	tt := newAppTester(t, a, 1280, 820)
	newBook(t, tt)
	tt.Frame()

	project := a.session.Project
	projectID := project.ID
	now := models.Now()
	legacy := []models.TranslationSegment{
		{ID: "legacy-mode", Owner: a.settings.OwnerID, Project: projectID, Target: "body:mode", SourceHash: "__mode__", Payload: "manual", UpdatedAt: now},
		{ID: "legacy-opts", Owner: a.settings.OwnerID, Project: projectID, Target: "body:opts", SourceHash: "__opts__", Payload: `{"bodyTypeset":false,"bodyChineseQuotes":true}`, UpdatedAt: now},
		{ID: "legacy-bookmark", Owner: a.settings.OwnerID, Project: projectID, Target: "body:bookmark", SourceHash: "__bookmark__", Payload: "7", UpdatedAt: now},
		{ID: "real", Owner: a.settings.OwnerID, Project: projectID, Target: models.DefaultTranslationTarget, SourceHash: "real-hash", ChunkHash: "real-hash", Payload: "真实译文", UpdatedAt: now},
	}
	if err := a.ws.Store().SaveTranslations(projectID, legacy); err != nil {
		t.Fatal(err)
	}

	a.CloseProject()
	a.shelf.loadProject(project)
	s := a.session
	if s == nil {
		t.Fatal("project did not reopen")
	}
	if !s.Payload.TranslationManualMode {
		t.Fatal("legacy manual mode was not migrated")
	}
	if s.Payload.TranslationTypeset == nil || *s.Payload.TranslationTypeset {
		t.Fatalf("legacy typeset = %v, want false", s.Payload.TranslationTypeset)
	}
	if !s.Payload.TranslationChineseQuotes {
		t.Fatal("legacy Chinese quotes were not migrated")
	}
	if s.Payload.TranslationBookmarkRow == nil || *s.Payload.TranslationBookmarkRow != 7 {
		t.Fatalf("legacy bookmark = %v, want 7", s.Payload.TranslationBookmarkRow)
	}
	if len(s.translator.Translations) != 1 || s.translator.Translations[0].ID != "real" {
		t.Fatalf("legacy rows were not removed: %+v", s.translator.Translations)
	}

	s.SaveNow(a)
	stored, err := a.ws.Store().LoadTranslations(projectID)
	if err != nil || len(stored) != 1 || stored[0].ID != "real" {
		t.Fatalf("stored translations = %+v err=%v", stored, err)
	}
	payload, err := a.ws.Store().LoadPayload(projectID)
	if err != nil {
		t.Fatal(err)
	}
	if !payload.TranslationManualMode ||
		payload.TranslationTypeset == nil || *payload.TranslationTypeset ||
		!payload.TranslationChineseQuotes ||
		payload.TranslationBookmarkRow == nil || *payload.TranslationBookmarkRow != 7 {
		t.Fatalf("payload fields not persisted: %+v", payload)
	}

	a.CloseProject()
	a.shelf.loadProject(project)
	if !a.session.Payload.TranslationManualMode ||
		a.session.Payload.TranslationTypeset == nil || *a.session.Payload.TranslationTypeset ||
		!a.session.Payload.TranslationChineseQuotes ||
		a.session.Payload.TranslationBookmarkRow == nil || *a.session.Payload.TranslationBookmarkRow != 7 {
		t.Fatalf("payload fields lost after reopen: %+v", a.session.Payload)
	}
}

func TestTranslationSettingsStayInProjectPayload(t *testing.T) {
	a := newTestApp(t)
	tt := newAppTester(t, a, 1280, 820)
	newBook(t, tt)
	tt.Frame()

	s := a.session
	project := s.Project
	setTranslationMode(a, s, true)
	setTranslationTypographyOpts(a, s, translationTypographyOpts{BodyTypeset: false, BodyChineseQuotes: true})
	s.reader.setTranslationBookmark(a)

	if !s.Payload.TranslationManualMode {
		t.Fatal("manual mode did not land in payload")
	}
	if s.Payload.TranslationTypeset == nil || *s.Payload.TranslationTypeset || !s.Payload.TranslationChineseQuotes {
		t.Fatalf("typography did not land in payload: %v / %v", s.Payload.TranslationTypeset, s.Payload.TranslationChineseQuotes)
	}
	if s.Payload.TranslationBookmarkRow == nil || *s.Payload.TranslationBookmarkRow != 0 {
		t.Fatalf("bookmark did not land in payload: %v", s.Payload.TranslationBookmarkRow)
	}
	if opts := loadTranslationTypographyOpts(s.translator); opts.BodyTypeset || !opts.BodyChineseQuotes {
		t.Fatalf("reader typography = %+v", opts)
	}
	if row, ok := s.reader.translationBookmarkRow(); !ok || row != 0 {
		t.Fatalf("reader bookmark = %d, %v", row, ok)
	}
	for _, seg := range s.translator.Translations {
		if isLegacyTranslationMetaTarget(seg.Target) {
			t.Fatalf("metadata row was written: %+v", seg)
		}
	}

	s.SaveNow(a)
	a.CloseProject()
	a.shelf.loadProject(project)
	if !a.session.Payload.TranslationManualMode ||
		a.session.Payload.TranslationTypeset == nil || *a.session.Payload.TranslationTypeset ||
		!a.session.Payload.TranslationChineseQuotes ||
		a.session.Payload.TranslationBookmarkRow == nil || *a.session.Payload.TranslationBookmarkRow != 0 {
		t.Fatalf("payload settings lost after reopen: %+v", a.session.Payload)
	}
}

func TestBubbleTranslationListAndDelete(t *testing.T) {
	a := newTestApp(t)
	tt := newAppTester(t, a, 1280, 820)
	newBook(t, tt)
	tt.Frame()

	s := a.session
	msg := models.NewChatMessage(models.RoleAssistant, "月亮升起来了。")
	s.Payload.Messages = []models.ChatMessage{msg}
	source := msg.Content()
	sourceHash := models.ContentHash(source)
	s.translator.saveBubbleTranslation(a, s.Project.ID, "bubble:"+msg.ID, sourceHash, "The moon rose.")
	if len(s.translator.Translations) != 1 || s.translator.Translations[0].ChunkHash != models.ContentHash("The moon rose.") {
		t.Fatalf("bubble segment = %+v", s.translator.Translations)
	}
	items := bubbleTranslationItems(s.translator)
	if len(items) != 1 || items[0].Label != source || items[0].Text != "The moon rose." {
		t.Fatalf("bubble items = %+v", items)
	}
	deleteBubbleTranslation(a, s, items[0].ID)
	if len(s.translator.Translations) != 0 {
		t.Fatalf("bubble translation was not deleted: %+v", s.translator.Translations)
	}
	stored, err := a.ws.Store().LoadTranslations(s.Project.ID)
	if err != nil || len(stored) != 0 {
		t.Fatalf("stored translations = %+v err=%v", stored, err)
	}
}
