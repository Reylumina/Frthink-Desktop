//go:build !windows

package installer

func pickFolderNative(title string) (path string, ok bool, fallback bool) {
	return "", false, true
}
