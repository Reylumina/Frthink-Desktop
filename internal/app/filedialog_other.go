//go:build !windows

package app

func showNativeFileDialog(title, mode, initialDir, defaultName string, exts []string) (string, bool, bool) {
	return "", false, true
}
