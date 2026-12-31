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
	"frthink/internal/textutil"
)

// defaultSourceRangeRunes is the range offered when a source is first linked,
// measured in runes. Local and shared documents use the same value.
const defaultSourceRangeRunes = 5000

// sharedSourcesController holds the app-wide reference index and the shared
// source dialog's edit state.
type sharedSourcesController struct {
	app *App
	// docs is the app-wide reference index. Books cite documents by id;
	// document text lives in encrypted store files and loads on demand.
	docs     []models.LocalSourceDocument
	err      string
	runes    map[string]int
	previews map[string]string
	modalID  *ui.Signal[string]
	// rev wakes the shared-source index and dialog in place.
	rev   ui.Signal[uint64]
	draft models.LocalSourceDocument
	start string
	end   string
	isNew bool
}

func newSharedSourcesController(a *App) *sharedSourcesController {
	ctrl := &sharedSourcesController{
		app:     a,
		modalID: ui.NewSignal(""),
	}
	if a.ws != nil {
		meta, err := a.ws.LoadSharedSourcesMeta()
		if err != nil {
			a.lastError = err.Error()
			ctrl.err = err.Error()
		}
		ctrl.docs = meta.Documents
		ctrl.runes = meta.ContentRunes
		ctrl.previews = meta.Previews
	}
	return ctrl
}

func (c *sharedSourcesController) isOpen() bool {
	return c.modalID != nil && c.modalID.Peek() != ""
}

func (c *sharedSourcesController) closeModal() {
	writeSignal(c.app, c.modalID, "")
}

func (c *sharedSourcesController) revSignal() *ui.Signal[uint64] { return &c.rev }

func (c *sharedSourcesController) invalidate() {
	sig := c.revSignal()
	writeSignal(c.app, sig, sig.Peek()+1)
}

func (c *sharedSourcesController) byID(id string) *models.LocalSourceDocument {
	for i := range c.docs {
		if c.docs[i].ID == id {
			return &c.docs[i]
		}
	}
	return nil
}

func (c *sharedSourcesController) runeCount(doc *models.LocalSourceDocument) int {
	if doc == nil {
		return 0
	}
	if doc.Content != "" {
		return utf8.RuneCountInString(doc.Content)
	}
	if c.runes != nil {
		if count, ok := c.runes[doc.ID]; ok {
			return count
		}
	}
	return 0
}

func (c *sharedSourcesController) previewText(doc *models.LocalSourceDocument) string {
	if doc == nil {
		return ""
	}
	if doc.Content != "" {
		return textutil.Preview(doc.Content, 70)
	}
	if c.previews != nil {
		if text, ok := c.previews[doc.ID]; ok {
			return text
		}
	}
	return ""
}

func (c *sharedSourcesController) content(doc *models.LocalSourceDocument) (string, error) {
	if doc == nil {
		return "", nil
	}
	if doc.Content != "" {
		return doc.Content, nil
	}
	ws := c.app.ws
	if ws == nil {
		return "", nil
	}
	return ws.LoadSharedSourceContent(doc.ID)
}

// publish keeps only metadata and the size/preview index in memory. Document
// text stays in its encrypted store file until an edit or a prompt actually
// needs it.
func (c *sharedSourcesController) publish(next []models.LocalSourceDocument) {
	if c.runes == nil {
		c.runes = map[string]int{}
	}
	if c.previews == nil {
		c.previews = map[string]string{}
	}
	published := slices.Clone(next)
	alive := make(map[string]bool, len(published))
	for i := range published {
		doc := &published[i]
		alive[doc.ID] = true
		if doc.Content != "" {
			c.runes[doc.ID] = utf8.RuneCountInString(doc.Content)
			c.previews[doc.ID] = textutil.Preview(doc.Content, 70)
			doc.Content = ""
		}
	}
	for id := range c.runes {
		if !alive[id] {
			delete(c.runes, id)
		}
	}
	for id := range c.previews {
		if !alive[id] {
			delete(c.previews, id)
		}
	}
	c.docs = published
	c.invalidate()
}

// documentsFor returns the shared references a book cites. Linking a document
// is what enables it for that book, so the copy handed to the prompt assembly
// is always enabled.
func (c *sharedSourcesController) documentsFor(s *Session) []models.LocalSourceDocument {
	if s == nil || len(s.Payload.SharedSourceIDs) == 0 {
		return nil
	}
	docs := make([]models.LocalSourceDocument, 0, len(s.Payload.SharedSourceIDs))
	for _, id := range s.Payload.SharedSourceIDs {
		doc := c.byID(id)
		if doc == nil {
			continue
		}
		copied := *doc
		if copied.Content == "" {
			if content, err := c.content(doc); err == nil {
				copied.Content = content
			}
		}
		copied.EnabledForPrompt = true
		docs = append(docs, copied)
	}
	return docs
}

func (c *sharedSourcesController) save() bool {
	return c.commit(c.docs)
}

// commit writes the library first, then publishes the in-memory value. A
// failed write leaves the current library and book links exactly as they were.
func (c *sharedSourcesController) commit(next []models.LocalSourceDocument) bool {
	if c.app.archive.fullImportBusy {
		c.app.Toast("正在恢复全量存档，请稍候")
		return false
	}
	if c.err != "" {
		c.app.Error("共享资料库无法读取，已阻止覆盖原文件：" + c.err)
		return false
	}
	if err := c.app.ws.SaveSharedSources(next); err != nil {
		c.app.Error("保存共享资料失败：" + err.Error())
		return false
	}
	c.publish(next)
	return true
}

// mergeSharedSources folds an archive's library into the local one. A document
// with the same id keeps the newer ImportedAt; new ids are appended.
func mergeSharedSources(local, incoming []models.LocalSourceDocument) []models.LocalSourceDocument {
	out := slices.Clone(local)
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

// link adds or removes a shared document from the open book.
func (c *sharedSourcesController) link(s *Session, id string, on bool) {
	if s == nil || id == "" {
		return
	}
	if on {
		s.Payload.SharedSourceIDs = appendUnique(s.Payload.SharedSourceIDs, id)
	} else {
		s.Payload.SharedSourceIDs = removeString(s.Payload.SharedSourceIDs, id)
	}
	s.scheduleSave(c.app)
	c.invalidate()
}

// importFile reads a file into the shared library and, when a book is open,
// links the new document to it.
func (c *sharedSourcesController) importFile(s *Session) {
	c.app.fileDialog.showOpenFile("导入共享资料", []string{"txt", "md", "markdown"}, func(path string) {
		if c.app.archive.fullImportBusy {
			c.app.Toast("正在恢复全量存档，请稍候")
			return
		}
		data, err := readFileWithin(path, maxImportTextBytes, "共享资料")
		if err != nil {
			c.app.Error(err.Error())
			return
		}
		decoded, err := models.DecodeTextFile(data)
		if err != nil {
			c.app.Error("解码共享资料失败：" + err.Error())
			return
		}
		text := strings.TrimSpace(decoded)
		if text == "" {
			c.app.Toast("所选文件为空")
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
		next := append(slices.Clone(c.docs), doc)
		if !c.commit(next) {
			return
		}
		if s != nil {
			c.link(s, doc.ID, true)
		}
		c.app.Toast("已导入共享资料：" + doc.Name)
	})
}

// promoteLocal copies a book-local document into the shared library, replaces
// the local copy with a reference, and keeps its slice rules.
func (c *sharedSourcesController) promoteLocal(s *Session, index int) {
	if s == nil || index < 0 || index >= len(s.Payload.LocalSourceDocuments) {
		return
	}
	if c.app.archive.fullImportBusy {
		c.app.Toast("正在恢复全量存档，请稍候")
		return
	}
	local := s.Payload.LocalSourceDocuments[index]
	local.ID = models.NewID()
	local.EnabledForPrompt = true
	next := append(slices.Clone(c.docs), local)
	if !c.commit(next) {
		return
	}
	s.Payload.LocalSourceDocuments = slices.Delete(s.Payload.LocalSourceDocuments, index, index+1)
	c.link(s, local.ID, true)
	c.app.Toast("已转为共享资料：" + local.Name)
	c.invalidate()
}

func (c *sharedSourcesController) openModal(doc *models.LocalSourceDocument) {
	if doc == nil {
		c.draft = models.LocalSourceDocument{
			ID:                   models.NewID(),
			Name:                 "",
			MediaType:            "text/plain",
			EnabledForPrompt:     true,
			SendWholeSource:      true,
			PromptStartCodePoint: -1,
			PromptEndCodePoint:   -1,
			ImportedAt:           models.Now().UnixMilli(),
		}
		c.isNew = true
	} else {
		copied := *doc
		if copied.Content == "" {
			content, err := c.content(doc)
			if err != nil {
				c.app.Error("读取共享资料失败：" + err.Error())
				return
			}
			copied.Content = content
		}
		c.draft = copied
		c.isNew = false
	}
	if c.draft.SendWholeSource {
		c.start = ""
		c.end = ""
	} else {
		c.start = strconv.Itoa(max(0, c.draft.PromptStartCodePoint))
		c.end = strconv.Itoa(max(0, c.draft.PromptEndCodePoint))
	}
	writeSignal(c.app, c.modalID, c.draft.ID)
}

func (c *sharedSourcesController) dialog() {
	ui.Dynamic(func() {
		c.revSignal().Get()
		c.dialogBody()
	})
}

func (c *sharedSourcesController) dialogBody() {
	ctx := ui.Current()
	draft := &c.draft
	totalRunes := utf8.RuneCountInString(draft.Content)
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
		ui.Text("共享资料").Style(style.FontSize(TypeHeadingSize), style.FontWeight(600), style.Grow(1))
		kit.TextAction("关闭").OnClick(func() {
			c.closeModal()
		})
	})
	ui.Text("导入一次，多个书项目按需引用；正文只保存一份。").Style(
		style.FontSize(TypeCaptionSize),
		style.TextColor(kit.DeskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
	)
	kit.TextInput(&draft.Name).Label("名称").Placeholder("参考资料名称")
	ui.Row().Style(style.Width(style.Fill), style.Gap(Space3), style.Align(style.Center)).Children(func() {
		kit.Checkbox(&draft.SendWholeSource, "整篇注入").OnChange(func() {
			if !draft.SendWholeSource {
				start := max(0, draft.PromptStartCodePoint)
				if start == 0 && draft.PromptEndCodePoint == 0 {
					end := min(totalRunes, defaultSourceRangeRunes)
					draft.PromptEndCodePoint = end
				}
				c.start = strconv.Itoa(max(0, draft.PromptStartCodePoint))
				c.end = strconv.Itoa(max(0, draft.PromptEndCodePoint))
			}
			c.invalidate()
		})
		ui.Spacer().Style(style.Grow(1))
		ui.Text(textutil.FormatCount(totalRunes)+" 字").Style(
			style.FontSize(TypeCaptionSize),
			style.TextColor(kit.DeskColor(ctx, func(p palette) style.Color { return p.InkTertiary })),
			style.FontFeatures("tnum"),
		)
	})
	if !draft.SendWholeSource {
		ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Center)).Children(func() {
			ui.Text("截取字符").Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(kit.DeskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
			)
			kit.CompactTextInput(&c.start).Style(style.Width(84))
			ui.Text("—").Style(
				style.TextColor(kit.DeskColor(ctx, func(p palette) style.Color { return p.InkTertiary })),
			)
			kit.CompactTextInput(&c.end).Style(style.Width(84))
		})
	}
	ui.Column().Style(style.Gap(Space1)).Children(func() {
		ui.Text("内容").Style(
			style.FontSize(TypeSmallSize),
			style.TextColor(kit.DeskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
		)
		kit.TextArea(&draft.Content).Label("内容").Placeholder("粘贴或编辑参考资料原文。").Style(
			style.Height(260),
		)
	})
	ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Center)).Children(func() {
		if !c.isNew {
			kit.DangerAction("删除").OnClick(func() {
				id := draft.ID
				c.app.confirm.confirmDelete("删除此共享资料？引用它的书项目将不再注入。", func() {
					c.delete(id)
					c.closeModal()
				})
			})
		}
		ui.Spacer().Style(style.Grow(1))
		kit.QuietButton("取消").Style(style.Height(ControlHeightLarge)).OnClick(func() {
			c.closeModal()
		})
		kit.PrimaryButton("保存").OnClick(func() {
			c.saveDraft()
		})
	})
}

func (c *sharedSourcesController) saveDraft() {
	draft := &c.draft
	draft.Name = strings.TrimSpace(draft.Name)
	if draft.Name == "" {
		c.app.Toast("请填写共享资料名称")
		return
	}
	draft.Content = strings.TrimSpace(draft.Content)
	if draft.Content == "" {
		c.app.Toast("共享资料内容为空")
		return
	}
	if draft.SendWholeSource {
		draft.PromptStartCodePoint = -1
		draft.PromptEndCodePoint = -1
	} else {
		total := utf8.RuneCountInString(draft.Content)
		start, startErr := strconv.Atoi(strings.TrimSpace(c.start))
		end, endErr := strconv.Atoi(strings.TrimSpace(c.end))
		if startErr != nil || endErr != nil || start < 0 || end <= start {
			c.app.Toast("截取范围无效")
			return
		}
		if end > total {
			end = total
		}
		if start >= end {
			c.app.Toast("截取范围超出正文")
			return
		}
		draft.PromptStartCodePoint = start
		draft.PromptEndCodePoint = end
	}
	draft.EnabledForPrompt = true
	draft.ImportedAt = models.Now().UnixMilli()
	candidate := slices.Clone(c.docs)
	if c.isNew {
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
	if !c.commit(candidate) {
		return
	}
	c.isNew = false
	if s := c.app.session; s != nil && c.byID(draft.ID) != nil {
		c.link(s, draft.ID, true)
	}
	c.closeModal()
	c.draft = models.LocalSourceDocument{}
	c.app.Toast("共享资料已保存")
}

func (c *sharedSourcesController) delete(id string) {
	if c.app.archive.fullImportBusy {
		c.app.Toast("正在恢复全量存档，请稍候")
		return
	}
	next := slices.DeleteFunc(slices.Clone(c.docs), func(doc models.LocalSourceDocument) bool {
		return doc.ID == id
	})
	if !c.commit(next) {
		return
	}
	if s := c.app.session; s != nil {
		s.Payload.SharedSourceIDs = removeString(s.Payload.SharedSourceIDs, id)
		s.scheduleSave(c.app)
	}
	c.app.Toast("已删除共享资料")
}
