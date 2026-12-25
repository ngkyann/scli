//go:build windows

package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

const (
	hkeyCurrentUser = syscall.Handle(0x80000001)
	keyQueryValue   = 0x0001
	keySetValue     = 0x0002
	regSZ           = 1
	regExpandSZ     = 2
	hwndBroadcast   = uintptr(0xffff)
	wmSettingChange = uintptr(0x001A)
	smtoAbortIfHung = uintptr(0x0002)
	errFileNotFound = syscall.Errno(2)
	errMoreData     = syscall.Errno(234)
	envBroadcastMS  = uintptr(5000)
)

var (
	modAdvapi32                  = syscall.NewLazyDLL("advapi32.dll")
	procRegOpenKeyExW            = modAdvapi32.NewProc("RegOpenKeyExW")
	procRegQueryValueExW         = modAdvapi32.NewProc("RegQueryValueExW")
	procRegSetValueExW           = modAdvapi32.NewProc("RegSetValueExW")
	procRegCloseKey              = modAdvapi32.NewProc("RegCloseKey")
	procExpandEnvironmentStrings = modKernel32.NewProc("ExpandEnvironmentStringsW")

	modUser32               = syscall.NewLazyDLL("user32.dll")
	procSendMessageTimeoutW = modUser32.NewProc("SendMessageTimeoutW")
)

func expandWindowsEnv(s string) string {
	if s == "" || !strings.ContainsRune(s, '%') {
		return s
	}
	src, err := syscall.UTF16PtrFromString(s)
	if err != nil {
		return s
	}
	size, _, _ := procExpandEnvironmentStrings.Call(uintptr(unsafe.Pointer(src)), 0, 0)
	if size == 0 {
		return s
	}
	buf := make([]uint16, size)
	n, _, _ := procExpandEnvironmentStrings.Call(uintptr(unsafe.Pointer(src)), uintptr(unsafe.Pointer(&buf[0])), size)
	if n == 0 || n > size {
		return s
	}
	return syscall.UTF16ToString(buf)
}

func readWindowsUserPath() (raw string, valType uint32, err error) {
	subKey, err := syscall.UTF16PtrFromString("Environment")
	if err != nil {
		return "", regExpandSZ, err
	}
	var hKey syscall.Handle
	r, _, _ := procRegOpenKeyExW.Call(uintptr(hkeyCurrentUser), uintptr(unsafe.Pointer(subKey)), 0, keyQueryValue, uintptr(unsafe.Pointer(&hKey)))
	if r != 0 {
		return "", regExpandSZ, syscall.Errno(r)
	}
	defer procRegCloseKey.Call(uintptr(hKey))

	valueName, err := syscall.UTF16PtrFromString("Path")
	if err != nil {
		return "", regExpandSZ, err
	}
	var dataLen uint32
	r, _, _ = procRegQueryValueExW.Call(uintptr(hKey), uintptr(unsafe.Pointer(valueName)), 0, uintptr(unsafe.Pointer(&valType)), 0, uintptr(unsafe.Pointer(&dataLen)))
	if r != 0 {
		if syscall.Errno(r) == errFileNotFound {
			return "", regExpandSZ, nil
		}
		return "", regExpandSZ, syscall.Errno(r)
	}
	if dataLen == 0 {
		if valType == 0 {
			valType = regExpandSZ
		}
		return "", valType, nil
	}
	// Allocate slightly larger buffer in case value grew between calls.
	for attempt := 0; attempt < 3; attempt++ {
		buf := make([]byte, dataLen)
		r, _, _ = procRegQueryValueExW.Call(uintptr(hKey), uintptr(unsafe.Pointer(valueName)), 0, uintptr(unsafe.Pointer(&valType)), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&dataLen)))
		if r == 0 {
			u16 := make([]uint16, dataLen/2)
			for i := range u16 {
				u16[i] = uint16(buf[2*i]) | uint16(buf[2*i+1])<<8
			}
			return syscall.UTF16ToString(u16), valType, nil
		}
		if syscall.Errno(r) != errMoreData {
			return "", regExpandSZ, syscall.Errno(r)
		}
	}
	return "", regExpandSZ, errors.New("không đọc được giá trị Path ổn định từ Registry")
}

func writeWindowsUserPath(raw string, valType uint32) error {
	subKey, err := syscall.UTF16PtrFromString("Environment")
	if err != nil {
		return err
	}
	var hKey syscall.Handle
	r, _, _ := procRegOpenKeyExW.Call(uintptr(hkeyCurrentUser), uintptr(unsafe.Pointer(subKey)), 0, keyQueryValue|keySetValue, uintptr(unsafe.Pointer(&hKey)))
	if r != 0 {
		return syscall.Errno(r)
	}
	defer procRegCloseKey.Call(uintptr(hKey))

	valueName, err := syscall.UTF16PtrFromString("Path")
	if err != nil {
		return err
	}
	u16, err := syscall.UTF16FromString(raw)
	if err != nil {
		return err
	}
	dataBytes := make([]byte, len(u16)*2)
	for i, v := range u16 {
		dataBytes[2*i] = byte(v)
		dataBytes[2*i+1] = byte(v >> 8)
	}
	if valType != regSZ && valType != regExpandSZ {
		valType = regExpandSZ
	}
	r, _, _ = procRegSetValueExW.Call(uintptr(hKey), uintptr(unsafe.Pointer(valueName)), 0, uintptr(valType), uintptr(unsafe.Pointer(&dataBytes[0])), uintptr(len(dataBytes)))
	if r != 0 {
		return syscall.Errno(r)
	}
	return nil
}

func broadcastEnvironmentChange() {
	envPtr, err := syscall.UTF16PtrFromString("Environment")
	if err != nil {
		return
	}
	var result uintptr
	_, _, _ = procSendMessageTimeoutW.Call(
		hwndBroadcast,
		wmSettingChange,
		0,
		uintptr(unsafe.Pointer(envPtr)),
		smtoAbortIfHung,
		envBroadcastMS,
		uintptr(unsafe.Pointer(&result)),
	)
}

func isDirInWindowsUserPath(directory string) bool {
	raw, _, err := readWindowsUserPath()
	if err != nil {
		return false
	}
	_, _, already := mergePathEntries(raw, directory, false, expandWindowsEnv)
	return already
}

func (a *app) updateWindowsUserPath(directory string, remove bool) error {
	_, err := a.updateWindowsUserPathDetailed(directory, remove)
	return err
}

func (a *app) updateWindowsUserPathDetailed(directory string, remove bool) (pathUpdateResult, error) {
	dir := filepath.Clean(directory)
	raw, valType, err := readWindowsUserPath()
	if err != nil {
		return pathUpdateResult{}, fmt.Errorf("không đọc được HKCU\\Environment\\Path: %w", err)
	}

	merged, changed, alreadyPresent := mergePathEntries(raw, dir, remove, expandWindowsEnv)
	// Always store User PATH as REG_EXPAND_SZ so %VARS% remain expandable by Windows.
	targetType := uint32(regExpandSZ)
	needTypeUpgrade := valType != regExpandSZ && (strings.ContainsRune(merged, '%') || !remove)
	if !changed && !needTypeUpgrade {
		return pathUpdateResult{AlreadyPresent: alreadyPresent}, nil
	}

	if err := writeWindowsUserPath(merged, targetType); err != nil {
		return pathUpdateResult{}, fmt.Errorf("không ghi được HKCU\\Environment\\Path: %w", err)
	}

	// Read back to verify the registry update actually persisted.
	verifyRaw, _, err := readWindowsUserPath()
	if err != nil {
		return pathUpdateResult{}, fmt.Errorf("đã ghi nhưng không xác minh được PATH: %w", err)
	}
	_, _, existsAfter := mergePathEntries(verifyRaw, dir, false, expandWindowsEnv)
	if !remove && !existsAfter {
		return pathUpdateResult{}, errors.New("xác minh thất bại: thư mục chưa xuất hiện trong HKCU\\Environment\\Path")
	}
	if remove && existsAfter {
		return pathUpdateResult{}, errors.New("xác minh thất bại: thư mục vẫn còn trong HKCU\\Environment\\Path")
	}

	broadcastEnvironmentChange()
	return pathUpdateResult{
		AlreadyPresent: alreadyPresent,
		Changed:        changed,
		Broadcasted:    true,
	}, nil
}
