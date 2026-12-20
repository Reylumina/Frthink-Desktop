package app

import (
	"io"
	"strings"

	frarchive "frthink/internal/core/archive"
	"frthink/internal/core/models"
	"frthink/internal/core/store"
)

func cloneProjectForExport(project models.Project) models.Project {
	out := project
	if project.CoverImagePayload != nil {
		value := *project.CoverImagePayload
		out.CoverImagePayload = &value
	}
	if project.TrashedAt != nil {
		value := *project.TrashedAt
		out.TrashedAt = &value
	}
	if project.BodyCharacterCount != nil {
		value := *project.BodyCharacterCount
		out.BodyCharacterCount = &value
	}
	if project.BodyUTF16Length != nil {
		value := *project.BodyUTF16Length
		out.BodyUTF16Length = &value
	}
	return out
}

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
	project = cloneProjectForExport(project)
	settings := cloneAppSettings(a.settings)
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
			if strings.TrimSpace(text) == "" {
				a.Error("这本作品暂无可导出的正文。")
				return
			}
			a.showSaveFile("导出正文", projectExportName(project.Title, "txt"), []string{"txt"}, func(path string) {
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
