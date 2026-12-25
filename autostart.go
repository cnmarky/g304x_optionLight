package main

import (
	"fmt"
	"os"
	"strings"
	"syscall"
	"unsafe"
)

var (
	modAdvapi32          = syscall.NewLazyDLL("advapi32.dll")
	procRegOpenKeyExW    = modAdvapi32.NewProc("RegOpenKeyExW")
	procRegQueryValueExW = modAdvapi32.NewProc("RegQueryValueExW")
	procRegSetValueExW   = modAdvapi32.NewProc("RegSetValueExW")
	procRegDeleteValueW  = modAdvapi32.NewProc("RegDeleteValueW")
	procRegCloseKey      = modAdvapi32.NewProc("RegCloseKey")
)

const (
	hkeyCurrentUser = uintptr(0x80000001)
	keyRead         = 0x20019
	keySetValue     = 0x0002
	regSZ           = 1
	runSubKey       = `Software\Microsoft\Windows\CurrentVersion\Run`
	runValueName    = `G304XCtl`
)

func autostartCommand() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(`"%s" --tray`, exe), nil
}

func IsAutostartEnabled() bool {
	subKeyPtr, _ := syscall.UTF16PtrFromString(runSubKey)
	valNamePtr, _ := syscall.UTF16PtrFromString(runValueName)
	var hKey uintptr
	r, _, _ := procRegOpenKeyExW.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(subKeyPtr)), 0, keyRead, uintptr(unsafe.Pointer(&hKey)))
	if r != 0 {
		return false
	}
	defer procRegCloseKey.Call(hKey)

	var valType uint32
	var buf [512]uint16
	bufBytes := uint32(len(buf) * 2)
	r, _, _ = procRegQueryValueExW.Call(
		hKey,
		uintptr(unsafe.Pointer(valNamePtr)),
		0,
		uintptr(unsafe.Pointer(&valType)),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&bufBytes)),
	)
	if r != 0 || valType != regSZ {
		return false
	}
	cur := strings.TrimSpace(syscall.UTF16ToString(buf[:]))
	if cur == "" {
		return false
	}
	// If exe moved, silently refresh the path
	if want, err := autostartCommand(); err == nil && !strings.EqualFold(cur, want) {
		_ = SetAutostart(true)
	}
	return true
}

func SetAutostart(enable bool) error {
	subKeyPtr, _ := syscall.UTF16PtrFromString(runSubKey)
	valNamePtr, _ := syscall.UTF16PtrFromString(runValueName)
	var hKey uintptr
	r, _, _ := procRegOpenKeyExW.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(subKeyPtr)), 0, keySetValue, uintptr(unsafe.Pointer(&hKey)))
	if r != 0 {
		return fmt.Errorf("打开注册表 Run 项失败 (code=%d)", r)
	}
	defer procRegCloseKey.Call(hKey)

	if !enable {
		r, _, _ = procRegDeleteValueW.Call(hKey, uintptr(unsafe.Pointer(valNamePtr)))
		if r != 0 && r != 2 { // 2 = ERROR_FILE_NOT_FOUND
			return fmt.Errorf("删除自启项失败 (code=%d)", r)
		}
		return nil
	}

	cmd, err := autostartCommand()
	if err != nil {
		return err
	}
	u16, err := syscall.UTF16FromString(cmd)
	if err != nil {
		return err
	}
	r, _, _ = procRegSetValueExW.Call(
		hKey,
		uintptr(unsafe.Pointer(valNamePtr)),
		0,
		regSZ,
		uintptr(unsafe.Pointer(&u16[0])),
		uintptr(len(u16)*2),
	)
	if r != 0 {
		return fmt.Errorf("写入自启项失败 (code=%d)", r)
	}
	return nil
}
