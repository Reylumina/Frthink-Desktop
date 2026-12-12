package app

import (
	"os"
	"strings"

	frarchive "frthink/internal/core/archive"
	"frthink/internal/core/models"
)

// exportProject writes a book without opening it. The shelf can hand over a
// copy while another book is open, which is what its card menu offers; an open
// book goes through ExportCurrentProject so the editor's buffer is what gets
// saved.
func (a *App) exportProject(project models.Project) {
	if a.session != nil && a.session.Project.ID == project.ID {
		a.exportCurrentProject()
		return
	}
	st := a.store
	settings := a.settings
	a.Toast("正在导出书项目…")
	go func() {
		item, err := readExportProject(st, settings, project)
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
			a.showSaveFile("导出书项目", projectExportName(project.Title, "json"), []string{"json"}, func(path string) {
				go func() {
					err := os.WriteFile(path, data, 0o600)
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
			if strings.TrimSpace(text) == "" {
				a.Error("这本作品暂无可导出的正文。")
				return
			}
			a.showSaveFile("导出正文", projectExportName(project.Title, "txt"), []string{"txt"}, func(path string) {
				go func() {
					err := os.WriteFile(path, []byte(text), 0o644)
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
