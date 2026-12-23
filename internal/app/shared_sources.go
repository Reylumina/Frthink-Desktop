package app

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/kit"
)

// sharedSourceState holds the app-wide reference index and the shared source
// dialog's edit state.
type sharedSourceState struct {
	// sharedSources is the app-wide reference index. Books cite documents by
	// id; document text lives in encrypted store files and loads on demand.
	sharedSources     []models.LocalSourceDocument
	sharedSourcesErr  string
	sharedSourceRunes map[string]int
	sharedSourcePrev  map[string]string
	sharedSourceOpen  *ui.Signal[bool]
	// sharedSourcesRev wakes the shared-source index and dialog in place.
	sharedSourcesRev  *ui.Signal[uint64]
	sharedSourceDraft models.LocalSourceDocument
	sharedSourceStart string
	sharedSourceEnd   string
	sharedSourceIsNew bool
}

func (a *App) sharedSourcesRevSignal() *ui.Signal[uint64] {
	if a.sharedSourcesRev == nil {
		a.sharedSourcesRev = ui.NewSignal[uint64](0)
	}
	return a.sharedSourcesRev
}

func (a *App) invalidateSharedSources() {
	sig := a.sharedSourcesRevSignal()
	writeSignal(a, sig, sig.Peek()+1)
}

func (a *App) sharedSourceByID(id string) *models.LocalSourceDocument {
	for i := range a.sharedSources {
		if a.sharedSources[i].ID == id {
			return &a.sharedSources[i]
		}
	}
	return nil
}

func (a *App) sharedSourceRuneCount(doc *models.LocalSourceDocument) int {
	if doc == nil {
		return 0
	}
	if doc.Content != "" {
		return utf8.RuneCountInString(doc.Content)
	}
	if a.sharedSourceRunes != nil {
		if count, ok := a.sharedSourceRunes[doc.ID]; ok {
			return count
		}
	}
	return 0
}

func (a *App) sharedSourcePreviewText(doc *models.LocalSourceDocument) string {
	if doc == nil {
		return ""
	}
	if doc.Content != "" {
		return preview(doc.Content, 70)
	}
	if a.sharedSourcePrev != nil {
		if text, ok := a.sharedSourcePrev[doc.ID]; ok {
			return text
		}
	}
	return ""
}

func (a *App) sharedSourceContent(doc *models.LocalSourceDocument) (string, error) {
	if doc == nil {
		return "", nil
	}
	if doc.Content != "" {
		return doc.Content, nil
	}
	if a.store == nil {
		return "", nil
	}
	return a.store.LoadSharedSourceContent(doc.ID)
}

// publishSharedSources keeps only metadata and the size/preview index in
// memory. Document text stays in its encrypted store file until an edit or a
// prompt actually needs it.
func (a *App) publishSharedSources(next []models.LocalSourceDocument) {
	if a.sharedSourceRunes == nil {
		a.sharedSourceRunes = map[string]int{}
	}
	if a.sharedSourcePrev == nil {
		a.sharedSourcePrev = map[string]string{}
	}
	published := slices.Clone(next)
	alive := make(map[string]bool, len(published))
	for i := range published {
		doc := &published[i]
		alive[doc.ID] = true
		if doc.Content != "" {
			a.sharedSourceRunes[doc.ID] = utf8.RuneCountInString(doc.Content)
			a.sharedSourcePrev[doc.ID] = preview(doc.Content, 70)
			doc.Content = ""
		}
	}
	for id := range a.sharedSourceRunes {
		if !alive[id] {
			delete(a.sharedSourceRunes, id)
		}
	}
	for id := range a.sharedSourcePrev {
		if !alive[id] {
			delete(a.sharedSourcePrev, id)
		}
	}
	a.sharedSources = published
	a.invalidateSharedSources()
}

// sharedDocumentsFor returns the shared references a book cites. Linking a
// document is what enables it for that book, so the copy handed to the prompt
// assembly is always enabled.
func (a *App) sharedDocumentsFor(s *Session) []models.LocalSourceDocument {
	if s == nil || len(s.Payload.SharedSourceIDs) == 0 {
		return nil
	}
	docs := make([]models.LocalSourceDocument, 0, len(s.Payload.SharedSourceIDs))
	for _, id := range s.Payload.SharedSourceIDs {
		doc := a.sharedSourceByID(id)
		if doc == nil {
			continue
		}
		copied := *doc
		if copied.Content == "" {
			if content, err := a.sharedSourceContent(doc); err == nil {
				copied.Content = content
			}
		}
		copied.EnabledForPrompt = true
		docs = append(docs, copied)
	}
	return docs
}

func (a *App) saveSharedSources() bool {
	return a.saveSharedSourcesCandidate(a.sharedSources)
}

// saveSharedSourcesCandidate writes the library first, then publishes the
// in-memory value. A failed write leaves the current library and book links
// exactly as they were.
func (a *App) saveSharedSourcesCandidate(next []models.LocalSourceDocument) bool {
	if a.fullImportBusy {
		a.Toast("正在恢复全量存档，请稍候")
		return false
	}
	if a.sharedSourcesErr != "" {
		a.Error("共享资料库无法读取，已阻止覆盖原文件：" + a.sharedSourcesErr)
		return false
	}
	if err := a.store.SaveSharedSources(next); err != nil {
		a.Error("保存共享资料失败：" + err.Error())
		return false
	}
	a.publishSharedSources(next)
	return true
}

// mergeSharedSources folds an archive's library into the local one. A document
// with the same id keeps the newer ImportedAt; new ids are appended.
func mergeSharedSources(local, incoming []models.LocalSourceDocument) []models.LocalSourceDocument {
	out := append([]models.LocalSourceDocument(nil), local...)
	index := make(map[string]int, len(out))
	for i := range out {
		index[out[i].ID] = i
	}
	for _, doc := range incoming {
		if doc.ID == "" {
			doc.ID = models.NewID()
		}
		if i, ok := index[doc.ID]; ok {
			// A tie keeps the local copy: an edit bumps ImportedAt, and an
			// archive with the same stamp must not undo it.
			if doc.ImportedAt > out[i].ImportedAt {
				out[i] = doc
			}
			continue
		}
		index[doc.ID] = len(out)
		out = append(out, doc)
	}
	return out
}

// linkSharedSource adds or removes a shared document from the open book.
func (a *App) linkSharedSource(s *Session, id string, on bool) {
	if s == nil || id == "" {
		return
	}
	if on {
		s.Payload.SharedSourceIDs = appendUnique(s.Payload.SharedSourceIDs, id)
	} else {
		s.Payload.SharedSourceIDs = removeString(s.Payload.SharedSourceIDs, id)
	}
	s.scheduleSave(a)
	a.invalidateSharedSources()
}

// importSharedSource reads a file into the shared library and, when a book is
// open, links the new document to it.
func (a *App) importSharedSource(s *Session) {
	a.showOpenFile("导入共享资料", []string{"txt", "md", "markdown"}, func(path string) {
		if a.fullImportBusy {
			a.Toast("正在恢复全量存档，请稍候")
			return
		}
		data, err := readFileWithin(path, maxImportTextBytes, "共享资料")
		if err != nil {
			a.Error(err.Error())
			return
		}
		decoded, err := models.DecodeTextFile(data)
		if err != nil {
			a.Error("解码共享资料失败：" + err.Error())
			return
		}
		text := strings.TrimSpace(decoded)
		if text == "" {
			a.Toast("所选文件为空")
			return
		}
		doc := models.LocalSourceDocument{
			ID:                   models.NewID(),
			Name:                 filepath.Base(path),
			MediaType:            "text/plain",
			Content:              text,
			EnabledForPrompt:     true,
			SendWholeSource:      true,
			PromptStartCodePoint: -1,
			PromptEndCodePoint:   -1,
			ImportedAt:           models.Now().UnixMilli(),
		}
		next := append(slices.Clone(a.sharedSources), doc)
		if !a.saveSharedSourcesCandidate(next) {
			return
		}
		if s != nil {
			a.linkSharedSource(s, doc.ID, true)
		}
		a.Toast("已导入共享资料：" + doc.Name)
	})
}

// promoteLocalSourceToShared copies a book-local document into the shared
// library, replaces the local copy with a reference, and keeps its slice rules.
func (a *App) promoteLocalSourceToShared(s *Session, index int) {
	if s == nil || index < 0 || index >= len(s.Payload.LocalSourceDocuments) {
		return
	}
	if a.fullImportBusy {
		a.Toast("正在恢复全量存档，请稍候")
		return
	}
	local := s.Payload.LocalSourceDocuments[index]
	local.ID = models.NewID()
	local.EnabledForPrompt = true
	next := append(slices.Clone(a.sharedSources), local)
	if !a.saveSharedSourcesCandidate(next) {
		return
	}
	s.Payload.LocalSourceDocuments = slices.Delete(s.Payload.LocalSourceDocuments, index, index+1)
	a.linkSharedSource(s, local.ID, true)
	a.Toast("已转为共享资料：" + local.Name)
	a.Invalidate()
}

func (a *App) openSharedSourceModal(doc *models.LocalSourceDocument) {
	if doc == nil {
		a.sharedSourceDraft = models.LocalSourceDocument{
			ID:                   models.NewID(),
			Name:                 "",
			MediaType:            "text/plain",
			EnabledForPrompt:     true,
			SendWholeSource:      true,
			PromptStartCodePoint: -1,
			PromptEndCodePoint:   -1,
			ImportedAt:           models.Now().UnixMilli(),
		}
		a.sharedSourceIsNew = true
	} else {
		copied := *doc
		if copied.Content == "" {
			content, err := a.sharedSourceContent(doc)
			if err != nil {
				a.Error("读取共享资料失败：" + err.Error())
				return
			}
			copied.Content = content
		}
		a.sharedSourceDraft = copied
		a.sharedSourceIsNew = false
	}
	if a.sharedSourceDraft.SendWholeSource {
		a.sharedSourceStart = ""
		a.sharedSourceEnd = ""
	} else {
		a.sharedSourceStart = strconv.Itoa(max(0, a.sharedSourceDraft.PromptStartCodePoint))
		a.sharedSourceEnd = strconv.Itoa(max(0, a.sharedSourceDraft.PromptEndCodePoint))
	}
	writeSignal(a, a.sharedSourceOpen, true)
}

func (a *App) sharedSourceDialog() {
	ui.Dynamic(func() {
		a.sharedSourcesRevSignal().Get()
		a.sharedSourceDialogBody()
	})
}

func (a *App) sharedSourceDialogBody() {
	c := ui.Current()
	draft := &a.sharedSourceDraft
	totalRunes := utf8.RuneCountInString(draft.Content)
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
		ui.Text("共享资料").Style(style.FontSize(TypeHeadingSize), style.FontWeight(600), style.Grow(1))
		textAction("关闭").OnClick(func() {
			writeSignal(a, a.sharedSourceOpen, false)
		})
	})
	ui.Text("导入一次，多个书项目按需引用；正文只保存一份。").Style(
		style.FontSize(TypeCaptionSize),
		style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
	)
	kit.TextInput(&draft.Name).Label("名称").Placeholder("参考资料名称")
	ui.Row().Style(style.Width(style.Fill), style.Gap(Space3), style.Align(style.Center)).Children(func() {
		checkBox(&draft.SendWholeSource, "整篇注入").OnChange(func() {
			if !draft.SendWholeSource {
				start := max(0, draft.PromptStartCodePoint)
				if start == 0 && draft.PromptEndCodePoint == 0 {
					end := min(totalRunes, defaultSourceRangeRunes)
					draft.PromptEndCodePoint = end
				}
				a.sharedSourceStart = strconv.Itoa(max(0, draft.PromptStartCodePoint))
				a.sharedSourceEnd = strconv.Itoa(max(0, draft.PromptEndCodePoint))
			}
			a.invalidateDialogs()
		})
		ui.Spacer().Style(style.Grow(1))
		ui.Text(formatCount(totalRunes)+" 字").Style(
			style.FontSize(TypeCaptionSize),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
			style.FontFeatures("tnum"),
		)
	})
	if !draft.SendWholeSource {
		ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Center)).Children(func() {
			ui.Text("截取字符").Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			)
			kit.CompactTextInput(&a.sharedSourceStart).Style(style.Width(84))
			ui.Text("—").Style(
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
			)
			kit.CompactTextInput(&a.sharedSourceEnd).Style(style.Width(84))
		})
	}
	ui.Column().Style(style.Gap(Space1)).Children(func() {
		ui.Text("内容").Style(
			style.FontSize(TypeSmallSize),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
		)
		kit.TextArea(&draft.Content).Label("内容").Placeholder("粘贴或编辑参考资料原文。").Style(
			style.Height(260),
		)
	})
	ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Center)).Children(func() {
		if !a.sharedSourceIsNew {
			dangerAction("删除").OnClick(func() {
				id := draft.ID
				a.confirmDelete("删除此共享资料？引用它的书项目将不再注入。", func() {
					a.deleteSharedSource(id)
					writeSignal(a, a.sharedSourceOpen, false)
				})
			})
		}
		ui.Spacer().Style(style.Grow(1))
		kit.QuietButton("取消").Style(style.Height(ControlHeightLarge)).OnClick(func() {
			writeSignal(a, a.sharedSourceOpen, false)
		})
		primaryButton("保存").OnClick(func() {
			a.saveSharedSourceDraft()
		})
	})
}

func (a *App) saveSharedSourceDraft() {
	draft := &a.sharedSourceDraft
	draft.Name = strings.TrimSpace(draft.Name)
	if draft.Name == "" {
		a.Toast("请填写共享资料名称")
		return
	}
	draft.Content = strings.TrimSpace(draft.Content)
	if draft.Content == "" {
		a.Toast("共享资料内容为空")
		return
	}
	if draft.SendWholeSource {
		draft.PromptStartCodePoint = -1
		draft.PromptEndCodePoint = -1
	} else {
		total := utf8.RuneCountInString(draft.Content)
		start, startErr := strconv.Atoi(strings.TrimSpace(a.sharedSourceStart))
		end, endErr := strconv.Atoi(strings.TrimSpace(a.sharedSourceEnd))
		if startErr != nil || endErr != nil || start < 0 || end <= start {
			a.Toast("截取范围无效")
			return
		}
		if end > total {
			end = total
		}
		if start >= end {
			a.Toast("截取范围超出正文")
			return
		}
		draft.PromptStartCodePoint = start
		draft.PromptEndCodePoint = end
	}
	draft.EnabledForPrompt = true
	draft.ImportedAt = models.Now().UnixMilli()
	candidate := slices.Clone(a.sharedSources)
	if a.sharedSourceIsNew {
		candidate = append(candidate, *draft)
	} else {
		if i := slices.IndexFunc(candidate, func(doc models.LocalSourceDocument) bool {
			return doc.ID == draft.ID
		}); i >= 0 {
			candidate[i] = *draft
		} else {
			candidate = append(candidate, *draft)
		}
	}
	if !a.saveSharedSourcesCandidate(candidate) {
		return
	}
	a.sharedSourceIsNew = false
	if s := a.session; s != nil && a.sharedSourceByID(draft.ID) != nil {
		a.linkSharedSource(s, draft.ID, true)
	}
	writeSignal(a, a.sharedSourceOpen, false)
	a.sharedSourceDraft = models.LocalSourceDocument{}
	a.Toast("共享资料已保存")
}

func (a *App) deleteSharedSource(id string) {
	if a.fullImportBusy {
		a.Toast("正在恢复全量存档，请稍候")
		return
	}
	next := slices.DeleteFunc(slices.Clone(a.sharedSources), func(doc models.LocalSourceDocument) bool {
		return doc.ID == id
	})
	if !a.saveSharedSourcesCandidate(next) {
		return
	}
	if s := a.session; s != nil {
		s.Payload.SharedSourceIDs = removeString(s.Payload.SharedSourceIDs, id)
		s.scheduleSave(a)
	}
	a.Toast("已删除共享资料")
}
