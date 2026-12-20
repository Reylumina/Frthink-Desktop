//go:build !windows

package install

func windowsDesktopDir() string        { return "" }
func windowsStartMenuPrograms() string { return "" }
