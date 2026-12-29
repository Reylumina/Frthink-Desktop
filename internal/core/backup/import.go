package backup

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	frarchive "frthink/internal/core/archive"
	"frthink/internal/core/models"
	"frthink/internal/core/store"
)

// WriteImportedBook persists one imported book. When store.ShouldPageBody
// reports that a manuscript exceeds store.InlineBodyPageLimit pages, it is
// paged out of payload.json so the archive's whole manuscript is never stored
// twice on disk.
func WriteImportedBook(st *store.Store, ownerID string, backup frarchive.Backup) error {
	project := backup.Project
	payload := backup.Payload
	payload.NormalizeBodyText(0)
	if text := payload.Manuscript; text != "" && store.ShouldPageBody(text) {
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
