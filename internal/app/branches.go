package app

import (
	"slices"

	"frthink/internal/app/branchesview"
	"frthink/internal/core/models"
)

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
		OnBack:  func() { a.goBack("/library") },
		OnOpen:  a.shelf.OpenProject,
	}
	if found {
		props.Branches = a.shelf.Branches(project)
		props.OnCreate = func() { a.shelf.CreateBranch(project) }
	}
	branchesview.Render(props)
}
