package main

import (
	"os"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	modUser32Key            = syscall.NewLazyDLL("user32.dll")
	procGetAsyncKeyState    = modUser32Key.NewProc("GetAsyncKeyState")
	procGetForegroundWindow = modUser32Key.NewProc("GetForegroundWindow")
	procGetWindowThreadPID  = modUser32Key.NewProc("GetWindowThreadProcessId")
)

// vkToHid maps Windows Virtual-Key codes (VK_*) to USB HID Keyboard Usage IDs (Page 0x07).
var vkToHid = map[int]byte{
	// Letters A-Z (0x41..0x5A)
	0x41: 0x04, 0x42: 0x05, 0x43: 0x06, 0x44: 0x07, 0x45: 0x08,
	0x46: 0x09, 0x47: 0x0A, 0x48: 0x0B, 0x49: 0x0C, 0x4A: 0x0D,
	0x4B: 0x0E, 0x4C: 0x0F, 0x4D: 0x10, 0x4E: 0x11, 0x4F: 0x12,
	0x50: 0x13, 0x51: 0x14, 0x52: 0x15, 0x53: 0x16, 0x54: 0x17,
	0x55: 0x18, 0x56: 0x19, 0x57: 0x1A, 0x58: 0x1B, 0x59: 0x1C,
	0x5A: 0x1D,
	// Top-row digits 1..9, 0
	0x31: 0x1E, 0x32: 0x1F, 0x33: 0x20, 0x34: 0x21, 0x35: 0x22,
	0x36: 0x23, 0x37: 0x24, 0x38: 0x25, 0x39: 0x26, 0x30: 0x27,
	// Control & editing keys
	0x0D: 0x28, // VK_RETURN (Enter)
	0x1B: 0x29, // VK_ESCAPE
	0x08: 0x2A, // VK_BACK
	0x09: 0x2B, // VK_TAB
	0x20: 0x2C, // VK_SPACE
	// OEM punctuation (US layout standard)
	0xBD: 0x2D, // VK_OEM_MINUS (-)
	0xBB: 0x2E, // VK_OEM_PLUS (=)
	0xDB: 0x2F, // VK_OEM_4 ([)
	0xDD: 0x30, // VK_OEM_6 (])
	0xDC: 0x31, // VK_OEM_5 (\)
	0xBA: 0x33, // VK_OEM_1 (;)
	0xDE: 0x34, // VK_OEM_7 (')
	0xC0: 0x35, // VK_OEM_3 (`)
	0xBC: 0x36, // VK_OEM_COMMA (,)
	0xBE: 0x37, // VK_OEM_PERIOD (.)
	0xBF: 0x38, // VK_OEM_2 (/)
	0x14: 0x39, // VK_CAPITAL (CapsLock)
	// Function keys F1-F12
	0x70: 0x3A, 0x71: 0x3B, 0x72: 0x3C, 0x73: 0x3D, 0x74: 0x3E, 0x75: 0x3F,
	0x76: 0x40, 0x77: 0x41, 0x78: 0x42, 0x79: 0x43, 0x7A: 0x44, 0x7B: 0x45,
	// Navigation & system keys
	0x2C: 0x46, // VK_SNAPSHOT (PrintScreen)
	0x91: 0x47, // VK_SCROLL
	0x13: 0x48, // VK_PAUSE
	0x2D: 0x49, // VK_INSERT
	0x24: 0x4A, // VK_HOME
	0x21: 0x4B, // VK_PRIOR (PageUp)
	0x2E: 0x4C, // VK_DELETE
	0x23: 0x4D, // VK_END
	0x22: 0x4E, // VK_NEXT (PageDown)
	0x27: 0x4F, // VK_RIGHT
	0x25: 0x50, // VK_LEFT
	0x28: 0x51, // VK_DOWN
	0x26: 0x52, // VK_UP
	// Numpad
	0x90: 0x53, // VK_NUMLOCK
	0x6F: 0x54, // VK_DIVIDE
	0x6A: 0x55, // VK_MULTIPLY
	0x6D: 0x56, // VK_SUBTRACT
	0x6B: 0x57, // VK_ADD
	0x61: 0x59, // VK_NUMPAD1
	0x62: 0x5A, // VK_NUMPAD2
	0x63: 0x5B, // VK_NUMPAD3
	0x64: 0x5C, // VK_NUMPAD4
	0x65: 0x5D, // VK_NUMPAD5
	0x66: 0x5E, // VK_NUMPAD6
	0x67: 0x5F, // VK_NUMPAD7
	0x68: 0x60, // VK_NUMPAD8
	0x69: 0x61, // VK_NUMPAD9
	0x60: 0x62, // VK_NUMPAD0
	0x6E: 0x63, // VK_DECIMAL
	0x5D: 0x65, // VK_APPS (Menu)
}

func isKeyDownAsync(vk int) bool {
	r, _, _ := procGetAsyncKeyState.Call(uintptr(vk))
	return (uint16(r) & 0x8000) != 0
}

func currentAsyncModifiers() byte {
	var m byte
	if isKeyDownAsync(0xA2) || isKeyDownAsync(0x11) {
		m |= 0x01
	}
	if isKeyDownAsync(0xA3) {
		m |= 0x10
	}
	if isKeyDownAsync(0xA0) || isKeyDownAsync(0x10) {
		m |= 0x02
	}
	if isKeyDownAsync(0xA1) {
		m |= 0x20
	}
	if isKeyDownAsync(0xA4) || isKeyDownAsync(0x12) {
		m |= 0x04
	}
	if isKeyDownAsync(0xA5) {
		m |= 0x40
	}
	if isKeyDownAsync(0x5B) {
		m |= 0x08
	}
	if isKeyDownAsync(0x5C) {
		m |= 0x80
	}
	return m
}

func isOurProcessForeground() bool {
	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd == 0 {
		return false
	}
	var pid uint32
	procGetWindowThreadPID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	return int(pid) == os.Getpid()
}

type keyPoller struct {
	mu     sync.Mutex
	stopCh chan struct{}
}

var globalKeyPoller keyPoller

// StartKeyRecorderHook starts a lightweight 15ms GetAsyncKeyState rising-edge poller
// (no OS hooks, zero deadlock risk, captures Ctrl+\, Alt+Home, Numpad, Enter, Esc, etc.).
func StartKeyRecorderHook(onMod func(mods byte), onKey func(mods, hidCode byte)) {
	globalKeyPoller.mu.Lock()
	if globalKeyPoller.stopCh != nil {
		close(globalKeyPoller.stopCh)
	}
	stop := make(chan struct{})
	globalKeyPoller.stopCh = stop
	globalKeyPoller.mu.Unlock()

	go func() {
		// Snapshot currently held keys so keys already down when opening dialog don't trigger
		var prev [256]bool
		for vk := range vkToHid {
			prev[vk] = isKeyDownAsync(vk)
		}
		lastMods := byte(0)

		ticker := time.NewTicker(15 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				if !isOurProcessForeground() {
					continue
				}
				mods := currentAsyncModifiers()
				if mods != lastMods {
					lastMods = mods
					if onMod != nil {
						onMod(mods)
					}
				}
				for vk, hid := range vkToHid {
					down := isKeyDownAsync(vk)
					if down && !prev[vk] {
						if onKey != nil {
							onKey(mods, hid)
						}
					}
					prev[vk] = down
				}
			}
		}
	}()
}

func StopKeyRecorderHook() {
	globalKeyPoller.mu.Lock()
	if globalKeyPoller.stopCh != nil {
		close(globalKeyPoller.stopCh)
		globalKeyPoller.stopCh = nil
	}
	globalKeyPoller.mu.Unlock()
}
