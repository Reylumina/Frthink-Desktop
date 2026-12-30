package app

import (
	"testing"

	"frthink/internal/core/models"
)

// Creating a branch copies the translation source and re-keys the segments onto the
// branch, because two books must not share a translation primary key. A branch that
// dropped the translation work would look complete on the shelf and lose it the
// moment the author opened the translation page.
func TestABranchInheritsItsTranslationWork(t *testing.T) {
	a := newTestApp(t)
	parent, err := a.ws.Store().CreateProject("母本")
	if err != nil {
		t.Fatal(err)
	}
	a.shelf.RefreshProjects()
	if err := a.ws.Store().SaveSource(parent.ID, "The lamp was on, and the wind came through the window."); err != nil {
		t.Fatal(err)
	}
	segment := models.NewTranslationSegment("owner-1", parent.ID, "", 0, "灯亮着，风从窗缝里进来。")
	if err := a.ws.Store().SaveTranslations(parent.ID, []models.TranslationSegment{segment}); err != nil {
		t.Fatal(err)
	}

	a.shelf.CreateBranch(parent)

	var branch models.Project
	for _, project := range a.shelf.projects {
		if project.ID != parent.ID && project.BranchRootID == parent.ID {
			branch = project
		}
	}
	if branch.ID == "" {
		t.Fatalf("no branch was created: %q", a.lastError)
	}
	source, err := a.ws.Store().LoadSource(branch.ID)
	if err != nil {
		t.Fatalf("the branch has no source: %v", err)
	}
	if source != "The lamp was on, and the wind came through the window." {
		t.Fatalf("branch source = %q", source)
	}
	copied, err := a.ws.Store().LoadTranslations(branch.ID)
	if err != nil {
		t.Fatalf("the branch has no translations: %v", err)
	}
	if len(copied) != 1 {
		t.Fatalf("the branch holds %d segments", len(copied))
	}
	if copied[0].Project != branch.ID {
		t.Fatalf("the segment belongs to %q", copied[0].Project)
	}
	if copied[0].Payload != segment.Payload {
		t.Fatalf("the segment text is %q", copied[0].Payload)
	}
	// The parent keeps its own.
	parentSegments, err := a.ws.Store().LoadTranslations(parent.ID)
	if err != nil || len(parentSegments) != 1 || parentSegments[0].Project != parent.ID {
		t.Fatalf("the parent's translations changed: %v %+v", err, parentSegments)
	}
}

// An unsaved edit in the open book travels with the copy because branching reads the
// open session rather than only the stored files.
func TestABranchTakesTheUnsavedSourceOfTheOpenBook(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("开着的母本")
	parent := a.session.Project
	a.session.translator.Source.Set("Unsaved source line.")
	a.shelf.CreateBranch(parent)

	for _, project := range a.shelf.projects {
		if project.ID == parent.ID || project.BranchRootID != parent.ID {
			continue
		}
		source, err := a.ws.Store().LoadSource(project.ID)
		if err != nil {
			t.Fatalf("the branch has no source: %v", err)
		}
		if source != "Unsaved source line." {
			t.Fatalf("branch source = %q", source)
		}
		return
	}
	t.Fatalf("no branch was created: %q", a.lastError)
}
