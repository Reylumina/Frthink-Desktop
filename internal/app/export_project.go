package app

import (
	"io"
	"strings"

	frarchive "frthink/internal/core/archive"
	"frthink/internal/core/backup"
	"frthink/internal/core/models"
	"frthink/internal/core/store"
)

// exportProject writes a book without opening it. The shelf can hand over a
// copy while another book is open, which is what its card menu offers; an open
// book goes through ExportCurrentProject so the live document is what gets
// saved.
func (a *App) exportProject(project models.Project) {
	if a.session != nil && a.session.Project.ID == project.ID {
		a.archive.exportCurrentProject()
		return
	}
	st := a.store
	project = models.CloneProject(project)
	settings := a.snapshot()
	a.Toast("正在导出书项目…")
	go func() {
		item, err := backup.ReadExportProject(st, settings, project)
		var data []byte
		if err == nil {
			data, err = frarchive.ExportProjectJSON(
				item.Project, item.Payload, item.Universe, item.Source,
				item.Translations, item.Narrative, item.StoryGraph,
			)
		}
		a.runOnUI(func() {
			if err != nil {
				a.Error(err.Error())
				return
			}
			a.fileDialog.showSaveFile("导出书项目", projectExportName(project.Title, "json"), []string{"json"}, func(path string) {
				go func() {
					err := store.WriteFileAtomic(path, func(w io.Writer) error {
						_, err := w.Write(data)
						return err
					})
					a.runOnUI(func() {
						if err != nil {
							a.Error("写入存档失败：" + err.Error())
							return
						}
						a.Toast("已导出书项目 JSON")
					})
				}()
			})
		})
	}()
}

// exportProjectBody writes a book's manuscript as plain text without opening it.
func (a *App) exportProjectBody(project models.Project) {
	if a.session != nil && a.session.Project.ID == project.ID {
		a.exportManuscript(a.session)
		return
	}
	st := a.store
	a.Toast("正在导出正文…")
	go func() {
		text, _, err := st.LoadBody(project.ID)
		a.runOnUI(func() {
			if err != nil {
				a.Error("读取正文失败：" + err.Error())
				return
			}
			text = models.NormalizeBody(text).Text
			if strings.TrimSpace(text) == "" {
				a.Error("这本作品暂无可导出的正文。")
				return
			}
			a.fileDialog.showSaveFile("导出正文", projectExportName(project.Title, "txt"), []string{"txt"}, func(path string) {
				go func() {
					err := store.WriteFileAtomic(path, func(w io.Writer) error {
						_, err := io.WriteString(w, text)
						return err
					})
					a.runOnUI(func() {
						if err != nil {
							a.Error("写入正文失败：" + err.Error())
							return
						}
						a.Toast("已导出正文")
					})
				}()
			})
		})
	}()
}
