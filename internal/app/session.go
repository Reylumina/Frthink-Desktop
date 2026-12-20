package app

import (
	"context"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"frthink/internal/core/models"
	"frthink/internal/core/store"
)

// Session is one open book: its payload, the editor buffer and the chat
// state. All fields are touched on the UI thread; background streams reach
// them through App.Update.
type Session struct {
	Project        models.Project
	Payload        models.ProjectPayload
	Editor         *editor.Buffer
	EditorState    *editor.State
	BodyWindow     *BodyWindow
	BodyError      string
	BodyWriteError string
	ChatList       ui.ListState
	// ChatScroll tracks the transcript's offset in DIPs. The anchor rail
	// glides it with ScrollTo; ListState.ScrollTo remains the exact jump for
	// scrubbing and for the final alignment.
	ChatScroll ui.ScrollState
	Draft      string
	WordCount  int

	SourceEditor            *editor.Buffer
	SourceState             *editor.State
	Translations            []models.TranslationSegment
	TranslationPlan         []models.PlannedTranslation
	TranslationCache        map[string]string
	TranslationVersion      uint64
	translationCacheVersion uint64
	TranslationRunning      bool
	TranslationDone         int
	TranslationTotal        int
	TranslationError        string
	translationDirty        int
	translationIndex        map[string]int
	translationPlanCount    map[string]int
	translationSaveSeq      atomic.Uint64
	translationSaveMu       sync.Mutex
	translationSavePending  *pendingTranslationSave
	translationSaveWriting  bool
	SourceLoadFailed        bool
	TranslationFailed       bool
	bodyExpandRunning       bool
	bodyExpandRun           int

	Streaming          bool
	StreamingMessageID string
	StreamCancel       context.CancelFunc
	StreamError        string
	StreamStopped      bool
	streamRun          int
	streamContentBuf   []byte
	streamContentMsg   string
	streamContentVar   int
	streamContentSet   bool
	streamReasonBuf    []byte
	streamReasonMsg    string
	streamReasonVar    int
	streamReasonSet    bool
	// AgentTask tracks live writing-agent status for the writer status strip,
	// mirroring Android v0.8.236 AgentTaskUI.
	AgentTask models.AgentTaskUI
	// generation collects the live and last-finished numbers the status
	// capsule reports. They are display data only; nothing in the request
	// path reads them.
	generation     generationStats
	generationAt   time.Time
	lastGeneration generationStats
	// usageFloor is how many messages existed when the author reset the usage
	// statistics; the per-turn chart counts only replies after it.
	usageFloor int

	ReaderList             ui.ListState
	ReaderChapterList      ui.ListState
	SidebarChapterList     ui.ListState
	ReaderTranslatedList   ui.ListState
	ReaderParagraphs       []models.Paragraph
	readerStore            *store.Store
	readerPrefixRefs       []readerParagraphRef
	readerPrefixPages      []int
	readerPrefixStartPage  int
	readerPrefixReady      bool
	readerPrefixEndsNL     bool
	readerBoundaryMerged   bool
	readerWindowStartsNL   bool
	readerWindowShifted    bool
	readerMergedText       string
	readerMergedValid      bool
	readerPageCache        map[int]readerPageEntry
	readerPageOrder        []int
	readerBoundaryText     map[readerParagraphRef]string
	readerPrefixLoading    bool
	readerPrefixLoadingFor int
	readerPrefixRun        int
	readerSearchTimer      *time.Timer
	readerSearchCancel     context.CancelFunc
	readerSearchRun        int
	translatedCache        []models.Paragraph
	translatedCacheVersion uint64
	translatedCacheValid   bool
	ReaderVersion          uint64
	ReaderPrepared         bool
	readerJumpPending      bool
	ReaderQuery            string
	ReaderMatches          []int
	ReaderMatch            int
	ReaderShowChapters     bool
	ReaderTranslationMode  bool
	ReaderDarkPage         bool
	ReaderShowDisplay      bool
	ReaderShowMore         bool
	ReaderShowSearch       bool
	ChapterQuery           string
	chapterFilterQuery     string
	chapterFilterCount     int
	chapterFiltered        []int
	editorStats            bufferStats
	sourceStats            bufferStats
	chapterVersion         uint64
	anchorMarkVersion      uint64
	anchorMarkAnchor       int
	anchorMarkStart        int
	anchorMarkByte         int
	anchorMarkComputed     bool
	anchorMarkVisible      bool

	saveTimer              *time.Timer
	scheduledEditorVersion uint64
	scheduledSourceVersion uint64
	savedEditorVersion     uint64
	bodyDirty              bool
	writeMu                sync.Mutex
	saveSeq                atomic.Uint64
	draftJournalSeq        atomic.Uint64
	draftJournalMu         sync.Mutex
	draftJournalPending    *pendingDraftJournal
	draftJournalWriting    bool
	translationStop        context.CancelFunc
	translationRun         int
	lastSaved              time.Time
	lastCheckpoint         time.Time
	draftJournalAt         time.Time
	draftJournalVersion    uint64
	lastSourceIDs          []string

	chatTurnsCache    []chatTurn
	chatTurnsMsgCount int
	chatTurnsFirstID  string
	chatTurnsLastID   string
	tokenCache        map[string]cachedMessageTokens

	// saving and savePending guard the asynchronous autosave: one write runs at
	// a time, and an edit that arrives during it schedules another.
	saving      bool
	savePending bool

	lineStyleVersion  uint64
	lineStylesSet     bool
	styleParagraphGap float32

	chapterOffsets   []int
	chapterLocations []int
	chapterBase      int
}

type pendingDraftJournal struct {
	seq     uint64
	journal models.IncrementalDraftJournal
}

// NewSession prepares a book for the writer page.
func NewSession(project models.Project, payload models.ProjectPayload, source string, translations []models.TranslationSegment) *Session {
	buffer := editor.NewBuffer(payload.Manuscript)
	s := &Session{
		Project:            project,
		Payload:            payload,
		Editor:             buffer,
		savedEditorVersion: buffer.Version(),
		EditorState: &editor.State{
			Buffer:         buffer,
			SoftWrap:       true,
			LineNumbers:    editor.LineNumbersOff,
			NoFolding:      true,
			NoIndentGuides: true,
			NoActiveLine:   true,
			NoAutoClose:    true,
			NoScrollbars:   true,
			Placeholder:    "从这里开始写正文…",
			Label:          "正文",
			Font:           ui.Font{Family: designSans, Size: TypeBodySize, LineHeight: TypeBodyLine},
			LineHeight:     TypeBodyLine,
		},
		ChatList:  ui.ListState{FollowEnd: true},
		WordCount: utf8.RuneCountInString(payload.Manuscript),
		// The composer comes back the way the author left it.
		Draft: payload.ComposerDraft,
	}
	s.SourceEditor = editor.NewBuffer(source)
	s.SourceState = &editor.State{
		Buffer:         s.SourceEditor,
		SoftWrap:       true,
		LineNumbers:    editor.LineNumbersOff,
		NoFolding:      true,
		NoIndentGuides: true,
		NoActiveLine:   true,
		NoAutoClose:    true,
		NoScrollbars:   true,
		Placeholder:    "粘贴或导入原文，然后分段翻译…",
		Font:           ui.Font{Family: designSans, Size: TypeBodySize, LineHeight: TypeBodyLine},
	}
	s.Translations = translations
	s.RebuildTranslationPlan()
	// Both closures guard the index: a row action can remove messages while the list is
	// still building the rest of the frame, which would otherwise index past the end.
	s.ChatList.Key = func(i int) any {
		if i < 0 || i >= len(s.Payload.Messages) {
			return i
		}
		return s.Payload.Messages[i].ID
	}
	s.ChatList.Label = func(i int) string {
		if i < 0 || i >= len(s.Payload.Messages) {
			return ""
		}
		return models.SingleLine(s.Payload.Messages[i].Content())
	}
	if len(s.Payload.Chapters) == 0 && s.Payload.Manuscript != "" {
		s.Payload.Chapters = models.ScanChapters(s.Payload.Manuscript)
	}
	return s
}

// Sync runs each frame: an edit to the manuscript or to the translation source
// schedules the one autosave that writes both.
func (s *Session) Sync(a *App) {
	s.flushStreamBuffers()
	if s.EditorState != nil {
		if want := a.uiFontFamily(); s.EditorState.Font.Family != want {
			s.EditorState.Font.Family = want
			s.lineStylesSet = false
		}
	}
	// The draft is part of the payload, so a half-typed instruction survives closing
	// the book or the app. iOS writes composerDraft on every change and restores it
	// when the pane appears.
	if s.Draft != s.Payload.ComposerDraft {
		s.Payload.ComposerDraft = s.Draft
		s.scheduleSave(a)
	}
	editorDirty := s.Editor.Modified() && s.Editor.Version() != s.scheduledEditorVersion
	sourceDirty := s.SourceEditor != nil && s.SourceEditor.Modified() &&
		s.SourceEditor.Version() != s.scheduledSourceVersion
	if editorDirty || sourceDirty {
		s.scheduleSave(a)
	}
	if s.Editor.Modified() && a.store != nil {
		version := s.Editor.Version()
		if version != s.draftJournalVersion && time.Since(s.draftJournalAt) >= time.Second/2 {
			s.draftJournalAt = time.Now()
			s.draftJournalVersion = version
			startOffset := 0
			if s.BodyWindow != nil {
				startOffset = s.BodyWindow.StartUTF16
			}
			journal := models.IncrementalDraftJournal{
				ProjectID:   s.Project.ID,
				BaseVersion: s.Project.Revision,
				Deltas: []models.IncrementalDraftDelta{{
					ID:        models.NewID(),
					Seq:       s.draftJournalAt.UnixMilli(),
					Start:     startOffset,
					Text:      s.Editor.String(),
					Timestamp: s.draftJournalAt.UnixMilli(),
				}},
				UpdatedAt: s.draftJournalAt.UnixMilli(),
			}
			seq := s.draftJournalSeq.Add(1)
			s.queueDraftJournal(a.store, seq, journal)
		}
	}
}

// queueDraftJournal keeps at most one waiting snapshot. A slow save or
// encryption can otherwise leave a row of goroutines each holding a full
// editor window while waiting for writeMu.
func (s *Session) queueDraftJournal(st *store.Store, seq uint64, journal models.IncrementalDraftJournal) {
	s.draftJournalMu.Lock()
	s.draftJournalPending = &pendingDraftJournal{seq: seq, journal: journal}
	if s.draftJournalWriting {
		s.draftJournalMu.Unlock()
		return
	}
	s.draftJournalWriting = true
	s.draftJournalMu.Unlock()
	go s.writeDraftJournals(st)
}

func (s *Session) writeDraftJournals(st *store.Store) {
	for {
		s.draftJournalMu.Lock()
		pending := s.draftJournalPending
		if pending == nil {
			s.draftJournalWriting = false
			s.draftJournalMu.Unlock()
			return
		}
		s.draftJournalPending = nil
		s.draftJournalMu.Unlock()

		s.writeMu.Lock()
		if pending.seq == s.draftJournalSeq.Load() {
			_ = st.SaveDraftJournal(pending.journal)
		}
		s.writeMu.Unlock()
	}
}

// clearPendingDraftJournal drops a snapshot queued behind a full save. The
// save is about to clear the journal on disk, so writing this snapshot later
// would only recreate a stale file.
func (s *Session) clearPendingDraftJournal() {
	s.draftJournalMu.Lock()
	s.draftJournalPending = nil
	s.draftJournalMu.Unlock()
}

// autosaveDelay is how long an edit waits before the autosave runs. iOS uses the same
// two seconds (`ProjectSession.debounceInterval`). It is a variable so a test can
// observe the debounce without sleeping through it.
var autosaveDelay = 2 * time.Second

// stopSaveTimer cancels a queued autosave. A test that ends while its two-second
// debounce is still pending would otherwise write into a bag of temporary files that
// is already being removed.
func (s *Session) stopSaveTimer() {
	if s.saveTimer != nil {
		s.saveTimer.Stop()
		s.saveTimer = nil
	}
}

func (s *Session) scheduleSave(a *App) {
	if s.saveTimer != nil {
		s.saveTimer.Stop()
	}
	if s.Editor != nil {
		s.scheduledEditorVersion = s.Editor.Version()
	}
	if s.SourceEditor != nil {
		s.scheduledSourceVersion = s.SourceEditor.Version()
	}
	s.saveTimer = time.AfterFunc(autosaveDelay, func() {
		a.Update(func() {
			// The encryption and the disk writes run off the UI thread; the
			// frame keeps drawing while they do.
			s.SaveAsync(a)
			a.Invalidate()
		})
	})
}

// SaveNow writes the manuscript and chat to disk. It blocks the caller until the
// files are written, which is what an explicit save, a route change and a
// close all need; the autosave timer uses SaveAsync instead.
func (s *Session) SaveNow(a *App) {
	if s == nil {
		return
	}
	s.flushTranslations(a)
	s.stopSaveTimer()
	s.savePending = false
	seq := s.saveSeq.Add(1)
	s.draftJournalSeq.Add(1)
	s.clearPendingDraftJournal()
	if s.BodyError != "" {
		// Advance the sequence and wait for any in-flight writer so a closed
		// or deleted project cannot be touched after this returns.
		s.drainWrites()
		a.Error("正文分页读取失败，已停止保存以免覆盖原稿：" + s.BodyError)
		return
	}
	snapshot := s.takeSnapshot(false)
	s.writeMu.Lock()
	var result saveResult
	if seq == s.saveSeq.Load() {
		result = writeSave(a.store, snapshot)
	}
	s.writeMu.Unlock()
	if seq == s.saveSeq.Load() {
		s.applySave(a, result)
	}
}

func (s *Session) drainWrites() uint64 {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.saveSeq.Load()
}

// SaveAsync writes the same files as SaveNow without holding the UI thread:
// the buffer and the payload are captured here, the encryption and the disk
// writes run in a goroutine, and the result is applied back on the UI thread.
// A save that arrives while one is running is remembered and runs after it, so
// no edit is lost.
func (s *Session) SaveAsync(a *App) {
	if s == nil || s.BodyError != "" {
		s.SaveNow(a)
		return
	}
	if s.saving {
		s.savePending = true
		return
	}
	seq := s.saveSeq.Add(1)
	s.draftJournalSeq.Add(1)
	s.clearPendingDraftJournal()
	snapshot := s.takeSnapshot(true)
	s.saving = true
	go func() {
		s.writeMu.Lock()
		var result saveResult
		if seq == s.saveSeq.Load() {
			result = writeSave(a.store, snapshot)
		}
		s.writeMu.Unlock()
		a.Update(func() {
			s.saving = false
			if seq == s.saveSeq.Load() {
				s.applySave(a, result)
			}
			if s.savePending {
				s.savePending = false
				s.SaveAsync(a)
			}
		})
	}()
}

func utf16Prefix(text string, offset int) string {
	if offset <= 0 || text == "" {
		return ""
	}
	cut := byteOffsetForUTF16(text, offset)
	if cut >= len(text) {
		return text
	}
	return text[:cut]
}

func utf16Suffix(text string, offset int) string {
	if offset <= 0 || text == "" {
		return text
	}
	cut := byteOffsetForUTF16(text, offset)
	if cut >= len(text) {
		return ""
	}
	return text[cut:]
}

func utf16Length(text string) int {
	return models.UTF16Length(text)
}

// utf8Boundary floors a byte offset to the start of its rune, so slices taken
// from editor offsets never split a multi-byte character or a surrogate pair.
func utf8Boundary(text string, at int) int {
	if at <= 0 {
		return 0
	}
	if at >= len(text) {
		return len(text)
	}
	for at > 0 && !utf8.RuneStart(text[at]) {
		at--
	}
	return at
}

// windowUTF16 is the UTF-16 length of the editor window. The writer header, the chapter
// list and the continuation anchor ask for it on every frame, so it is recomputed only
// when the text version changes rather than counted each time.
func (s *Session) windowUTF16() int {
	return s.editorBufferStats().units
}

func byteOffsetForUTF16(text string, units int) int {
	if units <= 0 {
		return 0
	}
	used := 0
	for offset, r := range text {
		if used >= units {
			return offset
		}
		width := 1
		if r > 0xFFFF {
			width = 2
		}
		if used+width > units {
			return offset
		}
		used += width
	}
	return len(text)
}
