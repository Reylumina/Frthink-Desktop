//go:build windows

package install

import (
	"syscall"
	"unsafe"
)

var (
	modShell32               = syscall.NewLazyDLL("shell32.dll")
	procSHGetKnownFolderPath = modShell32.NewProc("SHGetKnownFolderPath")
	modOle32                 = syscall.NewLazyDLL("ole32.dll")
	procCoTaskMemFree        = modOle32.NewProc("CoTaskMemFree")
)

type knownFolderID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var (
	desktopFolderID = &knownFolderID{
		0xB4BFCC3A, 0xDB2C, 0x424C,
		[8]byte{0xB0, 0x29, 0x7F, 0xE9, 0x9A, 0x87, 0xC6, 0x41},
	}
	programsFolderID = &knownFolderID{
		0xA77F5D77, 0x2E2B, 0x44C3,
		[8]byte{0xA6, 0xA2, 0xAB, 0xA6, 0x01, 0x05, 0x4A, 0x51},
	}
)

func knownFolderPath(id *knownFolderID) string {
	var path *uint16
	result, _, _ := procSHGetKnownFolderPath.Call(
		uintptr(unsafe.Pointer(id)), 0, 0, uintptr(unsafe.Pointer(&path)))
	if result != 0 || path == nil {
		return ""
	}
	defer func() { _, _, _ = procCoTaskMemFree.Call(uintptr(unsafe.Pointer(path))) }()
	length := 0
	for length < 32768 {
		if *(*uint16)(unsafe.Add(unsafe.Pointer(path), uintptr(length*2))) == 0 {
			break
		}
		length++
	}
	return syscall.UTF16ToString(unsafe.Slice(path, length))
}

func windowsDesktopDir() string        { return knownFolderPath(desktopFolderID) }
func windowsStartMenuPrograms() string { return knownFolderPath(programsFolderID) }
