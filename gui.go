package main

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type actionGroup struct {
	Title string
	Items []ButtonPreset
}

var inspectorActionGroups = []actionGroup{
	{
		Title: "常用快捷键",
		Items: []ButtonPreset{
			{"复制 (Ctrl+C)", ButtonAction{0x80, 0x02, 0x01, 0x06}},
			{"粘贴 (Ctrl+V)", ButtonAction{0x80, 0x02, 0x01, 0x19}},
			{"撤销 (Ctrl+Z)", ButtonAction{0x80, 0x02, 0x01, 0x1D}},
			{"切换窗口 (Alt+Tab)", ButtonAction{0x80, 0x02, 0x04, 0x2B}},
			{"显示桌面 (Win+D)", ButtonAction{0x80, 0x02, 0x08, 0x07}},
			{"回车", ButtonAction{0x80, 0x02, 0x00, 0x28}},
			{"Esc", ButtonAction{0x80, 0x02, 0x00, 0x29}},
			{"删除", ButtonAction{0x80, 0x02, 0x00, 0x4C}},
			{"空格", ButtonAction{0x80, 0x02, 0x00, 0x2C}},
		},
	},
	{
		Title: "媒体控制",
		Items: []ButtonPreset{
			{"播放 / 暂停", ButtonAction{0x80, 0x03, 0x00, 0xCD}},
			{"下一曲", ButtonAction{0x80, 0x03, 0x00, 0xB5}},
			{"上一曲", ButtonAction{0x80, 0x03, 0x00, 0xB6}},
			{"音量 +", ButtonAction{0x80, 0x03, 0x00, 0xE9}},
			{"音量 -", ButtonAction{0x80, 0x03, 0x00, 0xEA}},
			{"静音", ButtonAction{0x80, 0x03, 0x00, 0xE2}},
		},
	},
	{
		Title: "DPI 与配置",
		Items: []ButtonPreset{
			{"DPI 循环", ButtonAction{0x90, 0x05, 0x00, 0x00}},
			{"DPI +", ButtonAction{0x90, 0x03, 0x00, 0x00}},
			{"DPI -", ButtonAction{0x90, 0x04, 0x00, 0x00}},
			{"DPI 狙击", ButtonAction{0x90, 0x07, 0x00, 0x00}},
			{"默认 DPI", ButtonAction{0x90, 0x06, 0x00, 0x00}},
			{"配置循环", ButtonAction{0x90, 0x0A, 0x00, 0x00}},
			{"G-Shift", ButtonAction{0x90, 0x0B, 0x00, 0x00}},
		},
	},
	{
		Title: "其他",
		Items: []ButtonPreset{
			{"禁用", ButtonAction{0x80, 0x00, 0x00, 0x00}},
		},
	},
}

type sleepOption struct {
	Label string
	Sec   uint16
}

var powerSaveOptions = []sleepOption{
	{"30 秒", 30},
	{"1 分钟 (默认)", 60},
	{"2 分钟", 120},
	{"5 分钟", 300},
	{"10 分钟", 600},
}

var deepSleepOptions = []sleepOption{
	{"2 分钟", 120},
	{"5 分钟 (默认)", 300},
	{"10 分钟", 600},
	{"15 分钟", 900},
	{"30 分钟", 1800},
}

// calloutDef maps each of the 4 customizable physical buttons to a responsive card position
// and its exact normalized anchor inside the 444x738 cropped G304 X mouse image.
type calloutDef struct {
	BtnIdx     int
	Side       string  // "left" or "right"
	CardTopPct float32 // vertical % (0..1) of stage height for responsive placement
	AnchorX    float32 // 0..1 normalized X inside cropped 444x738 mouse image
	AnchorY    float32 // 0..1 normalized Y inside cropped 444x738 mouse image
}

var mouseCallouts = []calloutDef{
	// Left side: Forward & Back side buttons
	{BtnIdx: 4, Side: "left", CardTopPct: 0.34, AnchorX: 0.072, AnchorY: 0.398}, // 前进键
	{BtnIdx: 3, Side: "left", CardTopPct: 0.56, AnchorX: 0.058, AnchorY: 0.545}, // 后退键
	// Right side: Middle click (scroll wheel) & DPI button (oval button below wheel)
	{BtnIdx: 2, Side: "right", CardTopPct: 0.22, AnchorX: 0.500, AnchorY: 0.205}, // 中键 (滚轮)
	{BtnIdx: 5, Side: "right", CardTopPct: 0.44, AnchorX: 0.500, AnchorY: 0.352}, // DPI 键 (滚轮下方按键)
}

const (
	mouseImgAspect = 654.0 / 1086.0
	cardWidthDIP   = 188.0
	cardHeightDIP  = 60.0
)

var (
	colorChargeGreen = s.Hex("#22C55E")
	colorChargeBg    = s.LightDark(s.RGBA(34, 197, 94, 0.14), s.RGBA(34, 197, 94, 0.20))
)

type g304xApp struct {
	win  *mygo.Window
	tray *mygo.Tray
	ctx  *ui.Context

	// Hardware state
	mu              sync.Mutex
	dev             *MouseDevice
	busy            bool
	stopCh          chan struct{}
	lowBattNotified bool

	// Reactive UI signals
	tab            *ui.Signal[int] // 0=按键映射, 1=DPI与性能, 2=电源与配置
	selectedBtn    *ui.Signal[int] // 0..5
	inspectorOpen  *ui.Signal[bool]
	recDialogOpen  *ui.Signal[bool]
	recSteps       *ui.Signal[[]MacroStep]
	recPendingMods *ui.Signal[byte]
	mouseColor     *ui.Signal[string]
	themeMode      *ui.Signal[string] // "system", "light", "dark"
	themeSeg       *ui.Signal[int]    // 0=跟随系统, 1=浅色, 2=深色
	connected      *ui.Signal[bool]
	deviceName     *ui.Signal[string]
	connectionText *ui.Signal[string]
	firmwareText   *ui.Signal[string]
	bootloaderText *ui.Signal[string]
	serialText     *ui.Signal[string]
	unitIDText     *ui.Signal[string]
	onboardMode    *ui.Signal[byte]
	batteryPct     *ui.Signal[float64]
	chargingState  *ui.Signal[byte]
	currentDPI     *ui.Signal[uint16]
	activeSlot     *ui.Signal[int]
	currentRateHz  *ui.Signal[int]
	dirty          *ui.Signal[bool]
	saving         *ui.Signal[bool]

	// Editable profile signals
	btnSignals    [ButtonSlotCount]*ui.Signal[ButtonAction]
	btnMacros     [ButtonSlotCount]*ui.Signal[[]MacroStep]
	slotEnabled   [dpiSlots]*ui.Signal[bool]
	slotDPI       [dpiSlots]*ui.Signal[float64]
	slotDPIY      [dpiSlots]*ui.Signal[float64]
	independentXY *ui.Signal[bool]
	wiredRate     *ui.Signal[int]
	wirelessRate  *ui.Signal[int]
	defaultSlot   *ui.Signal[string]
	shiftSlot     *ui.Signal[string]
	powerSaveStr  *ui.Signal[string]
	deepSleepStr  *ui.Signal[string]

	// App preferences
	autostart   *ui.Signal[bool]
	lowBattWarn *ui.Signal[bool]

	// Element refs & GPU animation state
	stageCanvas   ui.Element
	recorderBox   ui.Element
	lastStageR    ui.Rect
	saveAnimStart time.Time
	saveAnimBtn   int
}

func themeModeToSeg(m string) int {
	switch m {
	case "light":
		return 1
	case "dark":
		return 2
	default:
		return 0
	}
}

func segToThemeMode(i int) string {
	switch i {
	case 1:
		return "light"
	case 2:
		return "dark"
	default:
		return "system"
	}
}

func newG304XApp() *g304xApp {
	prefs := LoadPrefs()
	a := &g304xApp{
		stopCh:         make(chan struct{}),
		tab:            ui.NewSignal(0),
		selectedBtn:    ui.NewSignal(5),
		inspectorOpen:  ui.NewSignal(false), // Hidden by default: clean mouse-first view!
		recDialogOpen:  ui.NewSignal(false),
		recSteps:       ui.NewSignalFunc([]MacroStep(nil), nil),
		recPendingMods: ui.NewSignal(byte(0)),
		mouseColor:     ui.NewSignal(prefs.MouseColor),
		themeMode:      ui.NewSignal(prefs.ThemeMode),
		themeSeg:       ui.NewSignal(themeModeToSeg(prefs.ThemeMode)),
		connected:      ui.NewSignal(false),
		deviceName:     ui.NewSignal("G304 X LIGHTSPEED"),
		connectionText: ui.NewSignal("等待连接"),
		firmwareText:   ui.NewSignal("--"),
		bootloaderText: ui.NewSignal(""),
		serialText:     ui.NewSignal("--"),
		unitIDText:     ui.NewSignal("--"),
		onboardMode:    ui.NewSignal(byte(1)),
		batteryPct:     ui.NewSignal(-1.0),
		chargingState:  ui.NewSignal(byte(0)),
		currentDPI:     ui.NewSignal(uint16(1600)),
		activeSlot:     ui.NewSignal(2),
		currentRateHz:  ui.NewSignal(1000),
		dirty:          ui.NewSignal(false),
		saving:         ui.NewSignal(false),
		independentXY:  ui.NewSignal(false),
		wiredRate:      ui.NewSignal(3),
		wirelessRate:   ui.NewSignal(3),
		defaultSlot:    ui.NewSignal("档位 3"),
		shiftSlot:      ui.NewSignal("档位 1"),
		powerSaveStr:   ui.NewSignal("1 分钟 (默认)"),
		deepSleepStr:   ui.NewSignal("5 分钟 (默认)"),
		autostart:      ui.NewSignal(IsAutostartEnabled()),
		lowBattWarn:    ui.NewSignal(prefs.LowBatteryAlert),
	}
	defaults := [dpiSlots]float64{800, 1200, 1600, 2400, 3200}
	for i := 0; i < dpiSlots; i++ {
		a.slotEnabled[i] = ui.NewSignal(true)
		a.slotDPI[i] = ui.NewSignal(defaults[i])
		a.slotDPIY[i] = ui.NewSignal(defaults[i])
	}
	for i := 0; i < ButtonSlotCount; i++ {
		a.btnSignals[i] = ui.NewSignal(DefaultButtonActions[i])
		a.btnMacros[i] = ui.NewSignalFunc([]MacroStep(nil), nil)
	}
	return a
}

func (a *g304xApp) saveCurrentPrefs() {
	SavePrefs(UserPrefs{
		MouseColor:      a.mouseColor.Peek(),
		LowBatteryAlert: a.lowBattWarn.Peek(),
		ThemeMode:       a.themeMode.Peek(),
	})
}

func (a *g304xApp) applyTheme(mode string) {
	if a.ctx == nil {
		return
	}
	ed := getMouseColorEdition(a.mouseColor.Peek())
	lightTheme := ui.LightTheme().WithAccent(s.Hex(ed.AccentLight))
	darkTheme := ui.DarkTheme().WithAccent(s.Hex(ed.AccentDark))
	a.ctx.SetThemes(lightTheme, darkTheme)
	switch mode {
	case "dark":
		a.ctx.SetTheme(darkTheme)
	case "light":
		a.ctx.SetTheme(lightTheme)
	default:
		a.ctx.SetTheme(nil)
	}
	a.stageCanvas.Repaint()
}

func (a *g304xApp) isDarkActive() bool {
	m := a.themeMode.Get()
	if m == "dark" {
		return true
	}
	if m == "light" {
		return false
	}
	if a.ctx != nil && a.ctx.Theme() != nil {
		return a.ctx.Theme().Dark
	}
	return false
}

func (a *g304xApp) post(fn func()) {
	if a.ctx != nil {
		a.ctx.Post(fn)
	}
}

func (a *g304xApp) toast(title, desc string, isErr bool) {
	if a.ctx == nil {
		return
	}
	t := ui.Toast{Title: title, Description: desc}
	if isErr {
		t.Type = "error"
	}
	a.ctx.AddToast(t)
}

func (a *g304xApp) openInspectorFor(btnIdx int) {
	a.selectedBtn.Set(btnIdx)
	a.inspectorOpen.Set(true)
	a.stageCanvas.Repaint()
}

func (a *g304xApp) closeInspector() {
	a.recDialogOpen.Set(false)
	a.inspectorOpen.Set(false)
	a.stageCanvas.Repaint()
}

func (a *g304xApp) openRecorderDialog() {
	a.recSteps.Set(nil)
	a.recPendingMods.Set(0)
	a.recDialogOpen.Set(true)
}

func (a *g304xApp) formatButtonLabel(idx int) string {
	act := a.btnSignals[idx].Get()
	if IsMacroAction(act) {
		steps := a.btnMacros[idx].Get()
		if len(steps) > 0 {
			return FormatMacroSteps(steps)
		}
		return "自定义宏"
	}
	return FormatButtonAction(act)
}

func isPresetAction(act ButtonAction) bool {
	for _, grp := range inspectorActionGroups {
		for _, item := range grp.Items {
			if item.Action == act {
				return true
			}
		}
	}
	return false
}

func (a *g304xApp) isCustomBindingSelected() bool {
	idx := a.selectedBtn.Get()
	act := a.btnSignals[idx].Get()
	if IsMacroAction(act) {
		return true
	}
	if act[0] == 0x80 && act[1] == 0x02 && !isPresetAction(act) {
		return true
	}
	return false
}

func (a *g304xApp) setButtonAction(idx int, act ButtonAction) {
	if idx < 0 || idx >= ButtonSlotCount {
		return
	}
	if !IsMacroAction(act) {
		a.btnMacros[idx].Set(nil)
	}
	if a.btnSignals[idx].Peek() != act {
		a.btnSignals[idx].Set(act)
		a.dirty.Set(true)
		a.stageCanvas.Repaint()
	}
}

func (a *g304xApp) setButtonMacro(idx int, steps []MacroStep) {
	if idx < 0 || idx >= ButtonSlotCount || len(steps) == 0 {
		return
	}
	if len(steps) == 1 {
		a.btnMacros[idx].Set(nil)
		act := ButtonAction{0x80, 0x02, steps[0].Mods, steps[0].Key}
		a.btnSignals[idx].Set(act)
		a.dirty.Set(true)
		a.stageCanvas.Repaint()
		return
	}
	cp := make([]MacroStep, len(steps))
	copy(cp, steps)
	a.btnMacros[idx].Set(cp)
	a.btnSignals[idx].Set(MacroButtonAction(idx))
	a.dirty.Set(true)
	a.stageCanvas.Repaint()
}

func (a *g304xApp) buildProfileFromSignals() (ProfileConfig, error) {
	var cfg ProfileConfig
	enabled := 0
	indXY := a.independentXY.Peek()
	for i := 0; i < dpiSlots; i++ {
		if !a.slotEnabled[i].Peek() {
			cfg.Slots[i] = 0
			cfg.SlotsY[i] = 0
			continue
		}
		vx := uint16(a.slotDPI[i].Peek())
		vx = (vx / 50) * 50
		if vx < 100 || vx > 25600 {
			return cfg, fmt.Errorf("第 %d 档 DPI 无效（范围 100–25600）", i+1)
		}
		vy := vx
		if indXY {
			vy = uint16(a.slotDPIY[i].Peek())
			vy = (vy / 50) * 50
			if vy < 100 || vy > 25600 {
				return cfg, fmt.Errorf("第 %d 档 Y 轴 DPI 无效（范围 100–25600）", i+1)
			}
		}
		cfg.Slots[i] = vx
		cfg.SlotsY[i] = vy
		enabled++
	}
	if enabled == 0 {
		return cfg, fmt.Errorf("请至少启用一个 DPI 档位")
	}
	cfg.WiredRateIdx = byte(a.wiredRate.Peek())
	cfg.WirelessRateIdx = byte(a.wirelessRate.Peek())
	cfg.DefaultDPIIndex = parseSlotLabelIndex(a.defaultSlot.Peek())
	cfg.ShiftDPIIndex = parseSlotLabelIndex(a.shiftSlot.Peek())
	cfg.PowerSaveSec = findSleepSec(powerSaveOptions, a.powerSaveStr.Peek(), 60)
	cfg.DeepSleepSec = findSleepSec(deepSleepOptions, a.deepSleepStr.Peek(), 300)
	for i := 0; i < ButtonSlotCount; i++ {
		cfg.Buttons[i] = a.btnSignals[i].Peek()
		cfg.Macros[i] = a.btnMacros[i].Peek()
	}
	return cfg, nil
}

func parseSlotLabelIndex(lbl string) byte {
	for i := 0; i < dpiSlots; i++ {
		if lbl == fmt.Sprintf("档位 %d", i+1) {
			return byte(i)
		}
	}
	return 0
}

func findSleepSec(opts []sleepOption, label string, fallback uint16) uint16 {
	for _, o := range opts {
		if o.Label == label {
			return o.Sec
		}
	}
	return fallback
}

func matchSleepLabel(opts []sleepOption, sec uint16) string {
	for _, o := range opts {
		if o.Sec == sec {
			return o.Label
		}
	}
	return opts[1].Label
}

func (a *g304xApp) applyStatus(st MouseStatus) {
	a.connected.Set(true)
	if st.Name != "" {
		a.deviceName.Set(st.Name)
	}
	a.connectionText.Set(st.Connection)
	if st.Firmware != "" {
		a.firmwareText.Set(st.Firmware)
	}
	a.bootloaderText.Set(st.Bootloader)
	if st.SerialNumber != "" {
		a.serialText.Set(st.SerialNumber)
	}
	if st.UnitID != "" {
		a.unitIDText.Set(st.UnitID)
	}
	a.onboardMode.Set(st.OnboardMode)
	a.batteryPct.Set(float64(st.BatteryPercent))
	a.chargingState.Set(st.ChargingState)
	a.currentDPI.Set(st.DPICurrent)
	a.activeSlot.Set(st.ActiveSlot)
	a.currentRateHz.Set(st.CurrentRateHz)

	if st.ProfileOK {
		hasDiffXY := false
		for i := 0; i < dpiSlots; i++ {
			v := st.Profile.Slots[i]
			vy := st.Profile.SlotsY[i]
			if v == 0 {
				a.slotEnabled[i].Set(false)
			} else {
				a.slotEnabled[i].Set(true)
				a.slotDPI[i].Set(float64(v))
				if vy > 0 && vy != v {
					hasDiffXY = true
					a.slotDPIY[i].Set(float64(vy))
				} else {
					a.slotDPIY[i].Set(float64(v))
				}
			}
		}
		a.independentXY.Set(hasDiffXY)
		if int(st.Profile.WiredRateIdx) < 4 {
			a.wiredRate.Set(int(st.Profile.WiredRateIdx))
		}
		if int(st.Profile.WirelessRateIdx) < 4 {
			a.wirelessRate.Set(int(st.Profile.WirelessRateIdx))
		}
		a.defaultSlot.Set(fmt.Sprintf("档位 %d", int(st.Profile.DefaultDPIIndex)+1))
		a.shiftSlot.Set(fmt.Sprintf("档位 %d", int(st.Profile.ShiftDPIIndex)+1))
		if st.Profile.PowerSaveSec > 0 {
			a.powerSaveStr.Set(matchSleepLabel(powerSaveOptions, st.Profile.PowerSaveSec))
		}
		if st.Profile.DeepSleepSec > 0 {
			a.deepSleepStr.Set(matchSleepLabel(deepSleepOptions, st.Profile.DeepSleepSec))
		}
		for i := 0; i < ButtonSlotCount; i++ {
			a.btnSignals[i].Set(st.Profile.Buttons[i])
			a.btnMacros[i].Set(st.Profile.Macros[i])
		}
	}
	a.dirty.Set(false)
	a.updateTrayTooltip()
	a.stageCanvas.Repaint()
}

func (a *g304xApp) updateTrayTooltip() {
	if a.tray == nil {
		return
	}
	if !a.connected.Peek() {
		a.tray.SetToolTip("G304 X · 等待连接")
		return
	}
	pct := int(a.batteryPct.Peek())
	chg := a.chargingState.Peek()
	batt := "--%"
	if pct >= 0 {
		switch chg {
		case 1, 2:
			batt = fmt.Sprintf("%d%% 充电中", pct)
		case 3:
			batt = fmt.Sprintf("%d%% 已充满", pct)
		default:
			batt = fmt.Sprintf("%d%%", pct)
		}
	}
	slot := a.activeSlot.Peek()
	slotTxt := ""
	if slot >= 0 {
		slotTxt = fmt.Sprintf(" 第%d档", slot+1)
	}
	a.tray.SetToolTip(fmt.Sprintf("G304 X · %s · %d DPI%s", batt, a.currentDPI.Peek(), slotTxt))
}

func (a *g304xApp) ensureDeviceLocked() (*MouseDevice, error) {
	if a.dev != nil {
		return a.dev, nil
	}
	d, err := OpenG304X()
	if err != nil {
		return nil, err
	}
	a.dev = d
	return d, nil
}

func (a *g304xApp) refreshFullAsync(showToast bool) {
	go func() {
		a.mu.Lock()
		a.busy = true
		d, err := a.ensureDeviceLocked()
		var st MouseStatus
		if err == nil {
			st, err = d.ReadStatus()
			if err != nil {
				d.Close()
				a.dev = nil
			}
		}
		a.busy = false
		a.mu.Unlock()

		a.post(func() {
			if err != nil {
				a.connected.Set(false)
				a.connectionText.Set("未连接")
				a.updateTrayTooltip()
				if showToast {
					a.toast("读取失败", err.Error(), true)
				}
			} else {
				a.applyStatus(st)
				if showToast {
					a.toast("状态已刷新", fmt.Sprintf("%d DPI · 电量 %d%%", st.DPICurrent, st.BatteryPercent), false)
				}
			}
		})
	}()
}

func (a *g304xApp) writeProfileAsync() {
	cfg, err := a.buildProfileFromSignals()
	if err != nil {
		a.toast("配置校验失败", err.Error(), true)
		return
	}
	activeSlot := a.activeSlot.Peek()
	editedBtn := a.selectedBtn.Peek()
	wasDrawerOpen := a.inspectorOpen.Peek()
	a.saving.Set(true)
	go func() {
		a.mu.Lock()
		a.busy = true
		d, err := a.ensureDeviceLocked()
		var st MouseStatus
		if err == nil {
			err = d.WriteProfile(cfg, activeSlot)
			if err == nil {
				st, _ = d.ReadStatus()
			}
		}
		a.busy = false
		a.mu.Unlock()

		a.post(func() {
			a.saving.Set(false)
			if err != nil {
				a.toast("写入失败", err.Error(), true)
			} else {
				if st.ProfileOK {
					a.applyStatus(st)
				} else {
					a.dirty.Set(false)
				}
				if wasDrawerOpen {
					a.closeInspector()
					a.saveAnimBtn = editedBtn
					a.saveAnimStart = time.Now()
					a.stageCanvas.Repaint()
				}
				a.toast("已写入板载内存", "配置已校验并生效", false)
			}
		})
	}()
}

func (a *g304xApp) switchSlotAsync(slot int) {
	go func() {
		a.mu.Lock()
		a.busy = true
		d, err := a.ensureDeviceLocked()
		var dpi uint16
		if err == nil {
			dpi, err = d.SetActiveSlot(slot)
		}
		a.busy = false
		a.mu.Unlock()

		a.post(func() {
			if err != nil {
				a.toast("切换失败", err.Error(), true)
			} else {
				a.activeSlot.Set(slot)
				a.currentDPI.Set(dpi)
				a.updateTrayTooltip()
				a.toast("已切换 DPI", fmt.Sprintf("第 %d 档 · %d DPI", slot+1, dpi), false)
			}
		})
	}()
}

func (a *g304xApp) loadFactoryAsync() {
	go func() {
		a.mu.Lock()
		a.busy = true
		d, err := a.ensureDeviceLocked()
		var cfg ProfileConfig
		if err == nil {
			cfg, err = d.ReadFactoryProfile()
		}
		a.busy = false
		a.mu.Unlock()

		a.post(func() {
			if err != nil {
				a.toast("读取出厂配置失败", err.Error(), true)
				return
			}
			for i := 0; i < dpiSlots; i++ {
				if cfg.Slots[i] == 0 {
					a.slotEnabled[i].Set(false)
				} else {
					a.slotEnabled[i].Set(true)
					a.slotDPI[i].Set(float64(cfg.Slots[i]))
					a.slotDPIY[i].Set(float64(cfg.Slots[i]))
				}
			}
			a.independentXY.Set(false)
			a.wiredRate.Set(int(cfg.WiredRateIdx))
			a.wirelessRate.Set(int(cfg.WirelessRateIdx))
			for i := 0; i < ButtonSlotCount; i++ {
				a.btnSignals[i].Set(cfg.Buttons[i])
			}
			a.dirty.Set(true)
			a.stageCanvas.Repaint()
			a.toast("已载入出厂默认", "点击「写入板载」即可应用", false)
		})
	}()
}

func (a *g304xApp) startPoller() {
	go func() {
		ticker := time.NewTicker(850 * time.Millisecond)
		defer ticker.Stop()
		failCount := 0
		for {
			select {
			case <-a.stopCh:
				return
			case <-ticker.C:
				a.mu.Lock()
				if a.busy {
					a.mu.Unlock()
					continue
				}
				if a.dev == nil {
					d, err := OpenG304X()
					if err != nil {
						a.mu.Unlock()
						continue
					}
					a.dev = d
					st, err := d.ReadStatus()
					if err == nil {
						a.mu.Unlock()
						a.post(func() { a.applyStatus(st) })
						failCount = 0
						continue
					}
					d.Close()
					a.dev = nil
					a.mu.Unlock()
					continue
				}
				ps, err := a.dev.PollState()
				if err != nil {
					failCount++
					if failCount >= 4 {
						a.dev.Close()
						a.dev = nil
						failCount = 0
						a.post(func() {
							a.connected.Set(false)
							a.connectionText.Set("休眠")
							a.updateTrayTooltip()
						})
					}
					a.mu.Unlock()
					continue
				}
				failCount = 0
				a.mu.Unlock()

				a.post(func() {
					a.currentDPI.Set(ps.DPICurrent)
					a.batteryPct.Set(float64(ps.BatteryPercent))
					a.chargingState.Set(ps.ChargingState)
					a.onboardMode.Set(ps.OnboardMode)
					a.activeSlot.Set(ps.ActiveSlot)
					a.currentRateHz.Set(ps.CurrentRateHz)
					a.updateTrayTooltip()

					if a.lowBattWarn.Peek() && ps.BatteryPercent >= 0 && ps.BatteryPercent < 15 && ps.ChargingState == 0 {
						if !a.lowBattNotified {
							a.lowBattNotified = true
							a.toast("电量低", fmt.Sprintf("剩余 %d%%，请及时充电", ps.BatteryPercent), true)
						}
					} else if ps.BatteryPercent >= 20 || ps.ChargingState != 0 {
						a.lowBattNotified = false
					}
				})
			}
		}
	}()
}

// ---------------------------------------------------------------------------
// Shared Styles
// ---------------------------------------------------------------------------

var (
	stRoot = s.Of(
		s.Width(s.Fill), s.Height(s.Fill),
		s.Background(s.Palette.Surface),
	)
	stTopBar = s.Of(
		s.Width(s.Fill),
		s.Padding(20, 28, 12, 28),
		s.Gap(16),
		s.Align(s.Center),
		s.Background(s.Palette.Surface),
	)
	stCard = s.Of(
		s.Padding(16),
		s.Gap(12),
		s.Radius(12),
		s.Background(s.Palette.Background),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: s.RGBA(0, 0, 0, 0.04)}),
	)
	stSectionTitle = s.Of(
		s.FontSize(13),
		s.FontWeight(s.Semibold),
		s.TextColor(s.Palette.Text),
	)
	stMuted = s.Of(
		s.FontSize(12),
		s.TextColor(s.Palette.TextMuted),
	)
	stSmallMuted = s.Of(
		s.FontSize(11),
		s.TextColor(s.Palette.TextMuted),
	)
	stCalloutCard = s.Of(
		s.Width(cardWidthDIP),
		s.Padding(10, 12),
		s.Gap(4),
		s.Radius(10),
		s.Background(s.Palette.Background),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.Shadow(s.BoxShadow{Y: 2, Blur: 10, Color: s.RGBA(0, 0, 0, 0.06)}),
		s.Cursor(s.CursorPointer),
		s.Hover(s.BorderColor(s.Palette.Accent.Alpha(0.60))),
	)
	stCalloutCardActive = s.Of(
		s.Background(s.Palette.Accent.Alpha(0.10)),
		s.BorderWidth(1.5),
		s.BorderColor(s.Palette.Accent),
		s.Shadow(s.BoxShadow{Y: 4, Blur: 16, Color: s.Palette.Accent.Alpha(0.18)}),
	)
	stDrawer = s.Of(
		s.Position(s.Absolute),
		s.Top(14), s.Right(14), s.Bottom(14),
		s.Width(332),
		s.Radius(14),
		s.Background(s.Palette.Background),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.Shadow(s.BoxShadow{X: -4, Y: 8, Blur: 28, Color: s.RGBA(0, 0, 0, 0.14)}),
		s.Overflow(s.Clip),
	)
	stActionRow = s.Of(
		s.Width(s.Fill),
		s.Padding(8, 10),
		s.Gap(10),
		s.Align(s.Center),
		s.Radius(8),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	stActionRowActive = s.Of(
		s.Background(s.Palette.Accent.Alpha(0.12)),
		s.TextColor(s.Palette.Accent),
	)
	stRecorderIdle = s.Of(
		s.Width(s.Fill),
		s.Padding(10, 12),
		s.Gap(8),
		s.Align(s.Center),
		s.Radius(8),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.Cursor(s.CursorPointer),
		s.Hover(s.BorderColor(s.Palette.Accent.Alpha(0.6))),
	)
	stRecorderActive = s.Of(
		s.Background(s.Palette.Accent.Alpha(0.10)),
		s.BorderWidth(1.5),
		s.BorderColor(s.Palette.Accent),
	)
)

// ---------------------------------------------------------------------------
// Root View
// ---------------------------------------------------------------------------

func (a *g304xApp) view() {
	a.ctx = ui.Current()
	a.applyTheme(a.themeMode.Peek())

	ui.Shortcut(ui.Cmd, ui.KeyQ, mygo.App.Quit)
	ui.Shortcut(ui.Cmd, ui.KeyS, a.writeProfileAsync)
	ui.Shortcut(0, ui.KeyEscape, func() {
		if a.recDialogOpen.Peek() {
			return
		}
		if a.inspectorOpen.Peek() {
			a.closeInspector()
		}
	})

	ui.Watch(a.autostart.Get, func(on bool, _ bool) {
		if err := SetAutostart(on); err != nil {
			a.toast("开机自启失败", err.Error(), true)
		}
	})
	ui.Watch(a.mouseColor.Get, func(string, string) {
		a.applyTheme(a.themeMode.Peek())
		a.saveCurrentPrefs()
		a.stageCanvas.Repaint()
	})
	ui.Watch(a.lowBattWarn.Get, func(bool, bool) {
		a.saveCurrentPrefs()
	})
	ui.Watch(a.themeMode.Get, func(m string, _ string) {
		a.themeSeg.Set(themeModeToSeg(m))
		a.applyTheme(m)
		a.saveCurrentPrefs()
	})
	ui.Watch(a.themeSeg.Get, func(idx int, _ int) {
		want := segToThemeMode(idx)
		if a.themeMode.Peek() != want {
			a.themeMode.Set(want)
		}
	})
	ui.Watch(a.recDialogOpen.Get, func(open bool, _ bool) {
		if open {
			StartKeyRecorderHook(
				func(mods byte) {
					a.post(func() {
						if a.recDialogOpen.Peek() {
							a.recPendingMods.Set(mods)
						}
					})
				},
				func(mods, hidCode byte) {
					a.post(func() {
						if !a.recDialogOpen.Peek() {
							return
						}
						a.recPendingMods.Set(0)
						a.recSteps.Update(func(cur []MacroStep) []MacroStep {
							if len(cur) >= maxMacroSteps {
								return cur
							}
							next := make([]MacroStep, len(cur)+1)
							copy(next, cur)
							next[len(cur)] = MacroStep{Mods: mods, Key: hidCode}
							return next
						})
					})
				},
			)
		} else {
			StopKeyRecorderHook()
		}
	})

	ui.Column().Style(stRoot).Children(func() {
		a.renderTopBar()
		ui.Box().Style(s.Width(s.Fill), s.Grow(1), s.Height(0)).Children(func() {
			ui.TabPanels(a.tab, a.renderButtonsTab, a.renderDPITab, a.renderPowerTab)
		})
	})

	// Modal Key Recorder Dialog (continuous keyboard capture until "录制完成")
	a.renderRecorderDialog()
}

// ---------------------------------------------------------------------------
// Shared Battery Status Pill (Consistent green charging UI in Top Bar & Power Tab)
// ---------------------------------------------------------------------------

func (a *g304xApp) isChargingOrFull() bool {
	c := a.chargingState.Get()
	return c == 1 || c == 2 || c == 3
}

func (a *g304xApp) renderBatteryPill(showLabel bool) {
	isChg := a.isChargingOrFull

	ui.Row().Style(
		s.Gap(6), s.Align(s.Center),
		s.Padding(5, 10), s.Radius(999),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.When(isChg,
			s.Background(colorChargeBg),
			s.BorderColor(colorChargeGreen.Alpha(0.55)),
		),
	).Children(func() {
		ui.Show(isChg, func() {
			ui.Icon(icBatteryChg).Style(s.Width(15), s.Height(15), s.TextColor(colorChargeGreen))
		}, func() {
			ui.Icon(icBattery).Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.TextMuted))
		})
		ui.Meter(func() float64 {
			p := a.batteryPct.Get()
			if p < 0 {
				return 0
			}
			return p
		}, 0, 100, &ui.MeterLevels{
			Warning:     25,
			Critical:    15,
			NormalColor: colorChargeGreen,
		}).Label("电量").Style(s.Width(38), s.Height(8))

		ui.Text(func() string {
			p := a.batteryPct.Get()
			if p < 0 {
				return "--%"
			}
			c := a.chargingState.Get()
			if showLabel {
				switch c {
				case 1, 2:
					return fmt.Sprintf("%.0f%% 充电中", p)
				case 3:
					return fmt.Sprintf("%.0f%% 已充满", p)
				}
			} else if c == 1 || c == 2 {
				return fmt.Sprintf("%.0f%% 充电中", p)
			}
			return fmt.Sprintf("%.0f%%", p)
		}).Style(
			s.FontSize(12), s.FontWeight(s.Semibold), s.NoWrap(true),
			s.When(isChg, s.TextColor(colorChargeGreen)),
		)
	})
}

// ---------------------------------------------------------------------------
// Top Header Bar
// ---------------------------------------------------------------------------

func (a *g304xApp) renderTopBar() {
	ui.Row().Style(stTopBar).Children(func() {
		// Left: Clean bold brand title (no icon, unified surface background)
		ui.Text("Logitech G304X").Style(
			s.FontSize(22),
			s.FontWeight(s.Bold),
			s.NoWrap(true),
		)

		ui.Spacer()

		// Right: Icon Segmented Navigation + Dark/Light Mode Toggle
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			seg := ui.SegmentedBase(a.tab)
			seg.Group.Label("视图切换").Style(
				s.Padding(3), s.Gap(2), s.Radius(10),
				s.Background(s.Palette.Background),
				s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			).Children(func() {
				navItems := []struct {
					label string
					icon  *ui.SVG
				}{
					{"按键", icMousePointer},
					{"性能", icGauge},
					{"设置", icSettings},
				}
				for _, it := range navItems {
					item := it
					seg.Segment().Label(item.label).Style(
						s.Padding(6, 13), s.Gap(6), s.Radius(7), s.Align(s.Center),
						s.FontSize(13), s.FontWeight(s.Medium),
						s.TextColor(s.Palette.TextMuted),
						s.Cursor(s.CursorPointer),
						s.Hover(s.TextColor(s.Palette.Text)),
						s.Checked(
							s.Background(s.Palette.Accent.Alpha(0.14)),
							s.TextColor(s.Palette.Accent),
							s.FontWeight(s.Semibold),
						),
					).Children(func() {
						ui.Icon(item.icon).Style(s.Width(14), s.Height(14))
						ui.Text(item.label).Style(s.NoWrap(true))
					})
				}
			})

			ui.Button("").Label("切换深色/浅色模式").Style(s.Padding(7, 9), s.Radius(10)).OnClick(func() {
				if a.isDarkActive() {
					a.themeMode.Set("light")
				} else {
					a.themeMode.Set("dark")
				}
			}).Children(func() {
				ui.Show(a.isDarkActive, func() {
					ui.Icon(icSun).Style(s.Width(15), s.Height(15))
				}, func() {
					ui.Icon(icMoon).Style(s.Width(15), s.Height(15))
				})
			})
		})
	})
}

func (a *g304xApp) renderStageStatusBar() {
	isWired := func() bool {
		return a.connected.Get() && strings.Contains(strings.ToUpper(a.connectionText.Get()), "USB")
	}

	ui.Row().Style(s.Width(s.Fill), s.Padding(4, 28, 6, 28), s.Gap(10), s.Align(s.Center)).Children(func() {
		// Connection Type Pill (USB-C / Wireless)
		ui.Row().Style(
			s.Gap(5), s.Align(s.Center),
			s.Padding(5, 10), s.Radius(999),
			s.Background(s.Palette.Background),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.When(a.connected.Get,
				s.Background(s.Palette.Accent.Alpha(0.12)),
				s.BorderColor(s.Palette.Accent.Alpha(0.30)),
			),
		).Children(func() {
			ui.Show(a.connected.Get, func() {
				ui.Show(isWired, func() {
					ui.Icon(icUsb).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.Accent))
				}, func() {
					ui.Icon(icBluetooth).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.Accent))
				})
			})
			ui.Text(func() string {
				if !a.connected.Get() {
					return "未连接"
				}
				if isWired() {
					return "USB-C"
				}
				return "无线"
			}).Style(
				s.FontSize(12), s.FontWeight(s.Semibold), s.NoWrap(true),
				s.TextColor(s.Palette.TextMuted),
				s.When(a.connected.Get, s.TextColor(s.Palette.Accent)),
			)
		})

		// Green Charging Battery Pill
		a.renderBatteryPill(false)

		// 5-Color Swatch Dots (white ring when selected)
		ui.Row().Style(
			s.Gap(6), s.Align(s.Center),
			s.Padding(5, 10), s.Radius(999),
			s.Background(s.Palette.Background),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		).Children(func() {
			for _, ed := range MouseColors {
				edition := ed
				dotColor := s.Hex(edition.Hex)
				ui.Box().
					Label("配色：" + edition.Name).
					Style(
						s.Width(14), s.Height(14), s.Radius(999),
						s.Background(dotColor),
						s.BorderWidth(1), s.BorderColor(s.RGBA(0, 0, 0, 0.20)),
						s.Cursor(s.CursorPointer),
						s.When(func() bool { return a.mouseColor.Get() == edition.ID },
							s.BorderWidth(2),
							s.BorderColor(s.Hex("#FFFFFF")),
							s.Shadow(s.BoxShadow{Blur: 4, Spread: 0.5, Color: s.RGBA(0, 0, 0, 0.35)}),
						),
					).
					OnClick(func() {
						a.mouseColor.Set(edition.ID)
					})
			}
		})

		// Refresh Button
		ui.Button("").Label("刷新").Style(s.Padding(5, 8), s.Radius(999)).OnClick(func() {
			a.refreshFullAsync(true)
		}).Children(func() {
			ui.Icon(icRefresh).Style(s.Width(14), s.Height(14))
		})
	})
}

// ---------------------------------------------------------------------------
// Tab 1: Full-Stage Responsive Mouse Canvas + Click-to-Open Inspector Drawer
// ---------------------------------------------------------------------------

// computeMouseRect calculates the responsive centered rect of the 444x738 mouse image.
func computeMouseRect(r ui.Rect) ui.Rect {
	imgH := r.H * 0.80
	if imgH < 300 {
		imgH = 300
	}
	if imgH > 560 {
		imgH = 560
	}
	imgW := imgH * mouseImgAspect
	cx := r.X + r.W/2
	cy := r.Y + r.H/2
	return ui.Rect{X: cx - imgW/2, Y: cy - imgH/2, W: imgW, H: imgH}
}

func computeCardEdgeX(r ui.Rect, side string) float32 {
	if side == "left" {
		return r.X + r.W*0.10 + cardWidthDIP
	}
	return r.X + r.W*0.90 - cardWidthDIP
}

func (a *g304xApp) renderButtonsTab() {
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Surface)).Children(func() {
		// Full-width responsive mouse stage
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			// Device status controls (Connection, Battery, Color Swatches, Refresh)
			a.renderStageStatusBar()

			// Interactive responsive stage
			ui.Box().
				Ref(&a.stageCanvas).
				Style(s.Width(s.Fill), s.Grow(1), s.Height(0)).
				Draw(func(p *ui.Painter, r ui.Rect) {
					a.lastStageR = r
					a.drawMouseStage(p, r)
				}).
				OnPointer(func(ev ui.PointerEvent) {
					if ev.Kind != ui.PointerPress || ev.Button != 0 {
						return
					}
					// Hit-test the 4 hotspot dots on the mouse image (radius 18 DIP)
					r := a.lastStageR
					if r.W <= 0 || r.H <= 0 {
						return
					}
					imgRect := computeMouseRect(r)
					px := r.X + ev.X
					py := r.Y + ev.Y
					for _, c := range mouseCallouts {
						ax := imgRect.X + c.AnchorX*imgRect.W
						ay := imgRect.Y + c.AnchorY*imgRect.H
						if math.Hypot(float64(px-ax), float64(py-ay)) <= 18 {
							a.openInspectorFor(c.BtnIdx)
							return
						}
					}
					// Clicking empty stage closes the inspector drawer
					if a.inspectorOpen.Peek() {
						a.closeInspector()
					}
				}).
				Children(func() {
					// 4 responsive floating callout cards (Forward, Back, Middle, DPI)
					for _, def := range mouseCallouts {
						c := def
						a.renderCalloutCard(c)
					}

					// Bottom-right subtle telemetry badge (DPI · Hz · Colorway)
					ui.Row().Style(
						s.Position(s.Absolute),
						s.Bottom(16), s.Right(28),
						s.Padding(5, 12), s.Radius(999),
						s.Background(s.Palette.Background.Alpha(0.85)),
						s.BorderWidth(1), s.BorderColor(s.Palette.Border),
					).Children(func() {
						ui.Text(func() string {
							ed := getMouseColorEdition(a.mouseColor.Get())
							if !a.connected.Get() {
								return fmt.Sprintf("%s · %s", ed.Name, ed.PartNumber)
							}
							return fmt.Sprintf("%d DPI · %d Hz · %s", a.currentDPI.Get(), a.currentRateHz.Get(), ed.Name)
						}).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
					})
				})
		})

		// Floating Right Inspector Drawer (only shown after clicking a button!)
		ui.Show(a.inspectorOpen.Get, func() {
			a.renderInspectorDrawer()
		})
	})
}

func (a *g304xApp) drawMouseStage(p *ui.Painter, r ui.Rect) {
	imgRect := computeMouseRect(r)
	cx := imgRect.X + imgRect.W/2
	cy := imgRect.Y + imgRect.H/2

	// Silky-smooth Gaussian radial studio glow behind mouse (strictly inside square so zero clipping edges!)
	isDark := p.Theme().Dark
	peakAlpha := float32(0.30)
	if isDark {
		peakAlpha = 0.38
	}
	glowColor := s.Palette.Accent
	glowR := imgRect.H * 0.72
	p.FillRadialGradient(
		ui.Rect{X: cx - glowR, Y: cy - glowR, W: glowR * 2, H: glowR * 2},
		ui.RadialGradient{
			Center: ui.Point{X: 0.5, Y: 0.5},
			Radius: glowR,
			Stops: []ui.GradientStop{
				{Color: glowColor.Alpha(peakAlpha), At: 0.00},
				{Color: glowColor.Alpha(peakAlpha * 0.68), At: 0.28},
				{Color: glowColor.Alpha(peakAlpha * 0.30), At: 0.54},
				{Color: glowColor.Alpha(peakAlpha * 0.08), At: 0.78},
				{Color: s.Transparent, At: 1.00},
			},
		},
		0,
	)

	// Draw big, crisp cropped 444x738 G304 X mouse image directly at imgRect
	if bmp := getMouseBitmap(a.mouseColor.Peek()); bmp != nil {
		p.Image(bmp, imgRect, ui.Contain)
	}

	open := a.inspectorOpen.Peek()
	selIdx := a.selectedBtn.Peek()
	now := p.Now()
	nowSec := float64(now.UnixNano()) / 1e9
	anyCustomized := false

	// Draw leader lines & anchor dots (unselected first, active on top)
	for pass := 0; pass < 2; pass++ {
		for idx, c := range mouseCallouts {
			isSel := open && c.BtnIdx == selIdx
			if (pass == 0 && isSel) || (pass == 1 && !isSel) {
				continue
			}

			ax := imgRect.X + c.AnchorX*imgRect.W
			ay := imgRect.Y + c.AnchorY*imgRect.H
			startX := computeCardEdgeX(r, c.Side)
			startY := r.Y + r.H*c.CardTopPct + cardHeightDIP/2

			var elbowX float32
			if c.Side == "left" {
				elbowX = startX + 26
			} else {
				elbowX = startX - 26
			}

			isCustom := a.btnSignals[c.BtnIdx].Peek() != DefaultButtonActions[c.BtnIdx]
			if isCustom {
				anyCustomized = true
			}

			lineColor := s.Palette.BorderStrong
			lineW := float32(1.4)
			if isSel {
				lineColor = s.Palette.Accent
				lineW = 2.4
			} else if isCustom {
				lineColor = s.Palette.Accent.Alpha(0.55)
				lineW = 1.6
			}

			var path ui.Path
			path.MoveTo(startX, startY).
				LineTo(elbowX, startY).
				LineTo(elbowX, ay).
				LineTo(ax, ay)
			p.StrokePath(path.Join(ui.RoundJoin).Cap(ui.RoundCap), lineW, lineColor)

			// Anchor hotspot dot on mouse physical button
			if isSel {
				p.FillPath((&ui.Path{}).Circle(ax, ay, 10), s.Palette.Accent.Alpha(0.25))
				p.FillPath((&ui.Path{}).Circle(ax, ay, 6), s.Palette.Background)
				p.FillPath((&ui.Path{}).Circle(ax, ay, 4.4), s.Palette.Accent)
			} else if isCustom {
				// Customized button: accent-colored dot + smooth breathing ring!
				wave := 0.5 + 0.5*math.Sin(nowSec*2.8+float64(idx)*1.1)
				ringR := float32(7.5 + wave*6.0)
				ringAlpha := float32(0.42 - wave*0.30)
				haloR := float32(7.0 + wave*3.0)
				p.FillPath((&ui.Path{}).Circle(ax, ay, haloR), s.Palette.Accent.Alpha(0.18))
				p.StrokePath((&ui.Path{}).Circle(ax, ay, ringR), 1.6, s.Palette.Accent.Alpha(ringAlpha))
				p.FillPath((&ui.Path{}).Circle(ax, ay, 5.8), s.Palette.Background)
				p.FillPath((&ui.Path{}).Circle(ax, ay, 4.2), s.Palette.Accent)
			} else {
				p.FillPath((&ui.Path{}).Circle(ax, ay, 6), s.Palette.Background)
				p.FillPath((&ui.Path{}).Circle(ax, ay, 3.6), s.Palette.TextMuted.Alpha(0.85))
			}
		}
	}

	// Curve slide-down animation when config is written to onboard memory
	animActive := false
	if !a.saveAnimStart.IsZero() {
		elapsed := time.Since(a.saveAnimStart).Seconds()
		const totalDur = 0.72
		if elapsed >= 0 && elapsed < totalDur {
			animActive = true
			// Find target button anchor
			for _, c := range mouseCallouts {
				if c.BtnIdx != a.saveAnimBtn {
					continue
				}
				ax := imgRect.X + c.AnchorX*imgRect.W
				ay := imgRect.Y + c.AnchorY*imgRect.H
				// Start from right-top where the drawer's Save button was
				sx := r.X + r.W - 56
				sy := r.Y + 28
				// Smooth cubic Bezier curving gently into the mouse button
				cp1x := sx - (sx-ax)*0.22
				cp1y := sy + (ay-sy)*0.65
				cp2x := ax + (sx-ax)*0.30
				cp2y := ay - 36

				// Ribbon travels along curve (0..0.52s)
				u := elapsed / 0.52
				if u > 1 {
					u = 1
				}
				ease := float32(1 - math.Pow(1-u, 3))
				tail := ease - 0.38
				if tail < 0 {
					tail = 0
				}
				if u < 1 {
					seg := (&ui.Path{}).MoveTo(sx, sy).CubeTo(cp1x, cp1y, cp2x, cp2y, ax, ay)
					seg.Cap(ui.RoundCap).Trim(tail, ease)
					p.StrokePath(seg, 6.0, s.Palette.Accent.Alpha(0.24))
					seg2 := (&ui.Path{}).MoveTo(sx, sy).CubeTo(cp1x, cp1y, cp2x, cp2y, ax, ay)
					seg2.Cap(ui.RoundCap).Trim(tail, ease)
					p.StrokePath(seg2, 2.6, s.Palette.Accent)
				}

				// Impact ripple ring at destination (0.38s..0.72s)
				if elapsed >= 0.36 {
					rp := (elapsed - 0.36) / (totalDur - 0.36)
					if rp > 1 {
						rp = 1
					}
					rr := float32(6 + rp*22)
					ra := float32(0.65 * (1 - rp))
					p.StrokePath((&ui.Path{}).Circle(ax, ay, rr), 2.2, s.Palette.Accent.Alpha(ra))
				}
				break
			}
		} else if elapsed >= totalDur {
			a.saveAnimStart = time.Time{}
		}
	}

	if animActive {
		p.AnimationFrame()
	} else if anyCustomized && !p.ReduceMotion() {
		p.AnimationFrameRate(30)
	}
}

func (a *g304xApp) renderCalloutCard(c calloutDef) {
	isSelected := func() bool {
		return a.inspectorOpen.Get() && a.selectedBtn.Get() == c.BtnIdx
	}

	// Responsive horizontal placement aligned with computeCardEdgeX
	hPos := s.Left(s.Percent(10))
	if c.Side == "right" {
		hPos = s.Right(s.Percent(10))
	}

	ui.Column().
		Style(
			s.Position(s.Absolute),
			s.Top(s.Percent(c.CardTopPct*100)),
			hPos,
			stCalloutCard,
			s.When(isSelected, stCalloutCardActive),
		).
		OnClick(func() {
			a.openInspectorFor(c.BtnIdx)
		}).
		Children(func() {
			ui.Text(ButtonNames[c.BtnIdx]).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			ui.Row().Style(s.Width(s.Fill), s.Gap(7), s.Align(s.Center)).Children(func() {
				ui.Dynamic(func() {
					act := a.btnSignals[c.BtnIdx].Get()
					sel := a.inspectorOpen.Get() && a.selectedBtn.Get() == c.BtnIdx
					icColor := s.Palette.Text
					if sel {
						icColor = s.Palette.Accent
					}
					ui.Icon(actionIcon(act)).Style(s.Width(15), s.Height(15), s.TextColor(icColor))
				})
				ui.Text(func() string {
					return a.formatButtonLabel(c.BtnIdx)
				}).Style(
					s.Grow(1), s.SingleLine(true),
					s.FontSize(13), s.FontWeight(s.Medium),
					s.When(isSelected, s.TextColor(s.Palette.Accent)),
				)
				ui.Icon(icChevronRight).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
			})
		})
}

func (a *g304xApp) renderSaveButton(compact bool) {
	pad := s.Padding(6, 12)
	if compact {
		pad = s.Padding(4, 10)
	}
	ui.PrimaryButton("").
		Label("写入板载").
		Style(pad).
		Disabled(func() bool {
			return !a.dirty.Get() || a.saving.Get() || !a.connected.Get()
		}).
		OnClick(a.writeProfileAsync).
		Children(func() {
			ui.Icon(icSave).Style(s.Width(13), s.Height(13))
			ui.Text(func() string {
				if a.saving.Get() {
					return "写入中..."
				}
				return "写入板载"
			}).Style(s.FontSize(12), s.NoWrap(true))
		})
}

func (a *g304xApp) renderInspectorDrawer() {
	ui.Column().
		Style(stDrawer).
		OnPressOutside(func() {
			// Close drawer when clicking anywhere outside it (except while recording modal is open)
			if !a.recDialogOpen.Peek() {
				a.closeInspector()
			}
		}).
		Children(func() {
		// Drawer Header (with Save-to-Onboard button right at the top!)
		ui.Column().Style(s.Width(s.Fill), s.Padding(14, 16, 12, 16), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Text(func() string {
					return ButtonNames[a.selectedBtn.Get()]
				}).Style(s.FontSize(16), s.FontWeight(s.Bold), s.Grow(1))
				a.renderSaveButton(true)
				ui.Button("").Label("关闭").Style(s.Padding(5, 6)).OnClick(a.closeInspector).Children(func() {
					ui.Icon(icX).Style(s.Width(14), s.Height(14))
				})
			})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Text(func() string {
					return "当前：" + a.formatButtonLabel(a.selectedBtn.Get())
				}).Style(stMuted, s.Grow(1), s.SingleLine(true))
				ui.Button("恢复默认").Style(s.FontSize(11), s.Padding(3, 8)).OnClick(func() {
					idx := a.selectedBtn.Peek()
					a.setButtonAction(idx, DefaultButtonActions[idx])
					a.writeProfileAsync()
				})
			})
		})

		ui.Divider()

		// Categorized Action Picker (with "录制自定义按键 / 宏序列…" highlighted ONLY when active!)
		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.Height(0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12), s.Gap(12)).Children(func() {
				// Custom Key / Macro Recording entry inside the list
				ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
					ui.Text("自定义").Style(
						s.Padding(0, 8, 4, 8),
						s.FontSize(11), s.FontWeight(s.Semibold),
						s.TextColor(s.Palette.TextMuted),
					)
					ui.Row().
						Style(stActionRow, s.When(a.isCustomBindingSelected, stActionRowActive)).
						OnClick(a.openRecorderDialog).
						Children(func() {
							ui.Icon(icKeyboard).Style(s.Width(15), s.Height(15))
							ui.Text(func() string {
								if a.isCustomBindingSelected() {
									return a.formatButtonLabel(a.selectedBtn.Get())
								}
								return "录制自定义按键 / 组合序列…"
							}).Style(s.Grow(1), s.SingleLine(true), s.FontSize(13))
							ui.Show(a.isCustomBindingSelected, func() {
								ui.Icon(icCheck).Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.Accent))
							}, func() {
								ui.Icon(icChevronRight).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
							})
						})
				})

				for _, grp := range inspectorActionGroups {
					group := grp
					ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
						ui.Text(group.Title).Style(
							s.Padding(0, 8, 4, 8),
							s.FontSize(11), s.FontWeight(s.Semibold),
							s.TextColor(s.Palette.TextMuted),
						)
						for _, item := range group.Items {
							preset := item
							isCurrent := func() bool {
								idx := a.selectedBtn.Get()
								return a.btnSignals[idx].Get() == preset.Action
							}
							ui.Row().
								Style(stActionRow, s.When(isCurrent, stActionRowActive)).
								OnClick(func() {
									a.setButtonAction(a.selectedBtn.Peek(), preset.Action)
								}).
								Children(func() {
									ui.Icon(actionIcon(preset.Action)).Style(s.Width(15), s.Height(15))
									ui.Text(preset.Label).Style(s.Grow(1), s.FontSize(13))
									ui.Show(isCurrent, func() {
										ui.Icon(icCheck).Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.Accent))
									})
								})
						}
					})
				}
			})
		})
	})
}

func (a *g304xApp) handleRecordKeyEvent(ev ui.KeyEvent) bool {
	// Key capture is handled globally by WH_KEYBOARD_LL while recDialogOpen is true.
	// Consume any residual UI key events so Enter/Space/Tab/Esc never trigger dialog controls.
	return a.recDialogOpen.Peek()
}

func (a *g304xApp) renderRecorderDialog() {
	ui.Dialog(a.recDialogOpen, func(panel ui.Element) {
		panel.Label("录制自定义按键或宏序列").
			Style(s.Width(460), s.Padding(22), s.Gap(14), s.Radius(14)).
			OnKey(a.handleRecordKeyEvent)

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.Text("录制按键 / 序列 · " + ButtonNames[a.selectedBtn.Peek()]).Style(s.FontSize(16), s.FontWeight(s.Bold), s.Grow(1))
			ui.Button("").Label("关闭").TabStop(false).Style(s.Padding(4, 6)).OnClick(func() {
				a.recDialogOpen.Set(false)
			}).Children(func() {
				ui.Icon(icX).Style(s.Width(14), s.Height(14))
			})
		})

		ui.Text("支持连续录制多个按键（如 1 2 3 4 5 6 + Enter）或组合键（如 Ctrl+C）。录制期间所有按键均被拦截不触发界面操作，按完后点击「录制完成」。").Style(stSmallMuted)

		// Focused capture area displaying ALL recorded key steps as keycaps
		ui.Box().
			Ref(&a.recorderBox).
			Focusable().
			AutoFocus().
			OnKey(a.handleRecordKeyEvent).
			Style(
				s.Width(s.Fill), s.MinHeight(112), s.MaxHeight(190), s.Radius(10),
				s.Background(s.Palette.Accent.Alpha(0.06)),
				s.BorderWidth(1.5), s.BorderColor(s.Palette.Accent),
				s.Padding(12),
			).
			Children(func() {
				ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
					ui.Dynamic(func() {
						steps := a.recSteps.Get()
						pending := a.recPendingMods.Get()
						if len(steps) == 0 && pending == 0 {
							ui.Row().Style(s.Width(s.Fill), s.Height(80), s.Gap(8), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
								ui.Icon(icKeyboard).Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.Accent))
								ui.Text("正在监听键盘，请连续按键…").Style(s.FontSize(14), s.FontWeight(s.Medium), s.TextColor(s.Palette.Accent))
							})
							return
						}
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6), s.Align(s.Center)).Children(func() {
							for _, st := range steps {
								label := st.String()
								ui.Box().Style(
									s.Padding(5, 10), s.Radius(7),
									s.Background(s.Palette.Background),
									s.BorderWidth(1), s.BorderColor(s.Palette.BorderStrong),
									s.Shadow(s.BoxShadow{Y: 2, Blur: 0, Color: s.Palette.Border}),
								).Children(func() {
									ui.Text(label).Style(s.FontSize(13), s.FontWeight(s.Semibold))
								})
							}
							if pending != 0 {
								pLabel := MacroStep{Mods: pending}.String() + "+…"
								ui.Box().Style(
									s.Padding(5, 10), s.Radius(7),
									s.Background(s.Palette.Accent.Alpha(0.14)),
									s.BorderWidth(1), s.BorderColor(s.Palette.Accent),
								).Children(func() {
									ui.Text(pLabel).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Accent))
								})
							}
						})
					})
				})
			})

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.Text(func() string {
				n := len(a.recSteps.Get())
				if n == 0 {
					return "未录制按键"
				}
				if n == 1 {
					return "已录制 1 个按键（直接绑定为快捷键）"
				}
				return fmt.Sprintf("已录制 %d / %d 个按键（将写入板载宏）", n, maxMacroSteps)
			}).Style(stSmallMuted)
		})

		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Button("删除上一个").TabStop(false).Disabled(func() bool {
				return len(a.recSteps.Get()) == 0
			}).OnClick(func() {
				a.recSteps.Update(func(cur []MacroStep) []MacroStep {
					if len(cur) == 0 {
						return cur
					}
					return cur[:len(cur)-1]
				})
				a.recorderBox.Focus()
			})
			ui.Button("清空").TabStop(false).Disabled(func() bool {
				return len(a.recSteps.Get()) == 0 && a.recPendingMods.Get() == 0
			}).OnClick(func() {
				a.recSteps.Set(nil)
				a.recPendingMods.Set(0)
				a.recorderBox.Focus()
			})
			ui.Spacer()
			ui.Button("取消").TabStop(false).OnClick(func() {
				a.recDialogOpen.Set(false)
			})
			ui.PrimaryButton("录制完成").TabStop(false).Disabled(func() bool {
				return len(a.recSteps.Get()) == 0
			}).OnClick(func() {
				steps := a.recSteps.Peek()
				idx := a.selectedBtn.Peek()
				a.setButtonMacro(idx, steps)
				a.recDialogOpen.Set(false)
				a.toast("录制完成", a.formatButtonLabel(idx)+"（点右上角「写入板载」生效）", false)
			})
		})
	})
}

// ---------------------------------------------------------------------------
// Tab 2: DPI & Sensor Performance
// ---------------------------------------------------------------------------

func (a *g304xApp) renderDPITab() {
	slotLabels := []string{"档位 1", "档位 2", "档位 3", "档位 4", "档位 5"}

	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Surface)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Padding(12, 28, 24, 28), s.Gap(18), s.Align(s.Stretch)).Children(func() {
			// Left Column: Current DPI + 5 Stages
			ui.Column().Style(s.Grow(1), s.Gap(14)).Children(func() {
				ui.Row().Style(stCard, s.Width(s.Fill), s.Padding(22, 20), s.Align(s.Center)).Children(func() {
					ui.Column().Style(s.Gap(6), s.Grow(1)).Children(func() {
						ui.Text("当前实时 DPI · HERO 25K 传感器").Style(stSmallMuted)
						ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
							ui.Textf("%d DPI", a.currentDPI).Style(s.FontSize(32), s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent))
							ui.Badge(func() string {
								sl := a.activeSlot.Get()
								if sl >= 0 {
									return fmt.Sprintf("第 %d 档", sl+1)
								}
								return "自定义"
							})
						})
					})
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Text("独立 X / Y 轴").Style(stMuted)
						ui.Switch(a.independentXY, "").Label("独立 X/Y 轴 DPI")
					})
				})

				ui.Column().Style(stCard, s.Width(s.Fill), s.Grow(1), s.Gap(14)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Icon(icSliders).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.Accent))
						ui.Text("5 档 DPI（100 – 25,600，步进 50）").Style(stSectionTitle)
					})
					ui.Divider()

					for i := 0; i < dpiSlots; i++ {
						idx := i
						isActive := func() bool { return a.activeSlot.Get() == idx }
						isDisabled := func() bool { return !a.slotEnabled[idx].Get() }

						ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
								ui.Switch(a.slotEnabled[idx], "").Label(fmt.Sprintf("启用档位 %d", idx+1))
								ui.Text(fmt.Sprintf("档位 %d", idx+1)).Style(
									s.Width(48), s.FontSize(13), s.FontWeight(s.Medium),
									s.When(isActive, s.TextColor(s.Palette.Accent)),
								)
								ui.StepSlider(a.slotDPI[idx], 100, 25600, 50).
									Label(fmt.Sprintf("档位 %d DPI", idx+1)).
									Disabled(isDisabled).
									Style(s.Grow(1))
								ni := ui.NumberInput(a.slotDPI[idx], 100, 25600, 50).
									Label(fmt.Sprintf("档位 %d DPI 数值", idx+1)).
									Disabled(isDisabled)
								ni.Input().Style(s.Width(68))

								ui.Button(func() string {
									if isDisabled() {
										return "关闭"
									}
									if isActive() {
										return "● 当前"
									}
									return "切换"
								}).Disabled(func() bool {
									return isDisabled() || isActive() || !a.connected.Get()
								}).Style(s.Width(72)).OnClick(func() {
									a.switchSlotAsync(idx)
								})
							})

							ui.Show(func() bool {
								return a.independentXY.Get() && a.slotEnabled[idx].Get()
							}, func() {
								ui.Row().Style(s.Width(s.Fill), s.Padding(0, 0, 0, 54), s.Gap(10), s.Align(s.Center)).Children(func() {
									ui.Text("Y 轴").Style(s.Width(48), stSmallMuted)
									ui.StepSlider(a.slotDPIY[idx], 100, 25600, 50).
										Label(fmt.Sprintf("档位 %d Y 轴 DPI", idx+1)).
										Style(s.Grow(1))
									niY := ui.NumberInput(a.slotDPIY[idx], 100, 25600, 50).
										Label(fmt.Sprintf("档位 %d Y 轴 DPI 数值", idx+1))
									niY.Input().Style(s.Width(68))
									ui.Box().Style(s.Width(72))
								})
							})
						})

						ui.Watch(a.slotDPI[idx].Get, func(float64, float64) { a.dirty.Set(true) })
						ui.Watch(a.slotDPIY[idx].Get, func(float64, float64) { a.dirty.Set(true) })
						ui.Watch(a.slotEnabled[idx].Get, func(bool, bool) { a.dirty.Set(true) })
					}
				})
			})

			// Right Column: Report Rate & Slot Behavior
			ui.Column().Style(s.Width(316), s.Gap(14)).Children(func() {
				ui.Column().Style(stCard, s.Width(s.Fill), s.Gap(12)).Children(func() {
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Icon(icZap).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.Accent))
						ui.Text("回报率").Style(stSectionTitle)
					})
					ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
						ui.Text("USB-C 有线").Style(stSmallMuted)
						ui.Segmented(a.wiredRate, "125", "250", "500", "1000 Hz").FillEqually().Label("有线回报率")
					})
					ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
						ui.Text("LIGHTSPEED 无线").Style(stSmallMuted)
						ui.Segmented(a.wirelessRate, "125", "250", "500", "1000 Hz").FillEqually().Label("无线回报率")
					})
					ui.Text("1000 Hz (1 ms) 适合游戏；250–500 Hz 可显著延长无线续航。").Style(stSmallMuted)
					ui.Watch(a.wiredRate.Get, func(int, int) { a.dirty.Set(true) })
					ui.Watch(a.wirelessRate.Get, func(int, int) { a.dirty.Set(true) })
				})

				ui.Column().Style(stCard, s.Width(s.Fill), s.Grow(1), s.Gap(12)).Children(func() {
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Icon(icGauge).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.Accent))
						ui.Text("档位行为").Style(stSectionTitle)
					})
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
						ui.Text("默认档位").Style(s.Grow(1), s.FontSize(13))
						ui.Select(a.defaultSlot, slotLabels).Label("默认档位").Style(s.Width(120))
					})
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
						ui.Text("DPI 狙击档位").Style(s.Grow(1), s.FontSize(13))
						ui.Select(a.shiftSlot, slotLabels).Label("狙击档位").Style(s.Width(120))
					})
					ui.Watch(a.defaultSlot.Get, func(string, string) { a.dirty.Set(true) })
					ui.Watch(a.shiftSlot.Get, func(string, string) { a.dirty.Set(true) })
					ui.Spacer()
					ui.Divider()
					ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
						a.renderSaveButton(false)
					})
				})
			})
		})
	})
}

// ---------------------------------------------------------------------------
// Tab 3: Power, Sleep Timers, Color Edition, Dark Mode & App Settings
// ---------------------------------------------------------------------------

func (a *g304xApp) renderPowerTab() {
	psLabels := make([]string, len(powerSaveOptions))
	for i, o := range powerSaveOptions {
		psLabels[i] = o.Label
	}
	dsLabels := make([]string, len(deepSleepOptions))
	for i, o := range deepSleepOptions {
		dsLabels[i] = o.Label
	}

	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Surface)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Padding(12, 28, 24, 28), s.Gap(18), s.Align(s.Stretch)).Children(func() {
			// Left Column: Battery (Unified Green Charging UI) + Sleep Timers + Specs
			ui.Column().Style(s.Grow(1), s.Gap(14)).Children(func() {
				ui.Column().Style(stCard, s.Width(s.Fill), s.Gap(12)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Show(a.isChargingOrFull, func() {
							ui.Icon(icBatteryChg).Style(s.Width(16), s.Height(16), s.TextColor(colorChargeGreen))
						}, func() {
							ui.Icon(icBattery).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.Accent))
						})
						ui.Text("电池与续航").Style(stSectionTitle)
						ui.Spacer()
						a.renderBatteryPill(true)
					})
					ui.Meter(func() float64 {
						p := a.batteryPct.Get()
						if p < 0 {
							return 0
						}
						return p
					}, 0, 100, &ui.MeterLevels{
						Warning:     25,
						Critical:    15,
						NormalColor: colorChargeGreen,
					}).Label("电池电量").Style(s.Width(s.Fill), s.Height(10))
					ui.Text(func() string {
						p := a.batteryPct.Get()
						if p < 0 {
							return "等待读取电池数据..."
						}
						estHrs := p * 106.0 / 100.0
						return fmt.Sprintf("290 mAh 内置锂电池 · 1000 Hz 满电约 106 小时，预计剩余约 %.0f 小时", estHrs)
					}).Style(stSmallMuted)
				})

				ui.Column().Style(stCard, s.Width(s.Fill), s.Gap(12)).Children(func() {
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Icon(icMoon).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.Accent))
						ui.Text("休眠与节能").Style(stSectionTitle)
					})
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
						ui.Text("浅度节能").Style(s.Grow(1), s.FontSize(13))
						ui.Select(a.powerSaveStr, psLabels).Label("浅度节能").Style(s.Width(148))
					})
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
						ui.Text("深度休眠").Style(s.Grow(1), s.FontSize(13))
						ui.Select(a.deepSleepStr, dsLabels).Label("深度休眠").Style(s.Width(148))
					})
					ui.Watch(a.powerSaveStr.Get, func(string, string) { a.dirty.Set(true) })
					ui.Watch(a.deepSleepStr.Get, func(string, string) { a.dirty.Set(true) })
					ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
						a.renderSaveButton(false)
					})
				})

				ui.Column().Style(stCard, s.Width(s.Fill), s.Grow(1), s.Gap(8)).Children(func() {
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Icon(icCpu).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.Accent))
						ui.Text("硬件规格").Style(stSectionTitle)
					})
					specRow("型号", func() string {
						ed := getMouseColorEdition(a.mouseColor.Get())
						return fmt.Sprintf("G304 X LIGHTSPEED · %s (%s)", ed.Name, ed.PartNumber)
					})
					specRow("序列号", func() string {
						sn := a.serialText.Get()
						uid := a.unitIDText.Get()
						if uid != "" && uid != "--" {
							return fmt.Sprintf("%s  (Unit ID: %s)", sn, uid)
						}
						return sn
					})
					specRow("连接", func() string { return a.connectionText.Get() })
					specRow("传感器", func() string { return "HERO 25K · 100–25,600 DPI · >400 IPS · >40G" })
					specRow("机身", func() string { return "116.6 × 62.1 × 38.2 mm · 57 克 · PTFE 脚垫" })
					specRow("固件", func() string {
						fw := a.firmwareText.Get()
						if bl := a.bootloaderText.Get(); bl != "" {
							return fmt.Sprintf("%s · 引导 %s · HID++ 4.2", fw, bl)
						}
						return fw + " · HID++ 4.2"
					})
				})
			})

			// Right Column: 5-Color Picker + Theme + App Settings
			ui.Column().Style(s.Width(336), s.Gap(14)).Children(func() {
				ui.Column().Style(stCard, s.Width(s.Fill), s.Gap(10)).Children(func() {
					ui.Text("机身配色").Style(stSectionTitle)
					ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
						for _, ed := range MouseColors {
							edition := ed
							isSel := func() bool { return a.mouseColor.Get() == edition.ID }
							ui.Row().
								Style(stActionRow, s.When(isSel, stActionRowActive)).
								OnClick(func() { a.mouseColor.Set(edition.ID) }).
								Children(func() {
									ui.Box().Style(
										s.Width(18), s.Height(18), s.Radius(999),
										s.Background(s.Hex(edition.Hex)),
										s.BorderWidth(1), s.BorderColor(s.RGBA(0, 0, 0, 0.22)),
									)
									ui.Text(edition.Name).Style(s.FontSize(13), s.FontWeight(s.Medium), s.Grow(1))
									ui.Text(edition.PartNumber).Style(stSmallMuted)
									ui.Show(isSel, func() {
										ui.Icon(icCheck).Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.Accent))
									})
								})
						}
					})
				})

				ui.Column().Style(stCard, s.Width(s.Fill), s.Grow(1), s.Gap(12)).Children(func() {
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Icon(icSettings).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.Accent))
						ui.Text("外观与客户端").Style(stSectionTitle)
					})
					ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
						ui.Text("主题外观").Style(stSmallMuted)
						ui.Segmented(a.themeSeg, "跟随系统", "浅色", "深色").FillEqually().Label("主题外观")
					})
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
						ui.Text("开机自启（静默到托盘）").Style(s.Grow(1), s.FontSize(13))
						ui.Switch(a.autostart, "").Label("开机自启")
					})
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
						ui.Text("低电量提醒 (<15%)").Style(s.Grow(1), s.FontSize(13))
						ui.Switch(a.lowBattWarn, "").Label("低电量提醒")
					})
					ui.Spacer()
					ui.Divider()
					ui.Button("").Label("恢复出厂配置").Style(s.Width(s.Fill)).OnClick(a.loadFactoryAsync).Children(func() {
						ui.Icon(icRotateCcw).Style(s.Width(14), s.Height(14))
						ui.Text("恢复鼠标出厂配置")
					})
				})
			})
		})
	})
}

func specRow(label string, value func() string) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
		ui.Text(label).Style(s.Width(64), stSmallMuted)
		ui.Text(value).Style(s.Grow(1), s.FontSize(12))
	})
}

// ---------------------------------------------------------------------------
// Entry Point for MyGo Desktop Window + System Tray
// ---------------------------------------------------------------------------

func runGUI(startInTray bool) {
	a := newG304XApp()
	mygo.App.SetName("G304 X 控制台")

	mygo.App.WhenReady(func() {
		tray, err := mygo.NewTray(mygo.TrayOptions{
			Icon:    getTrayIconBytes(),
			ToolTip: "G304 X · 正在连接...",
		})
		if err == nil {
			a.tray = tray
		}

		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:     "G304 X 控制台 · LIGHTSPEED",
			Width:     1040,
			Height:    680,
			MinWidth:  860,
			MinHeight: 580,
			Hidden:    startInTray,
			Content:   ui.View(a.view),
		})

		a.win.OnClose(func(e *mygo.CloseEvent) {
			if !e.Quitting && a.tray != nil {
				e.PreventDefault()
				a.win.Hide()
			}
		})

		if a.tray != nil {
			showWin := func() {
				a.win.Show()
				a.win.Focus()
			}
			menu := mygo.NewMenu([]*mygo.MenuItem{
				{Label: "显示主界面", Click: func(*mygo.MenuItem, *mygo.Window) { showWin() }},
				{Label: "刷新状态", Click: func(*mygo.MenuItem, *mygo.Window) { a.refreshFullAsync(false) }},
				mygo.Separator(),
				{Label: "退出", Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }},
			})
			a.tray.OnClick(func() {
				if a.win.IsVisible() {
					a.win.Focus()
				} else {
					showWin()
				}
			})
			a.tray.OnRightClick(func() {
				a.tray.SetMenu(menu)
				defer a.tray.SetMenu(nil)
				a.tray.PopUpMenu()
			})
		}

		mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
			StopKeyRecorderHook()
			close(a.stopCh)
			if a.tray != nil {
				a.tray.Destroy()
			}
			a.mu.Lock()
			if a.dev != nil {
				a.dev.Close()
				a.dev = nil
			}
			a.mu.Unlock()
		})

		a.refreshFullAsync(false)
		a.startPoller()
	})

	_ = mygo.App.Run()
}
