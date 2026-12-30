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
func (a *App) ExportCurrentProject() { a.archive.ExportCurrentProject() }

// ExportCurrentProject asks for a destination and writes a JSON file.
func (c *archiveController) ExportCurrentProject() { c.exportCurrentProject() }

func (c *archiveController) exportCurrentProject() {
	s := c.app.session
	if s == nil {
		c.app.Toast("书架里还没有书项目")
		return
	}
	s.SaveNow(c.app)
	if s.BodyError != "" || s.BodyWriteError != "" {
		c.app.Error("正文读取异常，未导出")
		return
	}
	st := c.app.store
	project := s.Project
	payload := s.Payload
	translations := slices.Clone(s.translator.Translations)
	settings := c.app.snapshot()
	var sourceSnapshot richtext.Text
	if s.translator.Source != nil {
		sourceSnapshot = s.translator.Source.Snapshot()
	}
	title := project.Title
	offload := c.app.window != nil
	if offload {
		project = models.CloneProject(project)
		payload = models.CloneProjectPayload(s.Payload)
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
		c.deliverProjectExport(data, err, title)
		return
	}
	go func() {
		data, err := build()
		c.app.runOnUI(func() {
			c.deliverProjectExport(data, err, title)
		})
	}()
}

func (c *archiveController) deliverProjectExport(data []byte, err error, title string) {
	if err != nil {
		c.app.Error(err.Error())
		return
	}
	c.app.fileDialog.showSaveFile("导出书项目", projectExportName(title, "json"), []string{"json"}, func(path string) {
		go c.writeProjectExport(path, data)
	})
}

func (c *archiveController) writeProjectExport(path string, data []byte) {
	err := store.WriteFileAtomic(path, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
	c.app.runOnUI(func() {
		if err != nil {
			c.app.Error("写入存档失败：" + err.Error())
			return
		}
		c.app.Toast("书项目 JSON 已导出：" + filepath.Base(path))
	})
}

// ImportArchive asks for a JSON file and adds every book it contains.
func (a *App) ImportArchive() { a.archive.ImportArchive() }

// ImportArchive asks for a JSON file and adds every book it contains.
func (c *archiveController) ImportArchive() {
	c.app.fileDialog.showOpenFile("导入书项目存档", []string{"json"}, func(path string) {
		c.app.Toast("正在导入书项目存档…")
		ownerID := c.app.settings.OwnerID
		go c.importArchiveFile(path, ownerID)
	})
}

func (c *archiveController) importArchiveFile(path, ownerID string) {
	backups, readErr := frarchive.ReadFile(path)
	shared := []models.UniverseEntry(nil)
	imported := 0
	var writeErr error
	if readErr == nil {
		// The write half also runs here: a multi-book backup encrypts every
		// payload and every page, which is not work for the UI thread.
		shared, imported, writeErr = backup.ImportBooks(c.app.store, ownerID, backups)
	}
	c.app.Update(func() {
		c.finishArchiveImport(backups, shared, imported, readErr, writeErr)
	})
}

func (c *archiveController) finishArchiveImport(backups []frarchive.Backup, shared []models.UniverseEntry, imported int, readErr, writeErr error) {
	if readErr != nil {
		c.app.Error("导入失败：" + readErr.Error())
		c.bumpRev()
		return
	}
	c.applyImportedArchive(backups, shared)
	if writeErr != nil {
		c.app.Error("导入时写入失败：" + writeErr.Error())
		c.app.Toast(fmt.Sprintf("存档已导入，%d 本书写入失败", len(backups)-imported))
	} else {
		c.app.Toast(fmt.Sprintf("存档已导入，共 %d 本书", imported))
	}
	c.bumpRev()
}

func (c *archiveController) applyImportedArchive(backups []frarchive.Backup, shared []models.UniverseEntry) {
	c.mergeUniverse(shared)
	c.app.RefreshProjects()
	c.app.setShowTrash(false)
	c.app.invalidateSidebar()
	c.reopenImportedProject(backups)
}

// applyArchive is the UI half of an import: it writes the books through
// backup.ImportBooks and then shows the result on the shelf. Tests drive this one.
func (c *archiveController) applyArchive(backups []frarchive.Backup) (int, error) {
	shared, imported, err := backup.ImportBooks(c.app.store, c.app.settings.OwnerID, backups)
	c.applyImportedArchive(backups, shared)
	return imported, err
}

func (c *archiveController) reopenImportedProject(backups []frarchive.Backup) {
	ids := make([]string, 0, len(backups))
	for _, b := range backups {
		ids = append(ids, b.Project.ID)
	}
	c.refreshImportedProjects(ids)
}

func (c *archiveController) refreshImportedProjects(ids []string) {
	s := c.app.session
	if s == nil || len(ids) == 0 {
		return
	}
	openID := s.Project.ID
	if !slices.Contains(ids, openID) {
		return
	}
	target := s.Project
	projects := c.app.projects
	if index := slices.IndexFunc(projects, func(project models.Project) bool {
		return project.ID == openID
	}); index >= 0 {
		target = projects[index]
	}
	route := c.app.router.Path()
	s.Stop(c.app)
	s.translator.StopTranslation(c.app)
	s.stopSaveTimer()
	c.app.session = nil
	c.app.pcCoreCtrl.refreshRuntime()
	c.app.OpenProject(target)
	if route != "" && route != routeWrite(openID) {
		c.app.pendingRoute = route
	}
}

// mergeUniverse adds shared entries without duplicating ids and enables them
// for the imported book.
func (c *archiveController) mergeUniverse(entries []models.UniverseEntry) {
	if len(entries) == 0 {
		return
	}
	previous := c.app.snapshot()
	next := models.CloneAppSettings(previous)
	if !frarchive.MergeUniverseEntries(&next, entries) {
		return
	}
	if err := c.app.commit(previous, next, false); err != nil {
		c.app.Error("保存共享世界书失败：" + err.Error())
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
