package workspace

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"unicode/utf8"

	"frthink/internal/core/models"
	"frthink/internal/core/store"
)

// BookOpenResult holds everything a book open prepares from storage, keeping
// reads and one-time legacy paged-body migration together off the UI thread.
type BookOpenResult struct {
	Project        models.Project
	Payload        models.ProjectPayload
	Window         *BodyWindow
	BodyError      string
	Source         string
	SourceErr      error
	Translations   []models.TranslationSegment
	TranslationErr error
	DraftRecovered bool
	DraftSkipped   bool
	Failed         error
}

// CheckPayloadPresent fails when a project directory has no payload.json.
func (s *Service) CheckPayloadPresent(projectID string) error {
	exists, err := s.HasPayload(projectID)
	if err != nil {
		return fmt.Errorf("打开书项目失败：%w", err)
	}
	if !exists {
		return fmt.Errorf("打开书项目失败：payload.json 不存在")
	}
	return nil
}

// OpenBook runs the blocking storage half of opening a project: payload check
// and load, paged body window open (with one-time legacy migration), draft
// journal recovery, source/translation reads, and body normalization.
func (s *Service) OpenBook(project models.Project) BookOpenResult {
	result := BookOpenResult{Project: project}
	// A project is created together with its payload, so a missing file means the
	// directory lost it. Opening it as an empty book would let the next save
	// overwrite what is left, so the open stops here and reports that payload.json
	// is missing.
	if err := s.CheckPayloadPresent(project.ID); err != nil {
		result.Failed = err
		return result
	}
	payload, err := s.LoadPayload(project.ID)
	if err != nil {
		result.Failed = fmt.Errorf("打开书项目失败：%w", err)
		return result
	}
	if payload.ChatRef != nil && payload.ChatRef.Migrated && len(payload.Messages) == 0 {
		messages, chatErr := s.store.LoadChatShards(project.ID, *payload.ChatRef)
		if chatErr != nil {
			result.Failed = fmt.Errorf("打开书项目失败：%w", chatErr)
			return result
		}
		payload.Messages = messages
	}
	result.Payload = payload
	result.Window, result.BodyError = openBodyWindow(s, project, &result.Payload)
	recoverDraftJournal(s, project, &result)
	result.Source, result.SourceErr = s.LoadSource(project.ID)
	result.Translations, result.TranslationErr = s.LoadTranslations(project.ID)
	if result.BodyError == "" {
		normalizeLoadedProjectBody(&result.Payload, result.Window)
	}
	return result
}

func recoverDraftJournal(s *Service, project models.Project, result *BookOpenResult) {
	journal, err := s.LoadDraftJournal(project.ID)
	if err != nil || len(journal.Deltas) == 0 || journal.BaseVersion != project.Revision {
		return
	}
	last := journal.Deltas[len(journal.Deltas)-1]
	switch {
	case result.Window == nil:
		result.Payload.Manuscript = last.Text
		result.DraftRecovered = true
	case last.Start == result.Window.StartUTF16:
		result.Payload.Manuscript = last.Text
		result.DraftRecovered = true
	case last.Start >= 0 && last.Start < result.Window.StartUTF16 &&
		models.UTF16Length(last.Text) == result.Window.TotalUTF16-last.Start:
		// The draft was written after the author expanded earlier pages;
		// trim its extra prefix back to the default tail window.
		result.Payload.Manuscript = UTF16Suffix(last.Text, result.Window.StartUTF16-last.Start)
		result.DraftRecovered = true
	default:
		result.DraftSkipped = true
	}
}

// openBodyWindow loads the paged tail of a book and returns the window the writer
// scrolls through. Inline books open without pages; missing metadata over existing
// pages or a tail that disagrees with its metadata returns an error and blocks saves.
func openBodyWindow(ws *Service, project models.Project, payload *models.ProjectPayload) (*BodyWindow, string) {
	meta, message := loadOpenBodyMeta(ws, project.ID)
	if meta == nil || message != "" {
		return nil, message
	}
	if meta.PageCount <= 0 {
		return nil, ""
	}
	meta, message = normalizeOpenBodyMeta(ws, project.ID, payload, meta)
	if message != "" {
		return nil, message
	}
	window, tail, message := loadTailWindow(ws, project, meta)
	if tail != "" {
		payload.Manuscript = tail
	}
	if window == nil && payload.Manuscript == "" {
		message = fillInlineBodyFallback(ws, project.ID, payload, message)
	}
	return window, message
}

func loadOpenBodyMeta(ws *Service, projectID string) (*store.BodyMeta, string) {
	meta, err := ws.LoadBodyMeta(projectID)
	if err != nil {
		return nil, "正文分页信息读取失败：" + err.Error()
	}
	if meta != nil {
		return meta, ""
	}
	if ws.HasBodyPages(projectID) {
		return nil, "正文页文件存在，但分页元信息缺失"
	}
	return nil, ""
}

func normalizeOpenBodyMeta(
	ws *Service,
	projectID string,
	payload *models.ProjectPayload,
	meta *store.BodyMeta,
) (*store.BodyMeta, string) {
	if !BodyInline(meta.PageCount) && meta.ParagraphFormat < models.BodyParagraphFormat {
		migrated, migrateErr := migrateLegacyPagedBody(ws, projectID, payload, meta)
		if migrateErr != "" {
			return nil, migrateErr
		}
		meta = migrated
	}
	if len(payload.Chapters) == 0 {
		payload.Chapters = slices.Clone(meta.Chapters)
	}
	return meta, ""
}

func fillInlineBodyFallback(
	ws *Service,
	projectID string,
	payload *models.ProjectPayload,
	message string,
) string {
	body, exists, bodyErr := ws.LoadBody(projectID)
	if bodyErr != nil {
		return "正文分页读取失败：" + bodyErr.Error()
	}
	if exists {
		payload.Manuscript = body
	}
	return message
}

// migrateLegacyPagedBody rewrites a paged book whose pages still use blank-line
// paragraphs, so the tail window, prefix pages and stored offsets all describe
// the same text before the editor opens.
func migrateLegacyPagedBody(ws *Service, projectID string, payload *models.ProjectPayload, meta *store.BodyMeta) (*store.BodyMeta, string) {
	full, exists, err := ws.LoadBody(projectID)
	if err != nil {
		return nil, "正文分页读取失败：" + err.Error()
	}
	if !exists {
		return nil, "正文分页文件缺失"
	}
	if len(payload.Chapters) == 0 {
		payload.Chapters = slices.Clone(meta.Chapters)
	}
	payload.Manuscript = full
	payload.NormalizeBodyText(0)

	chapters := payload.Chapters
	if len(chapters) == 0 {
		chapters = models.ScanChapters(payload.Manuscript)
	}
	updated, err := ws.SaveBodyWindow(projectID, payload.Manuscript, 0, 0, 0, chapters)
	if err != nil {
		return nil, "正文分页规范化失败：" + err.Error()
	}
	payload.Manuscript = ""
	payload.Chapters = updated.Chapters
	return updated, ""
}

// loadTailWindow reads and validates the last two pages a paged book opens on.
func loadTailWindow(ws *Service, project models.Project, meta *store.BodyMeta) (*BodyWindow, string, string) {
	if BodyInline(meta.PageCount) {
		return nil, "", ""
	}
	startPage := meta.PageCount - 2
	start := startPage * meta.PageSize
	if startPage < len(meta.PageStarts) {
		start = meta.PageStarts[startPage]
	}
	tail, err := ws.LoadBodyRange(project.ID, startPage, meta.PageCount)
	switch {
	case err != nil:
		return nil, "", "正文尾页读取失败：" + err.Error()
	case start+models.UTF16Length(tail) != meta.UTF16Length:
		return nil, "", "正文尾页长度与元信息不一致"
	}
	prefix := meta.CharacterCount - utf8.RuneCountInString(tail)
	if prefix < 0 {
		return nil, "", "正文页字符数与元信息不一致"
	}
	window := &BodyWindow{
		StartPage: startPage, StartUTF16: start, PrefixCharacterCount: prefix,
		TotalUTF16: meta.UTF16Length, TotalCharacterCount: meta.CharacterCount,
		PageStarts: slices.Clone(meta.PageStarts), PageSize: meta.PageSize,
	}
	return window, tail, ""
}

// normalizeLoadedProjectBody applies the single-newline convention to the
// loaded body and keeps the paged window totals aligned with it.
func normalizeLoadedProjectBody(payload *models.ProjectPayload, window *BodyWindow) {
	base := 0
	if window != nil {
		base = window.StartUTF16
	}
	body := payload.NormalizeBodyText(base)
	if window != nil {
		window.TotalUTF16 = base + body.UTF16Len()
		window.TotalCharacterCount = window.PrefixCharacterCount + body.RuneLen()
	}
}

// BookSaveInput is the pure storage input for one book save transaction.
type BookSaveInput struct {
	Project       models.Project
	ProjectID     string
	Payload       models.ProjectPayload
	BodyText      string
	Window        *BodyWindow
	SourceText    string
	HasSource     bool
	BodyDirty     bool
	BodyVersion   uint64
	SourceVersion uint64
}

// BookSaveResult reports what SaveBook wrote to storage and any per-file errors.
type BookSaveResult struct {
	Project       models.Project
	Touched       bool
	Paged         bool
	Inline        string
	Chapters      []models.Chapter
	Characters    int
	UTF16         int
	PageStarts    []int
	PageSize      int
	BodySaved     bool
	WroteSource   bool
	BodyVersion   uint64
	SourceVersion uint64
	SourceErr     error
	BodyErr       error
	PayloadErr    error
	TouchErr      error
}

// SaveBook performs the zero-UI storage writes for one book save snapshot.
func (s *Service) SaveBook(in BookSaveInput) BookSaveResult {
	saved := BookSaveResult{
		BodyVersion:   in.BodyVersion,
		SourceVersion: in.SourceVersion,
	}
	if in.HasSource {
		if err := s.SaveSource(in.ProjectID, in.SourceText); err != nil {
			saved.SourceErr = err
		} else {
			saved.WroteSource = true
		}
	}
	if !saveBookBody(s, &in, &saved) {
		return saved
	}
	if err := saveBookChat(s, &in); err != nil {
		saved.PayloadErr = err
		return saved
	}
	if err := s.SavePayload(in.ProjectID, in.Payload); err != nil {
		saved.PayloadErr = err
		return saved
	}
	_ = s.ClearDraftJournal(in.ProjectID)
	count, units := saved.Characters, saved.UTF16
	project := in.Project
	project.BodyCharacterCount = &count
	project.BodyUTF16Length = &units
	touched, err := s.TouchProject(project)
	if err != nil {
		saved.TouchErr = err
	} else {
		saved.Project = touched
		saved.Touched = true
	}
	return saved
}

func saveBookBody(s *Service, in *BookSaveInput, saved *BookSaveResult) bool {
	if in.BodyDirty {
		return saveDirtyBookBody(s, in, saved)
	}
	if in.Window != nil {
		saveWindowedBookBody(in, saved)
		return true
	}
	saveInlineBookBody(in, saved)
	return true
}

func saveDirtyBookBody(s *Service, in *BookSaveInput, saved *BookSaveResult) bool {
	startPage, startUTF16, prefixChars := 0, 0, 0
	if in.Window != nil {
		startPage = in.Window.StartPage
		startUTF16 = in.Window.StartUTF16
		prefixChars = in.Window.PrefixCharacterCount
	}
	meta, err := s.SaveBodyWindow(
		in.ProjectID, in.BodyText, startPage, startUTF16,
		prefixChars, models.ScanChapters(in.BodyText),
	)
	if err != nil {
		saved.BodyErr = err
		return false
	}
	if meta == nil {
		saved.BodyErr = fmt.Errorf("元信息缺失")
		return false
	}
	saved.BodySaved = true
	saved.Chapters = meta.Chapters
	saved.Characters = meta.CharacterCount
	saved.UTF16 = meta.UTF16Length
	saved.PageStarts = meta.PageStarts
	saved.PageSize = meta.PageSize
	in.Payload.Chapters = meta.Chapters
	if !BodyInline(meta.PageCount) || startPage > 0 {
		in.Payload.Manuscript = ""
		saved.Paged = true
	} else {
		in.Payload.Manuscript = in.BodyText
		saved.Inline = in.BodyText
	}
	return true
}

// saveWindowedBookBody keeps the paged book's inline manuscript empty: the
// window is only the editor's in-memory tail, while pages own the full text.
func saveWindowedBookBody(in *BookSaveInput, saved *BookSaveResult) {
	in.Payload.Manuscript = ""
	saved.Characters = in.Window.TotalCharacterCount
	saved.UTF16 = in.Window.TotalUTF16
	saved.PageStarts = in.Window.PageStarts
	saved.PageSize = in.Window.PageSize
	saved.Paged = true
}

func saveInlineBookBody(in *BookSaveInput, saved *BookSaveResult) {
	saved.Inline = in.Payload.Manuscript
	saved.Characters = utf8.RuneCountInString(in.Payload.Manuscript)
	saved.UTF16 = models.UTF16Length(in.Payload.Manuscript)
	if in.Payload.Manuscript == "" && in.Project.BodyCharacterCount != nil {
		saved.Characters = *in.Project.BodyCharacterCount
		if in.Project.BodyUTF16Length != nil {
			saved.UTF16 = *in.Project.BodyUTF16Length
		}
	}
}

// UTF16Suffix returns the suffix of text starting at the given UTF-16 offset,
// flooring inside a surrogate pair so the returned string stays valid UTF-8.
func UTF16Suffix(text string, offset int) string {
	if offset <= 0 || text == "" {
		return text
	}
	cut := byteOffsetForUTF16(text, offset)
	if cut >= len(text) {
		return ""
	}
	return text[cut:]
}

func saveBookChat(s *Service, in *BookSaveInput) error {
	if len(in.Payload.Messages) > models.ChatInlineThreshold {
		ref, err := s.store.SaveChatShards(in.ProjectID, in.Payload.Messages, models.DefaultChatShardSize)
		if err != nil {
			return err
		}
		ref.DeletedMessages = len(in.Payload.DeletedChatMessageIDs)
		if in.Payload.ComposerDraft != "" {
			sum := sha256.Sum256([]byte(in.Payload.ComposerDraft))
			ref.DraftHash = hex.EncodeToString(sum[:])
		}
		in.Payload.ChatRef = &ref
		// Clear only our copy's slice header so the caller's in-memory slice is untouched.
		in.Payload.Messages = nil
		return nil
	}
	// Preserve existing shards when saving an unhydrated sharded payload.
	if in.Payload.ChatRef != nil && in.Payload.ChatRef.Migrated && len(in.Payload.Messages) == 0 {
		return nil
	}
	hadChatRef := in.Payload.ChatRef != nil
	in.Payload.ChatRef = nil
	if hadChatRef || s.store.HasChatShards(in.ProjectID) {
		return s.store.ClearChatShards(in.ProjectID)
	}
	return nil
}
