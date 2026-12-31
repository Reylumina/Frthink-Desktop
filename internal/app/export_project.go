package app

import (
	"regexp"
	"strings"

	"frthink/internal/core/models"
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
	ws := a.ws
	project = models.CloneProject(project)
	settings := a.snapshot()
	a.Toast("正在导出书项目…")
	go func() {
		data, err := ws.ExportStoredBook(settings, project)
		a.runOnUI(func() {
			if err != nil {
				a.Error(err.Error())
				return
			}
			a.fileDialog.showSaveFile("导出书项目", projectExportName(project.Title, "frthink"), []string{"frthink", "json"}, func(path string) {
				go func() {
					err := ws.WriteBytesAtomic(path, data)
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
		a.writer.exportManuscript(a.session)
		return
	}
	ws := a.ws
	a.Toast("正在导出正文…")
	go func() {
		text, _, err := ws.LoadBodyText(project.ID)
		a.runOnUI(func() {
			if err != nil {
				a.Error("读取正文失败：" + err.Error())
				return
			}
			text = stripMarkdownForTXT(models.NormalizeBody(text).Text)
			if strings.TrimSpace(text) == "" {
				a.Error("这本作品暂无可导出的正文。")
				return
			}
			a.fileDialog.showSaveFile("导出正文", projectExportName(project.Title, "txt"), []string{"txt"}, func(path string) {
				go func() {
					err := ws.WriteBytesAtomic(path, []byte(text))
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

var (
	mdHeadingRe    = regexp.MustCompile(`^#{1,6}[ \t]+`)
	mdBlockquoteRe = regexp.MustCompile(`^>[ \t]?`)
	mdFenceRe      = regexp.MustCompile("^(`{3,}|~{3,})")
	mdImageRe      = regexp.MustCompile(`!\[([^\]]*)\]\([^)]*\)`)
	mdLinkRe       = regexp.MustCompile(`\[([^\]]+)\]\([^)]*\)`)
	mdInlineCodeRe = regexp.MustCompile("`([^`]+)`")
	mdBoldItalicRe = regexp.MustCompile(`\*\*\*([^*]+)\*\*\*|___([^_]+)___`)
	mdBoldRe       = regexp.MustCompile(`\*\*([^*]+)\*\*|__([^_]+)__`)
	mdItalicRe     = regexp.MustCompile(`\*([^*]+)\*`)
	mdStrikeRe     = regexp.MustCompile(`~~([^~]+)~~`)
)

// stripMarkdownForTXT removes Markdown heading markers, fences, blockquotes,
// and common inline formatting so exported .txt files contain clean plain text.
func stripMarkdownForTXT(text string) string {
	lines := strings.Split(text, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if mdFenceRe.MatchString(trimmed) {
			continue
		}
		cleaned := mdHeadingRe.ReplaceAllString(line, "")
		cleaned = mdBlockquoteRe.ReplaceAllString(cleaned, "")
		cleaned = mdImageRe.ReplaceAllString(cleaned, "$1")
		cleaned = mdLinkRe.ReplaceAllString(cleaned, "$1")
		cleaned = mdInlineCodeRe.ReplaceAllString(cleaned, "$1")
		cleaned = mdBoldItalicRe.ReplaceAllString(cleaned, "$1$2")
		cleaned = mdBoldRe.ReplaceAllString(cleaned, "$1$2")
		cleaned = mdItalicRe.ReplaceAllString(cleaned, "$1")
		cleaned = mdStrikeRe.ReplaceAllString(cleaned, "$1")
		out = append(out, cleaned)
	}
	return strings.Join(out, "\n")
}
