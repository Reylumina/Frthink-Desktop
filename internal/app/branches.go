package app

import (
	"slices"

	"frthink/internal/app/branchesview"
	"frthink/internal/core/models"
)

type branchesBack interface {
	goBack(fallback string)
}

type branchesActions struct {
	back    branchesBack
	shelf   *shelfController
	project models.Project
}

func (a branchesActions) Back() {
	a.back.goBack("/library")
}

func (a branchesActions) CreateBranch() {
	a.shelf.CreateBranch(a.project)
}

func (a branchesActions) OpenBranch(project models.Project) {
	a.shelf.OpenProject(project)
}

// branchesPage lists the parallel drafts of one book. It is a page rather
// than a shelf filter so the current branch, word counts and creation action
// stay together.
func (a *App) branchesPage(id string) {
	var project models.Project
	found := false
	if index := slices.IndexFunc(a.shelf.projects, func(candidate models.Project) bool {
		return candidate.ID == id
	}); index >= 0 {
		project, found = a.shelf.projects[index], true
	}
	props := branchesview.Props{
		Found:   found,
		Project: project,
		Actions: branchesActions{back: a, shelf: a.shelf, project: project},
	}
	if found {
		props.Branches = a.shelf.Branches(project)
	}
	branchesview.Render(props)
}
