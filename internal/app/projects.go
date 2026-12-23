package app

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"

	"frthink/internal/core/models"
)

// visibleProjects splits the shelf into active books and the trash.
func (a *App) visibleProjects(trash bool) []models.Project {
	out := make([]models.Project, 0, len(a.projects))
	for _, project := range a.projects {
		if project.IsTrashed() == trash {
			out = append(out, project)
		}
	}
	return out
}

// countProjects counts active or trashed books without allocating a slice.
func (a *App) countProjects(trash bool) int {
	n := 0
	for _, project := range a.projects {
		if project.IsTrashed() == trash {
			n++
		}
	}
	return n
}

// Branches returns the siblings of a book, ordered by branch number.
func (a *App) Branches(project models.Project) []models.Project {
	root := project.BranchRootID
	if root == "" {
		root = project.ID
	}
	out := make([]models.Project, 0)
	for _, candidate := range a.projects {
		candidateRoot := candidate.BranchRootID
		if candidateRoot == "" {
			candidateRoot = candidate.ID
		}
		if candidateRoot == root && !candidate.IsTrashed() {
			out = append(out, candidate)
		}
	}
	slices.SortFunc(out, func(left, right models.Project) int {
		if c := cmp.Compare(left.BranchOrder, right.BranchOrder); c != 0 {
			return c
		}
		return left.UpdatedAt.Compare(right.UpdatedAt.Time)
	})
	return out
}

// CreateBranch copies the world book and chat history into a new book with
// an empty manuscript, as the iOS and Android clients do.
func (a *App) CreateBranch(project models.Project) {
	// Flush any unsaved edits in the active session first so the branch copies
	// the latest world book, chat history, and translation work.
	if a.session != nil && a.session.Project.ID == project.ID {
		a.session.SaveNow(a)
	}
	payload, err := a.store.LoadPayload(project.ID)
	if err != nil {
		a.Error("创建分支失败：" + err.Error())
		return
	}
	source, err := a.branchSourceText(project)
	if err != nil {
		a.Error("创建分支失败：" + err.Error())
		return
	}
	translations, err := a.branchTranslations(project)
	if err != nil {
		a.Error("创建分支失败：" + err.Error())
		return
	}
	root := project.BranchRootID
	if root == "" {
		root = project.ID
	}
	maxOrder := 0
	for _, candidate := range a.projects {
		if candidate.BranchRootID == root && candidate.BranchOrder > maxOrder {
			maxOrder = candidate.BranchOrder
		}
	}
	order := maxOrder + 1
	branch := models.NewProject(project.Title + " · 分支 " + strconv.Itoa(order))
	branch.Synopsis = project.Synopsis
	if project.CoverImagePayload != nil {
		branch.CoverImagePayload = project.CoverImagePayload
	} else if project.CoverImageExternal {
		if cover, coverErr := a.store.LoadProjectCover(project.ID); coverErr == nil && cover != "" {
			branch.CoverImagePayload = &cover
		}
	}
	branch.BranchRootID = root
	branch.BranchOrder = order
	zero := 0
	branch.BodyCharacterCount = &zero
	branch.BodyUTF16Length = &zero

	payload.Manuscript = ""
	payload.Chapters = []models.Chapter{}
	payload.ContinuationAnchor = nil
	payload.SceneBoundaryOffset = nil
	payload.NarrativeSyncOffset = 0
	payload.ReaderOffset = 0
	payload.ReaderBookmarkOffset = 0
	payload.BodyAppendReceipts = []models.BodyAppendReceipt{}
	payload.LastBodyAppendUndo = nil
	payload.LastBodyAppendRedo = nil
	payload.GeneratingMessageID = nil
	payload.InterruptedMessageIDs = nil
	payload.Normalize()

	if err := a.store.SaveProject(branch); err != nil {
		a.Error("创建分支失败：" + err.Error())
		return
	}
	if err := a.store.SavePayload(branch.ID, payload); err != nil {
		_ = a.store.DeleteProject(branch.ID)
		a.Error("创建分支失败：" + err.Error())
		return
	}
	if err := a.copyBranchTranslation(branch.ID, source, translations); err != nil {
		_ = a.store.DeleteProject(branch.ID)
		a.Error("创建分支失败：" + err.Error())
		return
	}
	a.RefreshProjects()
	a.Toast("已创建分支「" + branch.Title + "」")
}

// branchSourceText reads the translation source the branch inherits, preferring the
// open session so unsaved edits travel with the copy.
func (a *App) branchSourceText(project models.Project) (string, error) {
	if a.session != nil && a.session.Project.ID == project.ID {
		return a.session.SourceEditor.String(), nil
	}
	source, err := a.store.LoadSource(project.ID)
	if err != nil {
		return "", fmt.Errorf("读取翻译原文失败：%w", err)
	}
	return source, nil
}

// branchTranslations returns the parent's segments re-keyed to the branch, the way
// iOS rewrites the project field before saving the copy.
func (a *App) branchTranslations(project models.Project) ([]models.TranslationSegment, error) {
	if a.session != nil && a.session.Project.ID == project.ID {
		segments := make([]models.TranslationSegment, 0, len(a.session.Translations))
		for _, segment := range a.session.Translations {
			segment.Project = project.ID
			segments = append(segments, segment)
		}
		return segments, nil
	}
	translations, err := a.store.LoadTranslations(project.ID)
	if err != nil {
		return nil, fmt.Errorf("读取译文失败：%w", err)
	}
	return translations, nil
}

// copyBranchTranslation writes the inherited translation work onto the branch.
func (a *App) copyBranchTranslation(branchID, source string, translations []models.TranslationSegment) error {
	if source != "" {
		if err := a.store.SaveSource(branchID, source); err != nil {
			return fmt.Errorf("写入翻译原文失败：%w", err)
		}
	}
	if len(translations) == 0 {
		return nil
	}
	copySegments := make([]models.TranslationSegment, 0, len(translations))
	for _, segment := range translations {
		segment.Project = branchID
		copySegments = append(copySegments, segment)
	}
	if err := a.store.SaveTranslations(branchID, copySegments); err != nil {
		return fmt.Errorf("写入译文失败：%w", err)
	}
	return nil
}

// purgeExpiredTrash deletes books that have sat in the trash past the retention
// window. It runs once at startup, before a book can be opened, so the shelf and
// the trash page agree from the first frame.
func (a *App) purgeExpiredTrash() {
	days := a.settings.TrashRetentionDays
	if days <= 0 || len(a.projects) == 0 {
		return
	}
	cutoff := models.Now().AddDate(0, 0, -days)
	kept := make([]models.Project, 0, len(a.projects))
	for _, project := range a.projects {
		if project.TrashedAt != nil && !project.TrashedAt.IsZero() && project.TrashedAt.Before(cutoff) {
			if err := a.store.DeleteProject(project.ID); err != nil {
				kept = append(kept, project)
			} else {
				_ = a.store.RecordDeletionTombstone(project.ID)
			}
			continue
		}
		kept = append(kept, project)
	}
	a.projects = kept
	a.projectsRev++
}

// TrashProject moves a book out of the active shelf.
func (a *App) TrashProject(project models.Project) {
	if a.session != nil && a.session.Project.ID == project.ID {
		a.CloseProject()
	}
	now := models.Now()
	project.TrashedAt = &now
	if err := a.store.SaveProject(project); err != nil {
		a.Error("移入回收站失败：" + err.Error())
		return
	}
	a.RefreshProjects()
	a.Toast("已移入回收站")
}

// RestoreProject returns a book to the active shelf.
func (a *App) RestoreProject(project models.Project) {
	project.TrashedAt = nil
	if err := a.store.SaveProject(project); err != nil {
		a.Error("恢复失败：" + err.Error())
		return
	}
	a.RefreshProjects()
	a.Toast("已恢复「" + project.Title + "」")
}

// DeleteProjectForever removes a project directory. The caller confirms
// first; this method itself is intentionally irreversible.
func (a *App) DeleteProjectForever(project models.Project) {
	if a.session != nil && a.session.Project.ID == project.ID {
		a.CloseProject()
	}
	if err := a.store.DeleteProject(project.ID); err != nil {
		a.Error("彻底删除失败：" + err.Error())
		return
	}
	_ = a.store.RecordDeletionTombstone(project.ID)
	a.RefreshProjects()
	a.Toast("已彻底删除")
}

func branchLabel(project models.Project, counts map[string]int) string {
	root := project.BranchRootID
	if root == "" {
		root = project.ID
	}
	count := counts[root]
	if count <= 1 {
		return ""
	}
	return " · " + strconv.Itoa(count) + " 条分支"
}
