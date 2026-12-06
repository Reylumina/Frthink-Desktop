//go:build !windows

package app

import (
	"os"
	"path/filepath"

	"frthink/internal/filedialog"
)

func systemFilePlaces() []filedialog.Place {
	home, _ := os.UserHomeDir()
	return []filedialog.Place{
		{Label: "主目录", Path: home},
		{Label: "桌面", Path: filepath.Join(home, "Desktop")},
		{Label: "文档", Path: filepath.Join(home, "Documents")},
		{Label: "下载", Path: filepath.Join(home, "Downloads")},
	}
}
