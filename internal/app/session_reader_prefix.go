package app

import (
	"fmt"
	"strings"
	"unicode"

	"frthink/internal/core/store"
)

type readerPrefixIndex struct {
	refs       []readerParagraphRef
	pageStarts []int
	endsNL     bool
}

type lineSpanScanner struct {
	refs          []readerParagraphRef
	pageStarts    []int
	pageStart     int
	lineStart     int
	lineStartPage int
	lineEndPage   int
	hasContent    bool
	endsNL        bool
}

func newLineSpanScanner(pageCount int) *lineSpanScanner {
	return &lineSpanScanner{
		refs:       make([]readerParagraphRef, 0),
		pageStarts: make([]int, pageCount),
	}
}

// scanReaderPrefix reads the pages before the manuscript window once and records
// only paragraph offsets and page spans. The work touches only the store and
// its captures, so it can run off the UI thread.
func scanReaderPrefix(st *store.Store, projectID string, startPage int) (readerPrefixIndex, error) {
	scanner := newLineSpanScanner(startPage)
	for pageIndex := range startPage {
		page, exists, err := st.LoadBodyPage(projectID, pageIndex)
		if err != nil {
			return readerPrefixIndex{}, err
		}
		if !exists {
			return readerPrefixIndex{}, fmt.Errorf("正文第 %d 页缺失", pageIndex)
		}
		scanner.feed(pageIndex, page)
	}
	return scanner.finish(), nil
}

func (sc *lineSpanScanner) feed(pageIndex int, page string) {
	sc.pageStarts[pageIndex] = sc.pageStart
	offset := sc.pageStart
	for _, r := range page {
		width := 1
		if r > 0xFFFF {
			width = 2
		}
		if r == '\n' {
			sc.finishLine()
			offset += width
			sc.lineStart = offset
			sc.lineStartPage = pageIndex
			sc.lineEndPage = pageIndex
			continue
		}
		if !unicode.IsSpace(r) {
			sc.markContent(pageIndex)
		}
		offset += width
	}
	sc.pageStart = offset
	sc.endsNL = strings.HasSuffix(page, "\n")
}

func (sc *lineSpanScanner) markContent(pageIndex int) {
	if !sc.hasContent {
		sc.hasContent = true
		if sc.lineStart == sc.pageStart {
			sc.lineStartPage = pageIndex
		}
	}
	sc.lineEndPage = pageIndex
}

func (sc *lineSpanScanner) finishLine() {
	if sc.hasContent {
		sc.refs = append(sc.refs, readerParagraphRef{
			utf16: sc.lineStart, startPage: sc.lineStartPage, endPage: sc.lineEndPage,
		})
	}
	sc.hasContent = false
}

func (sc *lineSpanScanner) finish() readerPrefixIndex {
	sc.finishLine()
	return readerPrefixIndex{refs: sc.refs, pageStarts: sc.pageStarts, endsNL: sc.endsNL}
}

func (s *Session) clearReaderPrefix() {
	s.readerPrefixRefs = nil
	s.readerPrefixPages = nil
	s.readerPrefixEndsNL = false
	s.readerPrefixStartPage = 0
	s.readerPrefixReady = false
	s.clearReaderBoundary()
}

func (s *Session) clearReaderBoundary() {
	s.readerBoundaryMerged = false
	s.readerBoundaryText = nil
	s.readerMergedText = ""
	s.readerMergedValid = false
}

func (s *Session) discardReaderPrefix() {
	s.clearReaderPrefix()
	s.resetReaderPageCache()
}

func (s *Session) applyReaderPrefix(index readerPrefixIndex, startPage int) {
	s.readerPrefixRefs = index.refs
	s.readerPrefixPages = index.pageStarts
	s.readerPrefixEndsNL = index.endsNL
	s.readerPrefixStartPage = startPage
	s.readerPrefixReady = true
	s.clearReaderBoundary()
	s.resetReaderPageCache()
}

// buildReaderPrefixIndex is the synchronous fallback for headless sessions.
// Windowed sessions use startReaderPrefixLoad instead.
func (s *Session) buildReaderPrefixIndex() error {
	window := s.BodyWindow
	if window == nil || window.StartPage <= 0 {
		s.clearReaderPrefix()
		return nil
	}
	if s.readerStore == nil {
		return fmt.Errorf("读取正文分页失败：存储未初始化")
	}
	index, err := scanReaderPrefix(s.readerStore, s.Project.ID, window.StartPage)
	if err != nil {
		return err
	}
	s.applyReaderPrefix(index, window.StartPage)
	return nil
}

func (s *Session) startReaderPrefixLoad(a *App) {
	window := s.BodyWindow
	if window == nil || window.StartPage <= 0 || s.readerStore == nil {
		return
	}
	if s.readerPrefixLoading && s.readerPrefixLoadingFor == window.StartPage {
		return
	}
	startPage := window.StartPage
	projectID := s.Project.ID
	st := s.readerStore
	s.readerPrefixRun++
	run := s.readerPrefixRun
	s.readerPrefixLoading = true
	s.readerPrefixLoadingFor = startPage
	go func() {
		index, err := scanReaderPrefix(st, projectID, startPage)
		a.runOnUI(func() {
			if run != s.readerPrefixRun || a.session != s {
				return
			}
			s.finishReaderPrefixLoad(a, startPage, index, err)
		})
	}()
}

func (s *Session) finishReaderPrefixLoad(a *App, startPage int, index readerPrefixIndex, loadErr error) {
	s.readerPrefixLoading = false
	s.readerPrefixLoadingFor = 0
	if loadErr != nil {
		a.Toast("正文分页读取失败：" + loadErr.Error())
		s.discardReaderPrefix()
		a.Invalidate()
		return
	}
	s.applyReaderPrefix(index, startPage)
	if s.BodyWindow != nil && s.BodyWindow.StartPage == startPage && s.ReaderPrepared {
		s.shiftReaderWindowParagraphs()
		s.applyReaderBoundary()
		s.scrollReaderToReaderOffset(s.Payload.ReaderOffset)
		s.requestReaderSearch(a, 0)
	}
	a.Invalidate()
}

func (s *Session) shiftReaderWindowParagraphs() {
	if s.BodyWindow == nil || s.BodyWindow.StartPage <= 0 || !s.readerPrefixReady || s.readerWindowShifted {
		return
	}
	offset := s.BodyWindow.StartUTF16
	for i := range s.ReaderParagraphs {
		s.ReaderParagraphs[i].UTF16 += offset
	}
	s.readerWindowShifted = true
}

func (s *Session) applyReaderBoundary() {
	s.readerMergedText = ""
	s.readerMergedValid = false
	prefixActive := s.BodyWindow != nil && s.BodyWindow.StartPage > 0 && s.readerPrefixReady
	s.readerBoundaryMerged = prefixActive && len(s.readerPrefixRefs) > 0 && len(s.ReaderParagraphs) > 0 &&
		!s.readerPrefixEndsNL && !s.readerWindowStartsNL
}

func (s *Session) readerParagraphTextForRef(ref readerParagraphRef) (string, bool) {
	if !s.readerPrefixReady || s.BodyWindow == nil ||
		ref.startPage < 0 || ref.endPage < ref.startPage ||
		ref.endPage >= len(s.readerPrefixPages) {
		return "", false
	}
	if ref.startPage != ref.endPage {
		if text, ok := s.readerBoundaryText[ref]; ok {
			return text, true
		}
	}
	text, ok := s.readerPageCache().refText(ref, s.readerPrefixPages)
	if !ok {
		return "", false
	}
	if ref.startPage != ref.endPage {
		if s.readerBoundaryText == nil {
			s.readerBoundaryText = map[readerParagraphRef]string{}
		}
		s.readerBoundaryText[ref] = text
	}
	return text, true
}

func (s *Session) syncReaderPrefix(a *App) {
	window := s.BodyWindow
	if window == nil || window.StartPage <= 0 {
		s.clearReaderPrefix()
		return
	}
	startPage := window.StartPage
	if s.readerPrefixReady {
		if s.readerPrefixStartPage == startPage {
			return
		}
		s.discardReaderPrefix()
	}
	if a != nil && a.window != nil && s.readerStore != nil {
		s.startReaderPrefixLoad(a)
		return
	}
	if err := s.buildReaderPrefixIndex(); err != nil {
		if a != nil {
			a.Toast("正文分页读取失败：" + err.Error())
		}
		s.discardReaderPrefix()
	}
}
