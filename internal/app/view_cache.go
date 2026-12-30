package app

import (
	"strings"

	"frthink/internal/core/models"
)

type chatModelMatchKey struct {
	providerID   string
	query        string
	current      string
	optionsLen   int
	optionsFirst string
	optionsLast  string
}

type richtextThemeKey struct {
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
	readerFont   models.ReaderFontChoice
	bodySize     float64
	lineHeight   float64
	paragraphGap float64
}

func filterShelfProjects(projects []models.Project, query string) []models.Project {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return projects
	}
	out := make([]models.Project, 0, len(projects))
	for _, p := range projects {
		if strings.Contains(strings.ToLower(p.Title), q) ||
			strings.Contains(strings.ToLower(p.Synopsis), q) {
			out = append(out, p)
		}
	}
	return out
}
