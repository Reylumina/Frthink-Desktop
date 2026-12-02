package app

import (
	"github.com/egoist/mygo/ui"
)

func (a *App) readerInk(c *ui.Context) ui.Color {
	return c.Theme().Text
}
