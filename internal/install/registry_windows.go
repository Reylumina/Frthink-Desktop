//go:build windows

package install

import (
	"fmt"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

var (
	modAdvapi32          = syscall.NewLazyDLL("advapi32.dll")
	procRegCreateKeyExW  = modAdvapi32.NewProc("RegCreateKeyExW")
	procRegOpenKeyExW    = modAdvapi32.NewProc("RegOpenKeyExW")
	procRegSetValueExW   = modAdvapi32.NewProc("RegSetValueExW")
	procRegQueryValueExW = modAdvapi32.NewProc("RegQueryValueExW")
	procRegCloseKey      = modAdvapi32.NewProc("RegCloseKey")
)

const (
	hkeyCurrentUser = uintptr(0x80000001)
	keyRead         = 0x20019
	keySetValue     = 0x0002
	regSZ           = 1
	regDWORD        = 4
)

func splitHKCU(key string) (string, error) {
	const prefix = `HKCU\`
	if !strings.HasPrefix(strings.ToUpper(key), prefix) {
		return "", fmt.Errorf("unsupported registry root: %s", key)
	}
	return key[len(prefix):], nil
}

// WriteRegistry writes the uninstall entry directly via Win32 advapi32 without
// spawning reg.exe subprocesses.
func (OSHost) WriteRegistry(key string, values []Value) error {
	subkey, err := splitHKCU(key)
	if err != nil {
		return err
	}
	subPtr, err := syscall.UTF16PtrFromString(subkey)
	if err != nil {
		return err
	}
	hKey, err := createRegistryKey(subPtr)
	if err != nil {
		return err
	}
	defer func() { _, _, _ = procRegCloseKey.Call(hKey) }()
	for _, v := range values {
		if err := writeRegistryValue(hKey, v); err != nil {
			return err
		}
	}
	return nil
}

func createRegistryKey(subPtr *uint16) (uintptr, error) {
	var hKey uintptr
	r, _, _ := procRegCreateKeyExW.Call(
		hkeyCurrentUser,
		uintptr(unsafe.Pointer(subPtr)),
		0, 0, 0,
		keySetValue,
		0,
		uintptr(unsafe.Pointer(&hKey)),
		0,
	)
	if r != 0 {
		return 0, fmt.Errorf("RegCreateKeyExW: %w", syscall.Errno(r))
	}
	return hKey, nil
}

func writeRegistryValue(hKey uintptr, v Value) error {
	namePtr, err := syscall.UTF16PtrFromString(v.Name)
	if err != nil {
		return fmt.Errorf("%s: %w", v.Name, err)
	}
	if v.DWORD {
		return writeRegistryDWORD(hKey, namePtr, v)
	}
	return writeRegistryString(hKey, namePtr, v)
}

func writeRegistryDWORD(hKey uintptr, namePtr *uint16, v Value) error {
	n, err := strconv.ParseUint(strings.TrimSpace(v.Data), 10, 32)
	if err != nil {
		return fmt.Errorf("%s: %w", v.Name, err)
	}
	dw := uint32(n)
	r, _, _ := procRegSetValueExW.Call(
		hKey,
		uintptr(unsafe.Pointer(namePtr)),
		0,
		regDWORD,
		uintptr(unsafe.Pointer(&dw)),
		4,
	)
	if r != 0 {
		return fmt.Errorf("%s: %w", v.Name, syscall.Errno(r))
	}
	return nil
}

func writeRegistryString(hKey uintptr, namePtr *uint16, v Value) error {
	u16, err := syscall.UTF16FromString(v.Data)
	if err != nil {
		return fmt.Errorf("%s: %w", v.Name, err)
	}
	r, _, _ := procRegSetValueExW.Call(
		hKey,
		uintptr(unsafe.Pointer(namePtr)),
		0,
		regSZ,
		uintptr(unsafe.Pointer(&u16[0])),
		uintptr(len(u16)*2),
	)
	if r != 0 {
		return fmt.Errorf("%s: %w", v.Name, syscall.Errno(r))
	}
	return nil
}

func readRegistryString(key, name string) string {
	subkey, err := splitHKCU(key)
	if err != nil {
		return ""
	}
	subPtr, err := syscall.UTF16PtrFromString(subkey)
	if err != nil {
		return ""
	}
	var hKey uintptr
	r, _, _ := procRegOpenKeyExW.Call(
		hkeyCurrentUser,
		uintptr(unsafe.Pointer(subPtr)),
		0,
		keyRead,
		uintptr(unsafe.Pointer(&hKey)),
	)
	if r != 0 {
		return ""
	}
	defer func() { _, _, _ = procRegCloseKey.Call(hKey) }()

	namePtr, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return ""
	}
	var typ, size uint32
	r, _, _ = procRegQueryValueExW.Call(
		hKey,
		uintptr(unsafe.Pointer(namePtr)),
		0,
		uintptr(unsafe.Pointer(&typ)),
		0,
		uintptr(unsafe.Pointer(&size)),
	)
	if r != 0 || typ != regSZ || size < 2 || size > 32768 {
		return ""
	}
	buf := make([]uint16, size/2)
	r, _, _ = procRegQueryValueExW.Call(
		hKey,
		uintptr(unsafe.Pointer(namePtr)),
		0,
		uintptr(unsafe.Pointer(&typ)),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)),
	)
	if r != 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}
