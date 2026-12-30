package app

import (
	"encoding/base64"
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/app/bookinfoview"
	"frthink/internal/core/models"
)

// bookInfoController holds the book-info editor dialog's draft fields and cover
// loading state.
type bookInfoController struct {
	app           *App
	open          *ui.Signal[bool]
	id            string
	titleDraft    string
	synopsisDraft string
	coverPayload  string
	coverDirty    bool
	coverLoading  bool
	coverLoadSeq  uint64
}

func newBookInfoController(a *App) *bookInfoController {
	return &bookInfoController{
		app:  a,
		open: ui.NewSignal(false),
	}
}

func (b *bookInfoController) setOpen(open bool) {
	if b.open == nil {
		return
	}
	postSignal(b.app, func() {
		b.open.Set(open)
	})
}

func (b *bookInfoController) begin(project models.Project) {
	wasOpen := b.open.Peek()
	b.close()
	b.id = project.ID
	b.titleDraft = project.Title
	b.synopsisDraft = project.Synopsis
	b.coverPayload = ""
	b.coverDirty = false
	b.coverLoading = false
	b.beginCover(project)
	b.setOpen(true)
	if wasOpen {
		b.app.invalidateDialogs()
	}
}

func (b *bookInfoController) beginCover(project models.Project) {
	if project.CoverImagePayload != nil {
		b.coverPayload = *project.CoverImagePayload
		_ = b.app.coverImageFor("bookinfo:"+project.ID, b.coverPayload)
		return
	}
	if !project.CoverImageExternal {
		return
	}
	if b.app.window != nil {
		b.loadCoverAsync(project.ID)
		return
	}
	b.loadCoverSync(project)
}

func (b *bookInfoController) loadCoverSync(project models.Project) {
	cover, err := b.app.store.LoadProjectCover(project.ID)
	if err != nil {
		b.app.Error("读取封面失败：" + err.Error())
		return
	}
	b.coverPayload = cover
	if cover != "" {
		_ = b.app.coverImageFor("bookinfo:"+project.ID, cover)
	}
}

func (b *bookInfoController) loadCoverAsync(id string) {
	seq := b.nextCoverSeq()
	b.coverLoading = true
	st := b.app.store
	go func() {
		raw, err := st.LoadProjectCover(id)
		var source ui.ImageSource
		bytes := 0
		if err == nil && strings.TrimSpace(raw) != "" {
			source, bytes = decodeCoverPayload(raw)
		}
		b.app.runOnUI(func() {
			if b.app.closed.Load() || b.coverLoadSeq != seq || b.id != id || !b.open.Peek() {
				return
			}
			b.coverLoading = false
			if err != nil {
				b.app.Error("读取封面失败：" + err.Error())
				b.app.invalidateDialogs()
				return
			}
			b.coverPayload = raw
			key := "bookinfo:" + id
			b.app.invalidateCover(key)
			switch {
			case strings.TrimSpace(raw) == "":
			case source != nil:
				b.app.putCoverEntry(key, coverCacheEntry{state: coverReady, source: source, bytes: bytes})
			default:
				b.app.putCoverEntry(key, coverCacheEntry{state: coverFailed})
			}
			b.app.invalidateDialogs()
		})
	}()
}

func (b *bookInfoController) save() {
	title := strings.TrimSpace(b.titleDraft)
	if title == "" {
		title = models.UntitledTitle
	}
	synopsis := strings.TrimSpace(b.synopsisDraft)
	projects := &b.app.projects
	i := slices.IndexFunc(*projects, func(project models.Project) bool {
		return project.ID == b.id
	})
	if i < 0 {
		b.close()
		return
	}
	st := b.app.store
	project := (*projects)[i]
	project.Title = title
	project.Synopsis = synopsis
	if !b.coverLoading {
		switch {
		case b.coverPayload != "":
			payload := b.coverPayload
			project.CoverImagePayload = &payload
			project.CoverImageExternal = true
		case b.coverDirty || !project.CoverImageExternal:
			project.CoverImagePayload = nil
			project.CoverImageExternal = false
			if err := st.DeleteProjectCover(project.ID); err != nil {
				b.app.Error("移除封面失败：" + err.Error())
				return
			}
		}
	}
	project.UpdatedAt = models.Now()
	if err := st.SaveProject(project); err != nil {
		b.app.Error("保存书项目信息失败：" + err.Error())
		return
	}
	project.CoverImagePayload = nil
	(*projects)[i] = project
	b.app.bumpProjectsRev()
	if s := b.app.session; s != nil && s.Project.ID == project.ID {
		s.Project = project
	}
	b.app.invalidateCover("project:" + project.ID)
	b.app.invalidateCover("bookinfo:" + project.ID)
	b.app.bumpCoverRev()
	b.app.rebuildBranchCounts()
	b.close()
	b.app.Toast("书项目信息已更新")
	b.app.invalidateSidebar()
}

func (b *bookInfoController) pickCover() {
	b.app.fileDialog.showOpenFile("选择封面", []string{"png", "jpg", "jpeg", "webp"}, b.applyCover)
}

// applyCover reads the picture off the UI thread: an 8 MB file from a slow disk
// plus a decode is long enough to be seen as a frozen dialog, and the rest of this
// package already splits its imports the same way.
func (b *bookInfoController) applyCover(path string) {
	targetID := b.id
	seq := b.nextCoverSeq()
	go func() {
		payload, source, bytes, err := readCoverImageBitmap(path)
		b.app.runOnUI(func() {
			if b.app.closed.Load() {
				return
			}
			if targetID != "" && (b.id != targetID || !b.open.Peek() || b.coverLoadSeq != seq) {
				return
			}
			if err != nil {
				b.coverLoading = false
				b.app.Error(err.Error())
				b.app.invalidateDialogs()
				return
			}
			b.coverPayload = payload
			b.coverDirty = true
			b.coverLoading = false
			if targetID != "" {
				key := "bookinfo:" + targetID
				b.app.invalidateCover(key)
				if source != nil {
					b.app.putCoverEntry(key, coverCacheEntry{state: coverReady, source: source, bytes: bytes})
				} else {
					b.app.putCoverEntry(key, coverCacheEntry{state: coverFailed})
				}
			}
			b.app.invalidateDialogs()
		})
	}()
}

// readCoverImage is the blocking half of the cover import: stat, the size guard,
// the read and the decode that proves the file is a picture.
func readCoverImage(path string) (string, error) {
	payload, _, _, err := readCoverImageBitmap(path)
	return payload, err
}

func readCoverImageBitmap(path string) (string, ui.ImageSource, int, error) {
	data, err := readFileWithin(path, maxCoverBytes, "封面图片")
	if err != nil {
		return "", nil, 0, err
	}
	source, err := ui.DecodeBitmapScaled(data, maxCoverDisplaySide)
	if err != nil || source == nil {
		return "", nil, 0, fmt.Errorf("不支持的图片格式")
	}
	width, height := ui.ImageSize(source)
	return base64.StdEncoding.EncodeToString(data), source, max(int(width*height)*4, 1), nil
}

func (b *bookInfoController) dialog() {
	bookinfoview.Render(bookinfoview.Props{
		TitleDraft:    &b.titleDraft,
		SynopsisDraft: &b.synopsisDraft,
		Cover:         b.coverSource(),
		HasCover:      b.coverPayload != "",
		OnClose:       b.close,
		OnPickCover:   b.pickCover,
		OnRemoveCover: func() {
			b.coverPayload = ""
			b.coverDirty = true
			b.coverLoading = false
			b.coverLoadSeq++
			b.app.invalidateCover("bookinfo:" + b.id)
			b.app.invalidateDialogs()
		},
		OnSave: b.save,
	})
}

func (b *bookInfoController) nextCoverSeq() uint64 {
	b.coverLoadSeq++
	return b.coverLoadSeq
}

func (b *bookInfoController) coverSource() ui.ImageSource {
	if !b.open.Peek() || b.id == "" || b.coverPayload == "" {
		return nil
	}
	key := "bookinfo:" + b.id
	if entry, ok := b.app.coverCache[key]; ok {
		if entry.state == coverReady {
			b.app.touchCoverOrder(key)
			return entry.source
		}
		return nil
	}
	return b.app.coverImageFor(key, b.coverPayload)
}

func (b *bookInfoController) hasStaleState() bool {
	return b.id != "" || b.coverPayload != "" || b.coverDirty || b.coverLoading
}

// close closes the sheet, drops its transient drafts and invalidates
// the dialog-only cover cache entry.
func (b *bookInfoController) close() {
	if b.id != "" {
		b.app.invalidateCover("bookinfo:" + b.id)
	}
	b.coverLoadSeq++
	b.setOpen(false)
	b.id = ""
	b.titleDraft = ""
	b.synopsisDraft = ""
	b.coverPayload = ""
	b.coverDirty = false
	b.coverLoading = false
}
