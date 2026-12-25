package main

import (
	"fmt"
	"strings"
)

// ButtonAction represents a 4-byte HID++ 0x8100 onboard button binding.
type ButtonAction [4]byte

// ButtonSlotCount is the number of programmable buttons on G304 X LIGHTSPEED.
const ButtonSlotCount = 6

var ButtonNames = [ButtonSlotCount]string{
	"左键",
	"右键",
	"中键",
	"后退键",
	"前进键",
	"DPI 键",
}

var DefaultButtonActions = [ButtonSlotCount]ButtonAction{
	{0x80, 0x01, 0x00, 0x01}, // Left
	{0x80, 0x01, 0x00, 0x02}, // Right
	{0x80, 0x01, 0x00, 0x04}, // Middle
	{0x80, 0x01, 0x00, 0x08}, // Back
	{0x80, 0x01, 0x00, 0x10}, // Forward
	{0x90, 0x05, 0x00, 0x00}, // DPI Cycle
}

type ButtonPreset struct {
	Label  string
	Action ButtonAction
}

// ButtonPresets lists common presets with concise labels.
var ButtonPresets = []ButtonPreset{
	{"左键", ButtonAction{0x80, 0x01, 0x00, 0x01}},
	{"右键", ButtonAction{0x80, 0x01, 0x00, 0x02}},
	{"中键", ButtonAction{0x80, 0x01, 0x00, 0x04}},
	{"后退", ButtonAction{0x80, 0x01, 0x00, 0x08}},
	{"前进", ButtonAction{0x80, 0x01, 0x00, 0x10}},
	{"DPI 循环", ButtonAction{0x90, 0x05, 0x00, 0x00}},
	{"DPI +", ButtonAction{0x90, 0x03, 0x00, 0x00}},
	{"DPI -", ButtonAction{0x90, 0x04, 0x00, 0x00}},
	{"DPI 狙击", ButtonAction{0x90, 0x07, 0x00, 0x00}},
	{"默认 DPI", ButtonAction{0x90, 0x06, 0x00, 0x00}},
	{"配置循环", ButtonAction{0x90, 0x0A, 0x00, 0x00}},
	{"G-Shift", ButtonAction{0x90, 0x0B, 0x00, 0x00}},
	{"复制 (Ctrl+C)", ButtonAction{0x80, 0x02, 0x01, 0x06}},
	{"粘贴 (Ctrl+V)", ButtonAction{0x80, 0x02, 0x01, 0x19}},
	{"撤销 (Ctrl+Z)", ButtonAction{0x80, 0x02, 0x01, 0x1D}},
	{"切换窗口 (Alt+Tab)", ButtonAction{0x80, 0x02, 0x04, 0x2B}},
	{"显示桌面 (Win+D)", ButtonAction{0x80, 0x02, 0x08, 0x07}},
	{"回车", ButtonAction{0x80, 0x02, 0x00, 0x28}},
	{"Esc", ButtonAction{0x80, 0x02, 0x00, 0x29}},
	{"退格", ButtonAction{0x80, 0x02, 0x00, 0x2A}},
	{"删除", ButtonAction{0x80, 0x02, 0x00, 0x4C}},
	{"空格", ButtonAction{0x80, 0x02, 0x00, 0x2C}},
	{"播放 / 暂停", ButtonAction{0x80, 0x03, 0x00, 0xCD}},
	{"下一曲", ButtonAction{0x80, 0x03, 0x00, 0xB5}},
	{"上一曲", ButtonAction{0x80, 0x03, 0x00, 0xB6}},
	{"音量 +", ButtonAction{0x80, 0x03, 0x00, 0xE9}},
	{"音量 -", ButtonAction{0x80, 0x03, 0x00, 0xEA}},
	{"静音", ButtonAction{0x80, 0x03, 0x00, 0xE2}},
	{"禁用", ButtonAction{0x80, 0x00, 0x00, 0x00}},
}

type HidKeyEntry struct {
	Code byte
	Name string
}

// HidKeyTable covers standard USB HID Keyboard Usage IDs (Usage Page 0x07).
var HidKeyTable = []HidKeyEntry{
	{0x04, "A"}, {0x05, "B"}, {0x06, "C"}, {0x07, "D"}, {0x08, "E"},
	{0x09, "F"}, {0x0A, "G"}, {0x0B, "H"}, {0x0C, "I"}, {0x0D, "J"},
	{0x0E, "K"}, {0x0F, "L"}, {0x10, "M"}, {0x11, "N"}, {0x12, "O"},
	{0x13, "P"}, {0x14, "Q"}, {0x15, "R"}, {0x16, "S"}, {0x17, "T"},
	{0x18, "U"}, {0x19, "V"}, {0x1A, "W"}, {0x1B, "X"}, {0x1C, "Y"},
	{0x1D, "Z"},
	{0x1E, "1"}, {0x1F, "2"}, {0x20, "3"}, {0x21, "4"}, {0x22, "5"},
	{0x23, "6"}, {0x24, "7"}, {0x25, "8"}, {0x26, "9"}, {0x27, "0"},
	{0x28, "Enter"}, {0x29, "Esc"}, {0x2A, "Backspace"}, {0x2B, "Tab"}, {0x2C, "Space"},
	{0x2D, "-"}, {0x2E, "="}, {0x2F, "["}, {0x30, "]"}, {0x31, "\\"},
	{0x33, ";"}, {0x34, "'"}, {0x35, "`"}, {0x36, ","}, {0x37, "."}, {0x38, "/"},
	{0x39, "CapsLock"},
	{0x3A, "F1"}, {0x3B, "F2"}, {0x3C, "F3"}, {0x3D, "F4"}, {0x3E, "F5"}, {0x3F, "F6"},
	{0x40, "F7"}, {0x41, "F8"}, {0x42, "F9"}, {0x43, "F10"}, {0x44, "F11"}, {0x45, "F12"},
	{0x46, "PrintScreen"}, {0x47, "ScrollLock"}, {0x48, "Pause"},
	{0x49, "Insert"}, {0x4A, "Home"}, {0x4B, "PageUp"},
	{0x4C, "Delete"}, {0x4D, "End"}, {0x4E, "PageDown"},
	{0x4F, "Right"}, {0x50, "Left"}, {0x51, "Down"}, {0x52, "Up"},
	{0x53, "NumLock"}, {0x54, "/"}, {0x55, "*"}, {0x56, "-"},
	{0x57, "+"}, {0x58, "Enter"},
	{0x59, "1"}, {0x5A, "2"}, {0x5B, "3"},
	{0x5C, "4"}, {0x5D, "5"}, {0x5E, "6"},
	{0x5F, "7"}, {0x60, "8"}, {0x61, "9"},
	{0x62, "0"}, {0x63, "."}, {0x65, "Menu"},
}

func HidKeyName(code byte) string {
	for _, k := range HidKeyTable {
		if k.Code == code {
			return k.Name
		}
	}
	return fmt.Sprintf("Key(0x%02X)", code)
}

func HidKeyByName(name string) (byte, bool) {
	upper := strings.ToUpper(strings.TrimSpace(name))
	for _, k := range HidKeyTable {
		if strings.ToUpper(k.Name) == upper {
			return k.Code, true
		}
	}
	return 0, false
}

func FormatButtonAction(a ButtonAction) string {
	for _, p := range ButtonPresets {
		if p.Action == a {
			return p.Label
		}
	}
	switch a[0] {
	case 0x80:
		switch a[1] {
		case 0x00:
			return "禁用 (无动作)"
		case 0x01:
			mask := uint16(a[2])<<8 | uint16(a[3])
			return fmt.Sprintf("鼠标键(0x%04X)", mask)
		case 0x02:
			var parts []string
			mod := a[2]
			if mod&0x01 != 0 || mod&0x10 != 0 {
				parts = append(parts, "Ctrl")
			}
			if mod&0x02 != 0 || mod&0x20 != 0 {
				parts = append(parts, "Shift")
			}
			if mod&0x04 != 0 || mod&0x40 != 0 {
				parts = append(parts, "Alt")
			}
			if mod&0x08 != 0 || mod&0x80 != 0 {
				parts = append(parts, "Win")
			}
			if a[3] != 0 {
				parts = append(parts, HidKeyName(a[3]))
			}
			if len(parts) == 0 {
				return "空"
			}
			return strings.Join(parts, "+")
		case 0x03:
			usage := uint16(a[2])<<8 | uint16(a[3])
			return fmt.Sprintf("媒体键(0x%04X)", usage)
		}
	case 0x90:
		switch a[1] {
		case 0x00:
			return "禁用 (无动作)"
		case 0x01:
			return "向左滚轮"
		case 0x02:
			return "向右滚轮"
		case 0x03:
			return "DPI 提高"
		case 0x04:
			return "DPI 降低"
		case 0x05:
			return "DPI 循环"
		case 0x06:
			return "默认 DPI"
		case 0x07:
			return "DPI 切换"
		case 0x08:
			return "下一配置"
		case 0x09:
			return "上一配置"
		case 0x0A:
			return "配置循环"
		case 0x0B:
			return "G-Shift"
		}
	case 0xFF:
		if a == (ButtonAction{0xFF, 0xFF, 0xFF, 0xFF}) {
			return "未定义"
		}
	}
	return fmt.Sprintf("原始(%02X %02X %02X %02X)", a[0], a[1], a[2], a[3])
}

// ParseButtonCLI parses CLI button specifications like:
//   left, right, middle, back, forward, dpicycle, dpiup, dpidown, dpishift,
//   disable, play, next, prev, volup, voldown, mute, or key combos like ctrl+c, alt+tab, f5.
func ParseButtonCLI(spec string) (ButtonAction, error) {
	s := strings.ToLower(strings.TrimSpace(spec))
	switch s {
	case "left", "lmb", "1":
		return ButtonAction{0x80, 0x01, 0x00, 0x01}, nil
	case "right", "rmb", "2":
		return ButtonAction{0x80, 0x01, 0x00, 0x02}, nil
	case "middle", "mmb", "3":
		return ButtonAction{0x80, 0x01, 0x00, 0x04}, nil
	case "back", "4":
		return ButtonAction{0x80, 0x01, 0x00, 0x08}, nil
	case "forward", "5":
		return ButtonAction{0x80, 0x01, 0x00, 0x10}, nil
	case "dpicycle", "dpi":
		return ButtonAction{0x90, 0x05, 0x00, 0x00}, nil
	case "dpiup":
		return ButtonAction{0x90, 0x03, 0x00, 0x00}, nil
	case "dpidown":
		return ButtonAction{0x90, 0x04, 0x00, 0x00}, nil
	case "dpidefault":
		return ButtonAction{0x90, 0x06, 0x00, 0x00}, nil
	case "dpishift":
		return ButtonAction{0x90, 0x07, 0x00, 0x00}, nil
	case "profilecycle":
		return ButtonAction{0x90, 0x0A, 0x00, 0x00}, nil
	case "gshift":
		return ButtonAction{0x90, 0x0B, 0x00, 0x00}, nil
	case "disable", "none", "off":
		return ButtonAction{0x80, 0x00, 0x00, 0x00}, nil
	case "play", "playpause":
		return ButtonAction{0x80, 0x03, 0x00, 0xCD}, nil
	case "next":
		return ButtonAction{0x80, 0x03, 0x00, 0xB5}, nil
	case "prev":
		return ButtonAction{0x80, 0x03, 0x00, 0xB6}, nil
	case "volup":
		return ButtonAction{0x80, 0x03, 0x00, 0xE9}, nil
	case "voldown":
		return ButtonAction{0x80, 0x03, 0x00, 0xEA}, nil
	case "mute":
		return ButtonAction{0x80, 0x03, 0x00, 0xE2}, nil
	}

	// Parse keyboard shortcut: e.g. ctrl+shift+c, alt+tab, win+d, f5
	parts := strings.Split(s, "+")
	var mod byte
	var key byte
	for _, p := range parts {
		p = strings.TrimSpace(p)
		switch p {
		case "ctrl", "control", "lctrl":
			mod |= 0x01
		case "shift", "lshift":
			mod |= 0x02
		case "alt", "lalt":
			mod |= 0x04
		case "win", "gui", "meta", "super":
			mod |= 0x08
		default:
			code, ok := HidKeyByName(p)
			if !ok {
				return ButtonAction{}, fmt.Errorf("无法识别的按键定义: %q", spec)
			}
			key = code
		}
	}
	if mod == 0 && key == 0 {
		return ButtonAction{}, fmt.Errorf("无效的按键定义: %q", spec)
	}
	return ButtonAction{0x80, 0x02, mod, key}, nil
}
