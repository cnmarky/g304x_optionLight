package main

import (
	"embed"
	_ "golang.org/x/image/webp"

	"github.com/egoist/mygo/ui"
)

//go:embed assets/*.webp assets/tray.png
var embeddedAssets embed.FS

// MouseColorEdition describes one of the 5 official Logitech G304 X colorways.
type MouseColorEdition struct {
	ID          string
	Name        string
	Hex         string
	AccentLight string
	AccentDark  string
	PartNumber  string
	AssetPath   string
}

var MouseColors = []MouseColorEdition{
	{ID: "black", Name: "黑色", Hex: "#22262E", AccentLight: "#374151", AccentDark: "#9CA3AF", PartNumber: "910-007667", AssetPath: "assets/black.webp"},
	{ID: "white", Name: "白色", Hex: "#E8ECF0", AccentLight: "#0D9488", AccentDark: "#2DD4BF", PartNumber: "910-007688", AssetPath: "assets/white.webp"},
	{ID: "purple", Name: "紫色", Hex: "#b9ace3", AccentLight: "#7C64CC", AccentDark: "#B9ACE3", PartNumber: "910-007690", AssetPath: "assets/purple.webp"},
	{ID: "mint", Name: "薄荷绿", Hex: "#59d3dc", AccentLight: "#0E9EB0", AccentDark: "#59D3DC", PartNumber: "910-007691", AssetPath: "assets/mint.webp"},
	{ID: "pink", Name: "粉色", Hex: "#ebaaa9", AccentLight: "#D66868", AccentDark: "#EBAAA9", PartNumber: "910-007689", AssetPath: "assets/pink.webp"},
}

var mouseBitmaps = map[string]*ui.Bitmap{}

func getMouseBitmap(colorID string) *ui.Bitmap {
	if bmp, ok := mouseBitmaps[colorID]; ok {
		return bmp
	}
	path := "assets/white.webp"
	for _, c := range MouseColors {
		if c.ID == colorID {
			path = c.AssetPath
			break
		}
	}
	data, err := embeddedAssets.ReadFile(path)
	if err != nil {
		return nil
	}
	bmp, err := ui.DecodeBitmap(data)
	if err != nil {
		return nil
	}
	mouseBitmaps[colorID] = bmp
	return bmp
}

func getTrayIconBytes() []byte {
	b, _ := embeddedAssets.ReadFile("assets/tray.png")
	return b
}

func getMouseColorEdition(colorID string) MouseColorEdition {
	for _, c := range MouseColors {
		if c.ID == colorID {
			return c
		}
	}
	return MouseColors[1] // white default
}

func lucide(inner string) *ui.SVG {
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` + inner + `</svg>`
	return ui.MustParseSVG([]byte(svg))
}

// Lucide icons (parsed once at startup).
var (
	icMouse        = lucide(`<rect x="5" y="2" width="14" height="20" rx="7"/><path d="M12 6v4"/>`)
	icMousePointer = lucide(`<path d="M12.586 12.586 19 19"/><path d="M3.688 3.037a.497.497 0 0 0-.651.651l6.5 15.999a.501.501 0 0 0 .947-.062l1.569-6.083a2 2 0 0 1 1.448-1.479l6.124-1.579a.5.5 0 0 0 .063-.947z"/>`)
	icGauge        = lucide(`<path d="m12 14 4-4"/><path d="M3.34 19a10 10 0 1 1 17.32 0"/>`)
	icSliders      = lucide(`<line x1="21" x2="14" y1="4" y2="4"/><line x1="10" x2="3" y1="4" y2="4"/><line x1="21" x2="12" y1="12" y2="12"/><line x1="8" x2="3" y1="12" y2="12"/><line x1="21" x2="16" y1="20" y2="20"/><line x1="12" x2="3" y1="20" y2="20"/><line x1="14" x2="14" y1="2" y2="6"/><line x1="8" x2="8" y1="10" y2="14"/><line x1="16" x2="16" y1="18" y2="22"/>`)
	icBattery      = lucide(`<rect width="16" height="10" x="2" y="7" rx="2" ry="2"/><line x1="22" x2="22" y1="11" y2="13"/>`)
	icBatteryChg   = lucide(`<path d="M15 7h1a2 2 0 0 1 2 2v6a2 2 0 0 1-2 2h-2"/><path d="M6 7H4a2 2 0 0 0-2 2v6a2 2 0 0 0 2 2h1"/><path d="m11 7-3 5h4l-3 5"/><line x1="22" x2="22" y1="11" y2="13"/>`)
	icZap          = lucide(`<path d="M4 14a1 1 0 0 1-.78-1.63l9.9-10.2a.5.5 0 0 1 .86.46l-1.92 6.02A1 1 0 0 0 13 10h7a1 1 0 0 1 .78 1.63l-9.9 10.2a.5.5 0 0 1-.86-.46l1.92-6.02A1 1 0 0 0 11 14z"/>`)
	icWifi         = lucide(`<path d="M12 20h.01"/><path d="M2 8.82a15 15 0 0 1 20 0"/><path d="M5 12.859a10 10 0 0 1 14 0"/><path d="M8.5 16.429a5 5 0 0 1 7 0"/>`)
	icUsb          = lucide(`<circle cx="10" cy="7" r="1"/><circle cx="4" cy="20" r="1"/><path d="M4.7 19.3 19 5"/><path d="m21 3-3 1 2 2Z"/><path d="M9.26 7.68 5 12l2 5"/><path d="m10 14 5 2 3.5-3.5"/><path d="m18 12 1-1 1 1-1 1Z"/>`)
	icSave         = lucide(`<path d="M15.2 3a2 2 0 0 1 1.4.6l3.8 3.8a2 2 0 0 1 .6 1.4V19a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2z"/><path d="M17 21v-7a1 1 0 0 0-1-1H8a1 1 0 0 0-1 1v7"/><path d="M7 3v4a1 1 0 0 0 1 1h7"/>`)
	icRefresh      = lucide(`<path d="M3 12a9 9 0 0 1 9-9 9.75 9.75 0 0 1 6.74 2.74L21 8"/><path d="M21 3v5h-5"/><path d="M21 12a9 9 0 0 1-9 9 9.75 9.75 0 0 1-6.74-2.74L3 16"/><path d="M8 16H3v5"/>`)
	icRotateCcw    = lucide(`<path d="M3 12a9 9 0 1 0 9-9 9.75 9.75 0 0 0-6.74 2.74L3 8"/><path d="M3 3v5h5"/>`)
	icChevronRight = lucide(`<path d="m9 18 6-6-6-6"/>`)
	icCheck        = lucide(`<path d="M20 6 9 17l-5-5"/>`)
	icKeyboard     = lucide(`<path d="M10 8h.01"/><path d="M12 12h.01"/><path d="M14 8h.01"/><path d="M16 12h.01"/><path d="M18 8h.01"/><path d="M6 8h.01"/><path d="M7 16h10"/><path d="M8 12h.01"/><rect width="20" height="16" x="2" y="4" rx="2"/>`)
	icPlay         = lucide(`<polygon points="6 3 20 12 6 21 6 3"/>`)
	icSkipForward  = lucide(`<polygon points="5 4 15 12 5 20 5 4"/><line x1="19" x2="19" y1="5" y2="19"/>`)
	icSkipBack     = lucide(`<polygon points="19 20 9 12 19 4 19 20"/><line x1="5" x2="5" y1="19" y2="5"/>`)
	icVolume2      = lucide(`<path d="M11 4.702a.705.705 0 0 0-1.203-.498L6.413 7.587A1.4 1.4 0 0 1 5.416 8H3a1 1 0 0 0-1 1v6a1 1 0 0 0 1 1h2.416a1.4 1.4 0 0 1 .997.413l3.383 3.384A.705.705 0 0 0 11 19.298z"/><path d="M16 9a5 5 0 0 1 0 6"/><path d="M19.364 18.364a9 9 0 0 0 0-12.728"/>`)
	icVolumeX      = lucide(`<path d="M11 4.702a.705.705 0 0 0-1.203-.498L6.413 7.587A1.4 1.4 0 0 1 5.416 8H3a1 1 0 0 0-1 1v6a1 1 0 0 0 1 1h2.416a1.4 1.4 0 0 1 .997.413l3.383 3.384A.705.705 0 0 0 11 19.298z"/><line x1="22" x2="16" y1="9" y2="15"/><line x1="16" x2="22" y1="9" y2="15"/>`)
	icBan          = lucide(`<circle cx="12" cy="12" r="10"/><path d="m4.9 4.9 14.2 14.2"/>`)
	icArrowLeft    = lucide(`<path d="m12 19-7-7 7-7"/><path d="M19 12H5"/>`)
	icArrowRight   = lucide(`<path d="M5 12h14"/><path d="m12 5 7 7-7 7"/>`)
	icLayers       = lucide(`<path d="M12.83 2.18a2 2 0 0 0-1.66 0L2.6 6.08a1 1 0 0 0 0 1.83l8.58 3.91a2 2 0 0 0 1.66 0l8.58-3.9a1 1 0 0 0 0-1.83z"/><path d="M2 12a1 1 0 0 0 .58.91l8.6 3.91a2 2 0 0 0 1.65 0l8.58-3.9A1 1 0 0 0 22 12"/><path d="M2 17a1 1 0 0 0 .58.91l8.6 3.91a2 2 0 0 0 1.65 0l8.58-3.9A1 1 0 0 0 22 17"/>`)
	icCpu          = lucide(`<rect width="16" height="16" x="4" y="4" rx="2"/><rect width="6" height="6" x="9" y="9" rx="1"/><path d="M15 2v2"/><path d="M15 20v2"/><path d="M2 15h2"/><path d="M2 9h2"/><path d="M20 15h2"/><path d="M20 9h2"/><path d="M9 2v2"/><path d="M9 20v2"/>`)
	icMoon         = lucide(`<path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9Z"/>`)
	icSun          = lucide(`<circle cx="12" cy="12" r="4"/><path d="M12 2v2"/><path d="M12 20v2"/><path d="m4.93 4.93 1.41 1.41"/><path d="m17.66 17.66 1.41 1.41"/><path d="M2 12h2"/><path d="M20 12h2"/><path d="m6.34 17.66-1.41 1.41"/><path d="m19.07 4.93-1.41 1.41"/>`)
	icBluetooth    = lucide(`<path d="m7 7 10 10-5 5V2l5 5L7 17"/>`)
	icX            = lucide(`<path d="M18 6 6 18"/><path d="m6 6 12 12"/>`)
	icSettings     = lucide(`<path d="M12.22 2h-.44a2 2 0 0 0-2 2v.18a2 2 0 0 1-1 1.73l-.43.25a2 2 0 0 1-2 0l-.15-.08a2 2 0 0 0-2.73.73l-.22.38a2 2 0 0 0 .73 2.73l.15.1a2 2 0 0 1 1 1.72v.51a2 2 0 0 1-1 1.74l-.15.09a2 2 0 0 0-.73 2.73l.22.38a2 2 0 0 0 2.73.73l.15-.08a2 2 0 0 1 2 0l.43.25a2 2 0 0 1 1 1.73V20a2 2 0 0 0 2 2h.44a2 2 0 0 0 2-2v-.18a2 2 0 0 1 1-1.73l.43-.25a2 2 0 0 1 2 0l.15.08a2 2 0 0 0 2.73-.73l.22-.39a2 2 0 0 0-.73-2.73l-.15-.08a2 2 0 0 1-1-1.74v-.5a2 2 0 0 1 1-1.74l.15-.09a2 2 0 0 0 .73-2.73l-.22-.38a2 2 0 0 0-2.73-.73l-.15.08a2 2 0 0 1-2 0l-.43-.25a2 2 0 0 1-1-1.73V4a2 2 0 0 0-2-2z"/><circle cx="12" cy="12" r="3"/>`)
)

func actionIcon(a ButtonAction) *ui.SVG {
	if IsMacroAction(a) {
		return icKeyboard
	}
	switch a[0] {
	case 0x80:
		switch a[1] {
		case 0x00:
			return icBan
		case 0x01:
			mask := uint16(a[2])<<8 | uint16(a[3])
			switch mask {
			case 0x0008:
				return icArrowLeft
			case 0x0010:
				return icArrowRight
			case 0x0004:
				return icMouse
			default:
				return icMousePointer
			}
		case 0x02:
			return icKeyboard
		case 0x03:
			usage := uint16(a[2])<<8 | uint16(a[3])
			switch usage {
			case 0x00CD:
				return icPlay
			case 0x00B5:
				return icSkipForward
			case 0x00B6:
				return icSkipBack
			case 0x00E2:
				return icVolumeX
			default:
				return icVolume2
			}
		}
	case 0x90:
		switch a[1] {
		case 0x00:
			return icBan
		case 0x03, 0x04, 0x05, 0x06, 0x07:
			return icGauge
		case 0x08, 0x09, 0x0A, 0x0B:
			return icLayers
		}
	}
	return icSliders
}
