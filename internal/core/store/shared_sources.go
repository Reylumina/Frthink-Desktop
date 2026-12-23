package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"frthink/internal/core/models"
)

const sharedSourcesVersion = 1

// SharedSources is the app-wide shared reference library. Documents are stored
// once and referenced by project id lists, so a long source is not copied into
// every book that cites it.
type SharedSources struct {
	Version   int                          `json:"version"`
	Documents []models.LocalSourceDocument `json:"documents"`
}

// SharedSourcesMeta is the lightweight half of the library: document metadata
// plus per-document size and preview, with every Content empty. Loading a
// library with many large references decrypts only this small index.
type SharedSourcesMeta struct {
	Version      int
	Documents    []models.LocalSourceDocument
	ContentRunes map[string]int
	Previews     map[string]string
}

type sharedSourceEntry struct {
	ID                   string `json:"id"`
	Name                 string `json:"name"`
	MediaType            string `json:"mediaType"`
	Content              string `json:"content,omitempty"`
	EnabledForPrompt     bool   `json:"enabledForPrompt"`
	SendWholeSource      bool   `json:"sendWholeSource"`
	PromptStartCodePoint int    `json:"promptStartCodePoint"`
	PromptEndCodePoint   int    `json:"promptEndCodePoint"`
	ImportedAt           int64  `json:"importedAt"`
	ContentRunes         int    `json:"contentRunes,omitempty"`
	Preview              string `json:"preview,omitempty"`
}

type sharedSourcesFile struct {
	Version   int                 `json:"version"`
	Documents []sharedSourceEntry `json:"documents"`
}

func (s *Store) sharedSourcesPath() string {
	return filepath.Join(s.Root, "shared-sources.json")
}

func (s *Store) sharedSourcesDir() string {
	return filepath.Join(s.Root, "shared-sources")
}

func sharedSourceFileName(id string) string {
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:]) + ".bin"
}

func (s *Store) sharedSourceContentPath(id string) string {
	return filepath.Join(s.sharedSourcesDir(), sharedSourceFileName(id))
}

func (s *Store) readSharedSourcesFile() (sharedSourcesFile, bool, error) {
	data, err := readFileRetry(s.sharedSourcesPath())
	if errors.Is(err, os.ErrNotExist) {
		return sharedSourcesFile{Version: sharedSourcesVersion, Documents: []sharedSourceEntry{}}, false, nil
	}
	if err != nil {
		return sharedSourcesFile{}, false, err
	}
	if IsEncrypted(data) {
		if s.Cipher == nil {
			return sharedSourcesFile{}, true, ErrCorrupted
		}
		data, err = s.Cipher.OpenInPlace(data)
		if err != nil {
			return sharedSourcesFile{}, true, ErrCorrupted
		}
	}
	var file sharedSourcesFile
	if err := json.Unmarshal(data, &file); err != nil {
		return sharedSourcesFile{}, true, fmt.Errorf("shared-sources.json: %w", err)
	}
	if file.Documents == nil {
		file.Documents = []sharedSourceEntry{}
	}
	return file, true, nil
}

func (s *Store) writeSharedSourcesFile(file sharedSourcesFile) error {
	data, err := json.Marshal(file)
	if err != nil {
		return err
	}
	return s.writeEncryptedFile(s.sharedSourcesPath(), data)
}

// sharedSourceStats counts runes and builds a short preview without turning a
// multi-megabyte source into a []rune slice.
func sharedSourceStats(content string) (int, string) {
	count := 0
	written := 0
	var builder strings.Builder
	pendingNewline := false
	for _, r := range content {
		count++
		if r == '\n' || r == '\r' {
			if written > 0 {
				pendingNewline = true
			}
			continue
		}
		if written < 71 {
			if pendingNewline {
				builder.WriteRune('；')
				pendingNewline = false
			}
			builder.WriteRune(r)
			written++
		}
	}
	text := strings.TrimSpace(builder.String())
	runes := []rune(text)
	if count > 70 && len(runes) > 70 {
		return count, string(runes[:70]) + "…"
	}
	return count, text
}

// migrateSharedSourceContents externalizes inline legacy Content into one
// encrypted file per document. If any write fails it leaves the inline library
// untouched so the caller still sees the original data.
func (s *Store) migrateSharedSourceContents(file *sharedSourcesFile) bool {
	hasInline := false
	for _, entry := range file.Documents {
		if entry.Content != "" {
			hasInline = true
			break
		}
	}
	if !hasInline {
		return true
	}
	type migrated struct {
		index   int
		runes   int
		preview string
	}
	ready := make([]migrated, 0, len(file.Documents))
	for index := range file.Documents {
		entry := &file.Documents[index]
		if entry.Content == "" {
			continue
		}
		if err := s.writeEncryptedFile(s.sharedSourceContentPath(entry.ID), []byte(entry.Content)); err != nil {
			return false
		}
		runes, preview := sharedSourceStats(entry.Content)
		ready = append(ready, migrated{index: index, runes: runes, preview: preview})
	}
	for _, item := range ready {
		entry := &file.Documents[item.index]
		entry.Content = ""
		if entry.ContentRunes == 0 {
			entry.ContentRunes = item.runes
		}
		if entry.Preview == "" {
			entry.Preview = item.preview
		}
	}
	_ = s.writeSharedSourcesFile(*file)
	return true
}

// LoadSharedSourcesMeta reads only the shared reference index. A legacy
// library with inline content is split into metadata plus content files on
// first read; if that migration cannot write, the inline copy is returned as
// before instead of losing access to the library.
func (s *Store) LoadSharedSourcesMeta() (SharedSourcesMeta, error) {
	file, exists, err := s.readSharedSourcesFile()
	if err != nil {
		return SharedSourcesMeta{}, err
	}
	if !exists {
		return SharedSourcesMeta{
			Version:      sharedSourcesVersion,
			Documents:    []models.LocalSourceDocument{},
			ContentRunes: map[string]int{},
			Previews:     map[string]string{},
		}, nil
	}
	migrated := s.migrateSharedSourceContents(&file)
	meta := SharedSourcesMeta{
		Version:      file.Version,
		Documents:    make([]models.LocalSourceDocument, 0, len(file.Documents)),
		ContentRunes: make(map[string]int, len(file.Documents)),
		Previews:     make(map[string]string, len(file.Documents)),
	}
	for _, entry := range file.Documents {
		runes := entry.ContentRunes
		previewText := entry.Preview
		content := entry.Content
		if !migrated {
			runes, previewText = sharedSourceStats(content)
		} else if runes == 0 && content != "" {
			runes, previewText = sharedSourceStats(content)
		}
		doc := models.LocalSourceDocument{
			ID:                   entry.ID,
			Name:                 entry.Name,
			MediaType:            entry.MediaType,
			Content:              content,
			EnabledForPrompt:     entry.EnabledForPrompt,
			SendWholeSource:      entry.SendWholeSource,
			PromptStartCodePoint: entry.PromptStartCodePoint,
			PromptEndCodePoint:   entry.PromptEndCodePoint,
			ImportedAt:           entry.ImportedAt,
		}
		meta.Documents = append(meta.Documents, doc)
		meta.ContentRunes[doc.ID] = runes
		meta.Previews[doc.ID] = previewText
	}
	return meta, nil
}

// LoadSharedSourceContent reads one document's content on demand. A missing
// content file is an empty document, not corruption.
func (s *Store) LoadSharedSourceContent(id string) (string, error) {
	data, exists, err := s.readEncryptedFile(s.sharedSourceContentPath(id))
	if err != nil {
		return "", err
	}
	if exists {
		return string(data), nil
	}
	file, ok, err := s.readSharedSourcesFile()
	if err != nil || !ok {
		return "", err
	}
	for _, entry := range file.Documents {
		if entry.ID == id {
			return entry.Content, nil
		}
	}
	return "", nil
}

// LoadSharedSources reads the complete shared reference library, loading each
// document's content from its content file. Startup uses LoadSharedSourcesMeta
// instead; this form serves backups and callers that need the full text.
func (s *Store) LoadSharedSources() (SharedSources, error) {
	meta, err := s.LoadSharedSourcesMeta()
	if err != nil {
		return SharedSources{}, err
	}
	documents := make([]models.LocalSourceDocument, len(meta.Documents))
	for index, doc := range meta.Documents {
		if doc.Content == "" {
			content, loadErr := s.LoadSharedSourceContent(doc.ID)
			if loadErr != nil {
				return SharedSources{}, loadErr
			}
			doc.Content = content
		}
		documents[index] = doc
	}
	return SharedSources{Version: meta.Version, Documents: documents}, nil
}

// SaveSharedSources writes metadata to shared-sources.json and each document's
// content to its own encrypted file. A caller that did not load Content for an
// unchanged document leaves that document's existing content file in place.
func (s *Store) SaveSharedSources(documents []models.LocalSourceDocument) error {
	return s.SaveSharedSourcesWithStats(documents, nil, nil)
}

// SaveSharedSourcesWithStats writes the library index and uses the supplied
// stats for metadata-only documents whose content files were written earlier,
// as a streaming archive import does.
func (s *Store) SaveSharedSourcesWithStats(documents []models.LocalSourceDocument, contentRunes map[string]int, previews map[string]string) error {
	if documents == nil {
		documents = []models.LocalSourceDocument{}
	}
	previous, _, err := s.readSharedSourcesFile()
	if err != nil {
		return err
	}
	previousByID := make(map[string]sharedSourceEntry, len(previous.Documents))
	for _, entry := range previous.Documents {
		previousByID[entry.ID] = entry
	}
	file := sharedSourcesFile{
		Version:   sharedSourcesVersion,
		Documents: make([]sharedSourceEntry, 0, len(documents)),
	}
	keepFiles := make(map[string]bool, len(documents))
	for _, doc := range documents {
		keepFiles[sharedSourceFileName(doc.ID)] = true
		entry := sharedSourceEntry{
			ID:                   doc.ID,
			Name:                 doc.Name,
			MediaType:            doc.MediaType,
			EnabledForPrompt:     doc.EnabledForPrompt,
			SendWholeSource:      doc.SendWholeSource,
			PromptStartCodePoint: doc.PromptStartCodePoint,
			PromptEndCodePoint:   doc.PromptEndCodePoint,
			ImportedAt:           doc.ImportedAt,
		}
		existing, hadPrevious := previousByID[doc.ID]
		content, writeErr := s.sharedSourceContentForSave(doc.ID, doc.Content, existing, hadPrevious, contentRunes)
		if writeErr != nil {
			return writeErr
		}
		applySharedSourceMetadata(&entry, doc.ID, content, existing, hadPrevious, contentRunes, previews)
		file.Documents = append(file.Documents, entry)
	}
	if err := s.writeSharedSourcesFile(file); err != nil {
		return err
	}
	s.cleanupSharedSourceFiles(keepFiles)
	return nil
}

func (s *Store) sharedSourceContentForSave(id, content string, existing sharedSourceEntry, hadPrevious bool, contentRunes map[string]int) (string, error) {
	if content != "" {
		if err := s.writeEncryptedFile(s.sharedSourceContentPath(id), []byte(content)); err != nil {
			return "", err
		}
		return content, nil
	}
	if !hadPrevious || existing.Content == "" {
		return "", nil
	}
	if _, supplied := contentRunes[id]; supplied {
		return "", nil
	}
	// A legacy index carried inline text that the caller did not load;
	// preserve it in its external content file.
	if err := s.preserveLegacySharedSourceContent(id, existing.Content); err != nil {
		return "", err
	}
	return existing.Content, nil
}

func (s *Store) preserveLegacySharedSourceContent(id, content string) error {
	path := s.sharedSourceContentPath(id)
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return s.writeEncryptedFile(path, []byte(content))
}

func applySharedSourceMetadata(entry *sharedSourceEntry, id, content string, existing sharedSourceEntry, hadPrevious bool, contentRunes map[string]int, previews map[string]string) {
	if content != "" {
		entry.ContentRunes, entry.Preview = sharedSourceStats(content)
		return
	}
	if runes, ok := contentRunes[id]; ok {
		entry.ContentRunes = runes
		if previews != nil {
			entry.Preview = previews[id]
		}
		return
	}
	if hadPrevious {
		entry.ContentRunes = existing.ContentRunes
		entry.Preview = existing.Preview
	}
}

// SaveSharedSourceContent writes one document's encrypted content file and
// returns the rune count and preview for its index entry. The caller writes the
// index later with SaveSharedSourcesWithStats.
func (s *Store) SaveSharedSourceContent(id, content string) (int, string, error) {
	if id == "" {
		return 0, "", errors.New("共享资料 id 不能为空")
	}
	if content == "" {
		err := os.Remove(s.sharedSourceContentPath(id))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return 0, "", err
		}
		return 0, "", nil
	}
	if err := s.writeEncryptedFile(s.sharedSourceContentPath(id), []byte(content)); err != nil {
		return 0, "", err
	}
	runes, previewText := sharedSourceStats(content)
	return runes, previewText, nil
}

func (s *Store) cleanupSharedSourceFiles(keep map[string]bool) {
	entries, err := os.ReadDir(s.sharedSourcesDir())
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".bin") {
			continue
		}
		if !keep[entry.Name()] {
			_ = os.Remove(filepath.Join(s.sharedSourcesDir(), entry.Name()))
		}
	}
}
