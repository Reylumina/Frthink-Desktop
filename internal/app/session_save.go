package app

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"frthink/internal/core/models"
	"frthink/internal/core/store"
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

	source        string
	hasSource     bool
	editorVersion uint64
	sourceVersion uint64
}

func (s *Session) takeSnapshot() saveSnapshot {
	snap := saveSnapshot{
		ProjectID:     s.Project.ID,
		Payload:       cloneProjectPayload(s.Payload),
		Text:          s.Editor.String(),
		editorVersion: s.Editor.Version(),
	}
	if s.SourceEditor != nil && s.SourceEditor.Modified() && !s.SourceLoadFailed {
		snap.source = s.SourceEditor.String()
		snap.hasSource = true
		snap.sourceVersion = s.SourceEditor.Version()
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
	paged      bool
	chapters   []models.Chapter
	characters int
	utf16      int
	// wrote list the optional parts that landed, so applySave clears only the
	// dirt flags whose data is on disk.
	wroteSource   bool
	editorVersion uint64
	sourceVersion uint64
}

// writeSave performs the store writes for one snapshot. It reads and writes no
// session or app state, which is what lets an autosave run off the UI thread.
// The optional parts are attempted first and reported together: a failed
// narrative write must not stop the manuscript from being saved, and the caller
// shows every failure it got.
func writeSave(st *store.Store, snap saveSnapshot) (saveResult, []error) {
	saved := saveResult{
		editorVersion: snap.editorVersion,
		sourceVersion: snap.sourceVersion,
	}
	var errs []error

	if snap.hasSource {
		if err := st.SaveSource(snap.ProjectID, snap.source); err != nil {
			errs = append(errs, fmt.Errorf("保存翻译原文失败：%w", err))
		} else {
			saved.wroteSource = true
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
		_ = st.ClearDraftJournal(snap.ProjectID)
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
	_ = st.ClearDraftJournal(snap.ProjectID)
	return saved, errs
}

// applySave updates the session and the shelf from a finished write. Each
// failure is reported; only a failure of the manuscript itself stops the
// success bookkeeping, because the other files are written independently.
func (s *Session) applySave(a *App, result saveResult, errs []error) {
	if result.wroteSource && s.SourceEditor != nil && s.SourceEditor.Version() == result.sourceVersion {
		s.SourceEditor.MarkSaved()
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
	if s.Editor.Version() == result.editorVersion {
		s.Editor.MarkSaved()
	}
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
