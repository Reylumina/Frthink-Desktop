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

// HasBodyWindow reports whether the editor holds only the tail.
func (s *Session) HasBodyWindow() bool {
	return s != nil && s.BodyWindow != nil
}

// FullManuscript joins the unchanged prefix pages with the live editor tail.
func (s *Session) FullManuscript(a *App) (string, error) {
	if s == nil {
		return "", nil
	}
	if s.BodyWindow == nil {
		return s.Editor.String(), nil
	}
	prefix, err := a.store.LoadBodyRange(s.Project.ID, 0, s.BodyWindow.StartPage)
	if err != nil {
		return "", err
	}
	if utf16Length(prefix) != s.BodyWindow.StartUTF16 {
		return "", fmt.Errorf("正文分页与窗口元信息不一致")
	}
	return prefix + s.Editor.String(), nil
}

// snapshotManuscript joins the unchanged prefix pages with an
// immutable editor snapshot. Callers can run it off the UI thread without
// racing edits or copying the editor window on the UI thread.
func snapshotManuscript(st *store.Store, projectID string, snapshot editor.Snapshot, window *BodyWindow) (string, error) {
	tail := snapshot.String()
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

// LoadEarlierPage prepends the page before the editor window. The rest of
// the window and the cursor content stay unchanged, so the next save still
// rewrites only the suffix from the new start page.
func (s *Session) LoadEarlierPage(a *App) {
	if s.BodyWindow == nil || s.BodyWindow.StartPage <= 0 {
		return
	}
	if s.BodyError != "" {
		a.Error("正文分页读取失败，已停止展开以免覆盖原稿：" + s.BodyError)
		return
	}
	if s.bodyExpandRunning {
		return
	}
	window := s.BodyWindow
	index := window.StartPage - 1
	if a.window == nil {
		page, exists, err := a.store.LoadBodyPage(s.Project.ID, index)
		if err != nil || !exists {
			if err != nil {
				a.Error("读取更早的正文页失败：" + err.Error())
			} else {
				a.Toast("更早的正文页不存在")
			}
			return
		}
		prefixCharacters := utf8.RuneCountInString(page)
		units := utf16Length(page)
		if !window.pageLengthMatches(index, units) ||
			prefixCharacters > window.PrefixCharacterCount || units > window.StartUTF16 {
			a.Toast("正文页字符数与元信息不一致")
			return
		}
		s.applyBodyExpansion(a, bodyExpansion{
			text:        page + s.Editor.String(),
			startPage:   window.StartPage - 1,
			startUTF16:  window.StartUTF16 - units,
			prefixChars: window.PrefixCharacterCount - prefixCharacters,
		})
		return
	}
	windowCopy := *window
	windowCopy.PageStarts = slices.Clone(window.PageStarts)
	projectID := s.Project.ID
	editorVersion := s.Editor.Version()
	tail := s.Editor.Snapshot()
	st := a.store
	s.bodyExpandRunning = true
	s.bodyExpandRun++
	run := s.bodyExpandRun
	a.Invalidate()
	go func() {
		result := readEarlierPageExpansion(st, projectID, windowCopy, tail)
		a.runOnUI(func() {
			if run != s.bodyExpandRun || a.session != s {
				return
			}
			s.bodyExpandRunning = false
			a.Invalidate()
			if result.errMsg != "" {
				a.Error(result.errMsg)
				return
			}
			if result.toast != "" {
				a.Toast(result.toast)
				return
			}
			if s.BodyWindow == nil || s.BodyWindow.StartPage != windowCopy.StartPage ||
				s.Editor.Version() != editorVersion {
				return
			}
			s.applyBodyExpansion(a, result.bodyExpansion)
		})
	}()
}

// readEarlierPageExpansion reads and validates the page before the window and
// joins it with the immutable tail snapshot. It runs off the UI thread.
func readEarlierPageExpansion(st *store.Store, projectID string, window BodyWindow, tail editor.Snapshot) bodyExpansionResult {
	var result bodyExpansionResult
	index := window.StartPage - 1
	page, exists, err := st.LoadBodyPage(projectID, index)
	switch {
	case err != nil:
		result.errMsg = "读取更早的正文页失败：" + err.Error()
	case !exists:
		result.toast = "更早的正文页不存在"
	default:
		prefixCharacters := utf8.RuneCountInString(page)
		units := utf16Length(page)
		if !window.pageLengthMatches(index, units) ||
			prefixCharacters > window.PrefixCharacterCount || units > window.StartUTF16 {
			result.toast = "正文页字符数与元信息不一致"
			break
		}
		result.bodyExpansion = bodyExpansion{
			text:        page + tail.String(),
			startPage:   window.StartPage - 1,
			startUTF16:  window.StartUTF16 - units,
			prefixChars: window.PrefixCharacterCount - prefixCharacters,
		}
	}
	return result
}

type bodyExpansion struct {
	text        string
	startPage   int
	startUTF16  int
	prefixChars int
}

type bodyExpansionResult struct {
	bodyExpansion
	errMsg string
	toast  string
}

// applyBodyExpansion installs the widened window on the UI thread. Reset is a
// structural replacement: it clears the undo stack so Ctrl+Z cannot shrink
// the buffer while the window metadata still claims the earlier pages are
// loaded. The next save persists the wider window; expanding pages alone does
// not need to rewrite the manuscript to disk.
func (s *Session) applyBodyExpansion(a *App, expansion bodyExpansion) {
	s.BodyWindow.StartPage = expansion.startPage
	s.BodyWindow.StartUTF16 = expansion.startUTF16
	s.BodyWindow.PrefixCharacterCount = expansion.prefixChars
	s.Editor.Reset(expansion.text)
	s.bodyDirty = true
	s.lineStylesSet = false
	a.Invalidate()
}

// LoadAllEarlierPages prepends every remaining page before the editor window
// so the author can view and edit the entire manuscript at once.
func (s *Session) LoadAllEarlierPages(a *App) {
	if s.BodyWindow == nil || s.BodyWindow.StartPage <= 0 {
		return
	}
	if s.BodyError != "" {
		a.Error("正文分页读取失败，已停止展开以免覆盖原稿：" + s.BodyError)
		return
	}
	if s.bodyExpandRunning {
		return
	}
	window := s.BodyWindow
	if a.window == nil {
		var prefix strings.Builder
		prefixCharacters, prefixUnits := 0, 0
		for index := range window.StartPage {
			page, exists, err := a.store.LoadBodyPage(s.Project.ID, index)
			if err != nil {
				a.Error("读取完整正文失败：" + err.Error())
				return
			}
			if !exists {
				a.Toast("更早的正文页不存在")
				return
			}
			pageUnits := utf16Length(page)
			if !window.pageLengthMatches(index, pageUnits) {
				a.Toast("正文页字符数与元信息不一致")
				return
			}
			prefix.WriteString(page)
			prefixCharacters += utf8.RuneCountInString(page)
			prefixUnits += pageUnits
		}
		if prefixUnits != window.StartUTF16 || prefixCharacters != window.PrefixCharacterCount {
			a.Toast("正文页字符数与元信息不一致")
			return
		}
		s.applyBodyExpansion(a, bodyExpansion{text: prefix.String() + s.Editor.String()})
		return
	}
	windowCopy := *window
	windowCopy.PageStarts = slices.Clone(window.PageStarts)
	projectID := s.Project.ID
	editorVersion := s.Editor.Version()
	tail := s.Editor.Snapshot()
	st := a.store
	s.bodyExpandRunning = true
	s.bodyExpandRun++
	run := s.bodyExpandRun
	a.Invalidate()
	go func() {
		result := loadEarlierPages(st, projectID, windowCopy, tail)
		a.runOnUI(func() {
			if run != s.bodyExpandRun || a.session != s {
				return
			}
			s.bodyExpandRunning = false
			a.Invalidate()
			if result.errMsg != "" {
				a.Error(result.errMsg)
				return
			}
			if result.toast != "" {
				a.Toast(result.toast)
				return
			}
			if s.BodyWindow == nil || s.BodyWindow.StartPage != windowCopy.StartPage ||
				s.Editor.Version() != editorVersion {
				return
			}
			s.applyBodyExpansion(a, bodyExpansion{text: result.text})
		})
	}()
}

// loadEarlierPages reads every page before the window, validates
// the totals against the window metadata and joins them with the tail snapshot.
func loadEarlierPages(st *store.Store, projectID string, window BodyWindow, tail editor.Snapshot) bodyExpansionResult {
	var result bodyExpansionResult
	var prefix strings.Builder
	prefixCharacters, prefixUnits := 0, 0
	for index := range window.StartPage {
		page, exists, err := st.LoadBodyPage(projectID, index)
		if err != nil {
			result.errMsg = "读取完整正文失败：" + err.Error()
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
		prefixCharacters += utf8.RuneCountInString(page)
		prefixUnits += pageUnits
	}
	if prefixUnits != window.StartUTF16 || prefixCharacters != window.PrefixCharacterCount {
		result.toast = "正文页字符数与元信息不一致"
		return result
	}
	result.bodyExpansion = bodyExpansion{text: prefix.String() + tail.String()}
	return result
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
