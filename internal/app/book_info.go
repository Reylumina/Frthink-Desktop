package app

import (
	"encoding/base64"
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/kit"
)

// bookInfoState holds the book-info editor dialog's draft fields and cover
// loading state.
type bookInfoState struct {
	bookInfoOpen      *ui.Signal[bool]
	bookInfoID        string
	bookTitleDraft    string
	bookSynopsisDraft string
	bookCoverPayload  string
	bookCoverDirty    bool
	bookCoverLoading  bool
	bookCoverLoadSeq  uint64
}

func (a *App) beginBookInfo(project models.Project) {
	wasOpen := a.bookInfoOpen.Peek()
	a.closeBookInfo()
	a.bookInfoID = project.ID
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
					if a.closed.Load() || a.bookCoverLoadSeq != seq || a.bookInfoID != id || !a.bookInfoOpen.Peek() {
						return
					}
					a.bookCoverLoading = false
					if err != nil {
						a.Error("读取封面失败：" + err.Error())
						a.invalidateDialogs()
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
					a.invalidateDialogs()
				})
			}()
		}
	}
	writeSignal(a, a.bookInfoOpen, true)
	if wasOpen {
		a.invalidateDialogs()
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
		a.invalidateSidebar()
		a.Invalidate()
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
			if targetID != "" && (a.bookInfoID != targetID || !a.bookInfoOpen.Peek() || a.bookCoverLoadSeq != seq) {
				return
			}
			if err != nil {
				a.bookCoverLoading = false
				a.Error(err.Error())
				a.invalidateDialogs()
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
			a.invalidateDialogs()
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

func (a *App) bookInfoDialog() {
	c := ui.Current()
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
		ui.Text("书项目信息").Style(style.FontSize(TypeHeadingSize), style.FontWeight(600), style.Grow(1))
		textAction("关闭").OnClick(func() {
			a.closeBookInfo()
		})
	})
	ui.Text("书名与简介会显示在书架和工作台。").Style(
		style.FontSize(TypeCaptionSize),
		style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
	)
	kit.TextInput(&a.bookTitleDraft).Label("书名").Placeholder("未命名书项目")
	ui.Text("简介").Style(
		style.FontSize(TypeCaptionSize),
		style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
	)
	kit.TextArea(&a.bookSynopsisDraft).Style(style.Height(92)).Placeholder("一句话介绍这本书")
	ui.Text("封面").Style(
		style.FontSize(TypeCaptionSize),
		style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
	)
	ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Center)).Children(func() {
		if source := a.bookInfoCoverSource(); source != nil {
			ui.Image(func() ui.ImageSource { return source }).Fit(ui.Cover).Style(
				style.Width(48),
				style.Height(64),
				style.Radius(RadiusMark),
			)
		} else {
			ui.Box().Style(
				style.Width(48),
				style.Height(64),
				style.Radius(RadiusMark),
				deskStyle(c, func(p palette) style.Attr {
					return style.Of(
						style.Background(p.Field),
						style.BorderWidth(1),
						style.BorderColor(p.Rule),
					)
				}),
			)
		}
		textAction("选择图片…").OnClick(func() {
			a.pickBookCover()
		})
		if a.bookCoverPayload != "" {
			textAction("移除封面").OnClick(func() {
				a.bookCoverPayload = ""
				a.bookCoverDirty = true
				a.bookCoverLoading = false
				a.bookCoverLoadSeq++
				a.invalidateCover("bookinfo:" + a.bookInfoID)
				a.invalidateDialogs()
			})
		}
	})
	ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Center)).Children(func() {
		ui.Spacer().Style(style.Grow(1))
		kit.QuietButton("取消").Style(style.Height(ControlHeightLarge)).OnClick(func() {
			a.closeBookInfo()
		})
		primaryButton("保存").OnClick(func() {
			a.saveBookInfo()
		})
	})
}

func (a *App) nextBookCoverSeq() uint64 {
	a.bookCoverLoadSeq++
	return a.bookCoverLoadSeq
}

func (a *App) bookInfoCoverSource() ui.ImageSource {
	if !a.bookInfoOpen.Peek() || a.bookInfoID == "" || a.bookCoverPayload == "" {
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
	writeSignal(a, a.bookInfoOpen, false)
	a.bookInfoID = ""
	a.bookTitleDraft = ""
	a.bookSynopsisDraft = ""
	a.bookCoverPayload = ""
	a.bookCoverDirty = false
	a.bookCoverLoading = false
}
