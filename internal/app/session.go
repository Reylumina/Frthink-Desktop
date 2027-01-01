package app

import (
	"context"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf16"

	"github.com/egoist/mygo/ui"

	"frthink/internal/app/translationview"
	"frthink/internal/core/models"
	"frthink/internal/engine/workspace"
)

// Session is one open book: its payload, manuscript and source documents, and
// the chat state. Stream and save state are embedded for flat field access;
// background streams reach it through App.Update.
type Session struct {
	Project           models.Project
	Payload           models.ProjectPayload
	Body              *textDocument
	manuscript        manuscriptPosition
	BodyWindow        *workspace.BodyWindow
	BodyError         string
	BodyWriteError    string
	bodyExpandRunning bool
	bodyExpandRun     int
	bodyExpandError   string
	ChatList          *ui.ListElement[int, string]
	// ChatScroll tracks the transcript's offset in DIPs. The anchor rail
	// glides it with ScrollTo; ChatList.ScrollTo remains the exact jump for
	// scrubbing and for the final alignment.
	ChatScroll *ui.ScrollState
	Draft      ui.Signal[string]
	WordCount  int
	find       *findState

	sessionStreamState
	sessionChatState
	reader     *sessionReader
	translator *sessionTranslator
	sessionSaveState
}

type streamBufferState struct {
	streamContentBuf []byte
	streamContentMsg string
	streamContentVar int
	streamContentSet bool
	streamReasonBuf  []byte
	streamReasonMsg  string
	streamReasonVar  int
	streamReasonSet  bool
}

type streamEstimateState struct {
	// streamEst* tracks the running token estimate for the streaming reply,
	// so a frame never rescans the whole accumulated text.
	streamEstMsgID        string
	streamEstVar          int
	streamEstBodyTokens   int
	streamEstReasonTokens int
}

type streamGenerationState struct {
	// generation collects the live and last-finished numbers the status
	// capsule reports. They are display data only; nothing in the request
	// path reads them.
	generation     generationStats
	generationAt   time.Time
	lastGeneration generationStats
	// usageFloor is how many messages existed when the author reset the usage
	// statistics; the per-turn chart counts only replies after it.
	usageFloor int
}

type streamCacheState struct {
	chatTurnsCache    []chatTurn
	chatTurnsMsgCount int
	chatTurnsFirstID  string
	chatTurnsLastID   string
	tokenCache        map[string]cachedMessageTokens
}

type sessionStreamState struct {
	Streaming             bool
	StreamingMessageID    string
	streamRev             ui.Signal[uint64]
	reasoningStreamRev    ui.Signal[uint64]
	agentTaskRev          ui.Signal[uint64]
	StreamCancel          context.CancelFunc
	StreamError           string
	StreamRetryNotice     string
	StreamFaultCategory   string
	StreamFaultSummary    string
	StreamFaultCauseChain string
	StreamStopped         bool
	streamRun             int
	streamBufferState
	streamEstimateState
	// AgentTask tracks live writing-agent status for the writer status strip,
	// mirroring Android v0.8.405 AgentTaskUI.
	AgentTask models.AgentTaskUI
	streamGenerationState
	streamCacheState
}

type sessionChatState struct {
	chatThinkingOpen map[string]bool
	chatReplyOpen    map[string]bool
	withdrawn        *withdrawnTurns
	chatSelection    bool
	chatSelected     *ui.Set[string]
	chatRev          ui.Signal[uint64]
}

type readerPrefixState struct {
	readerPrefixRefs       []workspace.ReaderParagraphRef
	readerPrefixPages      []int
	readerPrefixStartPage  int
	readerPrefixReady      bool
	readerPrefixEndsNL     bool
	readerBoundaryMerged   bool
	readerWindowStartsNL   bool
	readerWindowShifted    bool
	readerMergedText       string
	readerMergedValid      bool
	readerPages            workspace.BodyPageCache
	readerBoundaryText     map[workspace.ReaderParagraphRef]string
	readerPrefixLoading    bool
	readerPrefixLoadingFor int
	readerPrefixRun        int
}

type readerSearchState struct {
	readerSearchTimer  *time.Timer
	readerSearchCancel context.CancelFunc
	readerSearchRun    int
	ReaderMatches      []int
	ReaderMatch        int
	chapterQuerySig    ui.Signal[string]
	chapterFilterQuery string
	chapterFilterCount int
	chapterFiltered    []int
	readerQuerySig     ui.Signal[string]
}

type readerAnchorState struct {
	// Derived continuation-anchor cache.
	anchorMarkVersion  uint64
	anchorMarkAnchor   int
	anchorMarkStart    int
	anchorMarkRune     int
	anchorMarkComputed bool
	anchorMarkVisible  bool
}

type readerCacheState struct {
	translatedCache        []models.Paragraph
	translatedCacheVersion uint64
	translatedCacheValid   bool
	ReaderVersion          uint64
	ReaderPrepared         bool
	readerBodyRev          ui.Signal[uint64]
	readerFontRev          ui.Signal[uint64]
	chromeRev              ui.Signal[uint64]
}

type readerDisplayState struct {
	readerJumpPending     bool
	readerJumpRow         int // row+1 to restore on the next reader mount; 0 none
	ReaderShowChapters    bool
	ReaderTranslationMode bool
	ReaderDarkPage        bool
	ReaderShowDisplay     ui.Signal[bool]
	ReaderShowMore        ui.Signal[bool]
	ReaderShowSearch      ui.Signal[bool]
}

type sessionReader struct {
	session          *Session
	host             readerHost
	ReaderList       *ui.ListElement[int, int]
	ReaderParagraphs []models.Paragraph
	readerWS         *workspace.Service
	readerPrefixState
	readerSearchState
	readerAnchorState
	readerCacheState
	readerDisplayState
}

type sessionTranslator struct {
	session                 *Session
	rev                     ui.Signal[uint64]
	Source                  *textDocument
	SourceScroll            *ui.ScrollState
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
	translationWriter       workspace.CoalescedWriter[pendingTranslationSave]
	SourceLoadFailed        bool
	TranslationFailed       bool
	translationStop         context.CancelFunc
	translationRun          int
	translationDone         chan struct{}
	segmentEdit             segmentEditor
}

type sessionSaveState struct {
	saveTimer              *time.Timer
	scheduledBodyVersion   uint64
	scheduledSourceVersion uint64
	bodyDirty              bool
	writeMu                sync.Mutex
	saveSeq                atomic.Uint64
	draftJournalWriter     workspace.CoalescedWriter[models.IncrementalDraftJournal]
	lastSaved              time.Time
	lastCheckpoint         time.Time
	draftJournalAt         time.Time
	draftJournalVersion    uint64
	lastSourceIDs          []string

	// saving and savePending guard the asynchronous autosave: one write runs at
	// a time, and an edit that arrives during it schedules another.
	saving        bool
	savePending   bool
	saveStatusRev ui.Signal[uint64]
}

func (r *sessionReader) chapterQuerySignal() *ui.Signal[string] {
	return &r.chapterQuerySig
}

func (r *sessionReader) readerQuerySignal() *ui.Signal[string] {
	return &r.readerQuerySig
}

func (r *sessionReader) readerBodySignal() *ui.Signal[uint64] {
	return &r.readerBodyRev
}

func (r *sessionReader) readerFontSignal() *ui.Signal[uint64] {
	return &r.readerFontRev
}

func (r *sessionReader) readerChromeSignal() *ui.Signal[uint64] {
	return &r.chromeRev
}

func (r *sessionReader) readerShowDisplaySignal() *ui.Signal[bool] {
	return &r.ReaderShowDisplay
}

func (r *sessionReader) readerShowMoreSignal() *ui.Signal[bool] {
	return &r.ReaderShowMore
}

func (r *sessionReader) readerShowSearchSignal() *ui.Signal[bool] {
	return &r.ReaderShowSearch
}

func (r *sessionReader) bumpReaderBody() {
	sig := r.readerBodySignal()
	sig.Set(sig.Peek() + 1)
}

func (r *sessionReader) bumpReaderFont() {
	sig := r.readerFontSignal()
	sig.Set(sig.Peek() + 1)
}

func (r *sessionReader) bumpChrome() {
	sig := r.readerChromeSignal()
	if r.host != nil {
		r.host.bumpSignal(sig)
		return
	}
	sig.Set(sig.Peek() + 1)
}

func (t *sessionTranslator) revSignal() *ui.Signal[uint64] {
	return &t.rev
}

func (t *sessionTranslator) bumpRev(host sessionSignalHost) {
	sig := t.revSignal()
	if host == nil {
		sig.Set(sig.Peek() + 1)
	} else {
		host.bumpSignal(sig)
	}
	if t.session != nil && t.session.reader != nil && t.session.reader.ReaderTranslationMode {
		bsig := t.session.reader.readerBodySignal()
		if host == nil {
			bsig.Set(bsig.Peek() + 1)
		} else {
			host.bumpSignal(bsig)
		}
	}
}

// segmentEditor owns the inline translation editor state; its zero value is closed.
type segmentEditor struct {
	translator *sessionTranslator
	state      ui.Store[translationview.SegmentEditView]
	draft      ui.Signal[string]
}

func (e *segmentEditor) BeginEdit(ref translationview.SegmentRef, initial string) {
	if segmentRefInPlan(e.translator.TranslationPlan, ref) {
		e.draft.Set(initial)
		e.state.Set(translationview.SegmentEditView{Ref: &ref})
	}
}

func (e *segmentEditor) Cancel() {
	e.state.Set(translationview.SegmentEditView{})
	e.draft.Set("")
}

func (e *segmentEditor) Reconcile(plan []models.PlannedTranslation) {
	if ref := e.state.Peek().Ref; ref != nil && !segmentRefInPlan(plan, *ref) {
		e.Cancel()
	}
}

func (e *segmentEditor) StartTranslation(targets []models.PlannedTranslation) {
	if ref := e.state.Peek().Ref; ref != nil && slices.ContainsFunc(targets, func(item models.PlannedTranslation) bool {
		return item.Index == ref.Index && item.Hash == ref.Hash
	}) {
		e.Cancel()
	}
}

func (e *segmentEditor) Save(host sessionTranslationSaveHost, ownerID, draft string) {
	ref := e.state.Peek().Ref
	if ref == nil {
		return
	}
	text := strings.TrimSpace(draft)
	if text == "" {
		host.Toast("译文内容不能为空")
		return
	}
	t := e.translator
	if !segmentRefInPlan(t.TranslationPlan, *ref) {
		e.Cancel()
		host.Toast("分段已更新，请重新编辑")
		return
	}
	item := t.TranslationPlan[ref.Index]
	if isManualTranslationMode(t) {
		applyManualTranslation(t, item, text, ownerID)
		t.translationCacheVersion++
		t.clearReaderTranslatedCache()
	} else {
		t.applyTranslation(item, text, ownerID)
	}
	t.saveTranslationsNow(host)
	e.Cancel()
	t.bumpRev(nil)
	if t.session.reader != nil && !t.session.reader.ReaderTranslationMode {
		t.session.reader.bumpReaderBody()
	}
	host.Toast("已保存译文修改")
}

func segmentRefInPlan(plan []models.PlannedTranslation, ref translationview.SegmentRef) bool {
	return ref.Index >= 0 && ref.Index < len(plan) && ref.Hash != "" && plan[ref.Index].Hash == ref.Hash
}

// NewSession prepares a book for the writer page.
func NewSession(project models.Project, payload models.ProjectPayload, source string, translations []models.TranslationSegment) *Session {
	body := newBodyDocument(payload.Manuscript)
	s := &Session{
		Project:    project,
		Payload:    payload,
		Body:       body,
		ChatScroll: ui.NewScrollState(),
		WordCount:  body.Len(),
	}
	s.tokenCache = map[string]cachedMessageTokens{}
	s.chatThinkingOpen = map[string]bool{}
	s.chatReplyOpen = map[string]bool{}
	s.reader = &sessionReader{session: s}
	s.translator = &sessionTranslator{
		session:      s,
		SourceScroll: ui.NewScrollState(),
		Source:       newTextDocument(source),
		Translations: translations,
	}
	s.translator.segmentEdit.translator = s.translator
	// The composer comes back the way the author left it.
	s.draftSignal().Set(payload.ComposerDraft)
	s.initEditorCursor()
	s.translator.RebuildTranslationPlan()
	if len(s.Payload.Chapters) == 0 && s.Payload.Manuscript != "" {
		s.Payload.Chapters = models.ScanChapters(body.String())
	}
	return s
}

func (s *Session) draftSignal() *ui.Signal[string] {
	return &s.Draft
}

func (s *Session) draftText() string {
	return s.draftSignal().Peek()
}

func (s *Session) setDraft(text string) {
	s.draftSignal().Set(text)
}

func (s *Session) streamSignal() *ui.Signal[uint64] {
	return &s.streamRev
}

func (s *Session) bumpStreamRev(a sessionSignalHost) {
	sig := s.streamSignal()
	if a == nil {
		sig.Set(sig.Peek() + 1)
		return
	}
	a.bumpSignal(sig)
}

func (s *Session) reasoningStreamSignal() *ui.Signal[uint64] {
	return &s.reasoningStreamRev
}

func (s *Session) bumpReasoningStreamRev(a sessionSignalHost) {
	sig := s.reasoningStreamSignal()
	if a == nil {
		sig.Set(sig.Peek() + 1)
		return
	}
	a.bumpSignal(sig)
}

// Sync runs each frame: an edit to the manuscript or to the translation source
// schedules the one autosave that writes both.
func (s *Session) Sync(a sessionPersistenceHost) {
	s.flushStreamBuffers()
	// The draft is part of the payload, so a half-typed instruction survives closing
	// the book or the app. ComposerDraft is updated on every change and restored when
	// the session opens.
	if draft := s.draftText(); draft != s.Payload.ComposerDraft {
		s.Payload.ComposerDraft = draft
		s.scheduleSave(a)
	}
	bodyDirty := s.Body != nil && s.Body.Modified() && s.Body.Version() != s.scheduledBodyVersion
	sourceDirty := s.translator.Source != nil && s.translator.Source.Modified() &&
		s.translator.Source.Version() != s.scheduledSourceVersion
	if bodyDirty || sourceDirty {
		s.scheduleSave(a)
	}
	if s.Body != nil && s.Body.Modified() {
		version := s.Body.Version()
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
					Text:      s.Body.String(),
					Timestamp: s.draftJournalAt.UnixMilli(),
				}},
				UpdatedAt: s.draftJournalAt.UnixMilli(),
			}
			s.queueDraftJournal(a.Workspace(), journal)
		}
	}
}

// queueDraftJournal keeps at most one waiting snapshot. A slow save or
// encryption can otherwise leave a row of goroutines each holding a full
// manuscript window while waiting for writeMu.
func (s *Session) queueDraftJournal(ws *workspace.Service, journal models.IncrementalDraftJournal) {
	s.draftJournalWriter.Enqueue(
		journal,
		func(_, next models.IncrementalDraftJournal) models.IncrementalDraftJournal { return next },
		func(seq uint64, journal models.IncrementalDraftJournal) {
			s.writeMu.Lock()
			if s.draftJournalWriter.IsCurrent(seq) {
				_ = ws.SaveDraftJournal(journal)
			}
			s.writeMu.Unlock()
		},
	)
}

// clearPendingDraftJournal drops a snapshot queued behind a full save. The
// save is about to clear the journal on disk, so writing this snapshot later
// would only recreate a stale file.
func (s *Session) clearPendingDraftJournal() {
	s.draftJournalWriter.CancelPending()
}

// autosaveDelay is how long an edit waits before the autosave runs. It is a variable
// so a test can observe the two-second debounce without sleeping through it.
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

func (s *Session) scheduleSave(a sessionPersistenceHost) {
	if s.saveTimer != nil {
		s.saveTimer.Stop()
	}
	if s.Body != nil {
		s.scheduledBodyVersion = s.Body.Version()
	}
	if s.translator.Source != nil {
		s.scheduledSourceVersion = s.translator.Source.Version()
	}
	s.saveTimer = time.AfterFunc(autosaveDelay, func() {
		a.Update(func() {
			// The encryption and the disk writes run off the UI thread; the
			// frame keeps drawing while they do. Save status updates flow
			// reactively through saveStatusRev and invalidateSidebar in applySave.
			s.SaveAsync(a)
		})
	})
}

// SaveNow writes the manuscript and chat to disk. It blocks the caller until the
// files are written, which is what an explicit save, a route change and a
// close all need; the autosave timer uses SaveAsync instead.
func (s *Session) SaveNow(a sessionPersistenceHost) {
	if s == nil {
		return
	}
	s.translator.flushTranslations(a)
	s.stopSaveTimer()
	s.savePending = false
	seq := s.saveSeq.Add(1)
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
		result = writeSave(a.Workspace(), snapshot)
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
// the document snapshots and the payload are captured here, the encryption and the disk
// writes run in a goroutine, and the result is applied back on the UI thread.
// A save that arrives while one is running is remembered and runs after it, so
// no edit is lost.
func (s *Session) SaveAsync(a sessionPersistenceHost) {
	if s == nil || s.BodyError != "" {
		s.SaveNow(a)
		return
	}
	if s.saving {
		s.savePending = true
		return
	}
	seq := s.saveSeq.Add(1)
	s.clearPendingDraftJournal()
	snapshot := s.takeSnapshot(true)
	s.saving = true
	go func() {
		s.writeMu.Lock()
		var result saveResult
		if seq == s.saveSeq.Load() {
			result = writeSave(a.Workspace(), snapshot)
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

// windowUTF16 is the UTF-16 length of the loaded manuscript window. The chapter
// list and continuation anchor read it while rendering, so it is cached per document
// version rather than recounted each time.
func (s *Session) windowUTF16() int {
	if s == nil || s.Body == nil {
		return 0
	}
	return s.Body.UTF16Len()
}

// utf16PrefixLength is the UTF-16 length of the first runes of text.
func utf16PrefixLength(text string, runes int) int {
	if runes <= 0 || text == "" {
		return 0
	}
	used, count := 0, 0
	for _, r := range text {
		if count >= runes {
			break
		}
		used += utf16.RuneLen(r)
		count++
	}
	return used
}

// runeOffsetForUTF16 converts a UTF-16 offset to a rune offset, flooring
// inside a surrogate pair.
func runeOffsetForUTF16(text string, units int) int {
	if units <= 0 {
		return 0
	}
	used, runes := 0, 0
	for _, r := range text {
		if used >= units {
			return runes
		}
		width := utf16.RuneLen(r)
		if used+width > units {
			return runes
		}
		used += width
		runes++
	}
	return runes
}
