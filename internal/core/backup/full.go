// Package backup holds the store-level orchestration for full backups:
// snapshot export, streaming import, and the staged rollback that keeps a
// failed restore from leaving half-written books behind.
package backup

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	frarchive "frthink/internal/core/archive"
	"frthink/internal/core/models"
	"frthink/internal/core/store"
)

// Source is the UI-thread snapshot a full export reads on its goroutine.
// Settings stays as the archive-shaped map because iOS, Android and the
// desktop write different key sets.
type Source struct {
	Projects      []models.Project
	Settings      models.AppSettings
	ActiveID      string
	SettingsValue any
	CorpusValue   any
	Tombstones    []models.ProjectDeletionTombstone
	SharedSources []models.LocalSourceDocument
}

// Document reads every book and encodes the full archive.
func Document(st *store.Store, source Source) ([]byte, int, error) {
	var buffer bytes.Buffer
	err := frarchive.WriteFullJSON(&buffer, Stream(st, source))
	if err != nil {
		return nil, 0, fmt.Errorf("生成全量存档失败：%w", err)
	}
	return buffer.Bytes(), len(source.Projects), nil
}

// Stream builds the per-book and per-source readers a full export streams
// from, loading shared-source content on demand.
func Stream(st *store.Store, source Source) frarchive.FullBackupStream {
	return frarchive.FullBackupStream{
		Settings:          source.SettingsValue,
		Corpus:            source.CorpusValue,
		ActiveProjectID:   source.ActiveID,
		Tombstones:        source.Tombstones,
		ProjectCount:      len(source.Projects),
		SharedSourceCount: len(source.SharedSources),
		ProjectAt: func(index int) (frarchive.ExportProject, error) {
			if index < 0 || index >= len(source.Projects) {
				return frarchive.ExportProject{}, fmt.Errorf("书项目索引越界：%d", index)
			}
			return ReadExportProject(st, source.Settings, source.Projects[index])
		},
		SharedSourceAt: func(index int) (models.LocalSourceDocument, error) {
			if index < 0 || index >= len(source.SharedSources) {
				return models.LocalSourceDocument{}, fmt.Errorf("共享资料索引越界：%d", index)
			}
			doc := source.SharedSources[index]
			if doc.Content == "" {
				content, err := st.LoadSharedSourceContent(doc.ID)
				if err != nil {
					return models.LocalSourceDocument{}, fmt.Errorf("读取共享资料「%s」失败：%w", doc.Name, err)
				}
				doc.Content = content
			}
			return doc, nil
		},
	}
}

// WriteFile streams every book straight to a temporary file beside the
// destination and renames it on success, so a full backup never holds the
// whole archive in memory.
func WriteFile(path string, st *store.Store, source Source) (int, error) {
	err := store.WriteFileAtomic(path, func(w io.Writer) error {
		return frarchive.WriteFullJSON(w, Stream(st, source))
	})
	if err != nil {
		return 0, err
	}
	return len(source.Projects), nil
}

// ReadExportProject is the blocking half of one book's place in a full backup:
// every store read it needs, with the failure named after the book so a message
// says which one stopped the export.
func ReadExportProject(st *store.Store, settings models.AppSettings, project models.Project) (frarchive.ExportProject, error) {
	if project.CoverImagePayload == nil && project.CoverImageExternal {
		cover, err := st.LoadProjectCover(project.ID)
		if err != nil {
			return frarchive.ExportProject{}, fmt.Errorf("读取「%s」封面失败：%w", project.Title, err)
		}
		if cover != "" {
			project.CoverImagePayload = &cover
		}
	}
	if err := checkPayloadPresent(st, project); err != nil {
		return frarchive.ExportProject{}, fmt.Errorf("读取「%s」失败，未生成不完整的备份：%w", project.Title, err)
	}
	payload, err := st.LoadPayload(project.ID)
	if err != nil {
		return frarchive.ExportProject{}, fmt.Errorf("读取「%s」失败，未生成不完整的备份：%w", project.Title, err)
	}
	if err := ensurePayloadBody(st, &payload, project.ID); err != nil {
		return frarchive.ExportProject{}, fmt.Errorf("读取「%s」正文失败，未生成不完整的备份：%w", project.Title, err)
	}
	source, err := st.LoadSource(project.ID)
	if err != nil {
		return frarchive.ExportProject{}, fmt.Errorf("读取「%s」的翻译原文失败：%w", project.Title, err)
	}
	translations, err := st.LoadTranslations(project.ID)
	if err != nil {
		return frarchive.ExportProject{}, fmt.Errorf("读取「%s」的译文失败：%w", project.Title, err)
	}
	narrativeData, err := st.LoadNarrative(project.ID)
	if err != nil {
		return frarchive.ExportProject{}, fmt.Errorf("读取「%s」的剧情线失败：%w", project.Title, err)
	}
	graphData, err := st.LoadStoryGraph(project.ID)
	if err != nil {
		return frarchive.ExportProject{}, fmt.Errorf("读取「%s」的剧情线失败：%w", project.Title, err)
	}
	return frarchive.ExportProject{
		Project:      project,
		Payload:      payload,
		Universe:     settings.EnabledUniverseEntries(payload.EnabledUniverseEntryIDs),
		Source:       source,
		Translations: translations,
		Narrative:    narrativeData,
		StoryGraph:   graphData,
	}, nil
}

func checkPayloadPresent(st *store.Store, project models.Project) error {
	exists, err := st.HasPayload(project.ID)
	if err != nil {
		return fmt.Errorf("打开书项目失败：%w", err)
	}
	if !exists {
		return fmt.Errorf("打开书项目失败：payload.json 不存在")
	}
	return nil
}

// ensurePayloadBody fills a paged body back into a payload before an export.
func ensurePayloadBody(st *store.Store, payload *models.ProjectPayload, projectID string) error {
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

// WriteImportedBook persists one imported book. Books larger than two pages
// are paged out of payload.json so the archive's whole manuscript is never
// stored twice on disk.
func WriteImportedBook(st *store.Store, ownerID string, backup frarchive.Backup) error {
	project := backup.Project
	payload := backup.Payload
	if text := payload.Manuscript; text != "" && models.UTF16Length(text) > 2*store.BodyPageSize {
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

// SavedPath is the rollback record of one file or directory an import is about
// to overwrite.
type SavedPath struct {
	path    string
	existed bool
	isDir   bool
	saved   string
}

func (snap SavedPath) restore() error {
	if snap.path == "" {
		return nil
	}
	if err := os.RemoveAll(snap.path); err != nil {
		return err
	}
	if !snap.existed {
		return nil
	}
	if snap.isDir {
		return CopyDirTree(snap.saved, snap.path)
	}
	return CopyFileStreaming(snap.saved, snap.path)
}

type projectDirSnapshot struct {
	id       string
	existed  bool
	copyPath string
}

// Transaction stages rollback copies of every directory and file an import may
// touch, so a failure restores the previous library instead of leaving a
// half-written one.
type Transaction struct {
	store       *store.Store
	tempDir     string
	snapshotSeq int
	projects    []projectDirSnapshot
}

func (tx *Transaction) nextSnapshot(label string) string {
	tx.snapshotSeq++
	return filepath.Join(tx.tempDir, fmt.Sprintf("%s-%04d", label, tx.snapshotSeq))
}

// BeginTransaction validates every target id and snapshots the book
// directories that already exist before the import writes anything.
func BeginTransaction(st *store.Store, ids []string) (*Transaction, error) {
	for _, id := range ids {
		if err := store.ValidProjectID(id); err != nil {
			return nil, fmt.Errorf("书项目 id 无效：%w", err)
		}
	}
	tempDir, err := os.MkdirTemp(st.Root, ".full-import-rollback-")
	if err != nil {
		return nil, err
	}
	txn := &Transaction{store: st, tempDir: tempDir}
	for _, id := range ids {
		dir := st.ProjectDir(id)
		info, statErr := os.Stat(dir)
		switch {
		case statErr == nil:
			if !info.IsDir() {
				txn.Close()
				return nil, fmt.Errorf("书项目路径不是目录：%s", dir)
			}
			copyPath := txn.nextSnapshot("project")
			if err := CopyDirTree(dir, copyPath); err != nil {
				txn.Close()
				return nil, fmt.Errorf("备份书项目「%s」失败：%w", id, err)
			}
			txn.projects = append(txn.projects, projectDirSnapshot{id: id, existed: true, copyPath: copyPath})
		case os.IsNotExist(statErr):
			txn.projects = append(txn.projects, projectDirSnapshot{id: id})
		default:
			txn.Close()
			return nil, statErr
		}
	}
	return txn, nil
}

// CapturePath streams a file or directory into the transaction's rollback area
// before an import overwrites it.
func (tx *Transaction) CapturePath(path string) (SavedPath, error) {
	saved := tx.nextSnapshot("path")
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return SavedPath{path: path}, nil
	}
	if err != nil {
		return SavedPath{}, err
	}
	if info.IsDir() {
		if err := CopyDirTree(path, saved); err != nil {
			return SavedPath{}, err
		}
		return SavedPath{path: path, existed: true, isDir: true, saved: saved}, nil
	}
	if !info.Mode().IsRegular() {
		return SavedPath{}, fmt.Errorf("无法备份非普通文件：%s", path)
	}
	if err := CopyFileStreaming(path, saved); err != nil {
		return SavedPath{}, err
	}
	return SavedPath{path: path, existed: true, saved: saved}, nil
}

// RollbackResult restores every captured project directory and path, newest
// first, and joins the original failure with any restore errors.
func (tx *Transaction) RollbackResult(cause error, snapshots ...SavedPath) error {
	var errs []error
	for _, item := range tx.projects {
		dir := tx.store.ProjectDir(item.id)
		if err := os.RemoveAll(dir); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, fmt.Errorf("清理书项目「%s」失败：%w", item.id, err))
		}
		if item.existed {
			if err := CopyDirTree(item.copyPath, dir); err != nil {
				errs = append(errs, fmt.Errorf("恢复书项目「%s」失败：%w", item.id, err))
			}
		}
	}
	for _, snapshot := range slices.Backward(snapshots) {
		if err := snapshot.restore(); err != nil {
			errs = append(errs, fmt.Errorf("恢复 %s 失败：%w", snapshot.path, err))
		}
	}
	if len(errs) > 0 {
		return errors.Join(cause, fmt.Errorf("回滚未完全成功：%w", errors.Join(errs...)))
	}
	return cause
}

// Close removes the transaction's staging directory. It is safe to call more
// than once.
func (tx *Transaction) Close() {
	if tx.tempDir != "" {
		_ = os.RemoveAll(tx.tempDir)
		tx.tempDir = ""
	}
}

// CopyDirTree copies a directory recursively through streaming file copies.
func CopyDirTree(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("源路径不是目录：%s", src)
	}
	if err := os.MkdirAll(dst, info.Mode().Perm()); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		from := filepath.Join(src, entry.Name())
		to := filepath.Join(dst, entry.Name())
		entryInfo, err := entry.Info()
		if err != nil {
			return err
		}
		if entryInfo.IsDir() {
			if err := CopyDirTree(from, to); err != nil {
				return err
			}
			continue
		}
		if !entryInfo.Mode().IsRegular() {
			return fmt.Errorf("无法复制非普通文件：%s", from)
		}
		if err := CopyFileStreaming(from, to); err != nil {
			return err
		}
	}
	return nil
}

// CopyFileStreaming copies one file through an atomic write so a rollback
// never leaves a truncated destination.
func CopyFileStreaming(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	return store.WriteFileAtomic(dst, func(w io.Writer) error {
		_, err := io.Copy(w, in)
		return err
	})
}

// LocalState is the caller's library state that a streaming import needs to
// decide which local books a tombstone deletes and which shared sources it
// merges.
type LocalState struct {
	OwnerID          string
	SharedSourcesErr string
	SharedSources    []models.LocalSourceDocument
	SharedRunes      map[string]int
	SharedPreviews   map[string]string
	Projects         []models.Project
}

// ImportJob is the prepared plan for one streaming import: which books a
// tombstone deletes, which tombstones clear, and the shared-source state the
// write phase merges into.
type ImportJob struct {
	OwnerID            string
	LocalSources       []models.LocalSourceDocument
	LocalRunes         map[string]int
	LocalPreviews      map[string]string
	HasShared          bool
	IncomingTombstones []models.ProjectDeletionTombstone
	ClearTombstones    []string
	DeleteProjects     []models.Project
	DeletedIDs         []string
	HasTombstoneWork   bool

	SharedCandidate []models.LocalSourceDocument
	SharedRunes     map[string]int
	SharedPreviews  map[string]string
}

// PrepareImport validates the archive header against the local shared-source
// state and resolves the tombstone work before any write starts.
func PrepareImport(plan *frarchive.FullBackupPlan, existingTombstones []models.ProjectDeletionTombstone, local LocalState) (*ImportJob, error) {
	header := plan.Header
	if header.SharedSourceCount > 0 && local.SharedSourcesErr != "" {
		return nil, fmt.Errorf("共享资料库无法读取，未覆盖原文件：%s", local.SharedSourcesErr)
	}
	job := &ImportJob{OwnerID: local.OwnerID}
	if header.SharedSourceCount > 0 {
		job.HasShared = true
		job.LocalSources = slices.Clone(local.SharedSources)
		job.LocalRunes = maps.Clone(local.SharedRunes)
		job.LocalPreviews = maps.Clone(local.SharedPreviews)
	}
	mergedTombstones := previewMergedTombstones(existingTombstones, header.DeletionTombstones)
	tombstones := make(map[string]int64, len(mergedTombstones))
	for _, item := range mergedTombstones {
		tombstones[item.ProjectID] = item.MarkedAt
	}
	for _, project := range slices.Clone(local.Projects) {
		markedAt, ok := tombstones[project.ID]
		if !ok {
			continue
		}
		if project.UpdatedAt.Millis() > markedAt {
			job.ClearTombstones = append(job.ClearTombstones, project.ID)
			delete(tombstones, project.ID)
			continue
		}
		if err := store.ValidProjectID(project.ID); err != nil {
			return nil, fmt.Errorf("待删除书项目 id 无效：%w", err)
		}
		job.DeleteProjects = append(job.DeleteProjects, project)
		job.DeletedIDs = append(job.DeletedIDs, project.ID)
	}
	job.IncomingTombstones = header.DeletionTombstones
	job.HasTombstoneWork = len(header.DeletionTombstones) > 0 ||
		len(job.ClearTombstones) > 0 || len(job.DeleteProjects) > 0
	return job, nil
}

func previewMergedTombstones(existing, incoming []models.ProjectDeletionTombstone) []models.ProjectDeletionTombstone {
	items := append([]models.ProjectDeletionTombstone(nil), existing...)
	indexByID := make(map[string]int, len(items))
	for i := range items {
		indexByID[items[i].ProjectID] = i
	}
	for _, item := range incoming {
		if item.ProjectID == "" || item.MarkedAt <= 0 {
			continue
		}
		if i, ok := indexByID[item.ProjectID]; ok {
			if item.MarkedAt > items[i].MarkedAt {
				items[i].MarkedAt = item.MarkedAt
			}
			continue
		}
		items = append(items, item)
		indexByID[item.ProjectID] = len(items) - 1
	}
	return items
}

// ExecuteImport writes every kept book, applies tombstone work and merges
// shared sources inside one staged transaction. Any failure restores the
// previous store contents and leaves the library as it was.
func ExecuteImport(st *store.Store, plan *frarchive.FullBackupPlan, job *ImportJob) ([]models.UniverseEntry, int, error) {
	txnIDs := make([]string, 0, len(job.DeleteProjects)+plan.KeptProjects())
	seen := make(map[string]bool, cap(txnIDs))
	for _, project := range job.DeleteProjects {
		if !seen[project.ID] {
			seen[project.ID] = true
			txnIDs = append(txnIDs, project.ID)
		}
	}
	for _, id := range plan.ProjectIDs() {
		if !seen[id] {
			seen[id] = true
			txnIDs = append(txnIDs, id)
		}
	}
	txn, err := BeginTransaction(st, txnIDs)
	if err != nil {
		return nil, 0, err
	}
	defer txn.Close()

	var snapshots []SavedPath
	capture := func(path string) error {
		snapshot, snapErr := txn.CapturePath(path)
		if snapErr != nil {
			return snapErr
		}
		snapshots = append(snapshots, snapshot)
		return nil
	}
	if job.HasShared {
		if err := capture(filepath.Join(st.Root, "shared-sources.json")); err != nil {
			return nil, 0, txn.RollbackResult(err, snapshots...)
		}
		if err := capture(filepath.Join(st.Root, "shared-sources")); err != nil {
			return nil, 0, txn.RollbackResult(err, snapshots...)
		}
	}
	if job.HasTombstoneWork {
		if err := capture(filepath.Join(st.Root, "deletion_tombstones.json")); err != nil {
			return nil, 0, txn.RollbackResult(err, snapshots...)
		}
	}
	rollback := func(cause error) ([]models.UniverseEntry, int, error) {
		return nil, 0, txn.RollbackResult(cause, snapshots...)
	}

	shared := make([]models.UniverseEntry, 0)
	imported := 0
	if err := plan.EachProject(func(backup frarchive.Backup) error {
		if err := WriteImportedBook(st, job.OwnerID, backup); err != nil {
			return err
		}
		shared = append(shared, backup.UniverseEntries...)
		imported++
		return nil
	}); err != nil {
		return rollback(err)
	}
	if job.HasTombstoneWork {
		if _, err := st.MergeDeletionTombstones(job.IncomingTombstones); err != nil {
			return rollback(err)
		}
		for _, id := range job.ClearTombstones {
			if err := st.ClearDeletionTombstone(id); err != nil {
				return rollback(err)
			}
		}
		for _, project := range job.DeleteProjects {
			if err := st.DeleteProject(project.ID); err != nil {
				return rollback(err)
			}
		}
	}
	if job.HasShared {
		if err := importSharedSources(st, plan, job); err != nil {
			return rollback(err)
		}
	}
	return shared, imported, nil
}

// importSharedSources writes each archive document's content to its own store
// file while only keeping metadata in memory, then writes the merged index.
func importSharedSources(st *store.Store, plan *frarchive.FullBackupPlan, job *ImportJob) error {
	candidate := slices.Clone(job.LocalSources)
	byID := make(map[string]int, len(candidate))
	for i := range candidate {
		if candidate[i].ID == "" {
			candidate[i].ID = models.NewID()
		}
		byID[candidate[i].ID] = i
	}
	runes := maps.Clone(job.LocalRunes)
	if runes == nil {
		runes = make(map[string]int, len(candidate))
	}
	previews := maps.Clone(job.LocalPreviews)
	if previews == nil {
		previews = make(map[string]string, len(candidate))
	}
	for i := range candidate {
		doc := &candidate[i]
		if doc.Content != "" {
			runes[doc.ID] = utf8.RuneCountInString(doc.Content)
			previews[doc.ID] = preview(doc.Content, 70)
			continue
		}
		if _, ok := runes[doc.ID]; !ok {
			runes[doc.ID] = 0
			previews[doc.ID] = ""
		}
	}
	if err := plan.EachSharedSource(func(doc models.LocalSourceDocument) error {
		if doc.ID == "" {
			doc.ID = models.NewID()
		}
		content := doc.Content
		doc.Content = ""
		if index, ok := byID[doc.ID]; ok {
			if doc.ImportedAt <= candidate[index].ImportedAt {
				return nil
			}
			if err := storeSharedSourceContent(st, doc.ID, content, runes, previews); err != nil {
				return err
			}
			candidate[index] = doc
			return nil
		}
		if err := storeSharedSourceContent(st, doc.ID, content, runes, previews); err != nil {
			return err
		}
		byID[doc.ID] = len(candidate)
		candidate = append(candidate, doc)
		return nil
	}); err != nil {
		return err
	}
	if err := st.SaveSharedSourcesWithStats(candidate, runes, previews); err != nil {
		return err
	}
	job.SharedCandidate = candidate
	job.SharedRunes = runes
	job.SharedPreviews = previews
	return nil
}

func storeSharedSourceContent(st *store.Store, id, content string, runes map[string]int, previews map[string]string) error {
	count, previewText, err := st.SaveSharedSourceContent(id, content)
	if err != nil {
		return err
	}
	runes[id] = count
	previews[id] = previewText
	return nil
}

// preview collapses newlines into a short preview for the shared-source index.
func preview(text string, limit int) string {
	if limit < 0 {
		limit = 0
	}
	if !strings.ContainsAny(text, "\r\n") {
		count := 0
		for offset := 0; offset < len(text); {
			if count == limit {
				return text[:offset] + "…"
			}
			_, size := utf8.DecodeRuneInString(text[offset:])
			if size == 0 {
				break
			}
			offset += size
			count++
		}
		return text
	}
	var b strings.Builder
	b.Grow(min(len(text), limit*3+3))
	runes := 0
	truncated := false
	writePart := func(part string) bool {
		for offset := 0; offset < len(part); {
			if runes >= limit {
				truncated = true
				return false
			}
			r, size := utf8.DecodeRuneInString(part[offset:])
			if size == 0 {
				break
			}
			b.WriteRune(r)
			offset += size
			runes++
		}
		return true
	}
	first := true
	start := 0
	for i := 0; i <= len(text); i++ {
		if i < len(text) && text[i] != '\r' && text[i] != '\n' {
			continue
		}
		part := strings.TrimSpace(text[start:i])
		start = i + 1
		if part == "" {
			continue
		}
		if !first && !writePart("；") {
			break
		}
		first = false
		if !writePart(part) {
			break
		}
	}
	if truncated {
		b.WriteString("…")
	}
	return b.String()
}

// SettingsObject starts from the iOS settings JSON and adds the keys Android
// reads. Extra keys are ignored by iOS and by desktop.
func SettingsObject(settings models.AppSettings) map[string]any {
	data, _ := json.Marshal(settings)
	dict := map[string]any{}
	_ = json.Unmarshal(data, &dict)
	// Strip machine-local PC Core server configuration and device token so a
	// portable backup never leaks credentials or overwrites another device's bind setup.
	delete(dict, "coreDeviceToken")
	delete(dict, "coreServerEnabled")
	delete(dict, "coreServerPort")
	delete(dict, "coreBindMode")
	provider := settings.ActiveProvider()
	translationProvider := translationProviderFor(settings)
	dict["globalPreset"] = settings.GlobalPreset
	dict["aiFlavorRules"] = settings.AIFlavorRules
	dict["worldBuildInstruction"] = settings.WorldBuildInstruction
	dict["plotOutlineInstruction"] = settings.PlotOutlineInstruction
	dict["imitationInstruction"] = settings.ImitationInstruction
	dict["inputBudgetTokens"] = settings.InputBudgetTokens
	dict["outputBudgetTokens"] = settings.ReservedOutputTokens
	dict["autoConversationSummary"] = settings.AutoConversationSummary
	dict["conversationSummaryThresholdPercent"] = settings.ConversationSummaryThresholdPercent
	dict["excludeAssistantChatHistory"] = settings.ExcludeAssistantChatHistory
	dict["summaryModel"] = settings.SummaryModel
	dict["owner"] = settings.OwnerID
	dict["corpusEnabled"] = settings.CorpusEnabled
	dict["requireApproval"] = settings.RequireAgentApproval
	dict["requireWorldApproval"] = settings.RequireWorldApproval
	dict["supportModel"] = ""
	dict["availableModels"] = []string{}
	dict["modelCapabilities"] = []any{}
	dict["composerDraft"] = ""
	dict["apiConfigured"] = false
	dict["promptTokens"] = int64(0)
	dict["completionTokens"] = int64(0)
	dict["promptCacheHitTokens"] = settings.GlobalPromptCacheHitTokens
	dict["promptCacheMissTokens"] = settings.GlobalPromptCacheMissTokens
	dict["cacheMetricsRequests"] = settings.GlobalCacheMetricsRequests
	dict["credentials"] = []any{}
	dict["activeCredentialId"] = ""
	dict["agents"] = settings.Agents
	dict["skillProfiles"] = settings.SkillProfiles
	dict["readerFont"] = string(settings.ReaderFont)
	dict["aiFlavorRulesDraft"] = settings.AIFlavorRules
	dict["promptBlocks"] = []any{}
	motionFPS := string(settings.MotionFrameRate)
	if motionFPS == "" {
		if settings.LimitAnimationFrameRate {
			motionFPS = string(models.MotionFPS60)
		} else {
			motionFPS = string(models.MotionFPS120)
		}
	}
	dict["motionFrameRate"] = motionFPS
	dict["writingFontSize"] = int(settings.BodyFontSize)
	dict["readingFontSize"] = int(settings.BodyFontSize)
	dict["primaryModel"] = ""
	dict["writingModel"] = ""
	dict["translationModel"] = ""
	dict["baseUrl"] = ""
	dict["apiKey"] = ""
	dict["temperature"] = 0.2
	dict["maxTokens"] = 4096
	dict["useStream"] = true
	if provider != nil {
		model := provider.ResolvedModel()
		dict["primaryModel"] = model
		dict["writingModel"] = model
		dict["baseUrl"] = provider.BaseURLForDisplay()
		dict["apiConfigured"] = provider.BaseURLForDisplay() != "" && model != ""
		if model != "" {
			dict["availableModels"] = []string{model}
		}
		dict["temperature"] = provider.Temperature
		dict["maxTokens"] = provider.MaxTokens
		dict["useStream"] = provider.Stream
	}
	if translationProvider != nil {
		dict["supportModel"] = translationProvider.ResolvedModel()
		dict["translationModel"] = translationProvider.ResolvedModel()
	}
	skills := make([]map[string]any, 0, len(settings.Skills))
	for _, skill := range settings.Skills {
		skills = append(skills, map[string]any{
			"id": skill.ID, "name": skill.Name, "content": skill.Content,
			"prompt": skill.Content, "enabled": skill.Enabled,
		})
	}
	dict["skills"] = skills
	worldbooks := make([]map[string]any, 0)
	for _, entry := range settings.UniverseEntries {
		if entry.Kind != models.UniverseWorldbook {
			continue
		}
		worldbooks = append(worldbooks, map[string]any{
			"id": entry.ID, "title": entry.Title, "content": entry.Body,
			"keywords": "", "enabled": entry.Enabled, "dynamic": false,
		})
	}
	dict["worldbooks"] = worldbooks
	return dict
}

func translationProviderFor(settings models.AppSettings) *models.ProviderSetting {
	if settings.TranslationProviderID != "" {
		for i := range settings.Providers {
			if settings.Providers[i].ID == settings.TranslationProviderID {
				return &settings.Providers[i]
			}
		}
	}
	return settings.ActiveProvider()
}
