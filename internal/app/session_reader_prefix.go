package app

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf16"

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
		width := utf16.RuneLen(r)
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

func (r *sessionReader) clearReaderPrefix() {
	r.readerPrefixRefs = nil
	r.readerPrefixPages = nil
	r.readerPrefixEndsNL = false
	r.readerPrefixStartPage = 0
	r.readerPrefixReady = false
	r.clearReaderBoundary()
}

func (r *sessionReader) clearReaderBoundary() {
	r.readerBoundaryMerged = false
	r.readerBoundaryText = nil
	r.readerMergedText = ""
	r.readerMergedValid = false
}

func (r *sessionReader) discardReaderPrefix() {
	r.clearReaderPrefix()
	r.resetReaderPageCache()
}

func (r *sessionReader) applyReaderPrefix(index readerPrefixIndex, startPage int) {
	r.readerPrefixRefs = index.refs
	r.readerPrefixPages = index.pageStarts
	r.readerPrefixEndsNL = index.endsNL
	r.readerPrefixStartPage = startPage
	r.readerPrefixReady = true
	r.clearReaderBoundary()
	r.resetReaderPageCache()
}

// buildReaderPrefixIndex is the synchronous fallback for headless sessions.
// Windowed sessions use startReaderPrefixLoad instead.
func (r *sessionReader) buildReaderPrefixIndex() error {
	window := r.session.BodyWindow
	if window == nil || window.StartPage <= 0 {
		r.clearReaderPrefix()
		return nil
	}
	if r.readerStore == nil {
		return fmt.Errorf("读取正文分页失败：存储未初始化")
	}
	index, err := scanReaderPrefix(r.readerStore, r.session.Project.ID, window.StartPage)
	if err != nil {
		return err
	}
	r.applyReaderPrefix(index, window.StartPage)
	return nil
}

func (r *sessionReader) startReaderPrefixLoad(a *App) {
	window := r.session.BodyWindow
	if window == nil || window.StartPage <= 0 || r.readerStore == nil {
		return
	}
	if r.readerPrefixLoading && r.readerPrefixLoadingFor == window.StartPage {
		return
	}
	startPage := window.StartPage
	projectID := r.session.Project.ID
	st := r.readerStore
	r.readerPrefixRun++
	run := r.readerPrefixRun
	r.readerPrefixLoading = true
	r.readerPrefixLoadingFor = startPage
	go func() {
		index, err := scanReaderPrefix(st, projectID, startPage)
		a.runOnUI(func() {
			if run != r.readerPrefixRun || a.session != r.session {
				return
			}
			r.finishReaderPrefixLoad(a, startPage, index, err)
		})
	}()
}

func (r *sessionReader) finishReaderPrefixLoad(a *App, startPage int, index readerPrefixIndex, loadErr error) {
	r.readerPrefixLoading = false
	r.readerPrefixLoadingFor = 0
	if loadErr != nil {
		a.Toast("正文分页读取失败：" + loadErr.Error())
		r.discardReaderPrefix()
		writeSignal(a, r.readerBodySignal(), r.readerBodySignal().Peek()+1)
		return
	}
	r.applyReaderPrefix(index, startPage)
	if r.session.BodyWindow != nil && r.session.BodyWindow.StartPage == startPage && r.ReaderPrepared {
		r.shiftReaderWindowParagraphs()
		r.applyReaderBoundary()
		r.scrollReaderToReaderOffset(r.session.Payload.ReaderOffset)
		r.requestReaderSearch(a, 0)
	}
	writeSignal(a, r.readerBodySignal(), r.readerBodySignal().Peek()+1)
}

func (r *sessionReader) shiftReaderWindowParagraphs() {
	window := r.session.BodyWindow
	if window == nil || window.StartPage <= 0 || !r.readerPrefixReady || r.readerWindowShifted {
		return
	}
	offset := window.StartUTF16
	for i := range r.ReaderParagraphs {
		r.ReaderParagraphs[i].UTF16 += offset
	}
	r.readerWindowShifted = true
}

func (r *sessionReader) applyReaderBoundary() {
	r.readerMergedText = ""
	r.readerMergedValid = false
	window := r.session.BodyWindow
	prefixActive := window != nil && window.StartPage > 0 && r.readerPrefixReady
	r.readerBoundaryMerged = prefixActive && len(r.readerPrefixRefs) > 0 && len(r.ReaderParagraphs) > 0 &&
		!r.readerPrefixEndsNL && !r.readerWindowStartsNL
}

func (r *sessionReader) readerParagraphTextForRef(ref readerParagraphRef) (string, bool) {
	if !r.readerPrefixReady || r.session.BodyWindow == nil ||
		ref.startPage < 0 || ref.endPage < ref.startPage ||
		ref.endPage >= len(r.readerPrefixPages) {
		return "", false
	}
	if ref.startPage != ref.endPage {
		if text, ok := r.readerBoundaryText[ref]; ok {
			return text, true
		}
	}
	text, ok := r.readerPageCache().refText(ref, r.readerPrefixPages)
	if !ok {
		return "", false
	}
	if ref.startPage != ref.endPage {
		if r.readerBoundaryText == nil {
			r.readerBoundaryText = map[readerParagraphRef]string{}
		}
		r.readerBoundaryText[ref] = text
	}
	return text, true
}

func (r *sessionReader) syncReaderPrefix(a *App) {
	window := r.session.BodyWindow
	if window == nil || window.StartPage <= 0 {
		r.clearReaderPrefix()
		return
	}
	startPage := window.StartPage
	if r.readerPrefixReady {
		if r.readerPrefixStartPage == startPage {
			return
		}
		r.discardReaderPrefix()
	}
	if a != nil && a.window != nil && r.readerStore != nil {
		r.startReaderPrefixLoad(a)
		return
	}
	if err := r.buildReaderPrefixIndex(); err != nil {
		if a != nil {
			a.Toast("正文分页读取失败：" + err.Error())
		}
		r.discardReaderPrefix()
	}
}
