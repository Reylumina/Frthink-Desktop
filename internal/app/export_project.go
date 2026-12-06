package app

import (
	"fmt"
	"os"
	"strings"

	frarchive "frthink/internal/core/archive"
	"frthink/internal/core/models"
	"frthink/internal/core/store"
)

// exportProjectArchive writes a book without opening it. The shelf can hand over a
// copy while another book is open, which is what its card menu offers; an open book
// goes through ExportCurrentProject so the editor's buffer is what gets saved.
func (a *App) exportProjectArchive(project models.Project) {
	if a.session != nil && a.session.Project.ID == project.ID {
		a.ExportCurrentProject()
		return
	}
	st := a.store
	settings := a.settings
	a.Toast("正在导出书项目…")
	go func() {
		data, err := readProjectArchive(st, settings, project)
		a.runOnUI(func() {
			if err != nil {
				a.Error(err.Error())
				return
			}
			a.showSaveFile("导出书项目", safeFileName(project.Title)+".frthink", []string{"frthink"}, func(path string) {
				go func() {
					err := os.WriteFile(path, data, 0o600)
					a.runOnUI(func() {
						if err != nil {
							a.Error("写入存档失败：" + err.Error())
							return
						}
						a.Toast("已导出书项目")
					})
				}()
			})
		})
	}()
}

// readProjectArchive gathers one closed book and packs it. Every read and the
// encoding run here, so the shelf keeps painting while a long book is exported. It
// fills the payload from the body pages and passes the translation source, which is
// the order frarchive.Export expects; the earlier call passed the body as the source
// and lost the manuscript.
func readProjectArchive(st *store.Store, settings models.AppSettings, project models.Project) ([]byte, error) {
	if err := checkPayloadPresent(st, project); err != nil {
		return nil, fmt.Errorf("导出书项目失败：%w", err)
	}
	payload, err := st.LoadPayload(project.ID)
	if err != nil {
		return nil, fmt.Errorf("读取书项目失败：%w", err)
	}
	if err := ensurePayloadBodyIn(st, &payload, project.ID); err != nil {
		return nil, fmt.Errorf("读取正文分页失败：%w", err)
	}
	source, err := st.LoadSource(project.ID)
	if err != nil {
		return nil, fmt.Errorf("读取翻译原文失败：%w", err)
	}
	translations, err := st.LoadTranslations(project.ID)
	if err != nil {
		return nil, fmt.Errorf("读取译文失败：%w", err)
	}
	narrativeData, err := st.LoadNarrative(project.ID)
	if err != nil {
		return nil, fmt.Errorf("读取剧情线失败：%w", err)
	}
	graphData, err := st.LoadStoryGraph(project.ID)
	if err != nil {
		return nil, fmt.Errorf("读取剧情线失败：%w", err)
	}
	data, err := frarchive.Export(
		project,
		payload,
		settings.EnabledUniverseEntries(payload.EnabledUniverseEntryIDs),
		source,
		translations,
		narrativeData,
		graphData,
	)
	if err != nil {
		return nil, fmt.Errorf("导出失败：%w", err)
	}
	return data, nil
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
			a.showSaveFile("导出正文", safeFileName(project.Title)+".txt", []string{"txt"}, func(path string) {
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
