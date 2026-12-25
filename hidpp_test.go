package main

import (
	"testing"
)

func TestCRCCCITT(t *testing.T) {
	// Standard check value for CRC-16/CCITT-FALSE("123456789") = 0x29B1
	got := crcCCITT([]byte("123456789"))
	if got != 0x29B1 {
		t.Fatalf("expected 0x29B1, got 0x%04X", got)
	}
}

func TestParseExtDpiRange(t *testing.T) {
	// Exact live response from G304 X LIGHTSPEED 0x2202 fn 2:
	// 00 00 00 00 64 e0 32 64 00 00 00 00 00 00 00 00
	p := [16]byte{0x00, 0x00, 0x00, 0x00, 0x64, 0xE0, 0x32, 0x64, 0x00}
	rng := parseExtDpiRange(p)
	if rng.Min != 100 || rng.Max != 25600 || rng.Step != 50 {
		t.Fatalf("unexpected DPI range: %+v", rng)
	}
	if !rng.IsValid(100) || !rng.IsValid(1600) || !rng.IsValid(25600) {
		t.Fatalf("valid DPI rejected")
	}
	if rng.IsValid(50) || rng.IsValid(125) || rng.IsValid(26000) {
		t.Fatalf("invalid DPI accepted")
	}
}

func TestProfileFormat7RoundTrip(t *testing.T) {
	// Construct a 255-byte sector matching live G304 X LIGHTSPEED format 7
	sec := make([]byte, 255)
	for i := range sec {
		sec[i] = 0xFF
	}
	cfg := ProfileConfig{
		WiredRateIdx:    3, // 1000 Hz
		WirelessRateIdx: 2, // 500 Hz
		DefaultDPIIndex: 2,
		ShiftDPIIndex:   0,
		Slots:           [dpiSlots]uint16{800, 1200, 1600, 2400, 3200},
		SlotsY:          [dpiSlots]uint16{800, 1200, 1800, 2400, 3200},
		PowerSaveSec:    60,
		DeepSleepSec:    300,
		Buttons:         DefaultButtonActions,
	}
	cfg.Buttons[3] = ButtonAction{0x80, 0x02, 0x01, 0x06} // Ctrl+C
	cfg.Buttons[4] = ButtonAction{0x80, 0x02, 0x01, 0x19} // Ctrl+V

	if err := PatchProfileFormat7(sec, 255, cfg); err != nil {
		t.Fatalf("PatchProfileFormat7 failed: %v", err)
	}
	if !crcOK(sec, 255) {
		t.Fatalf("CRC verification failed after patch")
	}
	got := ParseProfileFormat7(sec)
	if got.WiredRateIdx != cfg.WiredRateIdx || got.WirelessRateIdx != cfg.WirelessRateIdx ||
		got.DefaultDPIIndex != cfg.DefaultDPIIndex || got.ShiftDPIIndex != cfg.ShiftDPIIndex ||
		got.Slots != cfg.Slots || got.SlotsY != cfg.SlotsY ||
		got.PowerSaveSec != cfg.PowerSaveSec || got.DeepSleepSec != cfg.DeepSleepSec ||
		got.Buttons != cfg.Buttons {
		t.Fatalf("round-trip mismatch:\nwant=%+v\ngot =%+v", cfg, got)
	}

	// Verify disabling default slot automatically fixes DefaultDPIIndex
	cfg2 := cfg
	cfg2.Slots = [dpiSlots]uint16{0, 1600, 0, 3200, 0}
	cfg2.DefaultDPIIndex = 2 // points to disabled slot
	if err := PatchProfileFormat7(sec, 255, cfg2); err != nil {
		t.Fatalf("PatchProfileFormat7 (disabled default) failed: %v", err)
	}
	got2 := ParseProfileFormat7(sec)
	if got2.DefaultDPIIndex != 1 {
		t.Fatalf("expected DefaultDPIIndex auto-fixed to 1, got %d", got2.DefaultDPIIndex)
	}
}

func TestParseButtonCLI(t *testing.T) {
	cases := []struct {
		in   string
		want ButtonAction
	}{
		{"left", ButtonAction{0x80, 0x01, 0x00, 0x01}},
		{"dpicycle", ButtonAction{0x90, 0x05, 0x00, 0x00}},
		{"disable", ButtonAction{0x80, 0x00, 0x00, 0x00}},
		{"play", ButtonAction{0x80, 0x03, 0x00, 0xCD}},
		{"ctrl+c", ButtonAction{0x80, 0x02, 0x01, 0x06}},
		{"ctrl+shift+v", ButtonAction{0x80, 0x02, 0x03, 0x19}},
		{"alt+tab", ButtonAction{0x80, 0x02, 0x04, 0x2B}},
		{"win+d", ButtonAction{0x80, 0x02, 0x08, 0x07}},
		{"f5", ButtonAction{0x80, 0x02, 0x00, 0x3E}},
	}
	for _, tc := range cases {
		got, err := ParseButtonCLI(tc.in)
		if err != nil {
			t.Fatalf("ParseButtonCLI(%q) error: %v", tc.in, err)
		}
		if got != tc.want {
			t.Fatalf("ParseButtonCLI(%q) = %X, want %X", tc.in, got, tc.want)
		}
	}
}

func TestMacroSectorRoundTrip(t *testing.T) {
	// 1 2 3 4 5 6 Enter
	steps := []MacroStep{
		{0, 0x1E}, {0, 0x1F}, {0, 0x20}, {0, 0x21}, {0, 0x22}, {0, 0x23}, {0, 0x28},
	}
	sec, err := EncodeMacroSector(steps, 255)
	if err != nil {
		t.Fatalf("EncodeMacroSector failed: %v", err)
	}
	if !crcOK(sec, 255) {
		t.Fatalf("Macro sector CRC check failed")
	}
	got := DecodeMacroSector(sec, 255)
	if len(got) != len(steps) {
		t.Fatalf("decoded %d steps, want %d", len(got), len(steps))
	}
	for i := range steps {
		if got[i] != steps[i] {
			t.Fatalf("step %d mismatch: got %+v, want %+v", i, got[i], steps[i])
		}
	}
}
