package store

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"frthink/internal/core/models"
)

// BodyPageSize is the UTF-16 units held by one manuscript page, matching the
// iOS client's 32,000-unit boundary.
const BodyPageSize = 32_000

// BodyMeta is the small header loaded before any page ciphertext.
type BodyMeta struct {
	CharacterCount int              `json:"characterCount"`
	UTF16Length    int              `json:"utf16Length"`
	Chapters       []models.Chapter `json:"chapters"`
	PageSize       int              `json:"pageSize"`
	PageCount      int              `json:"pageCount"`
	PageStarts     []int            `json:"pageStarts,omitempty"`
}

type bodyRange struct {
	byteStart  int
	byteEnd    int
	utf16Start int
	utf16End   int
}

func bodyPageRanges(text string) []bodyRange {
	ranges := make([]bodyRange, 0)
	startByte, startUTF16, units := 0, 0, 0
	for byteIndex, r := range text {
		width := utf16.RuneLen(r)
		if units+width > BodyPageSize && units > 0 {
			ranges = append(ranges, bodyRange{
				byteStart: startByte, byteEnd: byteIndex,
				utf16Start: startUTF16, utf16End: startUTF16 + units,
			})
			startByte, startUTF16 = byteIndex, startUTF16+units
			units = 0
		}
		units += width
	}
	if startByte < len(text) {
		ranges = append(ranges, bodyRange{
			byteStart: startByte, byteEnd: len(text),
			utf16Start: startUTF16, utf16End: startUTF16 + units,
		})
	}
	return ranges
}

func (s *Store) bodyPagesDir(projectID string) (string, error) {
	dir, err := s.projectDir(projectID)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "body.pages"), nil
}

func (s *Store) bodyPagePath(projectID string, index int) (string, error) {
	pagesDir, err := s.bodyPagesDir(projectID)
	if err != nil {
		return "", err
	}
	return filepath.Join(pagesDir, fmt.Sprintf("%04d.bin", index)), nil
}

func (s *Store) bodyMetaPath(projectID string) (string, error) {
	dir, err := s.projectDir(projectID)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "body.meta.json"), nil
}

// HasBodyPages reports whether page files exist, even when the header is
// missing. The caller can then refuse to replace them with an empty body.
func (s *Store) HasBodyPages(projectID string) bool {
	pagesDir, err := s.bodyPagesDir(projectID)
	if err != nil {
		return false
	}
	entries, err := os.ReadDir(pagesDir)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".bin") {
			return true
		}
	}
	return false
}

// LoadBodyMeta reads only the page header. A missing file returns nil.
func (s *Store) LoadBodyMeta(projectID string) (*BodyMeta, error) {
	metaPath, err := s.bodyMetaPath(projectID)
	if err != nil {
		return nil, err
	}
	data, exists, err := s.readEncryptedFile(metaPath)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, nil
	}
	var meta BodyMeta
	if err := json.Unmarshal(data, &meta); err != nil {
		return nil, fmt.Errorf("%w: 正文元信息损坏: %v", ErrCorrupted, err)
	}
	if meta.PageSize <= 0 {
		meta.PageSize = BodyPageSize
	}
	return &meta, nil
}

// LoadBodyPage decrypts one page. Missing pages are reported as exists=false.
func (s *Store) LoadBodyPage(projectID string, index int) (text string, exists bool, err error) {
	if index < 0 {
		return "", false, ValidProjectID(projectID)
	}
	pagePath, err := s.bodyPagePath(projectID, index)
	if err != nil {
		return "", false, err
	}
	data, exists, err := s.readEncryptedFile(pagePath)
	if err != nil || !exists {
		return "", exists, err
	}
	return string(data), true, nil
}

// LoadBodyRange joins pages [start, end). A missing page is an error so a
// caller never silently loses a prefix.
func (s *Store) LoadBodyRange(projectID string, start, end int) (text string, err error) {
	if err := ValidProjectID(projectID); err != nil {
		return "", err
	}
	if start < 0 {
		start = 0
	}
	var builder strings.Builder
	for index := start; index < end; index++ {
		page, exists, err := s.LoadBodyPage(projectID, index)
		if err != nil {
			return "", err
		}
		if !exists {
			return "", fmt.Errorf("正文第 %d 页缺失", index)
		}
		builder.WriteString(page)
	}
	return builder.String(), nil
}

// LoadBody joins every page. Callers that only edit the tail should use
// LoadBodyRange instead.
func (s *Store) LoadBody(projectID string) (string, bool, error) {
	meta, err := s.LoadBodyMeta(projectID)
	if err != nil || meta == nil {
		return "", false, err
	}
	text, err := s.LoadBodyRange(projectID, 0, meta.PageCount)
	if err != nil {
		return "", true, err
	}
	return text, true, nil
}

// SaveBody writes the whole manuscript as fixed-size pages, then the header.
func (s *Store) SaveBody(projectID, text string, chapters []models.Chapter) error {
	return s.SaveBodyWindow(projectID, text, 0, 0, 0, chapters)
}

// SaveBodyWindow rewrites pages from startPage to the end and keeps pages
// before startPage untouched. windowStart is the UTF-16 offset of text in the
// full manuscript; prefixCharacterCount is the code-point length before it.
func (s *Store) SaveBodyWindow(projectID, text string, startPage, windowStart, prefixCharacterCount int, chapters []models.Chapter) error {
	if startPage < 0 || windowStart < 0 || prefixCharacterCount < 0 {
		return fmt.Errorf("正文窗口参数无效")
	}
	oldMeta, err := s.LoadBodyMeta(projectID)
	if err != nil {
		return err
	}
	pagesDir, err := s.bodyPagesDir(projectID)
	if err != nil {
		return err
	}
	ranges := bodyPageRanges(text)
	if err := os.MkdirAll(pagesDir, 0o755); err != nil {
		return err
	}
	for index, current := range ranges {
		pagePath, err := s.bodyPagePath(projectID, startPage+index)
		if err != nil {
			return err
		}
		page := []byte(text[current.byteStart:current.byteEnd])
		if err := s.writeEncryptedFile(pagePath, page); err != nil {
			return err
		}
	}
	pageCount := startPage + len(ranges)
	pageStarts := make([]int, pageCount)
	for index := range startPage {
		if oldMeta != nil && index < len(oldMeta.PageStarts) {
			pageStarts[index] = oldMeta.PageStarts[index]
		} else {
			pageStarts[index] = index * BodyPageSize
		}
	}
	for index, current := range ranges {
		pageStarts[startPage+index] = windowStart + current.utf16Start
	}

	mergedChapters := make([]models.Chapter, 0, len(chapters))
	if oldMeta != nil {
		for _, chapter := range oldMeta.Chapters {
			if chapter.Location < windowStart {
				mergedChapters = append(mergedChapters, chapter)
			}
		}
	}
	for _, chapter := range chapters {
		chapter.Location += windowStart
		mergedChapters = append(mergedChapters, chapter)
	}
	slices.SortStableFunc(mergedChapters, func(a, b models.Chapter) int {
		return cmp.Compare(a.Location, b.Location)
	})
	meta := BodyMeta{
		CharacterCount: prefixCharacterCount + utf8.RuneCountInString(text),
		UTF16Length:    windowStart + utf16Length(text),
		Chapters:       mergedChapters,
		PageSize:       BodyPageSize,
		PageCount:      pageCount,
		PageStarts:     pageStarts,
	}
	data, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	metaPath, err := s.bodyMetaPath(projectID)
	if err != nil {
		return err
	}
	if err := s.writeEncryptedFile(metaPath, data); err != nil {
		return err
	}
	if oldMeta != nil {
		for index := pageCount; index < oldMeta.PageCount; index++ {
			if p, pErr := s.bodyPagePath(projectID, index); pErr == nil {
				_ = os.Remove(p)
			}
		}
	}
	return nil
}

// CopyBody copies page files and metadata to a new project, used when a
// parallel draft starts from an existing book.
func (s *Store) CopyBody(fromProjectID, toProjectID string) error {
	meta, err := s.LoadBodyMeta(fromProjectID)
	if err != nil || meta == nil {
		return err
	}
	toPagesDir, err := s.bodyPagesDir(toProjectID)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(toPagesDir, 0o755); err != nil {
		return err
	}
	for index := 0; index < meta.PageCount; index++ {
		fromPage, err := s.bodyPagePath(fromProjectID, index)
		if err != nil {
			return err
		}
		data, err := readFileRetry(fromPage)
		if err != nil {
			return err
		}
		toPage, err := s.bodyPagePath(toProjectID, index)
		if err != nil {
			return err
		}
		if err := writeAtomic(toPage, data); err != nil {
			return err
		}
	}
	fromMeta, err := s.bodyMetaPath(fromProjectID)
	if err != nil {
		return err
	}
	data, err := readFileRetry(fromMeta)
	if err != nil {
		return err
	}
	toMeta, err := s.bodyMetaPath(toProjectID)
	if err != nil {
		return err
	}
	if err := writeAtomic(toMeta, data); err != nil {
		return err
	}
	entries, err := os.ReadDir(toPagesDir)
	if err == nil {
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".bin") {
				continue
			}
			idx, convErr := strconv.Atoi(strings.TrimSuffix(entry.Name(), ".bin"))
			if convErr == nil && idx >= meta.PageCount {
				_ = os.Remove(filepath.Join(toPagesDir, entry.Name()))
			}
		}
	}
	return nil
}

func utf16Length(text string) int {
	return models.UTF16Length(text)
}
