package main

import (
	"fmt"
	"strings"
)

const (
	macroOpDelay      byte = 0x40
	macroOpKeyPress   byte = 0x43
	macroOpKeyRelease byte = 0x44
	macroOpEnd        byte = 0xFF

	// Dedicated macro sectors on G304 X (secCnt=16: 0x0000 dir, 0x0001..0x0005 profiles, 0x0006..0x000B macros)
	macroBaseSector uint16 = 0x0006
	maxMacroSteps          = 24
)

// MacroStep represents one recorded keystroke (optional modifiers + main HID keycode).
type MacroStep struct {
	Mods byte
	Key  byte
}

func (s MacroStep) String() string {
	var parts []string
	if s.Mods&0x11 != 0 {
		parts = append(parts, "Ctrl")
	}
	if s.Mods&0x22 != 0 {
		parts = append(parts, "Shift")
	}
	if s.Mods&0x44 != 0 {
		parts = append(parts, "Alt")
	}
	if s.Mods&0x88 != 0 {
		parts = append(parts, "Win")
	}
	if s.Key != 0 {
		parts = append(parts, HidKeyName(s.Key))
	}
	if len(parts) == 0 {
		return "?"
	}
	return strings.Join(parts, "+")
}

func FormatMacroSteps(steps []MacroStep) string {
	if len(steps) == 0 {
		return "空宏"
	}
	parts := make([]string, len(steps))
	for i, st := range steps {
		parts[i] = st.String()
	}
	joined := strings.Join(parts, " ")
	if len([]rune(joined)) > 24 {
		return "宏: " + string([]rune(joined)[:22]) + "…"
	}
	return "宏: " + joined
}

// EncodeMacroSector encodes a multi-key sequence into a 255-byte HID++ 0x8100 macroFormatId=1 sector with CRC-CCITT.
func EncodeMacroSector(steps []MacroStep, size int) ([]byte, error) {
	if size < 16 {
		return nil, fmt.Errorf("宏扇区尺寸过小: %d", size)
	}
	sec := make([]byte, size)
	for i := range sec {
		sec[i] = 0xFF
	}
	pos := 0
	maxData := size - 5 // reserve at least 3 bytes for END + 2 bytes for CRC
	for i, st := range steps {
		// Need 3 bytes press + 3 bytes delay + 3 bytes release (+ optional 3 bytes gap delay)
		need := 9
		if i+1 < len(steps) {
			need = 12
		}
		if pos+need > maxData {
			break
		}
		// Key press (3 bytes)
		sec[pos] = macroOpKeyPress
		sec[pos+1] = st.Mods
		sec[pos+2] = st.Key
		pos += 3
		// Short press hold delay 10ms (3 bytes, BE16)
		sec[pos] = macroOpDelay
		sec[pos+1] = 0x00
		sec[pos+2] = 0x0A
		pos += 3
		// Key release (3 bytes)
		sec[pos] = macroOpKeyRelease
		sec[pos+1] = st.Mods
		sec[pos+2] = st.Key
		pos += 3
		// Inter-key gap delay 10ms
		if i+1 < len(steps) {
			sec[pos] = macroOpDelay
			sec[pos+1] = 0x00
			sec[pos+2] = 0x0A
			pos += 3
		}
	}
	sec[pos] = macroOpEnd
	crc := crcCCITT(sec[:size-2])
	sec[size-2] = byte(crc >> 8)
	sec[size-1] = byte(crc)
	return sec, nil
}

// DecodeMacroSector decodes a HID++ 0x8100 macroFormatId=1 sector back into MacroSteps.
func DecodeMacroSector(sec []byte, size int) []MacroStep {
	if len(sec) < size || size < 5 {
		return nil
	}
	var steps []MacroStep
	for pos := 0; pos+3 <= size-2; pos += 3 {
		op := sec[pos]
		if op == macroOpEnd {
			break
		}
		if op == macroOpKeyPress {
			steps = append(steps, MacroStep{Mods: sec[pos+1], Key: sec[pos+2]})
		}
	}
	return steps
}

func MacroButtonAction(btnIdx int) ButtonAction {
	return ButtonAction{0x00, byte(macroBaseSector) + byte(btnIdx), 0x00, 0x00}
}

func IsMacroAction(a ButtonAction) bool {
	return a[0] == 0x00 && a[1] >= byte(macroBaseSector) && a[1] < 0x10
}
