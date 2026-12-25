package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type UserPrefs struct {
	MouseColor      string `json:"mouse_color"`
	LowBatteryAlert bool   `json:"low_battery_alert"`
	ThemeMode       string `json:"theme_mode"` // "system", "light", "dark"
}

func defaultPrefs() UserPrefs {
	return UserPrefs{
		MouseColor:      "white",
		LowBatteryAlert: true,
		ThemeMode:       "system",
	}
}

func prefsPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "g304xctl_prefs.json"
	}
	return filepath.Join(dir, "g304xctl", "prefs.json")
}

func LoadPrefs() UserPrefs {
	p := defaultPrefs()
	data, err := os.ReadFile(prefsPath())
	if err != nil {
		return p
	}
	_ = json.Unmarshal(data, &p)
	if p.MouseColor == "" {
		p.MouseColor = "white"
	}
	if p.ThemeMode == "" {
		p.ThemeMode = "system"
	}
	return p
}

func SavePrefs(p UserPrefs) {
	path := prefsPath()
	_ = os.MkdirAll(filepath.Dir(path), 0755)
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(path, data, 0644)
}
