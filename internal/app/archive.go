package app

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui/editor"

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
	st := a.store
	project := s.Project
	payload := s.Payload
	translations := slices.Clone(s.Translations)
	settings := a.settings
	var sourceSnapshot editor.Snapshot
	if s.SourceEditor != nil {
		sourceSnapshot = s.SourceEditor.Snapshot()
	}
	title := project.Title
	offload := a.window != nil
	if offload {
		project = cloneProjectForExport(project)
		payload = cloneProjectPayload(s.Payload)
		settings = cloneAppSettings(a.settings)
	}

	build := func() ([]byte, error) {
		if err := ensurePayloadBodyIn(st, &payload, project.ID); err != nil {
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
	deliver := func(data []byte) {
		a.showSaveFile("导出书项目", projectExportName(title, "json"), []string{"json"}, func(path string) {
			go func() {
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
			}()
		})
	}
	if !offload {
		data, err := build()
		if err != nil {
			a.Error(err.Error())
			return
		}
		deliver(data)
		return
	}
	go func() {
		data, err := build()
		a.runOnUI(func() {
			if err != nil {
				a.Error(err.Error())
				return
			}
			deliver(data)
		})
	}()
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
				a.invalidateSidebar()
				a.refreshImportedOpenProject(backups)
				if applyErr != nil {
					a.Error("导入时写入失败：" + applyErr.Error())
					a.Toast(fmt.Sprintf("存档已导入，%d 本书写入失败", len(backups)-imported))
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
	a.invalidateSidebar()
	a.refreshImportedOpenProject(backups)
	return imported, err
}

func (a *App) refreshImportedOpenProject(backups []frarchive.Backup) {
	ids := make([]string, 0, len(backups))
	for _, backup := range backups {
		ids = append(ids, backup.Project.ID)
	}
	a.refreshImportedOpenProjectIDs(ids)
}

func (a *App) refreshImportedOpenProjectIDs(ids []string) {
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
	if route != "" && route != "/write/"+openID {
		a.pendingRoute = route
	}
}

// writeArchive saves every book and returns the shared entries to merge, how many it
// wrote and the first failure. It reads and writes the store only, so the import
// runs it on a goroutine. Each book is transactional: a failure restores an
// existing project and removes a new one, so neither half-written books nor their
// shared entries reach the shelf.
func writeArchive(st *store.Store, ownerID string, backups []frarchive.Backup) ([]models.UniverseEntry, int, error) {
	imported := 0
	var firstErr error
	shared := make([]models.UniverseEntry, 0)
	for _, backup := range backups {
		if err := writeArchiveProject(st, ownerID, backup); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		shared = append(shared, backup.UniverseEntries...)
		imported++
	}
	return shared, imported, firstErr
}

var archiveImportPaths = []string{
	"project.json",
	"payload.json",
	"cover.b64",
	"body.meta.json",
	"body.pages",
	"source.txt",
	"translations.json",
	"narrative.json",
	"story_graph.json",
}

const (
	archivePathMissing = iota
	archivePathRegular
	archivePathDir
	archivePathOther
)

type archiveFileSnapshot struct {
	path  string
	saved string
	mode  os.FileMode
	state int
}

// writeArchiveProject commits one imported book. The files the import can
// overwrite are snapshotted first; any later failure restores them in place
// (or removes files that did not exist before), so an existing project is not
// destroyed and a new one is never left half-created.
func writeArchiveProject(st *store.Store, ownerID string, backup frarchive.Backup) (err error) {
	project := backup.Project
	dir := st.ProjectDir(project.ID)
	var snapshots []archiveFileSnapshot
	var snapshotDir string
	dirExisted := false
	if dir != "" {
		_, statErr := os.Stat(dir)
		if statErr == nil {
			dirExisted = true
		} else if !os.IsNotExist(statErr) {
			return statErr
		}
		snapshots, snapshotDir, err = snapshotArchiveFiles(dir)
		if err != nil {
			return fmt.Errorf("准备导入项目失败：%w", err)
		}
	}

	committed := false
	defer func() {
		if committed {
			if snapshotDir != "" {
				_ = os.RemoveAll(snapshotDir)
			}
			return
		}
		if dir != "" {
			if restoreErr := restoreArchiveFiles(dir, snapshots, dirExisted); restoreErr != nil {
				if err == nil {
					err = fmt.Errorf("恢复原项目失败：%w", restoreErr)
				} else {
					err = fmt.Errorf("%w；恢复原项目失败：%v", err, restoreErr)
				}
			}
		}
		if snapshotDir != "" {
			_ = os.RemoveAll(snapshotDir)
		}
	}()

	if err := writeImportedBook(st, ownerID, backup); err != nil {
		return err
	}
	committed = true
	return nil
}

// writeImportedBook persists one imported book. Books larger than two pages
// are paged out of payload.json so the archive's whole manuscript is never
// stored twice on disk.
func writeImportedBook(st *store.Store, ownerID string, backup frarchive.Backup) error {
	project := backup.Project
	payload := backup.Payload
	if text := payload.Manuscript; text != "" && utf16Length(text) > 2*store.BodyPageSize {
		chapters := payload.Chapters
		if len(chapters) == 0 {
			chapters = models.ScanChapters(text)
		}
		meta, err := st.SaveBodyWindow(project.ID, text, 0, 0, 0, chapters)
		if err != nil {
			return fmt.Errorf("保存书项目「%s」正文分页失败：%w", project.Title, err)
		}
		payload.Manuscript = ""
		payload.Chapters = meta.Chapters
		count, units := meta.CharacterCount, meta.UTF16Length
		project.BodyCharacterCount = &count
		project.BodyUTF16Length = &units
	}
	if err := st.SaveProject(project); err != nil {
		return fmt.Errorf("保存书项目「%s」失败：%w", project.Title, err)
	}
	if err := st.SavePayload(project.ID, payload); err != nil {
		return fmt.Errorf("保存书项目「%s」载荷失败：%w", project.Title, err)
	}
	if backup.SourceText != "" {
		if err := st.SaveSource(project.ID, backup.SourceText); err != nil {
			return fmt.Errorf("保存书项目「%s」翻译原文失败：%w", project.Title, err)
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
		if err := st.SaveTranslations(project.ID, translations); err != nil {
			return fmt.Errorf("保存书项目「%s」译文失败：%w", project.Title, err)
		}
	}
	if len(backup.Narrative) > 0 && string(backup.Narrative) != "null" {
		if err := st.SaveNarrative(project.ID, backup.Narrative); err != nil {
			return fmt.Errorf("保存书项目「%s」剧情线失败：%w", project.Title, err)
		}
	}
	if len(backup.StoryGraph) > 0 && string(backup.StoryGraph) != "null" {
		if err := st.SaveStoryGraph(project.ID, backup.StoryGraph); err != nil {
			return fmt.Errorf("保存书项目「%s」故事图失败：%w", project.Title, err)
		}
	}
	return nil
}

func snapshotArchiveFiles(dir string) ([]archiveFileSnapshot, string, error) {
	snapshots := make([]archiveFileSnapshot, 0, len(archiveImportPaths))
	var snapshotDir string
	cleanup := func() {
		if snapshotDir != "" {
			_ = os.RemoveAll(snapshotDir)
		}
	}
	for _, name := range archiveImportPaths {
		path := filepath.Join(dir, name)
		info, err := os.Lstat(path)
		snapshot := archiveFileSnapshot{path: path, state: archivePathMissing}
		switch {
		case os.IsNotExist(err):
			snapshots = append(snapshots, snapshot)
			continue
		case err != nil:
			cleanup()
			return nil, "", err
		case info.IsDir():
			snapshot.state = archivePathDir
		case !info.Mode().IsRegular():
			snapshot.state = archivePathOther
			snapshots = append(snapshots, snapshot)
			continue
		default:
			snapshot.state = archivePathRegular
		}
		if snapshotDir == "" {
			snapshotDir, err = os.MkdirTemp("", "frthink-import-backup-*")
			if err != nil {
				return nil, "", err
			}
		}
		snapshot.mode = info.Mode().Perm()
		snapshot.saved = filepath.Join(snapshotDir, fmt.Sprintf("%02d-%s", len(snapshots), name))
		if snapshot.state == archivePathDir {
			err = copyDirTree(path, snapshot.saved)
		} else {
			err = copyArchiveFile(path, snapshot.saved, snapshot.mode)
		}
		if err != nil {
			cleanup()
			return nil, "", err
		}
		snapshots = append(snapshots, snapshot)
	}
	return snapshots, snapshotDir, nil
}

func restoreArchiveFiles(dir string, snapshots []archiveFileSnapshot, dirExisted bool) error {
	var firstErr error
	record := func(err error) {
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}
	for _, snapshot := range snapshots {
		switch snapshot.state {
		case archivePathMissing:
			if err := os.RemoveAll(snapshot.path); err != nil && !os.IsNotExist(err) {
				record(err)
			}
		case archivePathRegular:
			record(copyArchiveFile(snapshot.saved, snapshot.path, snapshot.mode))
		case archivePathDir:
			record(os.RemoveAll(snapshot.path))
			record(copyDirTree(snapshot.saved, snapshot.path))
		case archivePathOther:
			continue
		}
	}
	if !dirExisted {
		if err := os.RemoveAll(dir); err != nil && !os.IsNotExist(err) {
			record(err)
		}
	}
	return firstErr
}

func copyArchiveFile(src, dst string, mode os.FileMode) error {
	if err := copyFileStreaming(src, dst); err != nil {
		return err
	}
	if mode != 0 {
		_ = os.Chmod(dst, mode)
	}
	return nil
}

// mergeUniverse adds shared entries without duplicating ids and enables them
// for the imported book.
func (a *App) mergeUniverse(entries []models.UniverseEntry) {
	if len(entries) == 0 {
		return
	}
	previous := a.settings
	next := cloneAppSettings(a.settings)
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
