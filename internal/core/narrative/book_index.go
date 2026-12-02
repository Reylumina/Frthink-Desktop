package narrative

import (
	"sort"
	"strings"
)

// BookIndexLines renders the compact entity and open-thread directory that the
// orchestrator places in the frozen prefix. It mirrors the iOS sorting and line
// shape, and caps the total number of lines.
func (s MaterializedNarrativeState) BookIndexLines(maxLines int) []string {
	if maxLines <= 0 {
		return nil
	}
	entities := make([]EntityPage, 0, len(s.EntityPages))
	for _, page := range s.EntityPages {
		if page.Enabled {
			entities = append(entities, page)
		}
	}
	sort.SliceStable(entities, func(i, j int) bool {
		if entities[i].Kind != entities[j].Kind {
			return entities[i].Kind < entities[j].Kind
		}
		if entities[i].Name != entities[j].Name {
			return entities[i].Name < entities[j].Name
		}
		return entities[i].ID < entities[j].ID
	})

	lines := make([]string, 0, maxLines)
	for _, page := range entities {
		if len(lines) >= maxLines {
			return lines
		}
		aliasSuffix := ""
		if len(page.Aliases) > 0 {
			aliasSuffix = "（别名：" + strings.Join(page.Aliases, "、") + "）"
		}
		base := "- [实体:" + string(page.Kind) + "/" + page.ID + "] " + page.Name + aliasSuffix
		if brief := strings.TrimSpace(page.Summary); brief != "" {
			base += "：" + brief
		}
		lines = append(lines, base)
	}

	threads := make([]ProspectiveThread, 0, len(s.Threads))
	for _, thread := range s.Threads {
		if !thread.State.IsTerminal() {
			threads = append(threads, thread)
		}
	}
	sort.SliceStable(threads, func(i, j int) bool {
		if threads[i].State != threads[j].State {
			return threads[i].State < threads[j].State
		}
		return threads[i].ID < threads[j].ID
	})
	for _, thread := range threads {
		if len(lines) >= maxLines {
			break
		}
		lines = append(lines, "- [伏笔:"+string(thread.State)+"/"+thread.ID+"] "+thread.Goal)
	}
	return lines
}
