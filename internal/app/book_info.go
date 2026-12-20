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
	a.invalidateCover("bookinfo:" + a.bookInfoID)
	a.bookInfoID = project.ID
	a.invalidateCover("bookinfo:" + project.ID)
	a.bookTitleDraft = project.Title
	a.bookSynopsisDraft = project.Synopsis
	a.bookCoverPayload = ""
	if project.CoverImagePayload != nil {
		a.bookCoverPayload = *project.CoverImagePayload
	} else if project.CoverImageExternal {
		cover, err := a.store.LoadProjectCover(project.ID)
		if err != nil {
			a.Error("读取封面失败：" + err.Error())
		} else {
			a.bookCoverPayload = cover
		}
	}
	a.bookInfoOpen = true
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
		if a.bookCoverPayload == "" {
			project.CoverImagePayload = nil
			project.CoverImageExternal = false
			if err := a.store.DeleteProjectCover(project.ID); err != nil {
				a.Error("移除封面失败：" + err.Error())
				return
			}
		} else {
			payload := a.bookCoverPayload
			project.CoverImagePayload = &payload
			project.CoverImageExternal = true
		}
		project.UpdatedAt = models.Now()
		if err := a.store.SaveProject(project); err != nil {
			a.Error("保存书项目信息失败：" + err.Error())
			return
		}
		project.CoverImagePayload = nil
		project.CoverImageExternal = a.bookCoverPayload != ""
		a.projects[i] = project
		if a.session != nil && a.session.Project.ID == project.ID {
			a.session.Project = project
		}
		a.invalidateCover("project:" + project.ID)
		a.invalidateCover("bookinfo:" + project.ID)
		a.rebuildBranchCounts()
		a.bookInfoOpen = false
		a.bookCoverPayload = ""
		a.Toast("书项目信息已更新")
		return
	}
	a.bookInfoOpen = false
	a.bookCoverPayload = ""
}

func (a *App) pickBookCover() {
	a.showOpenFile("选择封面", []string{"png", "jpg", "jpeg", "webp"}, a.applyBookCover)
}

// applyBookCover reads the picture off the UI thread: an 8 MB file from a slow disk
// plus a decode is long enough to be seen as a frozen dialog, and the rest of this
// package already splits its imports the same way.
func (a *App) applyBookCover(path string) {
	go func() {
		payload, err := readCoverImage(path)
		a.runOnUI(func() {
			if a.closed.Load() {
				return
			}
			if err != nil {
				a.Error(err.Error())
				return
			}
			a.bookCoverPayload = payload
			a.invalidateCover("bookinfo:" + a.bookInfoID)
			a.Invalidate()
		})
	}()
}

// readCoverImage is the blocking half of the cover import: stat, the size guard,
// the read and the decode that proves the file is a picture.
func readCoverImage(path string) (string, error) {
	data, err := readFileWithin(path, maxCoverBytes, "封面图片")
	if err != nil {
		return "", err
	}
	if _, err := ui.DecodeBitmapScaled(data, maxCoverDisplaySide); err != nil {
		return "", fmt.Errorf("不支持的图片格式")
	}
	return base64.StdEncoding.EncodeToString(data), nil
}

func (a *App) bookInfoDialog(c *ui.Context) {
	p := deskPalette(c.Theme())
	kit.ModalShell(c, &a.bookInfoOpen, 460, func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "书项目信息").FontSize(TypeHeadingSize).FontWeight(600).Grow(1)
			if textAction(c, "关闭").Clicked() {
				a.bookInfoOpen = false
				a.bookCoverPayload = ""
			}
		})
		ui.Text(c, "书名与简介会显示在书架和工作台。").FontSize(TypeCaptionSize).TextColor(p.InkMuted)
		kit.TextInput(c, &a.bookTitleDraft).Label("书名").Placeholder("未命名书项目")
		ui.Text(c, "简介").FontSize(TypeCaptionSize).TextColor(p.InkMuted)
		kit.TextArea(c, &a.bookSynopsisDraft).Height(92).Placeholder("一句话介绍这本书")
		ui.Text(c, "封面").FontSize(TypeCaptionSize).TextColor(p.InkMuted)
		ui.Row(c).FillWidth().Gap(Space2).AlignItems(ui.Center).Children(func() {
			if source := a.coverImageFor("bookinfo:"+a.bookInfoID, a.bookCoverPayload); source != nil {
				ui.Image(c, source).Size(48, 64).Fit(ui.Cover).Radius(RadiusMark)
			} else {
				ui.Box(c).Size(48, 64).Radius(RadiusMark).Background(p.Field).Border(1, p.Rule)
			}
			if textAction(c, "选择图片…").Clicked() {
				a.pickBookCover()
			}
			if a.bookCoverPayload != "" && textAction(c, "移除封面").Clicked() {
				a.bookCoverPayload = ""
				a.invalidateCover("bookinfo:" + a.bookInfoID)
			}
		})
		ui.Row(c).FillWidth().Gap(Space2).AlignItems(ui.Center).Children(func() {
			ui.Spacer(c).Grow(1)
			if kit.QuietButton(c, "取消").Height(ControlHeightLarge).Clicked() {
				a.bookInfoOpen = false
				a.bookCoverPayload = ""
			}
			if primaryButton(c, "保存").Clicked() {
				a.saveBookInfo()
			}
		})
	})
}
