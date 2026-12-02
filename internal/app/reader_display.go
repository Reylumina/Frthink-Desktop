package app

import (
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
)

func (a *App) readerPaper(c *ui.Context, s *Session) ui.Color {
	if s != nil && s.ReaderDarkPage {
		return design.ReaderDarkPaper
	}
	return deskPalette(c.Theme()).Sheet
}

func (a *App) readerInk(c *ui.Context) ui.Color {
	if a.session != nil && a.session.ReaderDarkPage {
		return design.ReaderDarkInk
	}
	return c.Theme().Text
}
