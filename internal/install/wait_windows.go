//go:build windows

package install

import (
	"syscall"
	"time"
)

var (
	waitKernel32            = syscall.NewLazyDLL("kernel32.dll")
	procWaitOpenProcess     = waitKernel32.NewProc("OpenProcess")
	procWaitForSingleObject = waitKernel32.NewProc("WaitForSingleObject")
	procWaitCloseHandle     = waitKernel32.NewProc("CloseHandle")
)

// WaitForProcessExit waits up to timeout for the process to end, so a silent
// update can replace the executable once the old process has quit.
func WaitForProcessExit(pid int, timeout time.Duration) {
	if pid <= 0 || timeout <= 0 {
		return
	}
	const synchronize = 0x00100000
	handle, _, _ := procWaitOpenProcess.Call(synchronize, 0, uintptr(pid))
	if handle == 0 {
		return
	}
	defer func() { _, _, _ = procWaitCloseHandle.Call(handle) }()
	_, _, _ = procWaitForSingleObject.Call(handle, uintptr(timeout/time.Millisecond))
}
