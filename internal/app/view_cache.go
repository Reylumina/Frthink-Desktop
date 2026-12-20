package app

import (
	"strings"

	"frthink/internal/core/models"
)

type shelfVisibleKey struct {
	rev   uint64
	trash bool
}

type shelfFilterKey struct {
	rev   uint64
	trash bool
	query string
}

type shelfSidebarKey struct {
	rev    uint64
	trash  bool
	openID string
}

type worldIndexCacheKey struct {
	kind        string
	query       string
	sortByNew   bool
	count       int
	fingerprint uint64
}

type corpusFilterKey struct {
	libraryID   string
	query       string
	count       int
	rev         uint64
	fingerprint uint64
}

type chatModelMatchKey struct {
	providerID   string
	query        string
	current      string
	optionsLen   int
	optionsFirst string
	optionsLast  string
}

type editorThemeKey struct {
	dark bool
	name string
}

type readerDarkThemeKey struct {
	dark      bool
	themeName string
	uiFont    models.ReaderFontChoice
}

type markdownThemeKey struct {
	dark         bool
	themeName    string
	uiFont       models.ReaderFontChoice
	bodySize     float64
	lineHeight   float64
	paragraphGap float64
}

type universeCacheKey struct {
	count       int
	rev         uint64
	fingerprint uint64
}

func (a *App) cachedVisibleProjects(trash bool) []models.Project {
	key := shelfVisibleKey{rev: a.projectsRev, trash: trash}
	if a.shelfVisibleOK && a.shelfVisibleKey == key {
		return a.shelfVisible
	}
	a.shelfVisible = a.visibleProjects(trash)
	a.shelfVisibleKey = key
	a.shelfVisibleOK = true
	return a.shelfVisible
}

func (a *App) cachedFilteredProjects(projects []models.Project, trash bool) []models.Project {
	query := strings.ToLower(strings.TrimSpace(a.librarySearch))
	key := shelfFilterKey{rev: a.projectsRev, trash: trash, query: query}
	if a.shelfFilterOK && a.shelfFilterKey == key {
		return a.shelfFiltered
	}
	if trash || query == "" {
		a.shelfFiltered = projects
	} else {
		a.shelfFiltered = filterShelfProjects(projects, a.librarySearch)
	}
	a.shelfFilterKey = key
	a.shelfFilterOK = true
	return a.shelfFiltered
}

func (a *App) cachedSidebarProjects(trash bool) []models.Project {
	openID := ""
	if a.session != nil {
		openID = a.session.Project.ID
	}
	key := shelfSidebarKey{rev: a.projectsRev, trash: trash, openID: openID}
	if a.sidebarListOK && a.sidebarListKey == key {
		return a.sidebarList
	}
	out := make([]models.Project, 0, len(a.projects))
	for _, project := range a.projects {
		if project.IsTrashed() != trash || project.ID == openID {
			continue
		}
		out = append(out, project)
	}
	a.sidebarList = out
	a.sidebarListKey = key
	a.sidebarListOK = true
	return a.sidebarList
}
