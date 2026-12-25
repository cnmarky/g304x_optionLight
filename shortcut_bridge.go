package main

import (
	"github.com/egoist/mygo/ui"
)

// uiKeyToHid maps mygo ui.Key to USB HID Keyboard Usage ID (Usage Page 0x07).
var uiKeyToHid = map[ui.Key]byte{
	ui.KeyA: 0x04, ui.KeyB: 0x05, ui.KeyC: 0x06, ui.KeyD: 0x07, ui.KeyE: 0x08,
	ui.KeyF: 0x09, ui.KeyG: 0x0A, ui.KeyH: 0x0B, ui.KeyI: 0x0C, ui.KeyJ: 0x0D,
	ui.KeyK: 0x0E, ui.KeyL: 0x0F, ui.KeyM: 0x10, ui.KeyN: 0x11, ui.KeyO: 0x12,
	ui.KeyP: 0x13, ui.KeyQ: 0x14, ui.KeyR: 0x15, ui.KeyS: 0x16, ui.KeyT: 0x17,
	ui.KeyU: 0x18, ui.KeyV: 0x19, ui.KeyW: 0x1A, ui.KeyX: 0x1B, ui.KeyY: 0x1C,
	ui.KeyZ: 0x1D,
	ui.Key1: 0x1E, ui.Key2: 0x1F, ui.Key3: 0x20, ui.Key4: 0x21, ui.Key5: 0x22,
	ui.Key6: 0x23, ui.Key7: 0x24, ui.Key8: 0x25, ui.Key9: 0x26, ui.Key0: 0x27,
	ui.KeyEnter: 0x28, ui.KeyEscape: 0x29, ui.KeyBackspace: 0x2A, ui.KeyTab: 0x2B, ui.KeySpace: 0x2C,
	ui.KeyMinus: 0x2D, ui.KeyEqual: 0x2E, ui.KeyBracketLeft: 0x2F, ui.KeyBracketRight: 0x30,
	ui.KeyBackslash: 0x31, ui.KeySemicolon: 0x33, ui.KeyQuote: 0x34, ui.KeyBackquote: 0x35,
	ui.KeyComma: 0x36, ui.KeyPeriod: 0x37, ui.KeySlash: 0x38,
	ui.KeyF1: 0x3A, ui.KeyF2: 0x3B, ui.KeyF3: 0x3C, ui.KeyF4: 0x3D, ui.KeyF5: 0x3E, ui.KeyF6: 0x3F,
	ui.KeyF7: 0x40, ui.KeyF8: 0x41, ui.KeyF9: 0x42, ui.KeyF10: 0x43, ui.KeyF11: 0x44, ui.KeyF12: 0x45,
	ui.KeyInsert: 0x49, ui.KeyHome: 0x4A, ui.KeyPageUp: 0x4B,
	ui.KeyDelete: 0x4C, ui.KeyEnd: 0x4D, ui.KeyPageDown: 0x4E,
	ui.KeyRight: 0x4F, ui.KeyLeft: 0x50, ui.KeyDown: 0x51, ui.KeyUp: 0x52,
}

// HidModifierFromCode maps a bare USB HID modifier keycode (0xE0..0xE7) to its modifier bit.
func HidModifierFromCode(code ui.KeyCode) byte {
	switch code {
	case 0xE0: // Left Ctrl
		return 0x01
	case 0xE1: // Left Shift
		return 0x02
	case 0xE2: // Left Alt
		return 0x04
	case 0xE3: // Left Win/GUI
		return 0x08
	case 0xE4: // Right Ctrl
		return 0x10
	case 0xE5: // Right Shift
		return 0x20
	case 0xE6: // Right Alt
		return 0x40
	case 0xE7: // Right Win/GUI
		return 0x80
	default:
		return 0
	}
}

// ModifiersToHidByte converts mygo ui.Modifiers to USB HID modifier bitmask.
func ModifiersToHidByte(mods ui.Modifiers) byte {
	var mod byte
	if mods&ui.Ctrl != 0 {
		mod |= 0x01
	}
	if mods&ui.Shift != 0 {
		mod |= 0x02
	}
	if mods&ui.Alt != 0 {
		mod |= 0x04
	}
	if mods&ui.Super != 0 {
		mod |= 0x08
	}
	return mod
}

// KeyEventToHidCode extracts the USB HID keycode (Page 0x07) for a non-modifier key event.
func KeyEventToHidCode(ev ui.KeyEvent) (byte, bool) {
	if ev.Code >= 0xE0 && ev.Code <= 0xE7 {
		return 0, false
	}
	if ev.Code >= 0x04 && ev.Code <= 0x65 {
		return byte(ev.Code), true
	}
	if c, ok := uiKeyToHid[ev.Key]; ok {
		return c, true
	}
	if c, ok := uiKeyToHid[ev.Physical]; ok {
		return c, true
	}
	return 0, false
}

// KeyEventToButtonAction converts any mygo KeyEvent (single key OR modifier+key combo)
// directly into a 4-byte HID++ 0x8100 keyboard binding.
func KeyEventToButtonAction(ev ui.KeyEvent) (ButtonAction, bool) {
	hidCode, ok := KeyEventToHidCode(ev)
	if !ok {
		return ButtonAction{}, false
	}
	return ButtonAction{0x80, 0x02, ModifiersToHidByte(ev.Mods), hidCode}, true
}
