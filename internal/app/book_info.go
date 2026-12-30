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
	projectID     *ui.Signal[string]
	rev           ui.Signal[uint64]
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
		app:       a,
		projectID: ui.NewSignal(""),
	}
}

func (b *bookInfoController) bumpRev() {
	if b.app == nil || b.app.closed.Load() {
		return
	}
	postSignal(b.app, func() {
		b.rev.Set(b.rev.Peek() + 1)
	})
}

func (b *bookInfoController) isOpen() bool {
	return b.projectID != nil && b.projectID.Peek() != ""
}

func (b *bookInfoController) setOpenID(id string) {
	if b.projectID == nil {
		return
	}
	postSignal(b.app, func() {
		b.projectID.Set(id)
	})
}

func (b *bookInfoController) begin(project models.Project) {
	wasOpen := b.isOpen()
	b.close()
	b.id = project.ID
	b.titleDraft = project.Title
	b.synopsisDraft = project.Synopsis
	b.coverPayload = ""
	b.coverDirty = false
	b.coverLoading = false
	b.beginCover(project)
	b.setOpenID(project.ID)
	if wasOpen {
		b.bumpRev()
	}
}

func (b *bookInfoController) beginCover(project models.Project) {
	if project.CoverImagePayload != nil {
		b.coverPayload = *project.CoverImagePayload
		_ = b.app.shelf.coverImageFor("bookinfo:"+project.ID, b.coverPayload)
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
	cover, err := b.app.ws.LoadCover(project.ID)
	if err != nil {
		b.app.Error("读取封面失败：" + err.Error())
		return
	}
	b.coverPayload = cover
	if cover != "" {
		_ = b.app.shelf.coverImageFor("bookinfo:"+project.ID, cover)
	}
}

func (b *bookInfoController) loadCoverAsync(id string) {
	seq := b.nextCoverSeq()
	b.coverLoading = true
	ws := b.app.ws
	go func() {
		raw, err := ws.LoadCover(id)
		var source ui.ImageSource
		bytes := 0
		if err == nil && strings.TrimSpace(raw) != "" {
			source, bytes = decodeCoverPayload(raw)
		}
		b.app.runOnUI(func() {
			if b.app.closed.Load() || b.coverLoadSeq != seq || b.id != id || !b.isOpen() {
				return
			}
			b.coverLoading = false
			if err != nil {
				b.app.Error("读取封面失败：" + err.Error())
				b.bumpRev()
				return
			}
			b.coverPayload = raw
			key := "bookinfo:" + id
			b.app.shelf.invalidateCover(key)
			switch {
			case strings.TrimSpace(raw) == "":
			case source != nil:
				b.app.shelf.putCoverEntry(key, coverCacheEntry{state: coverReady, source: source, bytes: bytes})
			default:
				b.app.shelf.putCoverEntry(key, coverCacheEntry{state: coverFailed})
			}
			b.bumpRev()
		})
	}()
}

func (b *bookInfoController) save() {
	title := strings.TrimSpace(b.titleDraft)
	if title == "" {
		title = models.UntitledTitle
	}
	synopsis := strings.TrimSpace(b.synopsisDraft)
	projects := &b.app.shelf.projects
	i := slices.IndexFunc(*projects, func(project models.Project) bool {
		return project.ID == b.id
	})
	if i < 0 {
		b.close()
		return
	}
	ws := b.app.ws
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
			if err := ws.DeleteCover(project.ID); err != nil {
				b.app.Error("移除封面失败：" + err.Error())
				return
			}
		}
	}
	project.UpdatedAt = models.Now()
	if err := ws.SaveProject(project); err != nil {
		b.app.Error("保存书项目信息失败：" + err.Error())
		return
	}
	project.CoverImagePayload = nil
	b.app.shelf.mutateProjects(func(list *[]models.Project) bool {
		idx := slices.IndexFunc(*list, func(candidate models.Project) bool {
			return candidate.ID == project.ID
		})
		if idx < 0 {
			return false
		}
		(*list)[idx] = project
		return true
	})
	if s := b.app.session; s != nil && s.Project.ID == project.ID {
		s.Project = project
	}
	b.app.shelf.invalidateCover("project:" + project.ID)
	b.app.shelf.invalidateCover("bookinfo:" + project.ID)
	b.app.shelf.bumpCoverRev()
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
			if targetID != "" && (b.id != targetID || !b.isOpen() || b.coverLoadSeq != seq) {
				return
			}
			if err != nil {
				b.coverLoading = false
				b.app.Error(err.Error())
				b.bumpRev()
				return
			}
			b.coverPayload = payload
			b.coverDirty = true
			b.coverLoading = false
			if targetID != "" {
				key := "bookinfo:" + targetID
				b.app.shelf.invalidateCover(key)
				if source != nil {
					b.app.shelf.putCoverEntry(key, coverCacheEntry{state: coverReady, source: source, bytes: bytes})
				} else {
					b.app.shelf.putCoverEntry(key, coverCacheEntry{state: coverFailed})
				}
			}
			b.bumpRev()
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
	ui.Dynamic(func() {
		b.rev.Get()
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
				b.app.shelf.invalidateCover("bookinfo:" + b.id)
				b.bumpRev()
			},
			OnSave: b.save,
		})
	})
}

func (b *bookInfoController) nextCoverSeq() uint64 {
	b.coverLoadSeq++
	return b.coverLoadSeq
}

func (b *bookInfoController) coverSource() ui.ImageSource {
	if !b.isOpen() || b.id == "" || b.coverPayload == "" {
		return nil
	}
	key := "bookinfo:" + b.id
	if entry, ok := b.app.shelf.coverCache[key]; ok {
		if entry.state == coverReady {
			b.app.shelf.touchCoverOrder(key)
			return entry.source
		}
		return nil
	}
	return b.app.shelf.coverImageFor(key, b.coverPayload)
}

func (b *bookInfoController) hasStaleState() bool {
	return b.id != "" || b.coverPayload != "" || b.coverDirty || b.coverLoading
}

// close closes the sheet, drops its transient drafts and invalidates
// the dialog-only cover cache entry.
func (b *bookInfoController) close() {
	if b.id != "" {
		b.app.shelf.invalidateCover("bookinfo:" + b.id)
	}
	b.coverLoadSeq++
	b.setOpenID("")
	b.id = ""
	b.titleDraft = ""
	b.synopsisDraft = ""
	b.coverPayload = ""
	b.coverDirty = false
	b.coverLoading = false
}
