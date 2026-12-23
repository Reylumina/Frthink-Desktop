package app

import (
	"frthink/internal/app/branchesview"
	"frthink/internal/core/models"
)

// branchesPage lists the parallel drafts of one book. It is a page rather
// than a shelf filter so the current branch, word counts and creation action
// stay together.
func (a *App) branchesPage(id string) {
	var project models.Project
	found := false
	for _, candidate := range a.projects {
		if candidate.ID == id {
			project, found = candidate, true
			break
		}
	}
	props := branchesview.Props{
		Found:   found,
		Project: project,
		OnBack:  func() { a.goBack("/library") },
		OnOpen:  a.OpenProject,
	}
	if found {
		props.Branches = a.Branches(project)
		props.OnCreate = func() { a.CreateBranch(project) }
	}
	branchesview.Render(props)
}
