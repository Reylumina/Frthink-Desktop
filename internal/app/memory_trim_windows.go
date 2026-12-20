//go:build windows

package app

import "syscall"

var (
	kernel32MemoryDLL          = syscall.NewLazyDLL("kernel32.dll")
	procGetCurrentProcess      = kernel32MemoryDLL.NewProc("GetCurrentProcess")
	procSetProcessWorkingSetEx = kernel32MemoryDLL.NewProc("SetProcessWorkingSetSizeEx")
)

// trimOSProcessMemory asks Windows to release unused pages from the working
// set after Go returns freed spans via debug.FreeOSMemory.
func trimOSProcessMemory() {
	handle, _, _ := procGetCurrentProcess.Call()
	if handle == 0 {
		return
	}
	const flush = ^uintptr(0)
	_, _, _ = procSetProcessWorkingSetEx.Call(handle, flush, flush, 0)
}
