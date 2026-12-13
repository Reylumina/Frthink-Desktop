package archive

import (
	"frthink/internal/core/models"
)

type archivedUniverseEntry struct {
	ID        string      `json:"id"`
	Title     string      `json:"title"`
	Body      string      `json:"body"`
	Kind      string      `json:"kind"`
	Content   string      `json:"content"`
	Keywords  string      `json:"keywords"`
	Enabled   bool        `json:"enabled"`
	UpdatedAt models.Date `json:"updatedAt"`
}

func archiveUniverse(entries []models.UniverseEntry, ids []string) []archivedUniverseEntry {
	selected := map[string]bool{}
	for _, id := range ids {
		selected[id] = true
	}
	out := make([]archivedUniverseEntry, 0, len(entries))
	for _, entry := range entries {
		if !selected[entry.ID] {
			continue
		}
		out = append(out, archivedUniverseEntry{
			ID:        entry.ID,
			Title:     entry.Title,
			Body:      entry.Body,
			Kind:      string(entry.Kind),
			Content:   entry.Body,
			Keywords:  "",
			Enabled:   entry.Enabled,
			UpdatedAt: entry.UpdatedAt,
		})
	}
	return out
}

func importUniverse(entries []archivedUniverseEntry) []models.UniverseEntry {
	out := make([]models.UniverseEntry, 0, len(entries))
	for _, entry := range entries {
		body := entry.Body
		if body == "" {
			body = entry.Content
		}
		if entry.Title == "" || body == "" {
			continue
		}
		kind := models.UniverseEntryKind(entry.Kind)
		if kind == "" {
			kind = models.UniverseWorldbook
		}
		id := entry.ID
		if id == "" {
			id = models.NewID()
		}
		out = append(out, models.UniverseEntry{
			ID:        id,
			Title:     entry.Title,
			Body:      body,
			Kind:      kind,
			Enabled:   entry.Enabled,
			UpdatedAt: entry.UpdatedAt,
		})
	}
	return out
}

// importProject maps a backup into desktop types. It is tolerant of missing
// optional fields, but a missing snapshot is treated as a corrupted file.
