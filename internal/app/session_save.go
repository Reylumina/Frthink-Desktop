package app

import (
	"fmt"
	"strings"
	"time"

	"encoding/json"
	"frthink/internal/core/models"
	"frthink/internal/core/store"
	"unicode/utf8"
)

// saveSnapshot is one save's input, captured on the UI thread. Everything after
// the capture is a pure write over the store, so it can run anywhere. The
// translation source, the narrative workspace and the story graph are encoded
// here too: JSON encoding is cheap, while encrypting and writing are not, and
// encoding on this side keeps the goroutine off state the frames mutate.
type saveSnapshot struct {
	ProjectID string
	Payload   models.ProjectPayload
	Text      string
	Chapters  []models.Chapter
	Window    *BodyWindow

	source       string
	hasSource    bool
	narrative    []byte
	hasNarrative bool
	graph        []byte
	hasGraph     bool
}

func (s *Session) takeSnapshot() saveSnapshot {
	snap := saveSnapshot{
		ProjectID: s.Project.ID,
		Payload:   s.Payload,
		Text:      s.Editor.String(),
	}
	// The payload is copied by value, so its slices still point at the arrays the
	// UI thread appends to while the write runs. Copy the ones a frame can change
	// (messages, chapters) instead of leaving a data race behind the goroutine.
	snap.Payload.Messages = append([]models.ChatMessage(nil), s.Payload.Messages...)
	snap.Payload.Chapters = append([]models.Chapter(nil), s.Payload.Chapters...)
	if s.SourceEditor != nil && s.SourceEditor.Modified() && !s.SourceLoadFailed {
		snap.source = s.SourceEditor.String()
		snap.hasSource = true
	}
	if s.NarrativeDirty {
		if data, err := json.Marshal(s.NarrativeState); err == nil {
			snap.narrative = data
			snap.hasNarrative = true
		}
	}
	if s.NarrativeGraphDirty {
		if data, err := json.Marshal(s.NarrativeGraph.WithoutCheckpoints()); err == nil {
			snap.graph = data
			snap.hasGraph = true
		}
	}
	if s.BodyWindow != nil {
		window := *s.BodyWindow
		snap.Window = &window
		snap.Chapters = s.windowChapters()
		return snap
	}
	snap.Payload.Manuscript = snap.Text
	snap.Payload.Chapters = models.ScanChapters(snap.Text)
	snap.Chapters = snap.Payload.Chapters
	return snap
}

// saveResult is what the UI thread applies once the files are written.
type saveResult struct {
	paged      bool
	chapters   []models.Chapter
	characters int
	utf16      int
	// wrote list the optional parts that landed, so applySave clears only the
	// dirt flags whose data is on disk.
	wroteSource    bool
	wroteNarrative bool
	wroteGraph     bool
}

// writeSave performs the store writes for one snapshot. It reads and writes no
// session or app state, which is what lets an autosave run off the UI thread.
// The optional parts are attempted first and reported together: a failed
// narrative write must not stop the manuscript from being saved, and the caller
// shows every failure it got.
func writeSave(st *store.Store, snap saveSnapshot) (saveResult, []error) {
	var saved saveResult
	var errs []error

	if snap.hasSource {
		if err := st.SaveSource(snap.ProjectID, snap.source); err != nil {
			errs = append(errs, fmt.Errorf("保存翻译原文失败：%w", err))
		} else {
			saved.wroteSource = true
		}
	}
	if snap.hasNarrative {
		if err := st.SaveNarrative(snap.ProjectID, snap.narrative); err != nil {
			errs = append(errs, fmt.Errorf("保存剧情线失败：%w", err))
		} else {
			saved.wroteNarrative = true
		}
	}
	if snap.hasGraph {
		if err := persistStoryGraph(st, snap.ProjectID, snap.graph); err != nil {
			errs = append(errs, fmt.Errorf("保存剧情线失败：%w", err))
		} else {
			saved.wroteGraph = true
		}
	}

	if snap.Window != nil {
		window := snap.Window
		if err := st.SaveBodyWindow(
			snap.ProjectID, snap.Text, window.StartPage, window.StartUTF16,
			window.PrefixCharacterCount, snap.Chapters,
		); err != nil {
			return saved, append(errs, fmt.Errorf("保存正文分页失败：%w", err))
		}
		meta, err := st.LoadBodyMeta(snap.ProjectID)
		if err != nil {
			return saved, append(errs, fmt.Errorf("读取正文分页信息失败：%w", err))
		}
		if meta == nil {
			return saved, append(errs, fmt.Errorf("读取正文分页信息失败：元信息缺失"))
		}
		snap.Payload.Manuscript = ""
		snap.Payload.Chapters = meta.Chapters
		if err := st.SavePayload(snap.ProjectID, snap.Payload); err != nil {
			return saved, append(errs, fmt.Errorf("保存失败：%w", err))
		}
		saved.paged = true
		saved.chapters = meta.Chapters
		saved.characters = meta.CharacterCount
		saved.utf16 = meta.UTF16Length
		return saved, errs
	}

	if err := st.SavePayload(snap.ProjectID, snap.Payload); err != nil {
		return saved, append(errs, fmt.Errorf("保存失败：%w", err))
	}
	saved.chapters = snap.Payload.Chapters
	saved.characters = utf8.RuneCountInString(snap.Payload.Manuscript)
	saved.utf16 = utf16Length(snap.Payload.Manuscript)
	if err := st.SaveBody(snap.ProjectID, snap.Payload.Manuscript, snap.Payload.Chapters); err != nil {
		return saved, append(errs, fmt.Errorf("保存正文分页失败：%w", err))
	}
	return saved, errs
}

// applySave updates the session and the shelf from a finished write. Each
// failure is reported; only a failure of the manuscript itself stops the
// success bookkeeping, because the other files are written independently.
func (s *Session) applySave(a *App, result saveResult, errs []error) {
	if result.wroteSource && s.SourceEditor != nil {
		s.SourceEditor.MarkSaved()
	}
	if result.wroteNarrative {
		s.NarrativeDirty = false
		s.NarrativeError = ""
	}
	if result.wroteGraph {
		s.NarrativeGraphDirty = false
	}
	fatal := false
	for _, err := range errs {
		msg := err.Error()
		if strings.HasPrefix(msg, "保存正文分页失败") || strings.HasPrefix(msg, "读取正文分页信息失败") {
			s.BodyWriteError = msg
		}
		if strings.HasPrefix(msg, "保存失败") || strings.HasPrefix(msg, "保存正文分页失败") ||
			strings.HasPrefix(msg, "读取正文分页信息失败") {
			fatal = true
		}
		a.Error(msg)
	}
	if fatal {
		return
	}
	s.BodyError = ""
	s.BodyWriteError = ""
	s.Editor.MarkSaved()
	s.lastSaved = time.Now()
	s.WordCount = result.characters
	if result.paged && s.BodyWindow != nil {
		s.Payload.Manuscript = ""
		s.Payload.Chapters = result.chapters
		s.BodyWindow.TotalUTF16 = result.utf16
		s.BodyWindow.TotalCharacterCount = result.characters
	}
	count := result.characters
	units := result.utf16
	s.Project.BodyCharacterCount = &count
	s.Project.BodyUTF16Length = &units
	project, err := a.store.TouchProject(s.Project)
	if err == nil {
		s.Project = project
		a.replaceProject(project)
	}
}

func (a *App) replaceProject(project models.Project) {
	for i := range a.projects {
		if a.projects[i].ID == project.ID {
			a.projects[i] = project
			return
		}
	}
}
