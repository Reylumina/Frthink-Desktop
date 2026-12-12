//go:build windows

package installer

import (
	"runtime"
	"syscall"
	"unsafe"
)

var (
	modShell32              = syscall.NewLazyDLL("shell32.dll")
	procSHBrowseForFolderW  = modShell32.NewProc("SHBrowseForFolderW")
	procSHGetPathFromIDList = modShell32.NewProc("SHGetPathFromIDListW")

	modOle32         = syscall.NewLazyDLL("ole32.dll")
	procCoInitialize = modOle32.NewProc("CoInitializeEx")
	procCoUninit     = modOle32.NewProc("CoUninitialize")
	procCoTaskMemFre = modOle32.NewProc("CoTaskMemFree")
)

const (
	coinitAPartment    = 0x2
	bifReturnOnlyFSDir = 0x0001
	bifNewDialogStyle  = 0x0040
)

type browseInfoW struct {
	hwndOwner      uintptr
	pidlRoot       uintptr
	pszDisplayName *uint16
	lpszTitle      *uint16
	ulFlags        uint32
	lpfn           uintptr
	lParam         uintptr
	iImage         int32
}

// pickFolderNative opens the Windows native folder browser on an STA COM thread.
func pickFolderNative(title string) (path string, ok bool, fallback bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hr, _, _ := procCoInitialize.Call(0, coinitAPartment)
	if hr == 0 || hr == 1 {
		defer func() { _, _, _ = procCoUninit.Call() }()
	}
	titlePtr, err := syscall.UTF16PtrFromString(title)
	if err != nil {
		return "", false, true
	}
	display := make([]uint16, 260)
	bi := browseInfoW{
		pszDisplayName: &display[0],
		lpszTitle:      titlePtr,
		ulFlags:        bifReturnOnlyFSDir | bifNewDialogStyle,
	}
	pidl, _, _ := procSHBrowseForFolderW.Call(uintptr(unsafe.Pointer(&bi)))
	if pidl == 0 {
		return "", false, false
	}
	defer func() { _, _, _ = procCoTaskMemFre.Call(pidl) }()

	buf := make([]uint16, 32768)
	ret, _, _ := procSHGetPathFromIDList.Call(pidl, uintptr(unsafe.Pointer(&buf[0])))
	if ret == 0 {
		return "", false, true
	}
	return syscall.UTF16ToString(buf), true, false
}
