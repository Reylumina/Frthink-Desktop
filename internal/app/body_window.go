package app

import (
	"fmt"
	"strings"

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

// manuscriptFromEditorSnapshot joins the unchanged prefix pages with an
// immutable editor snapshot. Callers can run it off the UI thread without
// racing edits or copying the editor window on the UI thread.
func manuscriptFromEditorSnapshot(st *store.Store, projectID string, snapshot editor.Snapshot, window *BodyWindow) (string, error) {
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
	window := s.BodyWindow
	index := window.StartPage - 1
	page, exists, err := a.store.LoadBodyPage(s.Project.ID, index)
	if err != nil || !exists {
		if err != nil {
			a.Error("读取更早的正文页失败：" + err.Error())
		} else {
			a.Toast("更早的正文页不存在")
		}
		return
	}
	prefixCharacters := len([]rune(page))
	if !window.pageLengthMatches(index, utf16Length(page)) ||
		prefixCharacters > window.PrefixCharacterCount || utf16Length(page) > window.StartUTF16 {
		a.Toast("正文页字符数与元信息不一致")
		return
	}
	window.StartPage--
	window.StartUTF16 -= utf16Length(page)
	window.PrefixCharacterCount -= prefixCharacters
	// Reset is a structural replacement: it clears the undo stack so Ctrl+Z
	// cannot shrink the buffer while the window metadata still claims the
	// earlier pages are loaded. SaveNow persists the wider window at once.
	s.Editor.Reset(page + s.Editor.String())
	s.lineStylesSet = false
	s.SaveNow(a)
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
	window := s.BodyWindow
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
		prefixCharacters += len([]rune(page))
		prefixUnits += pageUnits
	}
	if prefixUnits != window.StartUTF16 || prefixCharacters != window.PrefixCharacterCount {
		a.Toast("正文页字符数与元信息不一致")
		return
	}
	window.StartPage = 0
	window.StartUTF16 = 0
	window.PrefixCharacterCount = 0
	s.Editor.Reset(prefix.String() + s.Editor.String())
	s.lineStylesSet = false
	s.SaveNow(a)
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
