package app

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui/editor"

	"frthink/internal/core/store"
)

// BodyWindow is the tail slice of a large manuscript held by the editor.
// Pages before StartPage stay on disk and are joined only when a caller needs
// the whole text.
type BodyWindow struct {
	StartPage            int
	StartUTF16           int
	PrefixCharacterCount int
	TotalUTF16           int
	TotalCharacterCount  int
	PageStarts           []int
	PageSize             int
}

func (s *Session) bodyError() (title, msg string) {
	if s == nil {
		return "", ""
	}
	switch {
	case s.BodyError != "":
		return "正文分页异常", s.BodyError
	case s.BodyWriteError != "":
		return "正文保存异常", s.BodyWriteError
	case s.bodyExpandError != "":
		return "正文载入失败", s.bodyExpandError
	default:
		return "", ""
	}
}

// HasBodyWindow reports whether the editor holds only the tail.
func (s *Session) HasBodyWindow() bool {
	return s != nil && s.BodyWindow != nil
}

// FullManuscript joins the unchanged prefix pages with the live editor tail.
func (s *Session) FullManuscript(a *App) (string, error) {
	if s == nil {
		return "", nil
	}
	return joinManuscriptPrefix(a.store, s.Project.ID, s.BodyWindow, s.Editor.String())
}

// snapshotManuscript joins the unchanged prefix pages with an immutable editor
// snapshot. Callers can run it off the UI thread without racing edits.
func snapshotManuscript(st *store.Store, projectID string, snapshot editor.Snapshot, window *BodyWindow) (string, error) {
	return joinManuscriptPrefix(st, projectID, window, snapshot.String())
}

func joinManuscriptPrefix(st *store.Store, projectID string, window *BodyWindow, tail string) (string, error) {
	if window == nil {
		return tail, nil
	}
	prefix, err := st.LoadBodyRange(projectID, 0, window.StartPage)
	if err != nil {
		return "", err
	}
	if utf16Length(prefix) != window.StartUTF16 {
		return "", fmt.Errorf("正文分页与窗口元信息不一致")
	}
	return prefix + tail, nil
}

// manuscriptOffset is the UTF-16 position of the editor's first character in
// the full manuscript.
func (s *Session) manuscriptOffset() int {
	if s == nil || s.BodyWindow == nil {
		return 0
	}
	return s.BodyWindow.StartUTF16
}

// LoadEarlierPage prepends the page immediately before the editor window.
func (s *Session) LoadEarlierPage(a *App) {
	if s == nil || s.BodyWindow == nil || s.BodyWindow.StartPage <= 0 {
		return
	}
	s.expandBodyTo(a, s.BodyWindow.StartPage-1)
}

// LoadAllEarlierPages prepends every remaining page before the editor window
// so the author can view and edit the entire manuscript at once.
func (s *Session) LoadAllEarlierPages(a *App) {
	s.expandBodyTo(a, 0)
}

func (s *Session) expandBodyTo(a *App, targetStartPage int) {
	if s == nil || s.BodyWindow == nil {
		return
	}
	targetStartPage = max(targetStartPage, 0)
	if s.BodyWindow.StartPage <= targetStartPage {
		return
	}
	if s.BodyError != "" {
		msg := "正文分页读取失败，已停止展开以免覆盖原稿：" + s.BodyError
		s.bodyExpandError = msg
		a.Error(msg)
		a.Invalidate()
		return
	}
	if s.bodyExpandRunning {
		return
	}
	s.bodyExpandError = ""
	s.bodyExpandNotice = ""
	window := s.BodyWindow
	if a.window == nil {
		result := loadPrefixPages(a.store, s.Project.ID, *window, targetStartPage, s.Editor.Snapshot())
		if s.reportBodyExpansionProblem(a, result) {
			return
		}
		s.applyBodyExpansion(a, result.bodyExpansion)
		return
	}
	windowCopy := cloneBodyWindow(window)
	projectID := s.Project.ID
	editorVersion := s.Editor.Version()
	tail := s.Editor.Snapshot()
	st := a.store
	s.bodyExpandRunning = true
	s.bodyExpandRun++
	run := s.bodyExpandRun
	a.Invalidate()
	go func() {
		result := loadPrefixPages(st, projectID, windowCopy, targetStartPage, tail)
		a.runOnUI(func() {
			s.finishAsyncBodyExpansion(a, run, windowCopy.StartPage, editorVersion, result)
		})
	}()
}

func cloneBodyWindow(window *BodyWindow) BodyWindow {
	cloned := *window
	cloned.PageStarts = slices.Clone(window.PageStarts)
	return cloned
}

func (s *Session) reportBodyExpansionProblem(a *App, result bodyExpansionResult) bool {
	switch {
	case result.errMsg != "":
		s.bodyExpandError = result.errMsg
		a.Error(result.errMsg)
		a.Invalidate()
		return true
	case result.toast != "":
		s.bodyExpandNotice = result.toast
		a.Toast(result.toast)
		a.Invalidate()
		return true
	default:
		return false
	}
}

func (s *Session) finishAsyncBodyExpansion(a *App, run, startPage int, editorVersion uint64, result bodyExpansionResult) {
	if run != s.bodyExpandRun || a.session != s {
		return
	}
	s.bodyExpandRunning = false
	a.Invalidate()
	if s.reportBodyExpansionProblem(a, result) {
		return
	}
	if s.BodyWindow == nil || s.BodyWindow.StartPage != startPage ||
		s.Editor.Version() != editorVersion {
		s.bodyExpandNotice = "正文已变更，已取消本次载入"
		a.Toast(s.bodyExpandNotice)
		return
	}
	s.applyBodyExpansion(a, result.bodyExpansion)
}

type bodyExpansion struct {
	text        string
	startPage   int
	startUTF16  int
	prefixChars int
	prefixBytes int
}

type bodyExpansionResult struct {
	bodyExpansion
	errMsg string
	toast  string
}

// loadPrefixPages reads pages [targetStartPage, window.StartPage), validates
// every page against the saved page directory, and joins them with the tail
// snapshot. Shared by single-page and full-book expansion.
func loadPrefixPages(st *store.Store, projectID string, window BodyWindow, targetStartPage int, tail editor.Snapshot) bodyExpansionResult {
	var result bodyExpansionResult
	var prefix strings.Builder
	prefixChars, prefixUnits := 0, 0
	for index := targetStartPage; index < window.StartPage; index++ {
		page, exists, err := st.LoadBodyPage(projectID, index)
		if err != nil {
			if targetStartPage == 0 {
				result.errMsg = "读取完整正文失败：" + err.Error()
			} else {
				result.errMsg = "读取更早的正文页失败：" + err.Error()
			}
			return result
		}
		if !exists {
			result.toast = "更早的正文页不存在"
			return result
		}
		pageUnits := utf16Length(page)
		if !window.pageLengthMatches(index, pageUnits) {
			result.toast = "正文页字符数与元信息不一致"
			return result
		}
		prefix.WriteString(page)
		prefixChars += utf8.RuneCountInString(page)
		prefixUnits += pageUnits
	}
	if prefixChars > window.PrefixCharacterCount || prefixUnits > window.StartUTF16 {
		result.toast = "正文页字符数与元信息不一致"
		return result
	}
	if targetStartPage == 0 && (prefixUnits != window.StartUTF16 || prefixChars != window.PrefixCharacterCount) {
		result.toast = "正文页字符数与元信息不一致"
		return result
	}
	prefixText := prefix.String()
	result.bodyExpansion = bodyExpansion{
		text:        prefixText + tail.String(),
		startPage:   targetStartPage,
		startUTF16:  window.StartUTF16 - prefixUnits,
		prefixChars: window.PrefixCharacterCount - prefixChars,
		prefixBytes: len(prefixText),
	}
	return result
}

// applyBodyExpansion installs the widened window on the UI thread, invalidates
// every cache derived from StartPage, and preserves the author's position in
// the text (shifted by the prepended bytes) unless a chapter jump is pending.
func (s *Session) applyBodyExpansion(a *App, expansion bodyExpansion) {
	loadedPages := s.BodyWindow.StartPage - expansion.startPage
	var sel editor.Selection
	hasState := s.EditorState != nil
	if hasState {
		sel = s.EditorState.Selection()
	}

	s.BodyWindow.StartPage = expansion.startPage
	s.BodyWindow.StartUTF16 = expansion.startUTF16
	s.BodyWindow.PrefixCharacterCount = expansion.prefixChars

	// Any change to StartPage invalidates cached prefix indexes and anchors.
	s.readerPrefixReady = false
	s.readerWindowShifted = true
	s.anchorMarkComputed = false
	s.chapterVersion = 0
	s.lineStylesSet = false
	s.bodyDirty = true
	s.bodyExpandError = ""

	s.Editor.Reset(expansion.text)
	if hasState {
		newAnchor := min(max(sel.Anchor+expansion.prefixBytes, 0), len(expansion.text))
		newHead := min(max(sel.Head+expansion.prefixBytes, 0), len(expansion.text))
		s.EditorState.Select(newAnchor, newHead)
	}
	s.Sync(a)

	switch {
	case expansion.startPage == 0:
		s.bodyExpandNotice = "已载入全部正文"
	case loadedPages > 0:
		s.bodyExpandNotice = fmt.Sprintf("已载入更早 %d 页", loadedPages)
	default:
		s.bodyExpandNotice = ""
	}
	if s.bodyExpandNotice != "" {
		a.Toast(s.bodyExpandNotice)
	}
	a.Invalidate()
}

// pageLengthMatches verifies an earlier page against the saved page directory.
// Exact when PageStarts is present; legacy windows without it allow a page to
// end one UTF-16 unit early when a surrogate pair crossed the boundary.
func (w *BodyWindow) pageLengthMatches(index, units int) bool {
	if w == nil || index < 0 || index >= w.StartPage {
		return false
	}
	if index+1 < len(w.PageStarts) {
		return units == w.PageStarts[index+1]-w.PageStarts[index]
	}
	pageSize := w.PageSize
	if pageSize <= 0 {
		pageSize = store.BodyPageSize
	}
	if index == w.StartPage-1 {
		start := index * pageSize
		if index < len(w.PageStarts) {
			start = w.PageStarts[index]
		}
		return units == w.StartUTF16-start
	}
	return units == pageSize || units == pageSize-1
}
