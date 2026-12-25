package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"
)

const appVersion = "1.0.2"

var (
	procAttachConsole = modKernel32.NewProc("AttachConsole")
)

// attachParentConsole lets a -H windowsgui binary print cleanly when invoked from PowerShell/cmd,
// while still showing zero console flash when double-clicked in Explorer.
func attachParentConsole() {
	r, _, _ := procAttachConsole.Call(^uintptr(0)) // ATTACH_PARENT_PROCESS = -1
	if r != 0 {
		if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
			os.Stdout = f
			os.Stderr = f
		}
	}
}

func printHelp() {
	fmt.Printf(`g304xctl v%s — 罗技 G304 X LIGHTSPEED 轻量客户端（GUI + CLI）

用法：
  g304xctl                          打开图形界面（同双击）
  g304xctl --tray                   静默启动到系统托盘
  g304xctl status                   查看设备状态、电量、DPI 档位、回报率与 6 个按键映射
  g304xctl dpi <d1> [d2..d5]        设置 1–5 档 DPI 并写入板载内存（0 表示关闭该档）
  g304xctl slot <1-5>               立即切换当前 DPI 到第 N 档
  g304xctl rate <125|250|500|1000> [wireless_hz]
                                    设置有线（及无线）回报率并写入板载内存
  g304xctl button <1-6> <action>    自定义第 1–6 号按键并写入板载内存
                                    动作示例：left/right/middle/back/forward/dpicycle/dpiup/
                                              dpidown/dpishift/disable/play/next/prev/volup/
                                              voldown/mute/ctrl+c/alt+tab/win+d/f5
  g304xctl autostart on|off|status  开启 / 关闭 / 查看开机自启（静默到托盘）
  g304xctl diag                     输出 HID++ 功能表与扇区诊断信息
  g304xctl version / help           版本与帮助
`, appVersion)
}

func cmdStatus() int {
	dev, err := OpenG304X()
	if err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		return 1
	}
	defer dev.Close()

	st, err := dev.ReadStatus()
	if err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		return 1
	}

	battStr := "未知"
	if st.BatteryPercent >= 0 {
		bars := st.BatteryPercent / 10
		if bars > 10 {
			bars = 10
		}
		bar := strings.Repeat("#", bars) + strings.Repeat("-", 10-bars)
		chg := ""
		switch st.ChargingState {
		case 1, 2:
			chg = " (充电中)"
		case 3:
			chg = " (已充满)"
		}
		battStr = fmt.Sprintf("%d%%  [%s]%s", st.BatteryPercent, bar, chg)
	}

	slotStr := ""
	if st.ActiveSlot >= 0 {
		slotStr = fmt.Sprintf("  (第 %d 档)", st.ActiveSlot+1)
	}
	modeStr := "未知"
	if st.OnboardMode == 1 {
		modeStr = "板载模式 (已启用)"
	} else if st.OnboardMode == 2 {
		modeStr = "软件模式 (G HUB)"
	}

	fmt.Printf("设备      : %s  (%s)\n", st.Name, st.Connection)
	if st.SerialNumber != "" {
		fmt.Printf("序列号    : %s  (Unit ID: %s)\n", st.SerialNumber, st.UnitID)
	}
	fmt.Printf("固件版本  : %s  (HID++ %s)\n", st.Firmware, st.ProtocolVer)
	fmt.Printf("电量      : %s\n", battStr)
	fmt.Printf("当前 DPI  : %d%s\n", st.DPICurrent, slotStr)
	fmt.Printf("DPI 范围  : %d–%d，步进 %d\n", st.DPIRange.Min, st.DPIRange.Max, st.DPIRange.Step)
	fmt.Printf("回报率    : 当前 %d Hz (有线 %d Hz / 无线 %d Hz)\n",
		st.CurrentRateHz, RateIndexToHz(st.Profile.WiredRateIdx), RateIndexToHz(st.Profile.WirelessRateIdx))
	fmt.Printf("板载模式  : %s\n", modeStr)

	if st.ProfileOK {
		fmt.Println("DPI 档位  :")
		for i, v := range st.Profile.Slots {
			mark := ""
			if i == st.ActiveSlot {
				mark = "  <- 当前"
			}
			if v == 0 {
				fmt.Printf("    %d. (已关闭)\n", i+1)
			} else {
				fmt.Printf("    %d. %d%s\n", i+1, v, mark)
			}
		}
		fmt.Println("功能键映射:")
		for i := 0; i < ButtonSlotCount; i++ {
			fmt.Printf("    %d. %-10s -> %s\n", i+1, ButtonNames[i], FormatButtonAction(st.Profile.Buttons[i]))
		}
	}
	return 0
}

func cmdDPI(args []string) int {
	if len(args) == 0 || len(args) > dpiSlots {
		fmt.Fprintln(os.Stderr, "用法: g304xctl dpi <d1> [d2] [d3] [d4] [d5]  (0 表示关闭该档)")
		return 1
	}
	var slots [dpiSlots]uint16
	for i, a := range args {
		v, err := strconv.Atoi(a)
		if err != nil || v < 0 || v > 25600 {
			fmt.Fprintf(os.Stderr, "无效的 DPI 值: %s\n", a)
			return 1
		}
		slots[i] = uint16(v)
	}
	dev, err := OpenG304X()
	if err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		return 1
	}
	defer dev.Close()

	st, err := dev.ReadStatus()
	if err != nil || !st.ProfileOK {
		fmt.Fprintln(os.Stderr, "读取现有配置失败:", err)
		return 1
	}
	cfg := st.Profile
	cfg.Slots = slots
	if err := dev.WriteProfile(cfg, st.ActiveSlot); err != nil {
		fmt.Fprintln(os.Stderr, "写入失败:", err)
		return 1
	}
	fmt.Println("已写入 DPI 档位并通过回读校验 ✓")
	return 0
}

func cmdSlot(args []string) int {
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "用法: g304xctl slot <1-5>")
		return 1
	}
	n, err := strconv.Atoi(args[0])
	if err != nil || n < 1 || n > dpiSlots {
		fmt.Fprintln(os.Stderr, "档位必须在 1–5 之间")
		return 1
	}
	dev, err := OpenG304X()
	if err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		return 1
	}
	defer dev.Close()

	dpi, err := dev.SetActiveSlot(n - 1)
	if err != nil {
		fmt.Fprintln(os.Stderr, "切换失败:", err)
		return 1
	}
	fmt.Printf("已切换到第 %d 档 (%d DPI) ✓\n", n, dpi)
	return 0
}

func cmdRate(args []string) int {
	if len(args) < 1 || len(args) > 2 {
		fmt.Fprintln(os.Stderr, "用法: g304xctl rate <125|250|500|1000> [wireless_hz]")
		return 1
	}
	hz1, err := strconv.Atoi(args[0])
	idx1, ok1 := HzToRateIndex(hz1)
	if err != nil || !ok1 {
		fmt.Fprintln(os.Stderr, "回报率仅支持 125 / 250 / 500 / 1000")
		return 1
	}
	idx2 := idx1
	if len(args) == 2 {
		hz2, err := strconv.Atoi(args[1])
		i2, ok2 := HzToRateIndex(hz2)
		if err != nil || !ok2 {
			fmt.Fprintln(os.Stderr, "无线回报率仅支持 125 / 250 / 500 / 1000")
			return 1
		}
		idx2 = i2
	}

	dev, err := OpenG304X()
	if err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		return 1
	}
	defer dev.Close()

	st, err := dev.ReadStatus()
	if err != nil || !st.ProfileOK {
		fmt.Fprintln(os.Stderr, "读取现有配置失败:", err)
		return 1
	}
	cfg := st.Profile
	cfg.WiredRateIdx = idx1
	cfg.WirelessRateIdx = idx2
	if err := dev.WriteProfile(cfg, st.ActiveSlot); err != nil {
		fmt.Fprintln(os.Stderr, "写入失败:", err)
		return 1
	}
	fmt.Printf("已设置回报率（有线 %d Hz / 无线 %d Hz）并校验通过 ✓\n", RateIndexToHz(idx1), RateIndexToHz(idx2))
	return 0
}

func cmdButton(args []string) int {
	if len(args) != 2 {
		fmt.Fprintln(os.Stderr, "用法: g304xctl button <1-6> <action>")
		return 1
	}
	n, err := strconv.Atoi(args[0])
	if err != nil || n < 1 || n > ButtonSlotCount {
		fmt.Fprintln(os.Stderr, "按键编号必须在 1–6 之间")
		return 1
	}
	act, err := ParseButtonCLI(args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		return 1
	}

	dev, err := OpenG304X()
	if err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		return 1
	}
	defer dev.Close()

	st, err := dev.ReadStatus()
	if err != nil || !st.ProfileOK {
		fmt.Fprintln(os.Stderr, "读取现有配置失败:", err)
		return 1
	}
	cfg := st.Profile
	cfg.Buttons[n-1] = act
	if err := dev.WriteProfile(cfg, st.ActiveSlot); err != nil {
		fmt.Fprintln(os.Stderr, "写入失败:", err)
		return 1
	}
	fmt.Printf("已将「%s」绑定为「%s」并校验通过 ✓\n", ButtonNames[n-1], FormatButtonAction(act))
	return 0
}

func cmdDiag() int {
	dev, err := OpenG304X()
	if err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		return 1
	}
	defer dev.Close()
	fmt.Print(dev.Diagnostics())
	return 0
}

func cmdAutostart(args []string) int {
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "用法: g304xctl autostart on|off|status")
		return 1
	}
	switch strings.ToLower(args[0]) {
	case "on":
		if err := SetAutostart(true); err != nil {
			fmt.Fprintln(os.Stderr, "错误:", err)
			return 1
		}
		fmt.Println("已开启开机自启（静默到托盘）")
	case "off":
		if err := SetAutostart(false); err != nil {
			fmt.Fprintln(os.Stderr, "错误:", err)
			return 1
		}
		fmt.Println("已关闭开机自启")
	case "status":
		if IsAutostartEnabled() {
			fmt.Println("开机自启: 已开启")
		} else {
			fmt.Println("开机自启: 未开启")
		}
	default:
		fmt.Fprintln(os.Stderr, "用法: g304xctl autostart on|off|status")
		return 1
	}
	return 0
}

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		runGUI(false)
		return
	}
	cmd := strings.ToLower(args[0])
	switch cmd {
	case "gui":
		runGUI(false)
		return
	case "--tray", "tray":
		runGUI(true)
		return
	}

	attachParentConsole()
	var code int
	switch cmd {
	case "status":
		code = cmdStatus()
	case "dpi":
		code = cmdDPI(args[1:])
	case "slot":
		code = cmdSlot(args[1:])
	case "rate":
		code = cmdRate(args[1:])
	case "button", "btn":
		code = cmdButton(args[1:])
	case "autostart":
		code = cmdAutostart(args[1:])
	case "diag":
		code = cmdDiag()
	case "version", "-v", "--version":
		fmt.Printf("g304xctl v%s\n", appVersion)
	case "help", "-h", "--help":
		printHelp()
	default:
		fmt.Fprintf(os.Stderr, "未知命令: %s\n\n", args[0])
		printHelp()
		code = 1
	}
	syscall.Exit(code)
}
