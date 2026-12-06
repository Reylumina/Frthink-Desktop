package app

import (
	"frthink/internal/core/models"
)

// BodyWindow is the tail slice of a large manuscript held by the editor.
// Pages before StartPage stay on disk and are joined only when a caller needs
// the whole text.
type BodyWindow struct {
	StartPage            int
	StartUTF16           int
	PrefixCharacterCount int
	TotalUTF16           int
	TotalCharacterCount  int
}

// HasBodyWindow reports whether the editor holds only the tail.
func (s *Session) HasBodyWindow() bool {
	return s != nil && s.BodyWindow != nil
}

// FullManuscript joins the unchanged prefix pages with the live editor tail.
func (s *Session) FullManuscript(a *App) (string, error) {
	if s == nil {
		return "", nil
	}
	if s.BodyWindow == nil {
		return s.Editor.String(), nil
	}
	prefix, err := a.store.LoadBodyRange(s.Project.ID, 0, s.BodyWindow.StartPage)
	if err != nil {
		return "", err
	}
	return prefix + s.Editor.String(), nil
}

// manuscriptOffset is the UTF-16 position of the editor's first character in
// the full manuscript.
func (s *Session) manuscriptOffset() int {
	if s == nil || s.BodyWindow == nil {
		return 0
	}
	return s.BodyWindow.StartUTF16
}

// LoadEarlierPage prepends the page before the editor window. The rest of
// the window and the cursor content stay unchanged, so the next save still
// rewrites only the suffix from the new start page.
func (s *Session) LoadEarlierPage(a *App) {
	if s.BodyWindow == nil || s.BodyWindow.StartPage <= 0 {
		return
	}
	page, exists, err := a.store.LoadBodyPage(s.Project.ID, s.BodyWindow.StartPage-1)
	if err != nil || !exists {
		if err != nil {
			a.Error("读取更早的正文页失败：" + err.Error())
		} else {
			a.Toast("更早的正文页不存在")
		}
		return
	}
	prefixCharacters := len([]rune(page))
	if prefixCharacters > s.BodyWindow.PrefixCharacterCount || utf16Length(page) > s.BodyWindow.StartUTF16 {
		a.Toast("正文页字符数与元信息不一致")
		return
	}
	s.Editor.Set(page + s.Editor.String())
	s.BodyWindow.StartPage--
	s.BodyWindow.StartUTF16 -= utf16Length(page)
	s.BodyWindow.PrefixCharacterCount -= prefixCharacters
	a.Invalidate()
}

func (s *Session) windowChapters() []models.Chapter {
	return models.ScanChapters(s.Editor.String())
}
