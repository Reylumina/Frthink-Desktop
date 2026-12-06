package app

import (
	mygo "github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
)

// writeClipboard is the system clipboard write. A headless test replaces it, because
// there is no clipboard to write to without a window.
var writeClipboard = func(text string) error {
	return mygo.Clipboard.Write(transfer.TextData(text))
}

// copyMessageText puts a reply on the clipboard, which is what the writer's 复制 offers.
func (a *App) copyMessageText(text string) {
	if text == "" {
		return
	}
	if err := writeClipboard(text); err != nil {
		a.Error("复制失败：" + err.Error())
		return
	}
	a.Toast("已复制")
}
