package app

import (
	"slices"
	"time"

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
type saveResult = workspace.BookSaveResult

// writeSave adapts a UI-captured saveSnapshot into workspace.Service.SaveBook.
func writeSave(ws *workspace.Service, snap saveSnapshot) saveResult {
	in := workspace.BookSaveInput{
		Project:       snap.Project,
		ProjectID:     snap.ProjectID,
		Payload:       snap.Payload,
		Window:        snap.Window,
		HasSource:     snap.hasSource,
		BodyDirty:     snap.bodyDirty,
		BodyVersion:   snap.bodyVersion,
		SourceVersion: snap.sourceVersion,
	}
	if snap.bodyDirty {
		in.BodyText = snap.Body.String()
	}
	if snap.hasSource {
		in.SourceText = snap.Source.String()
	}
	return ws.SaveBook(in)
}

// applySave updates the session and the shelf from a finished write. Each
// failure is reported; only a failure of the manuscript itself stops the
// success bookkeeping, because the other files are written independently.
func (s *Session) applySave(a sessionSaveHost, result saveResult) {
	if result.SourceErr != nil {
		a.Error("保存翻译原文失败：" + result.SourceErr.Error())
	}
	if result.BodyErr != nil {
		msg := "保存正文分页失败：" + result.BodyErr.Error()
		s.BodyWriteError = msg
		a.Error(msg)
	}
	if result.PayloadErr != nil {
		a.Error("保存失败：" + result.PayloadErr.Error())
	}
	if result.TouchErr != nil {
		a.Error("更新书项目信息失败：" + result.TouchErr.Error())
	}
	if result.WroteSource && s.translator.Source != nil && s.translator.Source.Version() == result.SourceVersion {
		s.translator.Source.MarkSaved()
	}
	if result.BodyErr != nil || result.PayloadErr != nil {
		s.saveStatusRev.Set(s.saveStatusRev.Peek() + 1)
		a.invalidateSidebar()
		return
	}
	s.BodyError = ""
	s.BodyWriteError = ""
	s.commitBodySave(result)
	s.lastSaved = time.Now()
	if result.Touched {
		s.Project.Revision = result.Project.Revision
		s.Project.UpdatedAt = result.Project.UpdatedAt
		if result.Project.BodyCharacterCount != nil {
			count := *result.Project.BodyCharacterCount
			s.Project.BodyCharacterCount = &count
		}
		if result.Project.BodyUTF16Length != nil {
			units := *result.Project.BodyUTF16Length
			s.Project.BodyUTF16Length = &units
		}
		a.replaceProject(s.Project)
	}
	s.saveStatusRev.Set(s.saveStatusRev.Peek() + 1)
	a.invalidateSidebar()
}

func (s *Session) commitBodySave(result saveResult) {
	if s.Body.Version() != result.BodyVersion {
		return
	}
	if result.BodySaved {
		s.applySavedBody(result)
	}
	s.WordCount = result.Characters
}

func (s *Session) applySavedBody(result saveResult) {
	s.Body.MarkSaved()
	s.bodyDirty = false
	s.Payload.Chapters = result.Chapters
	if !result.Paged {
		s.Payload.Manuscript = result.Inline
		s.BodyWindow = nil
		return
	}
	s.Payload.Manuscript = ""
	if s.BodyWindow == nil {
		s.BodyWindow = &workspace.BodyWindow{
			TotalUTF16:          result.UTF16,
			TotalCharacterCount: result.Characters,
			PageStarts:          slices.Clone(result.PageStarts),
			PageSize:            result.PageSize,
		}
		return
	}
	s.BodyWindow.TotalUTF16 = result.UTF16
	s.BodyWindow.TotalCharacterCount = result.Characters
	s.BodyWindow.PageStarts = slices.Clone(result.PageStarts)
	s.BodyWindow.PageSize = result.PageSize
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
