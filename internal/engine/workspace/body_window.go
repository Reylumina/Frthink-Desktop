package workspace

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"frthink/internal/core/models"
)

// BodyWindow describes the tail slice of a paged manuscript held by the editor.
type BodyWindow struct {
	StartPage            int
	StartUTF16           int
	PrefixCharacterCount int
	TotalUTF16           int
	TotalCharacterCount  int
	PageStarts           []int
	PageSize             int
}

// Clone returns a copy of w with an independent PageStarts slice.
func (w *BodyWindow) Clone() BodyWindow {
	if w == nil {
		return BodyWindow{}
	}
	cloned := *w
	cloned.PageStarts = slices.Clone(w.PageStarts)
	return cloned
}

// PageLengthMatches verifies an earlier page against the saved page directory.
// Exact when PageStarts is present; legacy windows without it allow a page to
// end one UTF-16 unit early when a surrogate pair crossed the boundary.
func (w *BodyWindow) PageLengthMatches(index, units int) bool {
	if w == nil || index < 0 || index >= w.StartPage {
		return false
	}
	if index+1 < len(w.PageStarts) {
		return units == w.PageStarts[index+1]-w.PageStarts[index]
	}
	pageSize := w.PageSize
	if pageSize <= 0 {
		pageSize = BodyPageSize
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

// SnapshotManuscript joins unchanged prefix pages with an immutable tail string.
func SnapshotManuscript(ws *Service, projectID, visibleText string, window *BodyWindow) (string, error) {
	return JoinManuscriptPrefix(ws, projectID, window, visibleText)
}

// JoinManuscriptPrefix loads pages [0, window.StartPage) and prepends them to tail.
func JoinManuscriptPrefix(ws *Service, projectID string, window *BodyWindow, tail string) (string, error) {
	if window == nil {
		return tail, nil
	}
	prefix, err := ws.LoadBodyRange(projectID, 0, window.StartPage)
	if err != nil {
		return "", err
	}
	if models.UTF16Length(prefix) != window.StartUTF16 {
		return "", fmt.Errorf("正文分页与窗口元信息不一致")
	}
	return prefix + tail, nil
}

// BodyExpansion holds the expanded manuscript text and updated window bounds.
type BodyExpansion struct {
	Text        string
	StartPage   int
	StartUTF16  int
	PrefixChars int
	PrefixRunes int
}

// BodyExpansionResult captures the result of loading earlier body pages.
type BodyExpansionResult struct {
	BodyExpansion
	ErrMsg string
	Toast  string
}

func (s *Service) loadBodyPages(projectID string, start, end int) ([]string, error) {
	if s == nil || s.store == nil {
		return nil, fmt.Errorf("workspace store is not initialized")
	}
	return s.store.LoadBodyPages(projectID, start, end)
}

// ExpandBodyWindow reads pages [targetStartPage, window.StartPage), verifies
// their hashes, and joins them with tail.
func ExpandBodyWindow(ws *Service, projectID string, window BodyWindow, targetStartPage int, tail string) BodyExpansionResult {
	var result BodyExpansionResult
	if !ws.HasBodyPages(projectID) {
		meta, metaErr := ws.LoadBodyMeta(projectID)
		if metaErr != nil {
			result.ErrMsg = bodyWindowReadError(targetStartPage, metaErr)
			return result
		}
		if meta == nil {
			result.Toast = "更早的正文页不存在"
			return result
		}
	}
	pages, err := ws.loadBodyPages(projectID, targetStartPage, window.StartPage)
	if err != nil {
		result.ErrMsg = bodyWindowReadError(targetStartPage, err)
		return result
	}
	return buildBodyExpansion(window, targetStartPage, pages, tail)
}

func bodyWindowReadError(targetStartPage int, err error) string {
	if targetStartPage == 0 {
		return "读取完整正文失败：" + err.Error()
	}
	return "读取更早的正文页失败：" + err.Error()
}

func buildBodyExpansion(
	window BodyWindow,
	targetStartPage int,
	pages []string,
	tail string,
) BodyExpansionResult {
	var result BodyExpansionResult
	var prefix strings.Builder
	prefixChars, prefixUnits := 0, 0
	for offset, page := range pages {
		index := targetStartPage + offset
		pageUnits := models.UTF16Length(page)
		if !window.PageLengthMatches(index, pageUnits) {
			result.Toast = "正文页字符数与元信息不一致"
			return result
		}
		prefix.WriteString(page)
		prefixChars += utf8.RuneCountInString(page)
		prefixUnits += pageUnits
	}
	if prefixChars > window.PrefixCharacterCount || prefixUnits > window.StartUTF16 {
		result.Toast = "正文页字符数与元信息不一致"
		return result
	}
	if targetStartPage == 0 && (prefixUnits != window.StartUTF16 || prefixChars != window.PrefixCharacterCount) {
		result.Toast = "正文页字符数与元信息不一致"
		return result
	}
	prefixText := prefix.String()
	result.BodyExpansion = BodyExpansion{
		Text:        prefixText + tail,
		StartPage:   targetStartPage,
		StartUTF16:  window.StartUTF16 - prefixUnits,
		PrefixChars: window.PrefixCharacterCount - prefixChars,
		PrefixRunes: prefixChars,
	}
	return result
}
