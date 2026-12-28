package app

import (
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui/richtext"

	frarchive "frthink/internal/core/archive"
	"frthink/internal/core/backup"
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
	st := a.store
	project := s.Project
	payload := s.Payload
	translations := slices.Clone(s.Translations)
	settings := a.settings
	var sourceSnapshot richtext.Text
	if s.Source != nil {
		sourceSnapshot = s.Source.Snapshot()
	}
	title := project.Title
	offload := a.window != nil
	if offload {
		project = models.CloneProject(project)
		payload = models.CloneProjectPayload(s.Payload)
		settings = models.CloneAppSettings(a.settings)
	}

	build := func() ([]byte, error) {
		if err := backup.EnsurePayloadBody(st, &payload, project.ID); err != nil {
			return nil, fmt.Errorf("读取正文分页失败：%w", err)
		}
		if project.CoverImagePayload == nil && project.CoverImageExternal {
			cover, err := st.LoadProjectCover(project.ID)
			if err != nil {
				return nil, fmt.Errorf("读取封面失败：%w", err)
			}
			if cover != "" {
				project.CoverImagePayload = &cover
			}
		}
		narrativeData, err := st.LoadNarrative(project.ID)
		if err != nil {
			return nil, fmt.Errorf("读取剧情线失败：%w", err)
		}
		graphData, err := st.LoadStoryGraph(project.ID)
		if err != nil {
			return nil, fmt.Errorf("读取剧情线失败：%w", err)
		}
		data, err := frarchive.ExportProjectJSON(
			project,
			payload,
			settings.EnabledUniverseEntries(payload.EnabledUniverseEntryIDs),
			sourceSnapshot.String(),
			translations,
			narrativeData,
			graphData,
		)
		if err != nil {
			return nil, fmt.Errorf("导出失败：%w", err)
		}
		return data, nil
	}
	if !offload {
		data, err := build()
		a.deliverProjectExport(data, err, title)
		return
	}
	go func() {
		data, err := build()
		a.runOnUI(func() {
			a.deliverProjectExport(data, err, title)
		})
	}()
}

func (a *App) deliverProjectExport(data []byte, err error, title string) {
	if err != nil {
		a.Error(err.Error())
		return
	}
	a.showSaveFile("导出书项目", projectExportName(title, "json"), []string{"json"}, func(path string) {
		go a.writeProjectExport(path, data)
	})
}

func (a *App) writeProjectExport(path string, data []byte) {
	err := store.WriteFileAtomic(path, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
	a.runOnUI(func() {
		if err != nil {
			a.Error("写入存档失败：" + err.Error())
			return
		}
		a.Toast("书项目 JSON 已导出：" + filepath.Base(path))
	})
}

// ImportArchive asks for a JSON file and adds every book it contains.
func (a *App) ImportArchive() {
	a.showOpenFile("导入书项目存档", []string{"json"}, func(path string) {
		a.Toast("正在导入书项目存档…")
		ownerID := a.settings.OwnerID
		go a.importArchiveFile(path, ownerID)
	})
}

func (a *App) importArchiveFile(path, ownerID string) {
	backups, readErr := frarchive.ReadFile(path)
	shared := []models.UniverseEntry(nil)
	imported := 0
	var writeErr error
	if readErr == nil {
		// The write half also runs here: a multi-book backup encrypts every
		// payload and every page, which is not work for the UI thread.
		shared, imported, writeErr = backup.ImportBooks(a.store, ownerID, backups)
	}
	a.Update(func() {
		a.finishArchiveImport(backups, shared, imported, readErr, writeErr)
	})
}

func (a *App) finishArchiveImport(backups []frarchive.Backup, shared []models.UniverseEntry, imported int, readErr, writeErr error) {
	if readErr != nil {
		a.Error("导入失败：" + readErr.Error())
		a.Invalidate()
		return
	}
	a.applyImportedArchive(backups, shared)
	if writeErr != nil {
		a.Error("导入时写入失败：" + writeErr.Error())
		a.Toast(fmt.Sprintf("存档已导入，%d 本书写入失败", len(backups)-imported))
	} else {
		a.Toast(fmt.Sprintf("存档已导入，共 %d 本书", imported))
	}
	a.Invalidate()
}

func (a *App) applyImportedArchive(backups []frarchive.Backup, shared []models.UniverseEntry) {
	a.mergeUniverse(shared)
	a.RefreshProjects()
	a.showTrash = false
	a.invalidateSidebar()
	a.reopenImportedProject(backups)
}

// applyArchive is the UI half of an import: it writes the books through
// backup.ImportBooks and then shows the result on the shelf. Tests drive this one.
func (a *App) applyArchive(backups []frarchive.Backup) (int, error) {
	shared, imported, err := backup.ImportBooks(a.store, a.settings.OwnerID, backups)
	a.applyImportedArchive(backups, shared)
	return imported, err
}

func (a *App) reopenImportedProject(backups []frarchive.Backup) {
	ids := make([]string, 0, len(backups))
	for _, backup := range backups {
		ids = append(ids, backup.Project.ID)
	}
	a.refreshImportedProjects(ids)
}

func (a *App) refreshImportedProjects(ids []string) {
	if a.session == nil || len(ids) == 0 {
		return
	}
	openID := a.session.Project.ID
	if !slices.Contains(ids, openID) {
		return
	}
	target := a.session.Project
	for _, project := range a.projects {
		if project.ID == openID {
			target = project
			break
		}
	}
	route := a.router.Path()
	a.session.Stop(a)
	a.session.StopTranslation(a)
	a.session.stopSaveTimer()
	a.session = nil
	a.refreshCoreRuntime()
	a.OpenProject(target)
	if route != "" && route != routeWrite(openID) {
		a.pendingRoute = route
	}
}

// mergeUniverse adds shared entries without duplicating ids and enables them
// for the imported book.
func (a *App) mergeUniverse(entries []models.UniverseEntry) {
	if len(entries) == 0 {
		return
	}
	previous := a.settings
	next := models.CloneAppSettings(a.settings)
	if !frarchive.MergeUniverseEntries(&next, entries) {
		return
	}
	if err := a.commitImportedSettings(previous, next, false); err != nil {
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
	if utf8.RuneCountInString(name) > 60 {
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
