package backup

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"unicode/utf8"

	frarchive "frthink/internal/core/archive"
	"frthink/internal/core/models"
	"frthink/internal/core/store"
	"frthink/internal/textutil"
)

// WriteImportedBook persists one imported book. When store.ShouldPageBody
// reports that a manuscript exceeds store.InlineBodyPageLimit pages, it is
// paged out of payload.json so the archive's whole manuscript is never stored
// twice on disk.
func WriteImportedBook(st *store.Store, ownerID string, backup frarchive.Backup) error {
	project := backup.Project
	payload := backup.Payload
	payload.NormalizeBodyText(0)
	if err := pageImportedBody(st, &project, &payload); err != nil {
		return err
	}
	if err := saveImportedBookCore(st, project, payload); err != nil {
		return err
	}
	return saveImportedBookAssets(st, ownerID, project, backup)
}

func pageImportedBody(st *store.Store, project *models.Project, payload *models.ProjectPayload) error {
	text := payload.Manuscript
	if text == "" || !store.ShouldPageBody(text) {
		return nil
	}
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
	return nil
}

func saveImportedBookCore(st *store.Store, project models.Project, payload models.ProjectPayload) error {
	if err := st.SaveProject(project); err != nil {
		return fmt.Errorf("保存书项目「%s」失败：%w", project.Title, err)
	}
	if err := st.SavePayload(project.ID, payload); err != nil {
		return fmt.Errorf("保存书项目「%s」载荷失败：%w", project.Title, err)
	}
	return nil
}

func saveImportedBookAssets(st *store.Store, ownerID string, project models.Project, backup frarchive.Backup) error {
	if err := saveImportedSource(st, project, backup.SourceText); err != nil {
		return err
	}
	if err := saveImportedTranslations(st, ownerID, project, backup.Translations); err != nil {
		return err
	}
	if err := saveImportedRawAsset(project, backup.Narrative, "剧情线", st.SaveNarrative); err != nil {
		return err
	}
	if err := saveImportedRawAsset(project, backup.StoryGraph, "故事图", st.SaveStoryGraph); err != nil {
		return err
	}
	return saveImportedRawAsset(project, backup.RoleplayArchive, "演绎存档", st.SaveRoleplayArchiveRaw)
}

func saveImportedSource(st *store.Store, project models.Project, source string) error {
	if source == "" {
		return nil
	}
	if err := st.SaveSource(project.ID, source); err != nil {
		return fmt.Errorf("保存书项目「%s」翻译原文失败：%w", project.Title, err)
	}
	return nil
}

func saveImportedTranslations(st *store.Store, ownerID string, project models.Project, segments []models.TranslationSegment) error {
	if len(segments) == 0 {
		return nil
	}
	translations := make([]models.TranslationSegment, 0, len(segments))
	for _, segment := range segments {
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
	return nil
}

func saveImportedRawAsset(project models.Project, raw []byte, label string, save func(string, []byte) error) error {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	if err := save(project.ID, raw); err != nil {
		return fmt.Errorf("保存书项目「%s」%s失败：%w", project.Title, label, err)
	}
	return nil
}

// ImportBooks persists each backup in its own transaction. A failed book is
// rolled back and skipped so neither half-written books nor their shared
// entries reach the shelf.
func ImportBooks(st *store.Store, ownerID string, backups []frarchive.Backup) ([]models.UniverseEntry, int, error) {
	shared := make([]models.UniverseEntry, 0)
	imported := 0
	var firstErr error
	for _, backup := range backups {
		txn, err := BeginTransaction(st, []string{backup.Project.ID})
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if err := WriteImportedBook(st, ownerID, backup); err != nil {
			err = txn.RollbackResult(err)
			txn.Close()
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		txn.Close()
		shared = append(shared, backup.UniverseEntries...)
		imported++
	}
	return shared, imported, firstErr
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
	items := slices.Clone(existing)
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
	txn, err := BeginTransaction(st, collectImportTxnIDs(job, plan))
	if err != nil {
		return nil, 0, err
	}
	defer txn.Close()
	run := &importExecution{
		st:     st,
		plan:   plan,
		job:    job,
		txn:    txn,
		shared: make([]models.UniverseEntry, 0),
	}
	if err := run.capturePaths(); err != nil {
		return run.rollback(err)
	}
	if err := run.writeProjects(); err != nil {
		return run.rollback(err)
	}
	if err := run.applyTombstones(); err != nil {
		return run.rollback(err)
	}
	if job.HasShared {
		if err := importSharedSources(st, plan, job); err != nil {
			return run.rollback(err)
		}
	}
	return run.shared, run.imported, nil
}

func collectImportTxnIDs(job *ImportJob, plan *frarchive.FullBackupPlan) []string {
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
	return txnIDs
}

type importExecution struct {
	st        *store.Store
	plan      *frarchive.FullBackupPlan
	job       *ImportJob
	txn       *Transaction
	snapshots []SavedPath
	shared    []models.UniverseEntry
	imported  int
}

func (e *importExecution) rollback(cause error) ([]models.UniverseEntry, int, error) {
	return nil, 0, e.txn.RollbackResult(cause, e.snapshots...)
}

func (e *importExecution) capturePaths() error {
	if e.job.HasShared {
		if err := e.capturePath(filepath.Join(e.st.Root, "shared-sources.json")); err != nil {
			return err
		}
		if err := e.capturePath(filepath.Join(e.st.Root, "shared-sources")); err != nil {
			return err
		}
	}
	if e.job.HasTombstoneWork {
		return e.capturePath(filepath.Join(e.st.Root, "deletion_tombstones.json"))
	}
	return nil
}

func (e *importExecution) capturePath(path string) error {
	snapshot, err := e.txn.CapturePath(path)
	if err != nil {
		return err
	}
	e.snapshots = append(e.snapshots, snapshot)
	return nil
}

func (e *importExecution) writeProjects() error {
	return e.plan.EachProject(func(backup frarchive.Backup) error {
		if err := WriteImportedBook(e.st, e.job.OwnerID, backup); err != nil {
			return err
		}
		e.shared = append(e.shared, backup.UniverseEntries...)
		e.imported++
		return nil
	})
}

func (e *importExecution) applyTombstones() error {
	if !e.job.HasTombstoneWork {
		return nil
	}
	if _, err := e.st.MergeDeletionTombstones(e.job.IncomingTombstones); err != nil {
		return err
	}
	for _, id := range e.job.ClearTombstones {
		if err := e.st.ClearDeletionTombstone(id); err != nil {
			return err
		}
	}
	for _, project := range e.job.DeleteProjects {
		if err := e.st.DeleteProject(project.ID); err != nil {
			return err
		}
	}
	return nil
}

// importSharedSources writes each archive document's content to its own store
// file while only keeping metadata in memory, then writes the merged index.
func importSharedSources(st *store.Store, plan *frarchive.FullBackupPlan, job *ImportJob) error {
	candidate, byID := cloneSharedSourceCandidate(job.LocalSources)
	runes := cloneMapOrDefault(job.LocalRunes, len(candidate))
	previews := cloneMapOrDefault(job.LocalPreviews, len(candidate))
	seedLocalSharedStats(candidate, runes, previews)
	if err := plan.EachSharedSource(func(doc models.LocalSourceDocument) error {
		return mergeArchivedSharedSource(st, &candidate, byID, runes, previews, doc)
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

func cloneSharedSourceCandidate(sources []models.LocalSourceDocument) ([]models.LocalSourceDocument, map[string]int) {
	candidate := slices.Clone(sources)
	byID := make(map[string]int, len(candidate))
	for i := range candidate {
		if candidate[i].ID == "" {
			candidate[i].ID = models.NewID()
		}
		byID[candidate[i].ID] = i
	}
	return candidate, byID
}

func cloneMapOrDefault[K comparable, V any](source map[K]V, capacity int) map[K]V {
	if source == nil {
		return make(map[K]V, capacity)
	}
	return maps.Clone(source)
}

func seedLocalSharedStats(candidate []models.LocalSourceDocument, runes map[string]int, previews map[string]string) {
	for i := range candidate {
		doc := &candidate[i]
		if doc.Content != "" {
			runes[doc.ID] = utf8.RuneCountInString(doc.Content)
			previews[doc.ID] = textutil.Preview(doc.Content, 70)
			continue
		}
		if _, ok := runes[doc.ID]; !ok {
			runes[doc.ID] = 0
			previews[doc.ID] = ""
		}
	}
}

func mergeArchivedSharedSource(
	st *store.Store,
	candidate *[]models.LocalSourceDocument,
	byID map[string]int,
	runes map[string]int,
	previews map[string]string,
	doc models.LocalSourceDocument,
) error {
	if doc.ID == "" {
		doc.ID = models.NewID()
	}
	content := doc.Content
	doc.Content = ""
	if index, ok := byID[doc.ID]; ok {
		if doc.ImportedAt <= (*candidate)[index].ImportedAt {
			return nil
		}
		if err := storeSharedSourceContent(st, doc.ID, content, runes, previews); err != nil {
			return err
		}
		(*candidate)[index] = doc
		return nil
	}
	if err := storeSharedSourceContent(st, doc.ID, content, runes, previews); err != nil {
		return err
	}
	byID[doc.ID] = len(*candidate)
	*candidate = append(*candidate, doc)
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
