package app

import (
	"encoding/base64"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/kit"
)

func (a *App) beginBookInfo(project models.Project) {
	a.closeBookInfo()
	a.bookInfoID = project.ID
	a.bookInfoOpen = true
	a.bookTitleDraft = project.Title
	a.bookSynopsisDraft = project.Synopsis
	a.bookCoverPayload = ""
	a.bookCoverDirty = false
	a.bookCoverLoading = false
	if project.CoverImagePayload != nil {
		a.bookCoverPayload = *project.CoverImagePayload
		_ = a.coverImageFor("bookinfo:"+project.ID, a.bookCoverPayload)
	} else if project.CoverImageExternal {
		if a.window == nil {
			cover, err := a.store.LoadProjectCover(project.ID)
			if err != nil {
				a.Error("读取封面失败：" + err.Error())
			} else {
				a.bookCoverPayload = cover
				if cover != "" {
					_ = a.coverImageFor("bookinfo:"+project.ID, cover)
				}
			}
		} else {
			seq := a.nextBookCoverSeq()
			a.bookCoverLoading = true
			st := a.store
			id := project.ID
			go func() {
				raw, err := st.LoadProjectCover(id)
				var source ui.ImageSource
				bytes := 0
				if err == nil && strings.TrimSpace(raw) != "" {
					source, bytes = decodeCoverPayload(raw)
				}
				a.runOnUI(func() {
					if a.closed.Load() || a.bookCoverLoadSeq != seq || a.bookInfoID != id || !a.bookInfoOpen {
						return
					}
					a.bookCoverLoading = false
					if err != nil {
						a.Error("读取封面失败：" + err.Error())
						a.Invalidate()
						return
					}
					a.bookCoverPayload = raw
					key := "bookinfo:" + id
					a.invalidateCover(key)
					switch {
					case strings.TrimSpace(raw) == "":
					case source != nil:
						a.putCoverEntry(key, coverCacheEntry{state: coverReady, source: source, bytes: bytes})
					default:
						a.putCoverEntry(key, coverCacheEntry{state: coverFailed})
					}
					a.Invalidate()
				})
			}()
		}
	}
}

func (a *App) saveBookInfo() {
	title := strings.TrimSpace(a.bookTitleDraft)
	if title == "" {
		title = models.UntitledTitle
	}
	synopsis := strings.TrimSpace(a.bookSynopsisDraft)
	for i := range a.projects {
		if a.projects[i].ID != a.bookInfoID {
			continue
		}
		project := a.projects[i]
		project.Title = title
		project.Synopsis = synopsis
		if !a.bookCoverLoading {
			switch {
			case a.bookCoverPayload != "":
				payload := a.bookCoverPayload
				project.CoverImagePayload = &payload
				project.CoverImageExternal = true
			case a.bookCoverDirty || !project.CoverImageExternal:
				project.CoverImagePayload = nil
				project.CoverImageExternal = false
				if err := a.store.DeleteProjectCover(project.ID); err != nil {
					a.Error("移除封面失败：" + err.Error())
					return
				}
			}
		}
		project.UpdatedAt = models.Now()
		if err := a.store.SaveProject(project); err != nil {
			a.Error("保存书项目信息失败：" + err.Error())
			return
		}
		project.CoverImagePayload = nil
		a.projects[i] = project
		a.projectsRev++
		if a.session != nil && a.session.Project.ID == project.ID {
			a.session.Project = project
		}
		a.invalidateCover("project:" + project.ID)
		a.invalidateCover("bookinfo:" + project.ID)
		a.rebuildBranchCounts()
		a.closeBookInfo()
		a.Toast("书项目信息已更新")
		return
	}
	a.closeBookInfo()
}

func (a *App) pickBookCover() {
	a.showOpenFile("选择封面", []string{"png", "jpg", "jpeg", "webp"}, a.applyBookCover)
}

// applyBookCover reads the picture off the UI thread: an 8 MB file from a slow disk
// plus a decode is long enough to be seen as a frozen dialog, and the rest of this
// package already splits its imports the same way.
func (a *App) applyBookCover(path string) {
	targetID := a.bookInfoID
	seq := a.nextBookCoverSeq()
	go func() {
		payload, source, bytes, err := readCoverImageBitmap(path)
		a.runOnUI(func() {
			if a.closed.Load() {
				return
			}
			if targetID != "" && (a.bookInfoID != targetID || !a.bookInfoOpen || a.bookCoverLoadSeq != seq) {
				return
			}
			if err != nil {
				a.bookCoverLoading = false
				a.Error(err.Error())
				a.Invalidate()
				return
			}
			a.bookCoverPayload = payload
			a.bookCoverDirty = true
			a.bookCoverLoading = false
			if targetID != "" {
				key := "bookinfo:" + targetID
				a.invalidateCover(key)
				if source != nil {
					a.putCoverEntry(key, coverCacheEntry{state: coverReady, source: source, bytes: bytes})
				} else {
					a.putCoverEntry(key, coverCacheEntry{state: coverFailed})
				}
			}
			a.Invalidate()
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

func (a *App) bookInfoDialog(c *ui.Context) {
	p := deskPalette(c.Theme())
	kit.ModalShell(c, &a.bookInfoOpen, 460, func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "书项目信息").FontSize(TypeHeadingSize).FontWeight(600).Grow(1)
			if textAction(c, "关闭").Clicked() {
				a.closeBookInfo()
			}
		})
		ui.Text(c, "书名与简介会显示在书架和工作台。").FontSize(TypeCaptionSize).TextColor(p.InkMuted)
		kit.TextInput(c, &a.bookTitleDraft).Label("书名").Placeholder("未命名书项目")
		ui.Text(c, "简介").FontSize(TypeCaptionSize).TextColor(p.InkMuted)
		kit.TextArea(c, &a.bookSynopsisDraft).Height(92).Placeholder("一句话介绍这本书")
		ui.Text(c, "封面").FontSize(TypeCaptionSize).TextColor(p.InkMuted)
		ui.Row(c).FillWidth().Gap(Space2).AlignItems(ui.Center).Children(func() {
			if source := a.bookInfoCoverSource(); source != nil {
				ui.Image(c, source).Size(48, 64).Fit(ui.Cover).Radius(RadiusMark)
			} else {
				ui.Box(c).Size(48, 64).Radius(RadiusMark).Background(p.Field).Border(1, p.Rule)
			}
			if textAction(c, "选择图片…").Clicked() {
				a.pickBookCover()
			}
			if a.bookCoverPayload != "" && textAction(c, "移除封面").Clicked() {
				a.bookCoverPayload = ""
				a.bookCoverDirty = true
				a.bookCoverLoading = false
				a.bookCoverLoadSeq++
				a.invalidateCover("bookinfo:" + a.bookInfoID)
			}
		})
		ui.Row(c).FillWidth().Gap(Space2).AlignItems(ui.Center).Children(func() {
			ui.Spacer(c).Grow(1)
			if kit.QuietButton(c, "取消").Height(ControlHeightLarge).Clicked() {
				a.closeBookInfo()
			}
			if primaryButton(c, "保存").Clicked() {
				a.saveBookInfo()
			}
		})
	})
}

func (a *App) nextBookCoverSeq() uint64 {
	a.bookCoverLoadSeq++
	return a.bookCoverLoadSeq
}

func (a *App) bookInfoCoverSource() ui.ImageSource {
	if !a.bookInfoOpen || a.bookInfoID == "" || a.bookCoverPayload == "" {
		return nil
	}
	key := "bookinfo:" + a.bookInfoID
	if entry, ok := a.coverCache[key]; ok {
		if entry.state == coverReady {
			a.touchCoverOrder(key)
			return entry.source
		}
		return nil
	}
	return a.coverImageFor(key, a.bookCoverPayload)
}

// closeBookInfo closes the sheet, drops its transient drafts and invalidates
// the dialog-only cover cache entry.
func (a *App) closeBookInfo() {
	if a.bookInfoID != "" {
		a.invalidateCover("bookinfo:" + a.bookInfoID)
	}
	a.bookCoverLoadSeq++
	a.bookInfoOpen = false
	a.bookInfoID = ""
	a.bookTitleDraft = ""
	a.bookSynopsisDraft = ""
	a.bookCoverPayload = ""
	a.bookCoverDirty = false
	a.bookCoverLoading = false
}
