//go:build windows

package app

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	modComdlg32              = syscall.NewLazyDLL("comdlg32.dll")
	procGetOpenFileNameW     = modComdlg32.NewProc("GetOpenFileNameW")
	procGetSaveFileNameW     = modComdlg32.NewProc("GetSaveFileNameW")
	procCommDlgExtendedError = modComdlg32.NewProc("CommDlgExtendedError")

	modOle32         = syscall.NewLazyDLL("ole32.dll")
	procCoInitialize = modOle32.NewProc("CoInitializeEx")
	procCoUninit     = modOle32.NewProc("CoUninitialize")
)

const (
	coinitApartmentThreaded = 0x2
	ofnOverwritePrompt      = 0x00000002
	ofnNoChangeDir          = 0x00000008
	ofnPathMustExist        = 0x00000800
	ofnFileMustExist        = 0x00001000
	ofnExplorer             = 0x00080000
)

type openFileNameW struct {
	lStructSize       uint32
	hwndOwner         uintptr
	hInstance         uintptr
	lpstrFilter       *uint16
	lpstrCustomFilter *uint16
	nMaxCustFilter    uint32
	nFilterIndex      uint32
	lpstrFile         *uint16
	nMaxFile          uint32
	lpstrFileTitle    *uint16
	nMaxFileTitle     uint32
	lpstrInitialDir   *uint16
	lpstrTitle        *uint16
	flags             uint32
	nFileOffset       uint16
	nFileExtension    uint16
	lpstrDefExt       *uint16
	lCustData         uintptr
	lpfnHook          uintptr
	lpTemplateName    *uint16
	pvReserved        uintptr
	dwReserved        uint32
	flagsEx           uint32
}

// showNativeFileDialog opens the native Windows Explorer file picker on an STA
// COM-initialized OS thread. ok=true means a path was chosen; ok=false && fallback=false
// means the user cancelled; fallback=true means Win32 returned a dialog error so the
// caller should open the in-window picker instead.
func showNativeFileDialog(title, mode, initialDir, defaultName string, exts []string) (path string, ok bool, fallback bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hr, _, _ := procCoInitialize.Call(0, coinitApartmentThreaded)
	if hr == 0 || hr == 1 { // S_OK or S_FALSE
		defer func() { _, _, _ = procCoUninit.Call() }()
	}

	buf := make([]uint16, 4096)
	if !fillDialogName(buf, mode, defaultName) {
		return "", false, true
	}

	filter := buildWin32Filter(exts)
	titlePtr, _ := syscall.UTF16PtrFromString(title)
	dirPtr := existingDirPtr(initialDir)
	defExtPtr := defaultExtPtr(exts)

	ofn := openFileNameW{
		lStructSize:     uint32(unsafe.Sizeof(openFileNameW{})),
		lpstrFilter:     &filter[0],
		nFilterIndex:    1,
		lpstrFile:       &buf[0],
		nMaxFile:        uint32(len(buf)),
		lpstrInitialDir: dirPtr,
		lpstrTitle:      titlePtr,
		lpstrDefExt:     defExtPtr,
	}
	ret := invokeFileDialog(&ofn, mode)

	runtime.KeepAlive(buf)
	runtime.KeepAlive(filter)
	runtime.KeepAlive(titlePtr)
	runtime.KeepAlive(dirPtr)
	runtime.KeepAlive(defExtPtr)
	return dialogResult(buf, ret)
}

func fillDialogName(buf []uint16, mode, defaultName string) bool {
	if mode != "save" || defaultName == "" {
		return true
	}
	encoded, err := syscall.UTF16FromString(defaultName)
	if err != nil {
		return false
	}
	copy(buf, encoded)
	return true
}

func existingDirPtr(initialDir string) *uint16 {
	if initialDir == "" {
		return nil
	}
	info, err := os.Stat(initialDir)
	if err != nil || !info.IsDir() {
		return nil
	}
	dirPtr, _ := syscall.UTF16PtrFromString(initialDir)
	return dirPtr
}

func defaultExtPtr(exts []string) *uint16 {
	if len(exts) == 0 || strings.TrimSpace(exts[0]) == "" {
		return nil
	}
	defExtPtr, _ := syscall.UTF16PtrFromString(strings.TrimPrefix(strings.TrimSpace(exts[0]), "."))
	return defExtPtr
}

func invokeFileDialog(ofn *openFileNameW, mode string) uintptr {
	if mode == "save" {
		ofn.flags = ofnExplorer | ofnPathMustExist | ofnOverwritePrompt | ofnNoChangeDir
		ret, _, _ := procGetSaveFileNameW.Call(uintptr(unsafe.Pointer(ofn)))
		return ret
	}
	ofn.flags = ofnExplorer | ofnPathMustExist | ofnFileMustExist | ofnNoChangeDir
	ret, _, _ := procGetOpenFileNameW.Call(uintptr(unsafe.Pointer(ofn)))
	return ret
}

func dialogResult(buf []uint16, ret uintptr) (path string, ok bool, fallback bool) {
	if ret == 0 {
		extErr, _, _ := procCommDlgExtendedError.Call()
		if extErr != 0 {
			return "", false, true
		}
		return "", false, false
	}

	chosen := syscall.UTF16ToString(buf)
	if strings.TrimSpace(chosen) == "" {
		return "", false, false
	}
	return filepath.Clean(chosen), true, false
}

func buildWin32Filter(exts []string) []uint16 {
	var patterns []string
	for _, ext := range exts {
		ext = strings.TrimPrefix(strings.TrimSpace(ext), ".")
		if ext != "" {
			patterns = append(patterns, "*."+ext)
		}
	}
	var raw string
	if len(patterns) > 0 {
		joined := strings.Join(patterns, ";")
		raw = "支持的文件 (" + joined + ")\x00" + joined + "\x00所有文件 (*.*)\x00*.*\x00\x00"
	} else {
		raw = "所有文件 (*.*)\x00*.*\x00\x00"
	}
	return utf16.Encode([]rune(raw))
}
