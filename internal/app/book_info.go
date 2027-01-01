package app

import (
	"encoding/base64"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/app/bookinfoview"
	"frthink/internal/core/models"
)

// bookInfoController holds the book-info editor dialog's draft fields and cover
// loading state.
type bookInfoController struct {
	host          controllerRuntimeHost
	shelf         bookInfoShelf
	fileDialog    *fileDialogController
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

func newBookInfoController(host controllerRuntimeHost, shelf bookInfoShelf, fileDialog *fileDialogController) *bookInfoController {
	return &bookInfoController{
		host:       host,
		shelf:      shelf,
		fileDialog: fileDialog,
		projectID:  ui.NewSignal(""),
	}
}

func (b *bookInfoController) bumpRev() {
	if b.host.lifecycleContext().Err() != nil {
		return
	}
	b.host.postSignal(func() {
		b.rev.Set(b.rev.Peek() + 1)
	})
}

func (b *bookInfoController) isOpen() bool {
	return b.projectID.Peek() != ""
}

func (b *bookInfoController) setOpenID(id string) {
	b.host.postSignal(func() {
		b.projectID.Set(id)
	})
}

func (b *bookInfoController) begin(project models.Project) {
	wasOpen := b.isOpen()
	b.Close()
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
		_ = b.shelf.coverImageFor("bookinfo:"+project.ID, b.coverPayload)
		return
	}
	if !project.CoverImageExternal {
		return
	}
	if b.host.Window() != nil {
		b.loadCoverAsync(project.ID)
		return
	}
	b.loadCoverSync(project)
}

func (b *bookInfoController) loadCoverSync(project models.Project) {
	cover, err := b.host.Workspace().LoadCover(project.ID)
	if err != nil {
		b.host.Error("读取封面失败：" + err.Error())
		return
	}
	b.coverPayload = cover
	if cover != "" {
		_ = b.shelf.coverImageFor("bookinfo:"+project.ID, cover)
	}
}

func (b *bookInfoController) loadCoverAsync(id string) {
	seq := b.nextCoverSeq()
	b.coverLoading = true
	ws := b.host.Workspace()
	go func() {
		raw, err := ws.LoadCover(id)
		var source ui.ImageSource
		bytes := 0
		if err == nil && strings.TrimSpace(raw) != "" {
			source, bytes = decodeCoverPayload(raw)
		}
		b.host.runOnUI(func() {
			if b.host.lifecycleContext().Err() != nil || b.coverLoadSeq != seq || b.id != id || !b.isOpen() {
				return
			}
			b.coverLoading = false
			if err != nil {
				b.host.Error("读取封面失败：" + err.Error())
				b.bumpRev()
				return
			}
			b.coverPayload = raw
			key := "bookinfo:" + id
			b.shelf.invalidateCover(key)
			switch {
			case strings.TrimSpace(raw) == "":
			case source != nil:
				b.shelf.putCoverEntry(key, coverCacheEntry{state: coverReady, source: source, bytes: bytes})
			default:
				b.shelf.putCoverEntry(key, coverCacheEntry{state: coverFailed})
			}
			b.bumpRev()
		})
	}()
}

func (b *bookInfoController) Save() {
	title := strings.TrimSpace(b.titleDraft)
	if title == "" {
		title = models.UntitledTitle
	}
	synopsis := strings.TrimSpace(b.synopsisDraft)
	project, ok := b.shelf.projectByID(b.id)
	if !ok {
		b.Close()
		return
	}
	ws := b.host.Workspace()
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
				b.host.Error("移除封面失败：" + err.Error())
				return
			}
		}
	}
	project.UpdatedAt = models.Now()
	if err := ws.SaveProject(project); err != nil {
		b.host.Error("保存书项目信息失败：" + err.Error())
		return
	}
	project.CoverImagePayload = nil
	b.shelf.replaceProject(project)
	if s := b.host.Session(); s != nil && s.Project.ID == project.ID {
		s.Project = project
	}
	b.shelf.invalidateCover("project:" + project.ID)
	b.shelf.invalidateCover("bookinfo:" + project.ID)
	b.shelf.bumpCoverRev()
	b.Close()
	b.host.Toast("书项目信息已更新")
	b.host.invalidateSidebar()
}

func (b *bookInfoController) PickCover() {
	b.fileDialog.showOpenFile("选择封面", []string{"png", "jpg", "jpeg", "webp"}, b.applyCover)
}

func (b *bookInfoController) RemoveCover() {
	b.coverPayload = ""
	b.coverDirty = true
	b.coverLoading = false
	b.coverLoadSeq++
	b.shelf.invalidateCover("bookinfo:" + b.id)
	b.bumpRev()
}

// applyCover reads the picture off the UI thread: an 8 MB file from a slow disk
// plus a decode is long enough to be seen as a frozen dialog, and the rest of this
// package already splits its imports the same way.
func (b *bookInfoController) applyCover(path string) {
	targetID := b.id
	seq := b.nextCoverSeq()
	go func() {
		payload, source, bytes, err := readCoverImageBitmap(path)
		b.host.runOnUI(func() {
			b.finishApplyCover(targetID, seq, coverBitmap{
				payload: payload,
				source:  source,
				bytes:   bytes,
				err:     err,
			})
		})
	}()
}

type coverBitmap struct {
	payload string
	source  ui.ImageSource
	bytes   int
	err     error
}

func (b *bookInfoController) finishApplyCover(targetID string, seq uint64, bitmap coverBitmap) {
	if b.host.lifecycleContext().Err() != nil {
		return
	}
	if targetID != "" && (b.id != targetID || !b.isOpen() || b.coverLoadSeq != seq) {
		return
	}
	if bitmap.err != nil {
		b.coverLoading = false
		b.host.Error(bitmap.err.Error())
		b.bumpRev()
		return
	}
	b.coverPayload = bitmap.payload
	b.coverDirty = true
	b.coverLoading = false
	b.recordCoverCache(targetID, bitmap)
	b.bumpRev()
}

func (b *bookInfoController) recordCoverCache(targetID string, bitmap coverBitmap) {
	if targetID == "" {
		return
	}
	key := "bookinfo:" + targetID
	b.shelf.invalidateCover(key)
	if bitmap.source != nil {
		b.shelf.putCoverEntry(key, coverCacheEntry{state: coverReady, source: bitmap.source, bytes: bitmap.bytes})
		return
	}
	b.shelf.putCoverEntry(key, coverCacheEntry{state: coverFailed})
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
			Actions:       b,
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
	if entry, ok := b.shelf.coverEntry(key); ok {
		if entry.state == coverReady {
			b.shelf.touchCoverOrder(key)
			return entry.source
		}
		return nil
	}
	return b.shelf.coverImageFor(key, b.coverPayload)
}

func (b *bookInfoController) hasStaleState() bool {
	return b.id != "" || b.coverPayload != "" || b.coverDirty || b.coverLoading
}

// Close closes the sheet, drops its transient drafts and invalidates
// the dialog-only cover cache entry.
func (b *bookInfoController) Close() {
	if b.id != "" {
		b.shelf.invalidateCover("bookinfo:" + b.id)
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
