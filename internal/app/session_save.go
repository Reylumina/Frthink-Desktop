package app

import (
	"fmt"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui/richtext"

	"frthink/internal/core/models"
	"frthink/internal/engine/workspace"
)

// saveSnapshot is one save's input, captured on the UI thread. Everything after
// the capture is a pure write over the store, so it can run anywhere without
// racing the frame state or the live documents.
type saveSnapshot struct {
	Project   models.Project
	ProjectID string
	Payload   models.ProjectPayload
	Body      richtext.Text
	Window    *workspace.BodyWindow

	Source        richtext.Text
	hasSource     bool
	bodyDirty     bool
	bodyVersion   uint64
	sourceVersion uint64
}

// takeSnapshot captures one save's inputs on the UI thread. Background saves
// pass clone=true so the payload can be mutated and encoded without racing the
// frame; a synchronous save on the UI thread uses clone=false and only copies
// the struct and the O(1) document snapshots.
func (s *Session) takeSnapshot(clone bool) saveSnapshot {
	s.flushStreamBuffers()
	payload := s.Payload
	if clone {
		payload = models.CloneProjectPayload(s.Payload)
	}
	bodySnapshot := s.Body.Snapshot()
	bodyVersion := s.Body.Version()
	snap := saveSnapshot{
		Project:     s.Project,
		ProjectID:   s.Project.ID,
		Payload:     payload,
		Body:        bodySnapshot,
		bodyVersion: bodyVersion,
		bodyDirty:   s.bodyDirty || !bodySnapshot.Same(s.Body.saved),
	}
	if t := s.translator; t.Source != nil && t.Source.Modified() && !t.SourceLoadFailed {
		snap.Source = t.Source.Snapshot()
		snap.hasSource = true
		snap.sourceVersion = t.Source.Version()
	}
	if s.BodyWindow != nil {
		window := *s.BodyWindow
		snap.Window = &window
	}
	return snap
}

// saveResult is what the UI thread applies once the files are written.
type saveResult struct {
	project    models.Project
	touched    bool
	paged      bool
	inline     string
	chapters   []models.Chapter
	characters int
	utf16      int
	pageStarts []int
	pageSize   int

	// bodySaved reports whether the manuscript pages were rewritten. A
	// metadata-only save leaves the body files untouched.
	bodySaved     bool
	wroteSource   bool
	bodyVersion   uint64
	sourceVersion uint64

	sourceErr  error
	bodyErr    error
	payloadErr error
	touchErr   error
}

// writeSave performs the store writes for one snapshot. It reads and writes no
// session or app state, which is what lets an autosave run off the UI thread.
func writeSave(ws *workspace.Service, snap saveSnapshot) saveResult {
	saved := saveResult{
		bodyVersion:   snap.bodyVersion,
		sourceVersion: snap.sourceVersion,
	}

	if snap.hasSource {
		if err := ws.SaveSource(snap.ProjectID, snap.Source.String()); err != nil {
			saved.sourceErr = err
		} else {
			saved.wroteSource = true
		}
	}

	switch {
	case snap.Window != nil:
		window := snap.Window
		if snap.bodyDirty {
			text := snap.Body.String()
			meta, err := ws.SaveBodyWindow(
				snap.ProjectID, text, window.StartPage, window.StartUTF16,
				window.PrefixCharacterCount, models.ScanChapters(text),
			)
			if err != nil {
				saved.bodyErr = err
				return saved
			}
			if meta == nil {
				saved.bodyErr = fmt.Errorf("元信息缺失")
				return saved
			}
			saved.bodySaved = true
			saved.chapters = meta.Chapters
			saved.characters = meta.CharacterCount
			saved.utf16 = meta.UTF16Length
			saved.pageStarts = meta.PageStarts
			saved.pageSize = meta.PageSize
			snap.Payload.Chapters = meta.Chapters
			if !workspace.BodyInline(meta.PageCount) || window.StartPage > 0 {
				snap.Payload.Manuscript = ""
				saved.paged = true
			} else {
				snap.Payload.Manuscript = text
				saved.inline = text
			}
		} else {
			saved.characters = window.TotalCharacterCount
			saved.utf16 = window.TotalUTF16
			saved.pageStarts = window.PageStarts
			saved.pageSize = window.PageSize
			saved.inline = snap.Payload.Manuscript
			saved.paged = snap.Payload.Manuscript == ""
		}
		if err := ws.SavePayload(snap.ProjectID, snap.Payload); err != nil {
			saved.payloadErr = err
			return saved
		}
	case snap.bodyDirty:
		text := snap.Body.String()
		meta, err := ws.SaveBodyWindow(snap.ProjectID, text, 0, 0, 0, models.ScanChapters(text))
		if err != nil {
			saved.bodyErr = err
			return saved
		}
		if meta == nil {
			saved.bodyErr = fmt.Errorf("元信息缺失")
			return saved
		}
		saved.bodySaved = true
		saved.chapters = meta.Chapters
		saved.characters = meta.CharacterCount
		saved.utf16 = meta.UTF16Length
		saved.pageStarts = meta.PageStarts
		saved.pageSize = meta.PageSize
		snap.Payload.Chapters = meta.Chapters
		if !workspace.BodyInline(meta.PageCount) {
			snap.Payload.Manuscript = ""
			saved.paged = true
		} else {
			snap.Payload.Manuscript = text
			saved.inline = text
		}
		if err := ws.SavePayload(snap.ProjectID, snap.Payload); err != nil {
			saved.payloadErr = err
			return saved
		}
	default:
		saved.inline = snap.Payload.Manuscript
		saved.characters = utf8.RuneCountInString(snap.Payload.Manuscript)
		saved.utf16 = models.UTF16Length(snap.Payload.Manuscript)
		if snap.Payload.Manuscript == "" && snap.Project.BodyCharacterCount != nil {
			saved.characters = *snap.Project.BodyCharacterCount
			if snap.Project.BodyUTF16Length != nil {
				saved.utf16 = *snap.Project.BodyUTF16Length
			}
		}
		if err := ws.SavePayload(snap.ProjectID, snap.Payload); err != nil {
			saved.payloadErr = err
			return saved
		}
	}

	_ = ws.ClearDraftJournal(snap.ProjectID)
	count, units := saved.characters, saved.utf16
	project := snap.Project
	project.BodyCharacterCount = &count
	project.BodyUTF16Length = &units
	touched, err := ws.TouchProject(project)
	if err != nil {
		saved.touchErr = err
	} else {
		saved.project = touched
		saved.touched = true
	}
	return saved
}

// applySave updates the session and the shelf from a finished write. Each
// failure is reported; only a failure of the manuscript itself stops the
// success bookkeeping, because the other files are written independently.
func (s *Session) applySave(a sessionSaveHost, result saveResult) {
	if result.sourceErr != nil {
		a.Error("保存翻译原文失败：" + result.sourceErr.Error())
	}
	if result.bodyErr != nil {
		msg := "保存正文分页失败：" + result.bodyErr.Error()
		s.BodyWriteError = msg
		a.Error(msg)
	}
	if result.payloadErr != nil {
		a.Error("保存失败：" + result.payloadErr.Error())
	}
	if result.touchErr != nil {
		a.Error("更新书项目信息失败：" + result.touchErr.Error())
	}
	if result.wroteSource && s.translator.Source != nil && s.translator.Source.Version() == result.sourceVersion {
		s.translator.Source.MarkSaved()
	}
	if result.bodyErr != nil || result.payloadErr != nil {
		s.saveStatusRev.Set(s.saveStatusRev.Peek() + 1)
		a.invalidateSidebar()
		return
	}
	s.BodyError = ""
	s.BodyWriteError = ""
	s.commitBodySave(result)
	s.lastSaved = time.Now()
	if result.touched {
		s.Project.Revision = result.project.Revision
		s.Project.UpdatedAt = result.project.UpdatedAt
		if result.project.BodyCharacterCount != nil {
			count := *result.project.BodyCharacterCount
			s.Project.BodyCharacterCount = &count
		}
		if result.project.BodyUTF16Length != nil {
			units := *result.project.BodyUTF16Length
			s.Project.BodyUTF16Length = &units
		}
		a.replaceProject(s.Project)
	}
	s.saveStatusRev.Set(s.saveStatusRev.Peek() + 1)
	a.invalidateSidebar()
}

func (s *Session) commitBodySave(result saveResult) {
	if s.Body.Version() != result.bodyVersion {
		return
	}
	if result.bodySaved {
		s.applySavedBody(result)
	}
	s.WordCount = result.characters
}

func (s *Session) applySavedBody(result saveResult) {
	s.Body.MarkSaved()
	s.bodyDirty = false
	s.Payload.Chapters = result.chapters
	if !result.paged {
		s.Payload.Manuscript = result.inline
		s.BodyWindow = nil
		return
	}
	s.Payload.Manuscript = ""
	if s.BodyWindow == nil {
		s.BodyWindow = &workspace.BodyWindow{
			TotalUTF16:          result.utf16,
			TotalCharacterCount: result.characters,
			PageStarts:          slices.Clone(result.pageStarts),
			PageSize:            result.pageSize,
		}
		return
	}
	s.BodyWindow.TotalUTF16 = result.utf16
	s.BodyWindow.TotalCharacterCount = result.characters
	s.BodyWindow.PageStarts = slices.Clone(result.pageStarts)
	s.BodyWindow.PageSize = result.pageSize
}

func (a *App) replaceProject(project models.Project) {
	replaced := false
	a.shelf.mutateProjects(func(list *[]models.Project) bool {
		for i := range *list {
			if (*list)[i].ID == project.ID {
				(*list)[i] = project
				slices.SortStableFunc(*list, func(left, right models.Project) int {
					// Project dates persist at whole-second precision; compare at
					// that precision so the cached order matches a store reload.
					lt := left.UpdatedAt.Truncate(time.Second)
					rt := right.UpdatedAt.Truncate(time.Second)
					return rt.Compare(lt)
				})
				replaced = true
				return true
			}
		}
		return false
	})
	if replaced {
		a.invalidateSidebar()
	}
}
