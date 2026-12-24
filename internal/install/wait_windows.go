//go:build windows

package install

import (
	"syscall"
	"time"
)

var (
	modKernel32             = syscall.NewLazyDLL("kernel32.dll")
	procWaitOpenProcess     = modKernel32.NewProc("OpenProcess")
	procWaitForSingleObject = modKernel32.NewProc("WaitForSingleObject")
	procWaitCloseHandle     = modKernel32.NewProc("CloseHandle")
)

const (
	waitSynchronize       = 0x00100000
	waitObject            = 0x00000000
	waitErrorInvalidParam = 87
	maxWaitMilliseconds   = 0xFFFFFFFE
)

// WaitForProcessExit waits up to timeout for the process to end and reports
// whether it is gone. A missing process counts as already exited.
func WaitForProcessExit(pid int, timeout time.Duration) bool {
	if pid <= 0 {
		return true
	}
	handle, _, callErr := procWaitOpenProcess.Call(waitSynchronize, 0, uintptr(pid))
	if handle == 0 {
		if errno, ok := callErr.(syscall.Errno); ok && errno == waitErrorInvalidParam {
			return true
		}
		return false
	}
	defer func() { _, _, _ = procWaitCloseHandle.Call(handle) }()
	milliseconds := min(max(timeout.Milliseconds(), 0), maxWaitMilliseconds)
	result, _, _ := procWaitForSingleObject.Call(handle, uintptr(milliseconds))
	return result == waitObject
}
