package app

import (
	"fmt"
	"maps"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui/editor"

	"frthink/internal/core/models"
	"frthink/internal/core/store"
)

// saveSnapshot is one save's input, captured on the UI thread. Everything after
// the capture is a pure write over the store, so it can run anywhere without
// racing the frame state or the editor buffers.
type saveSnapshot struct {
	Project   models.Project
	ProjectID string
	Payload   models.ProjectPayload
	Editor    editor.Snapshot
	Window    *BodyWindow

	Source        editor.Snapshot
	hasSource     bool
	bodyDirty     bool
	editorVersion uint64
	sourceVersion uint64
}

// takeSnapshot captures one save's inputs on the UI thread. Background saves
// pass clone=true so the payload can be mutated and encoded without racing the
// frame; a synchronous save on the UI thread uses clone=false and only copies
// the struct and the O(1) editor snapshots.
func (s *Session) takeSnapshot(clone bool) saveSnapshot {
	s.flushStreamBuffers()
	payload := s.Payload
	if clone {
		payload = cloneProjectPayload(s.Payload)
	}
	editorSnapshot := s.Editor.Snapshot()
	editorVersion := editorSnapshot.Version()
	snap := saveSnapshot{
		Project:       s.Project,
		ProjectID:     s.Project.ID,
		Payload:       payload,
		Editor:        editorSnapshot,
		editorVersion: editorVersion,
		bodyDirty:     s.bodyDirty || editorVersion != s.savedEditorVersion,
	}
	if s.SourceEditor != nil && s.SourceEditor.Modified() && !s.SourceLoadFailed {
		sourceSnapshot := s.SourceEditor.Snapshot()
		snap.Source = sourceSnapshot
		snap.hasSource = true
		snap.sourceVersion = sourceSnapshot.Version()
	}
	if s.BodyWindow != nil {
		window := *s.BodyWindow
		snap.Window = &window
	}
	return snap
}

func cloneProjectPayload(src models.ProjectPayload) models.ProjectPayload {
	out := src
	out.Chapters = slices.Clone(src.Chapters)
	out.Messages = cloneChatMessages(src.Messages)
	out.World = cloneWorldBook(src.World)
	out.EnabledUniverseEntryIDs = slices.Clone(src.EnabledUniverseEntryIDs)
	out.SharedSourceIDs = slices.Clone(src.SharedSourceIDs)
	out.LocalSourceDocuments = slices.Clone(src.LocalSourceDocuments)
	out.DeletedChatMessageIDs = slices.Clone(src.DeletedChatMessageIDs)
	out.RequestSnapshots = cloneRequestSnapshots(src.RequestSnapshots)
	out.BodyAppendReceipts = slices.Clone(src.BodyAppendReceipts)
	out.InterruptedMessageIDs = slices.Clone(src.InterruptedMessageIDs)
	if src.ContinuationAnchor != nil {
		value := *src.ContinuationAnchor
		out.ContinuationAnchor = &value
	}
	if src.SceneBoundaryOffset != nil {
		value := *src.SceneBoundaryOffset
		out.SceneBoundaryOffset = &value
	}
	if src.LastBodyAppendUndo != nil {
		value := *src.LastBodyAppendUndo
		out.LastBodyAppendUndo = &value
	}
	if src.LastBodyAppendRedo != nil {
		value := *src.LastBodyAppendRedo
		out.LastBodyAppendRedo = &value
	}
	if src.GeneratingMessageID != nil {
		value := *src.GeneratingMessageID
		out.GeneratingMessageID = &value
	}
	if src.OnlineDistillationCheckpoint != nil {
		checkpoint := *src.OnlineDistillationCheckpoint
		checkpoint.Characters = cloneCharacterCards(src.OnlineDistillationCheckpoint.Characters)
		checkpoint.Events = cloneEventCards(src.OnlineDistillationCheckpoint.Events)
		out.OnlineDistillationCheckpoint = &checkpoint
	}
	return out
}

func cloneChatMessages(src []models.ChatMessage) []models.ChatMessage {
	if src == nil {
		return nil
	}
	out := slices.Clone(src)
	for i := range out {
		out[i].Variants = slices.Clone(out[i].Variants)
		out[i].VariantReasonings = slices.Clone(out[i].VariantReasonings)
	}
	return out
}

func cloneRequestSnapshots(src []models.RequestSnapshot) []models.RequestSnapshot {
	if src == nil {
		return nil
	}
	out := slices.Clone(src)
	for i := range out {
		out[i].SourceIDs = slices.Clone(out[i].SourceIDs)
		out[i].Messages = slices.Clone(out[i].Messages)
		for j := range out[i].Messages {
			out[i].Messages[j].ToolCalls = slices.Clone(out[i].Messages[j].ToolCalls)
		}
	}
	return out
}

func cloneWorldBook(src models.WorldBook) models.WorldBook {
	out := src
	out.SummarizedMessageIDs = slices.Clone(src.SummarizedMessageIDs)
	out.Characters = cloneCharacterCards(src.Characters)
	out.CharacterGroups = slices.Clone(src.CharacterGroups)
	out.Events = cloneEventCards(src.Events)
	out.OpenThreads = clonePlotThreads(src.OpenThreads)
	out.ActiveEpistemicGaps = slices.Clone(src.ActiveEpistemicGaps)
	out.Corpus = cloneCorpusEntries(src.Corpus)
	out.WorldbookEntries = cloneWorldbookEntries(src.WorldbookEntries)
	out.Relationships = slices.Clone(src.Relationships)
	out.CharacterSummaries = slices.Clone(src.CharacterSummaries)
	out.MaterialChunkHashes = maps.Clone(src.MaterialChunkHashes)
	out.MaterialSourceProgress = maps.Clone(src.MaterialSourceProgress)
	out.CompletedAnalysisSegments = slices.Clone(src.CompletedAnalysisSegments)
	out.AnalysisSegments = slices.Clone(src.AnalysisSegments)
	if src.AnalysisMergedDraft != nil {
		draft := *src.AnalysisMergedDraft
		draft.Aliases = slices.Clone(draft.Aliases)
		out.AnalysisMergedDraft = &draft
	}
	out.AnalysisMergedCards = cloneCharacterCards(src.AnalysisMergedCards)
	out.SummarySourceMessageKeys = slices.Clone(src.SummarySourceMessageKeys)
	out.SummaryPreviousRevisions = cloneSummaryRevisions(src.SummaryPreviousRevisions)
	if src.LastStateSyncOffset != nil {
		value := *src.LastStateSyncOffset
		out.LastStateSyncOffset = &value
	}
	if src.LastRefreshedAt != nil {
		value := *src.LastRefreshedAt
		out.LastRefreshedAt = &value
	}
	return out
}

func cloneCharacterCards(src []models.CharacterCard) []models.CharacterCard {
	if src == nil {
		return nil
	}
	out := slices.Clone(src)
	for i := range out {
		out[i].Aliases = slices.Clone(out[i].Aliases)
		out[i].CustomEntries = slices.Clone(out[i].CustomEntries)
		out[i].Memories = slices.Clone(out[i].Memories)
		out[i].SnapshotConflicts = slices.Clone(out[i].SnapshotConflicts)
		if out[i].Enabled != nil {
			value := *out[i].Enabled
			out[i].Enabled = &value
		}
		if out[i].DynamicSnapshot != nil {
			ds := *out[i].DynamicSnapshot
			ds.Possessions = slices.Clone(ds.Possessions)
			out[i].DynamicSnapshot = &ds
		}
	}
	return out
}

func cloneEventCards(src []models.EventCard) []models.EventCard {
	if src == nil {
		return nil
	}
	out := slices.Clone(src)
	for i := range out {
		out[i].Characters = slices.Clone(out[i].Characters)
	}
	return out
}

func clonePlotThreads(src []models.PlotThread) []models.PlotThread {
	if src == nil {
		return nil
	}
	out := slices.Clone(src)
	for i := range out {
		out[i].RelatedCharacters = slices.Clone(out[i].RelatedCharacters)
	}
	return out
}

func cloneCorpusEntries(src []models.CorpusEntry) []models.CorpusEntry {
	if src == nil {
		return nil
	}
	out := slices.Clone(src)
	for i := range out {
		out[i].Tags = slices.Clone(out[i].Tags)
	}
	return out
}

func cloneWorldbookEntries(src []models.WorldbookEntry) []models.WorldbookEntry {
	if src == nil {
		return nil
	}
	out := slices.Clone(src)
	for i := range out {
		out[i].Keys = slices.Clone(out[i].Keys)
		if out[i].ActivationMode != nil {
			value := *out[i].ActivationMode
			out[i].ActivationMode = &value
		}
		if out[i].Order != nil {
			value := *out[i].Order
			out[i].Order = &value
		}
	}
	return out
}

func cloneSummaryRevisions(src []models.SummaryRevision) []models.SummaryRevision {
	if src == nil {
		return nil
	}
	out := slices.Clone(src)
	for i := range out {
		out[i].SourceMessageKeys = slices.Clone(out[i].SourceMessageKeys)
	}
	return out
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
	editorVersion uint64
	sourceVersion uint64

	sourceErr  error
	bodyErr    error
	payloadErr error
	touchErr   error
}

// writeSave performs the store writes for one snapshot. It reads and writes no
// session or app state, which is what lets an autosave run off the UI thread.
func writeSave(st *store.Store, snap saveSnapshot) saveResult {
	saved := saveResult{
		editorVersion: snap.editorVersion,
		sourceVersion: snap.sourceVersion,
	}

	if snap.hasSource {
		if err := st.SaveSource(snap.ProjectID, snap.Source.String()); err != nil {
			saved.sourceErr = err
		} else {
			saved.wroteSource = true
		}
	}

	switch {
	case snap.Window != nil:
		window := snap.Window
		if snap.bodyDirty {
			text := snap.Editor.String()
			meta, err := st.SaveBodyWindow(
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
			if meta.PageCount > 2 || window.StartPage > 0 {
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
		if err := st.SavePayload(snap.ProjectID, snap.Payload); err != nil {
			saved.payloadErr = err
			return saved
		}
	case snap.bodyDirty:
		text := snap.Editor.String()
		meta, err := st.SaveBodyWindow(snap.ProjectID, text, 0, 0, 0, models.ScanChapters(text))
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
		if meta.PageCount > 2 {
			snap.Payload.Manuscript = ""
			saved.paged = true
		} else {
			snap.Payload.Manuscript = text
			saved.inline = text
		}
		if err := st.SavePayload(snap.ProjectID, snap.Payload); err != nil {
			saved.payloadErr = err
			return saved
		}
	default:
		saved.inline = snap.Payload.Manuscript
		saved.characters = utf8.RuneCountInString(snap.Payload.Manuscript)
		saved.utf16 = utf16Length(snap.Payload.Manuscript)
		if snap.Payload.Manuscript == "" && snap.Project.BodyCharacterCount != nil {
			saved.characters = *snap.Project.BodyCharacterCount
			if snap.Project.BodyUTF16Length != nil {
				saved.utf16 = *snap.Project.BodyUTF16Length
			}
		}
		if err := st.SavePayload(snap.ProjectID, snap.Payload); err != nil {
			saved.payloadErr = err
			return saved
		}
	}

	_ = st.ClearDraftJournal(snap.ProjectID)
	count, units := saved.characters, saved.utf16
	project := snap.Project
	project.BodyCharacterCount = &count
	project.BodyUTF16Length = &units
	touched, err := st.TouchProject(project)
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
func (s *Session) applySave(a *App, result saveResult) {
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
	if result.wroteSource && s.SourceEditor != nil && s.SourceEditor.Version() == result.sourceVersion {
		s.SourceEditor.MarkSaved()
	}
	if result.bodyErr != nil || result.payloadErr != nil {
		a.invalidateSidebar()
		a.Invalidate()
		return
	}
	s.BodyError = ""
	s.BodyWriteError = ""
	if s.Editor.Version() == result.editorVersion {
		if result.bodySaved {
			s.Editor.MarkSaved()
			s.savedEditorVersion = result.editorVersion
			s.bodyDirty = false
			s.Payload.Chapters = result.chapters
			if result.paged {
				s.Payload.Manuscript = ""
				if s.BodyWindow == nil {
					s.BodyWindow = &BodyWindow{
						TotalUTF16:          result.utf16,
						TotalCharacterCount: result.characters,
						PageStarts:          slices.Clone(result.pageStarts),
						PageSize:            result.pageSize,
					}
				} else {
					s.BodyWindow.TotalUTF16 = result.utf16
					s.BodyWindow.TotalCharacterCount = result.characters
					s.BodyWindow.PageStarts = slices.Clone(result.pageStarts)
					s.BodyWindow.PageSize = result.pageSize
				}
			} else {
				s.Payload.Manuscript = result.inline
				s.BodyWindow = nil
			}
		}
		s.WordCount = result.characters
	}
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
	a.invalidateSidebar()
	a.Invalidate()
}

func (a *App) replaceProject(project models.Project) {
	for i := range a.projects {
		if a.projects[i].ID == project.ID {
			a.projects[i] = project
			slices.SortStableFunc(a.projects, func(left, right models.Project) int {
				// Project dates persist at whole-second precision; compare at
				// that precision so the cached order matches a store reload.
				lt := left.UpdatedAt.Truncate(time.Second)
				rt := right.UpdatedAt.Truncate(time.Second)
				return rt.Compare(lt)
			})
			a.projectsRev++
			a.invalidateSidebar()
			return
		}
	}
}
