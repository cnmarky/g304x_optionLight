# G304X OptionLight

专为 **Logitech G304 X LIGHTSPEED** 打造的轻量级原生 Windows 客户端，基于 [MyGo](https://github.com/egoist/mygo) GPU 原生 UI 框架开发，直接通过 **HID++ 4.2** 协议与鼠标硬件通信，**无需安装臃肿的 Logitech G HUB**。

> 项目主页：https://cnmarky.github.io/g304x_optionLight/ · 参考了 [OpenLogi](https://github.com/AprilNEA/OpenLogi) 的可视化按键引导线交互与 [g304ctl](https://github.com/account-2678/g304ctl) 的板载协议思路，全面适配 G304 X LIGHTSPEED 新一代硬件协议。

![G304X OptionLight 深色模式主界面](docs/assets/screenshot-dark.png)

---

## 核心特性

### 1. 可视化按键映射 & 硬件板载宏
- **全幅自适应鼠标画布**：居中展示高清透明 G304 X 俯视图，4 条抗锯齿引导线精准指向可自定义物理按键（**前进键、后退键、中键、DPI 键**），点击卡片或鼠标定位圆点即可弹出配置抽屉，点击屏幕任意空白处自动收起。
- **内置常用快捷键 & 媒体控制**：一键绑定 `Ctrl+C` / `Ctrl+V` / `Ctrl+Z` / `Alt+Tab` / `Win+D` / `回车` / `Esc` / `删除` / `空格`、播放/暂停、上下曲、音量加减、静音、DPI 循环/加/减/狙击、配置循环、G-Shift 或禁用。
- **连续按键序列录制（板载硬件宏）**：
  - 独立模态录制弹窗，支持单键、组合键（如 `Ctrl+Shift+S`）以及 **多按键连续序列**（如 `1 2 3 4 5 6 Enter`，最多 24 步），完整兼容主键盘与右侧数字小键盘。
  - 录制期间自动拦截 `Enter`、`Esc`、`Tab`、`Space` 等功能键，避免误触界面操作。
  - 单键/组合键编码为 4 字节 HID++ 快捷键；2 步及以上序列自动编码为原生 **HID++ `0x8100` `macroFormatId = 1` 板载宏字节码** 写入独立宏扇区（`0x0006–0x000B`），断电或更换电脑依然直接生效。

### 2. DPI、传感器与回报率
- **5 档板载 DPI（HERO 25K）**：支持 **100 – 25,600 DPI（步进 50）**，每档独立开关、滑块与精确数值输入，支持一键即时切换档位，按鼠标实体 DPI 键实时同步。
- **独立 X / Y 轴 DPI**：支持开启 X/Y 轴独立灵敏度调节。
- **有线 / 无线独立回报率**：支持 `125 / 250 / 500 / 1000 Hz` 独立配置，并可指定开机默认档位与 DPI 狙击目标档位。

### 3. 电量监控、休眠与 5 色动态主题
- **双模无缝识别**：同时支持 **USB-C 有线直连 (`PID 0xC0A7`)** 与 **LIGHTSPEED 无线接收器 (`PID 0xC547`)**，自动识别并显示对应图标；插拔数据线或鼠标休眠唤醒自动重连。
- **实时电量 & 续航估算**：基于 `0x1004 UnifiedBattery v5` 读取精确百分比与充电状态，充电/满电采用统一绿色视觉提示，结合官方 `290 mAh / 106h` 规格估算剩余续航，低电量（<15% 且未充电）自动提醒。
- **板载休眠计时器**：自定义浅度节能与深度休眠时间，写入板载内存。
- **5 种官方配色 & 动态主题色联动**：内置 G304 X 全系 5 种配色透明图与官方部件号，切换配色时整套 UI 强调色自动跟随联动，且完整支持 **跟随系统 / 浅色 / 深色（Dark Mode）**：
  - 黑色 (`910-007667`) · 白色 (`910-007688`) · 紫色 (`910-007690`, `#b9ace3`) · 薄荷绿 (`910-007691`, `#59d3dc`) · 粉色 (`910-007689`, `#ebaaa9`)
- **系统托盘 & 开机自启**：关闭窗口自动最小化到系统托盘持续监控电量，支持一键开启开机静默自启（`--tray`）。

---

## 为什么旧版 `g304ctl` 不适用 G304 X？

| 协议能力 | 旧版 G304 (`g304ctl`) | 新版 G304 X LIGHTSPEED (`G304X OptionLight`) |
| --- | --- | --- |
| 电量协议 | `0x1000` BatteryStatus | `0x1004` **UnifiedBattery v5**（精确百分比 + 充电状态） |
| DPI 协议 | `0x2201` AdjustableDPI (200–12000) | `0x2202` **ExtendedAdjustableDPI** (100–25600 步进 50) |
| 回报率协议 | 无独立扩展 | `0x8061` **ExtendedAdjustableReportRate** (125–1000 Hz) |
| 板载配置格式 | `profileFormatId = 1/4`（每档 2 字节） | `profileFormatId = 7`（每档 5 字节 X/Y/LOD，按键 `0x30..0x47`，休眠 `0x2C..0x2F`） |
| 板载宏 | 不支持 | `macroFormatId = 1`（扇区 `0x0006–0x000B`，每指令 3 字节 + CRC-CCITT） |
| 连接方式 | 仅接收器 | **USB-C 有线 (`0xC0A7`) + LIGHTSPEED 无线 (`0xC547`)** |

---

## 使用方式

### 图形界面（推荐）
从 [Releases](https://github.com/cnmarky/g304x_optionLight/releases) 下载最新 `G304X_optionLight.exe`，双击直接运行即可，无需安装任何运行库或 G HUB。

- 关闭窗口默认最小化到系统托盘，右键托盘图标可刷新状态或彻底退出。
- 修改任意按键、DPI、回报率或休眠设置后，点击「写入板载」即可持久化到鼠标硬件内存并回读校验。

### 命令行（CLI）

```powershell
.\G304X_optionLight.exe                          # 启动图形界面
.\G304X_optionLight.exe --tray                   # 静默启动到系统托盘
.\G304X_optionLight.exe status                   # 查看设备状态、电量、DPI、回报率与按键映射
.\G304X_optionLight.exe dpi 800 1200 1600 2400 3200
.\G304X_optionLight.exe slot 3                   # 立即切换到第 3 档 DPI
.\G304X_optionLight.exe rate 1000 1000           # 设置有线/无线回报率 (125/250/500/1000)
.\G304X_optionLight.exe button 4 ctrl+c          # 将后退键绑定为 Ctrl+C
.\G304X_optionLight.exe button 5 ctrl+v          # 将前进键绑定为 Ctrl+V
.\G304X_optionLight.exe autostart on|off|status  # 管理开机自启
.\G304X_optionLight.exe diag                     # 打印 HID++ 功能表与扇区 CRC 诊断信息
```

---

## 从源码编译

需要 Go 1.27+（Windows 64 位）以及 [MyGo](https://github.com/egoist/mygo) 框架（默认在 `go.mod` 中配置了本地 `replace` 指向 `mygo`，如使用远端模块请按需调整 `go.mod`）：

```powershell
go test -v ./...
go build -ldflags="-s -w -H windowsgui" -o G304X_optionLight.exe .
```

## 项目结构

```text
├── main.go              # 入口与 CLI 子命令
├── gui.go               # MyGo 原生界面、OpenLogi 引导线画布、录制弹窗与系统托盘
├── hidpp.go             # G304 X HID++ 4.2 协议与板载 Format 7 读写校验
├── winhid.go            # Win32 SetupDi / HID 枚举与异步重叠读写
├── buttons.go           # 按键映射编解码与完整 USB HID 键码表（含小键盘）
├── macro.go             # HID++ 0x8100 macroFormatId=1 多按键板载宏编解码
├── shortcut_bridge.go   # MyGo KeyEvent 到 USB HID 键码桥接
├── icons.go             # 5 色 WebP 资源嵌入、主题配色方案与 Lucide SVG 图标
├── autostart.go         # Windows HKCU Run 开机自启管理
├── prefs.go             # 本地用户偏好持久化（配色 / 主题 / 低电提醒）
├── crc.go               # CRC-16/CCITT-FALSE 校验
├── hidpp_test.go        # 协议、Format 7 与板载宏单元测试
├── assets/              # 5 种官方配色裁剪超采样透明 WebP 与托盘图标
└── resources/           # 应用图标 PNG / 多尺寸 ICO
```

## 致谢与协议参考

- [MyGo](https://github.com/egoist/mygo) — 纯 Go GPU 渲染原生桌面 UI 框架
- [Lucide](https://lucide.dev) — 开源矢量图标集
- [libratbag](https://github.com/libratbag/libratbag) / [Solaar](https://github.com/pwr-Solaar/Solaar) / [OpenLogi](https://github.com/AprilNEA/OpenLogi) / [g304ctl](https://github.com/account-2678/g304ctl) — HID++ 2.0/4.2 协议与交互参考
