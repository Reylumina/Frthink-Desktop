package app

import (
	"encoding/base64"
	"fmt"
	"os"
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/kit"
)

func (a *App) beginBookInfo(project models.Project) {
	a.bookInfoID = project.ID
	a.bookTitleDraft = project.Title
	a.bookSynopsisDraft = project.Synopsis
	a.bookCoverPayload = ""
	if project.CoverImagePayload != nil {
		a.bookCoverPayload = *project.CoverImagePayload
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
		} else {
			payload := a.bookCoverPayload
			project.CoverImagePayload = &payload
		}
		project.UpdatedAt = models.Now()
		if err := a.store.SaveProject(project); err != nil {
			a.Error("保存书项目信息失败：" + err.Error())
			return
		}
		a.projects[i] = project
		if a.session != nil && a.session.Project.ID == project.ID {
			a.session.Project = project
		}
		a.rebuildBranchCounts()
		a.bookInfoOpen = false
		a.Toast("书项目信息已更新")
		return
	}
	a.bookInfoOpen = false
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
			if a.closed {
				return
			}
			if err != nil {
				a.Error(err.Error())
				return
			}
			a.bookCoverPayload = payload
			a.Invalidate()
		})
	}()
}

// readCoverImage is the blocking half of the cover import: stat, the size guard,
// the read and the decode that proves the file is a picture.
func readCoverImage(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("读取图片信息失败：%w", err)
	}
	const maxBytes = 8 * 1024 * 1024
	if info.Size() > maxBytes {
		return "", fmt.Errorf("封面图片过大（超过 8 MB）")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("读取图片失败：%w", err)
	}
	if _, err := ui.DecodeImage(data); err != nil {
		return "", fmt.Errorf("不支持的图片格式")
	}
	return base64.StdEncoding.EncodeToString(data), nil
}

func (a *App) bookInfoDialog(c *ui.Context) {
	p := deskPalette(c.Theme())
	kit.ModalShell(c, 460, func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "书项目信息").FontSize(TypeHeadingSize).FontWeight(600).Grow(1)
			if textAction(c, "关闭").Clicked() {
				a.bookInfoOpen = false
			}
		})
		ui.Text(c, "书名与简介会显示在书架和工作台。").FontSize(TypeCaptionSize).TextColor(p.InkMuted)
		kit.TextInput(c, &a.bookTitleDraft).Label("书名").Placeholder("未命名书项目")
		ui.Text(c, "简介").FontSize(TypeCaptionSize).TextColor(p.InkMuted)
		kit.TextArea(c, &a.bookSynopsisDraft).Height(92).Placeholder("一句话介绍这本书")
		ui.Text(c, "封面").FontSize(TypeCaptionSize).TextColor(p.InkMuted)
		ui.Row(c).FillWidth().Gap(Space2).AlignItems(ui.Center).Children(func() {
			if source := a.coverImage(a.bookCoverPayload); source != nil {
				ui.Image(c, source).Size(48, 64).Fit(ui.Cover).Radius(RadiusMark)
			} else {
				ui.Box(c).Size(48, 64).Radius(RadiusMark).Background(p.Field).Border(1, p.Rule)
			}
			if textAction(c, "选择图片…").Clicked() {
				a.pickBookCover()
			}
			if a.bookCoverPayload != "" && textAction(c, "移除封面").Clicked() {
				a.bookCoverPayload = ""
			}
		})
		ui.Row(c).FillWidth().Gap(Space2).AlignItems(ui.Center).Children(func() {
			ui.Spacer(c).Grow(1)
			if kit.QuietButton(c, "取消").Height(ControlHeightLarge).Clicked() {
				a.bookInfoOpen = false
			}
			if primaryButton(c, "保存").Clicked() {
				a.saveBookInfo()
			}
		})
	})
}
