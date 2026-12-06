//go:build windows

package app

import (
	"os"
	"syscall"
	"unsafe"

	"frthink/internal/filedialog"
)

var (
	shell32              = syscall.NewLazyDLL("shell32.dll")
	procSHGetKnownFolder = shell32.NewProc("SHGetKnownFolderPath")
	ole32                = syscall.NewLazyDLL("ole32.dll")
	procCoTaskMemFree    = ole32.NewProc("CoTaskMemFree")
)

type knownFolderID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var (
	folderDesktop = &knownFolderID{
		0xB4BFCC3A, 0xDB2C, 0x424C,
		[8]byte{0xB0, 0x29, 0x7F, 0xE9, 0x9A, 0x87, 0xC6, 0x41},
	}
	folderDocuments = &knownFolderID{
		0xFDD39AD0, 0x238F, 0x46AF,
		[8]byte{0xAD, 0xB4, 0x6C, 0x85, 0x48, 0x03, 0x69, 0xC7},
	}
	folderDownloads = &knownFolderID{
		0x374DE290, 0x123F, 0x4565,
		[8]byte{0x91, 0x64, 0x39, 0xC4, 0x92, 0x5E, 0x46, 0x7B},
	}
)

func knownFolder(id *knownFolderID) string {
	var p *uint16
	result, _, _ := procSHGetKnownFolder.Call(
		uintptr(unsafe.Pointer(id)), 0, 0, uintptr(unsafe.Pointer(&p)))
	if result != 0 || p == nil {
		return ""
	}
	defer func() { _, _, _ = procCoTaskMemFree.Call(uintptr(unsafe.Pointer(p))) }()
	length := 0
	for *(*uint16)(unsafe.Add(unsafe.Pointer(p), uintptr(length*2))) != 0 {
		length++
	}
	return syscall.UTF16ToString(unsafe.Slice(p, length))
}

func systemFilePlaces() []filedialog.Place {
	home, _ := os.UserHomeDir()
	return []filedialog.Place{
		{Label: "主目录", Path: home},
		{Label: "桌面", Path: knownFolder(folderDesktop)},
		{Label: "文档", Path: knownFolder(folderDocuments)},
		{Label: "下载", Path: knownFolder(folderDownloads)},
	}
}
