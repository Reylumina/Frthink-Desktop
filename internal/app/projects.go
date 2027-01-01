package app

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"

	"frthink/internal/core/models"
)

// visibleProjects splits the shelf into active books and the trash.
func (c *shelfController) visibleProjects(trash bool) []models.Project {
	out := make([]models.Project, 0, len(c.projects))
	for _, project := range c.projects {
		if project.IsTrashed() == trash {
			out = append(out, project)
		}
	}
	return out
}

// countProjects counts active or trashed books without allocating a slice.
func (c *shelfController) countProjects(trash bool) int {
	n := 0
	for _, project := range c.projects {
		if project.IsTrashed() == trash {
			n++
		}
	}
	return n
}

// Branches returns the siblings of a book, ordered by branch number.
func (c *shelfController) Branches(project models.Project) []models.Project {
	root := project.BranchRootID
	if root == "" {
		root = project.ID
	}
	out := make([]models.Project, 0)
	for _, candidate := range c.projects {
		candidateRoot := candidate.BranchRootID
		if candidateRoot == "" {
			candidateRoot = candidate.ID
		}
		if candidateRoot == root && !candidate.IsTrashed() {
			out = append(out, candidate)
		}
	}
	slices.SortFunc(out, func(left, right models.Project) int {
		if cmpVal := cmp.Compare(left.BranchOrder, right.BranchOrder); cmpVal != 0 {
			return cmpVal
		}
		return left.UpdatedAt.Compare(right.UpdatedAt.Time)
	})
	return out
}

// CreateBranch copies the world book and chat history into a new book with
// an empty manuscript, matching the Android client.
func (c *shelfController) CreateBranch(project models.Project) {
	a := c.app
	// Flush any unsaved edits in the active session first so the branch copies
	// the latest world book, chat history, and translation work.
	if a.session != nil && a.session.Project.ID == project.ID {
		a.session.SaveNow(a)
	}
	payload, err := a.ws.LoadPayload(project.ID)
	if err != nil {
		a.Error("创建分支失败：" + err.Error())
		return
	}
	source, err := c.branchSourceText(project)
	if err != nil {
		a.Error("创建分支失败：" + err.Error())
		return
	}
	translations, err := c.branchTranslations(project)
	if err != nil {
		a.Error("创建分支失败：" + err.Error())
		return
	}
	branch := c.newBranchProject(project)
	resetBranchPayload(&payload)

	if err := a.ws.SaveProject(branch); err != nil {
		a.Error("创建分支失败：" + err.Error())
		return
	}
	if err := a.ws.SavePayload(branch.ID, payload); err != nil {
		_ = a.ws.DeleteProject(branch.ID)
		a.Error("创建分支失败：" + err.Error())
		return
	}
	if err := c.copyBranchTranslation(branch.ID, source, translations); err != nil {
		_ = a.ws.DeleteProject(branch.ID)
		a.Error("创建分支失败：" + err.Error())
		return
	}
	c.RefreshProjects()
	a.Toast("已创建分支「" + branch.Title + "」")
}

func (c *shelfController) newBranchProject(project models.Project) models.Project {
	root := project.BranchRootID
	if root == "" {
		root = project.ID
	}
	order := c.nextBranchOrder(root)
	branch := models.NewProject(project.Title + "（分支 " + strconv.Itoa(order) + "）")
	branch.Synopsis = project.Synopsis
	branch.CoverImagePayload = c.branchCoverPayload(project)
	branch.BranchRootID = root
	branch.BranchOrder = order
	branch.BodyCharacterCount = new(0)
	branch.BodyUTF16Length = new(0)
	return branch
}

func (c *shelfController) nextBranchOrder(root string) int {
	maxOrder := 0
	for _, candidate := range c.projects {
		if candidate.BranchRootID == root && candidate.BranchOrder > maxOrder {
			maxOrder = candidate.BranchOrder
		}
	}
	return maxOrder + 1
}

func (c *shelfController) branchCoverPayload(project models.Project) *string {
	if project.CoverImagePayload != nil {
		return project.CoverImagePayload
	}
	if !project.CoverImageExternal {
		return nil
	}
	if cover, err := c.app.ws.LoadCover(project.ID); err == nil && cover != "" {
		return &cover
	}
	return nil
}

func resetBranchPayload(payload *models.ProjectPayload) {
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
}

// branchSourceText reads the translation source the branch inherits, preferring the
// open session so unsaved edits travel with the copy.
func (c *shelfController) branchSourceText(project models.Project) (string, error) {
	a := c.app
	if a.session != nil && a.session.Project.ID == project.ID {
		return a.session.translator.Source.String(), nil
	}
	source, err := a.ws.LoadSource(project.ID)
	if err != nil {
		return "", fmt.Errorf("读取翻译原文失败：%w", err)
	}
	return source, nil
}

// branchTranslations returns the parent's segments so copying the branch can re-key
// their project field before saving.
func (c *shelfController) branchTranslations(project models.Project) ([]models.TranslationSegment, error) {
	a := c.app
	if a.session != nil && a.session.Project.ID == project.ID {
		segments := make([]models.TranslationSegment, 0, len(a.session.translator.Translations))
		for _, segment := range a.session.translator.Translations {
			segment.Project = project.ID
			segments = append(segments, segment)
		}
		return segments, nil
	}
	translations, err := a.ws.LoadTranslations(project.ID)
	if err != nil {
		return nil, fmt.Errorf("读取译文失败：%w", err)
	}
	return translations, nil
}

// copyBranchTranslation writes the inherited translation work onto the branch.
func (c *shelfController) copyBranchTranslation(branchID, source string, translations []models.TranslationSegment) error {
	a := c.app
	if source != "" {
		if err := a.ws.SaveSource(branchID, source); err != nil {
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
	if err := a.ws.SaveTranslations(branchID, copySegments); err != nil {
		return fmt.Errorf("写入译文失败：%w", err)
	}
	return nil
}

// purgeExpiredTrash deletes books that have sat in the trash past the retention
// window. It runs once at startup, before a book can be opened, so the shelf and
// the trash page agree from the first frame.
func (c *shelfController) purgeExpiredTrash() {
	a := c.app
	days := a.settings.TrashRetentionDays
	if days <= 0 || len(c.projects) == 0 {
		return
	}
	cutoff := models.Now().AddDate(0, 0, -days)
	kept := make([]models.Project, 0, len(c.projects))
	for _, project := range c.projects {
		if project.TrashedAt != nil && !project.TrashedAt.IsZero() && project.TrashedAt.Before(cutoff) {
			if err := a.ws.DeleteProject(project.ID); err != nil {
				kept = append(kept, project)
			} else {
				_ = a.ws.RecordDeletionTombstone(project.ID)
			}
			continue
		}
		kept = append(kept, project)
	}
	c.setProjects(kept)
}

// TrashProject moves a book out of the active shelf.
func (c *shelfController) TrashProject(project models.Project) {
	a := c.app
	if a.session != nil && a.session.Project.ID == project.ID {
		c.CloseProject()
	}
	now := models.Now()
	project.TrashedAt = &now
	if err := a.ws.SaveProject(project); err != nil {
		a.Error("移入回收站失败：" + err.Error())
		return
	}
	c.RefreshProjects()
	a.Toast("已移入回收站")
}

// RestoreProject returns a book to the active shelf.
func (c *shelfController) RestoreProject(project models.Project) {
	a := c.app
	project.TrashedAt = nil
	if err := a.ws.SaveProject(project); err != nil {
		a.Error("恢复失败：" + err.Error())
		return
	}
	c.RefreshProjects()
	a.Toast("已恢复「" + project.Title + "」")
}

// DeleteProjectForever removes a project directory. The caller confirms
// first; this method itself is intentionally irreversible.
func (c *shelfController) DeleteProjectForever(project models.Project) {
	a := c.app
	if a.session != nil && a.session.Project.ID == project.ID {
		c.CloseProject()
	}
	if err := a.ws.DeleteProject(project.ID); err != nil {
		a.Error("彻底删除失败：" + err.Error())
		return
	}
	_ = a.ws.RecordDeletionTombstone(project.ID)
	c.RefreshProjects()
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
	return "（" + strconv.Itoa(count) + " 条分支）"
}
