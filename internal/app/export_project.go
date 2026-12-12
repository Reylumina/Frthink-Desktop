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
	a.exportProjectAs(project, false)
}

// exportProjectCompat writes the gzip+base64 envelope the iOS and Android
// clients open.
func (a *App) exportProjectCompat(project models.Project) {
	a.exportProjectAs(project, true)
}

func (a *App) exportProjectAs(project models.Project, compat bool) {
	if a.session != nil && a.session.Project.ID == project.ID {
		a.exportCurrentProjectAs(compat)
		return
	}
	st := a.store
	settings := a.settings
	a.Toast("正在导出书项目…")
	go func() {
		item, err := readExportProject(st, settings, project)
		var data []byte
		if err == nil {
			if compat {
				data, err = frarchive.ExportProjectEnvelope(
					item.Project, item.Payload, item.Universe, item.Source,
					item.Translations, item.Narrative, item.StoryGraph,
				)
			} else {
				data, err = frarchive.ExportProjectJSON(
					item.Project, item.Payload, item.Universe, item.Source,
					item.Translations, item.Narrative, item.StoryGraph,
				)
			}
		}
		a.runOnUI(func() {
			if err != nil {
				a.Error(err.Error())
				return
			}
			ext := "json"
			if compat {
				ext = frarchive.FileExtension
			}
			a.showSaveFile("导出书项目", projectExportName(project.Title, ext), []string{ext}, func(path string) {
				go func() {
					err := os.WriteFile(path, data, 0o600)
					a.runOnUI(func() {
						if err != nil {
							a.Error("写入存档失败：" + err.Error())
							return
						}
						if compat {
							a.Toast("兼容存档已导出")
						} else {
							a.Toast("已导出书项目 JSON")
						}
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
