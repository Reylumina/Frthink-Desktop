package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	frarchive "frthink/internal/core/archive"
	"frthink/internal/core/models"
	"frthink/internal/core/store"
)

// ExportCurrentProject asks for a destination and writes a JSON file.
func (a *App) ExportCurrentProject() { a.exportCurrentProject() }

func (a *App) exportCurrentProject() {
	s := a.session
	if s == nil {
		a.Toast("书架里还没有书项目")
		return
	}
	s.SaveNow(a)
	if s.BodyError != "" || s.BodyWriteError != "" {
		a.Error("正文读取异常，未导出")
		return
	}
	narrativeData, err := a.store.LoadNarrative(s.Project.ID)
	if err != nil {
		a.Error("读取剧情线失败：" + err.Error())
		return
	}
	graphData, err := a.store.LoadStoryGraph(s.Project.ID)
	if err != nil {
		a.Error("读取剧情线失败：" + err.Error())
		return
	}
	if err := a.ensurePayloadBody(&s.Payload, s.Project.ID); err != nil {
		a.Error("读取正文分页失败：" + err.Error())
		return
	}
	data, err := frarchive.ExportProjectJSON(
		s.Project,
		s.Payload,
		a.settings.EnabledUniverseEntries(s.Payload.EnabledUniverseEntryIDs),
		s.SourceEditor.String(),
		s.Translations,
		narrativeData,
		graphData,
	)
	if err != nil {
		a.Error("导出失败：" + err.Error())
		return
	}
	a.showSaveFile("导出书项目", projectExportName(s.Project.Title, "json"), []string{"json"}, func(path string) {
		go func() {
			err := os.WriteFile(path, data, 0o600)
			a.runOnUI(func() {
				if err != nil {
					a.Error("写入存档失败：" + err.Error())
					return
				}
				a.Toast("书项目 JSON 已导出：" + filepath.Base(path))
			})
		}()
	})
}

// ensurePayloadBody fills a paged body back into a payload before an export.
func (a *App) ensurePayloadBody(payload *models.ProjectPayload, projectID string) error {
	return ensurePayloadBodyIn(a.store, payload, projectID)
}

// ensurePayloadBodyIn is the store half, so an export can run it off the UI thread.
func ensurePayloadBodyIn(st *store.Store, payload *models.ProjectPayload, projectID string) error {
	if payload.Manuscript != "" {
		return nil
	}
	body, exists, err := st.LoadBody(projectID)
	if err != nil {
		return err
	}
	if !exists {
		return nil
	}
	payload.Manuscript = body
	if meta, metaErr := st.LoadBodyMeta(projectID); metaErr == nil && meta != nil && len(payload.Chapters) == 0 {
		payload.Chapters = meta.Chapters
	}
	return nil
}

// ImportArchive asks for a JSON file and adds every book it contains.
func (a *App) ImportArchive() {
	a.showOpenFile("导入书项目存档", []string{"json"}, func(path string) {
		a.Toast("正在导入书项目存档…")
		ownerID := a.settings.OwnerID
		go func() {
			backups, err := frarchive.ReadFile(path)
			shared := []models.UniverseEntry(nil)
			imported := 0
			var applyErr error
			if err == nil {
				// The write half also runs here: a multi-book backup encrypts every
				// payload and every page, which is not work for the UI thread.
				shared, imported, applyErr = writeArchive(a.store, ownerID, backups)
			}
			a.Update(func() {
				if err != nil {
					a.Error("导入失败：" + err.Error())
					a.Invalidate()
					return
				}
				a.mergeUniverse(shared)
				a.RefreshProjects()
				a.showTrash = false
				a.refreshImportedOpenProject(backups)
				if applyErr != nil {
					a.Error("导入时写入失败：" + applyErr.Error())
					a.Toast(fmt.Sprintf("存档已导入，%d 本书写入失败", imported))
				} else {
					a.Toast(fmt.Sprintf("存档已导入，共 %d 本书", imported))
				}
				a.Invalidate()
			})
		}()
	})
}

// applyArchive is the UI half of an import: it writes the books through
// writeArchive and then shows the result on the shelf. Tests drive this one.
func (a *App) applyArchive(backups []frarchive.Backup) (int, error) {
	shared, imported, err := writeArchive(a.store, a.settings.OwnerID, backups)
	a.mergeUniverse(shared)
	a.RefreshProjects()
	a.showTrash = false
	a.refreshImportedOpenProject(backups)
	return imported, err
}

func (a *App) refreshImportedOpenProject(backups []frarchive.Backup) {
	if a.session == nil {
		return
	}
	openID := a.session.Project.ID
	for _, backup := range backups {
		if backup.Project.ID != openID {
			continue
		}
		target := a.session.Project
		for _, p := range a.projects {
			if p.ID == openID {
				target = p
				break
			}
		}
		route := a.router.Path()
		a.session.stopSaveTimer()
		a.session.Stop(a)
		a.session.StopTranslation(a)
		a.session = nil
		a.OpenProject(target)
		if route != "" && route != "/write/"+openID {
			a.pendingRoute = route
		}
		return
	}
}

// writeArchive saves every book and returns the shared entries to merge, how many it
// wrote and the first failure. It reads and writes the store only, so the import
// runs it on a goroutine; a book whose payload fails is removed so the shelf never
// shows a half-created project.
func writeArchive(st *store.Store, ownerID string, backups []frarchive.Backup) ([]models.UniverseEntry, int, error) {
	imported := 0
	var firstErr error
	shared := make([]models.UniverseEntry, 0)
	for _, backup := range backups {
		project := backup.Project
		if err := st.SaveProject(project); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		payload := backup.Payload
		if err := st.SavePayload(project.ID, payload); err != nil {
			_ = st.DeleteProject(project.ID)
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if backup.SourceText != "" {
			if err := st.SaveSource(project.ID, backup.SourceText); err != nil && firstErr == nil {
				firstErr = err
			}
		}
		if len(backup.Translations) > 0 {
			translations := make([]models.TranslationSegment, 0, len(backup.Translations))
			for _, segment := range backup.Translations {
				segment.Project = project.ID
				segment.Owner = ownerID
				if segment.ID == "" {
					segment.ID = models.NewID()
				}
				translations = append(translations, segment)
			}
			if err := st.SaveTranslations(project.ID, translations); err != nil && firstErr == nil {
				firstErr = err
			}
		}
		if len(backup.Narrative) > 0 && string(backup.Narrative) != "null" {
			if err := st.SaveNarrative(project.ID, backup.Narrative); err != nil && firstErr == nil {
				firstErr = err
			}
		}
		if len(backup.StoryGraph) > 0 && string(backup.StoryGraph) != "null" {
			if err := st.SaveStoryGraph(project.ID, backup.StoryGraph); err != nil && firstErr == nil {
				firstErr = err
			}
		}
		shared = append(shared, backup.UniverseEntries...)
		imported++
	}
	return shared, imported, firstErr
}

// mergeUniverse adds shared entries without duplicating ids and enables them
// for the imported book.
func (a *App) mergeUniverse(entries []models.UniverseEntry) {
	if len(entries) == 0 {
		return
	}
	existing := map[string]bool{}
	for _, entry := range a.settings.UniverseEntries {
		existing[entry.ID] = true
	}
	for _, entry := range entries {
		if !existing[entry.ID] {
			a.settings.UniverseEntries = append(a.settings.UniverseEntries, entry)
			existing[entry.ID] = true
		}
	}
	if err := a.store.SaveSettings(a.settings); err != nil {
		a.Error("保存共享世界书失败：" + err.Error())
	}
}

// safeFileName turns a book title into a name a Windows save dialog accepts: the
// characters the platform reserves become dashes, control characters are dropped,
// leading and trailing dots and spaces are removed, a device name gets a suffix, and the
// result is capped at 60 runes. The output is only ever a suggested name, but a title of
// ".." or "CON" must not survive into it.
func safeFileName(title string) string {
	title = strings.TrimSpace(title)
	var builder strings.Builder
	for _, r := range title {
		switch {
		case r < 0x20 || r == 0x7F:
			continue
		case strings.ContainsRune(`/\:*?"<>|`, r):
			builder.WriteRune('-')
		default:
			builder.WriteRune(r)
		}
	}
	name := strings.Trim(builder.String(), ". ")
	if name == "" {
		name = models.UntitledTitle
	}
	if len([]rune(name)) > 60 {
		name = strings.TrimRight(string([]rune(name)[:60]), ". ")
	}
	if reservedFileName(name) {
		name += "_"
	}
	return name
}

// reservedFileName reports whether Windows would refuse the name, whichever extension it
// is given, because the device names are reserved with and without one.
func reservedFileName(name string) bool {
	base := name
	if index := strings.IndexByte(base, '.'); index >= 0 {
		base = base[:index]
	}
	switch strings.ToUpper(base) {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}
	if len(base) == 4 {
		prefix := strings.ToUpper(base[:3])
		digit := base[3]
		if (prefix == "COM" || prefix == "LPT") && digit >= '1' && digit <= '9' {
			return true
		}
	}
	return false
}
