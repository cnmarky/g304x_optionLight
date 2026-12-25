package main

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	hidppSWID       byte = 0x0A
	hidppReportLong byte = 0x11

	// HID++ 2.0/4.2 Feature IDs
	featRoot          uint16 = 0x0000
	featFeatureSet    uint16 = 0x0001
	featDeviceFwVer   uint16 = 0x0003
	featDeviceName    uint16 = 0x0005
	featBatteryStatus uint16 = 0x1000
	featUnifiedBatt   uint16 = 0x1004
	featAdjDPI        uint16 = 0x2201
	featExtAdjDPI     uint16 = 0x2202
	featExtReportRate uint16 = 0x8061
	featOnboardProf   uint16 = 0x8100

	// OnboardProfiles (0x8100) function IDs (shifted << 4)
	obGetDesc        byte = 0x00
	obSetMode        byte = 0x10
	obGetMode        byte = 0x20
	obSetCurProfile  byte = 0x30
	obGetCurProfile  byte = 0x40
	obReadSector     byte = 0x50
	obWriteStart     byte = 0x60
	obWriteData      byte = 0x70
	obWriteEnd       byte = 0x80
	obGetCurDpiIndex byte = 0xB0
	obSetCurDpiIndex byte = 0xC0

	modeOnboard byte = 0x01
	dpiSlots         = 5

	// Profile Format 7 (G304 X LIGHTSPEED) byte offsets
	fmt7OffWiredRate    = 0x00
	fmt7OffWirelessRate = 0x01
	fmt7OffDefaultDPI   = 0x02
	fmt7OffShiftDPI     = 0x03
	fmt7OffDPISlots     = 0x04 // 5 slots * 5 bytes (X_le16, Y_le16, flags)
	fmt7DPISlotStride   = 5
	fmt7OffPowerSaveSec = 0x2C // u16 LE (default 60s)
	fmt7OffDeepSleepSec = 0x2E // u16 LE (default 300s)
	fmt7OffButtons      = 0x30 // 6 buttons * 4 bytes
)

var ReportRateHz = [4]int{125, 250, 500, 1000}

func RateIndexToHz(idx byte) int {
	if int(idx) < len(ReportRateHz) {
		return ReportRateHz[idx]
	}
	return 1000
}

func HzToRateIndex(hz int) (byte, bool) {
	for i, v := range ReportRateHz {
		if v == hz {
			return byte(i), true
		}
	}
	return 0, false
}

type FeatureEntry struct {
	ID      uint16
	Index   byte
	Version byte
	Type    byte
}

type DpiRange struct {
	Min  uint16
	Max  uint16
	Step uint16
}

func (r DpiRange) IsValid(dpi uint16) bool {
	if dpi < r.Min || dpi > r.Max {
		return false
	}
	if r.Step == 0 {
		return true
	}
	return dpi == r.Max || (dpi-r.Min)%r.Step == 0
}

type ProfileConfig struct {
	WiredRateIdx    byte
	WirelessRateIdx byte
	DefaultDPIIndex byte
	ShiftDPIIndex   byte
	Slots           [dpiSlots]uint16
	SlotsY          [dpiSlots]uint16
	PowerSaveSec    uint16
	DeepSleepSec    uint16
	Buttons         [ButtonSlotCount]ButtonAction
	Macros          [ButtonSlotCount][]MacroStep
}

type MouseStatus struct {
	Name            string
	Connection      string // e.g. "USB-C 有线" or "LIGHTSPEED 无线 (通道 1)"
	Firmware        string
	Bootloader      string
	SerialNumber    string
	UnitID          string
	ProtocolVer     string
	BatteryPercent  int  // -1 if unknown
	ChargingState   byte // 0=discharging, 1=charging, 2=slow, 3=full
	DPICurrent      uint16
	DPIRange        DpiRange
	CurrentRateHz   int
	OnboardMode     byte // 1=onboard, 2=host
	ActiveSlot      int  // 0..4, -1 if unknown
	ProfileFormatID byte
	SectorSize      int
	Profile         ProfileConfig
	ProfileOK       bool
	ProfileFromOOB  bool
}

type PollState struct {
	DPICurrent     uint16
	BatteryPercent int
	ChargingState  byte
	OnboardMode    byte
	ActiveSlot     int
	CurrentRateHz  int
}

type MouseDevice struct {
	mu          sync.Mutex
	dev         *HidDevice
	devIdx      byte
	name        string
	connection  string
	firmware    string
	bootloader  string
	serialNum   string
	unitID      string
	protoVer    string
	features    map[uint16]FeatureEntry
	featureList []FeatureEntry
}

var (
	errTimeout = errors.New("设备无响应（超时，鼠标可能正在休眠）")
)

type hidppProtoError struct {
	code byte
}

func (e hidppProtoError) Error() string {
	if e.code == 0x08 {
		return "设备忙/休眠 (HID++ 0x08)"
	}
	return fmt.Sprintf("HID++ 错误码 0x%02X", e.code)
}

func be16(hi, lo byte) uint16 {
	return uint16(hi)<<8 | uint16(lo)
}

func le16(lo, hi byte) uint16 {
	return uint16(lo) | uint16(hi)<<8
}

func transactRaw(dev *HidDevice, devIdx, featIdx, fnShifted byte, params []byte, timeoutMs uint32) ([16]byte, error) {
	var pkt [20]byte
	pkt[0] = hidppReportLong
	pkt[1] = devIdx
	pkt[2] = featIdx
	pkt[3] = (fnShifted & 0xF0) | (hidppSWID & 0x0F)
	n := len(params)
	if n > 16 {
		n = 16
	}
	copy(pkt[4:4+n], params[:n])

	if err := dev.Write(pkt[:], 1000); err != nil {
		return [16]byte{}, fmt.Errorf("USB 写入失败: %w", err)
	}

	deadline := time.Now().Add(time.Duration(timeoutMs) * time.Millisecond)
	var buf [64]byte
	readLen := dev.InputLen
	if readLen < 20 {
		readLen = 20
	}
	if readLen > len(buf) {
		readLen = len(buf)
	}

	for {
		remain := time.Until(deadline)
		if remain <= 0 {
			return [16]byte{}, errTimeout
		}
		ms := uint32(remain.Milliseconds())
		if ms == 0 {
			ms = 1
		}
		got, ok := dev.Read(buf[:readLen], ms)
		if !ok {
			return [16]byte{}, errTimeout
		}
		if got < 4 || buf[0] != hidppReportLong || buf[1] != devIdx {
			continue
		}
		// HID++ 2.0 error frame
		if (buf[2] == 0xFF || buf[2] == 0x8F) && buf[3] == featIdx && buf[4] == pkt[3] {
			return [16]byte{}, hidppProtoError{code: buf[5]}
		}
		if buf[2] == featIdx && buf[3] == pkt[3] {
			var out [16]byte
			avail := got - 4
			if avail > 16 {
				avail = 16
			}
			copy(out[:avail], buf[4:4+avail])
			return out, nil
		}
	}
}

func callRawRetry(dev *HidDevice, devIdx, featIdx, fnShifted byte, params []byte, timeoutMs uint32, retries int) ([16]byte, error) {
	for attempt := 0; ; attempt++ {
		res, err := transactRaw(dev, devIdx, featIdx, fnShifted, params, timeoutMs)
		if err == nil {
			return res, nil
		}
		if attempt >= retries {
			return [16]byte{}, err
		}
		if errors.Is(err, errTimeout) {
			time.Sleep(45 * time.Millisecond)
			continue
		}
		var pe hidppProtoError
		if errors.As(err, &pe) && pe.code == 0x08 {
			time.Sleep(80 * time.Millisecond)
			continue
		}
		return [16]byte{}, err
	}
}

// OpenG304X discovers and opens a connected Logitech G304 X LIGHTSPEED mouse
// (either wired via USB-C PID 0xC0A7 or wireless via LIGHTSPEED receiver PID 0xC547).
func OpenG304X() (*MouseDevice, error) {
	infos := EnumerateLogitechHID()
	if len(infos) == 0 {
		return nil, errors.New("未发现罗技 HID++ 设备，请检查 USB 线或 LIGHTSPEED 接收器")
	}

	// Prefer direct wired G304X (PID 0xC0A7 or non-receiver product) before receiver
	sort.SliceStable(infos, func(i, j int) bool {
		iDirect := infos[i].PID == 0xC0A7 || !strings.Contains(strings.ToLower(infos[i].Product), "receiver")
		jDirect := infos[j].PID == 0xC0A7 || !strings.Contains(strings.ToLower(infos[j].Product), "receiver")
		if iDirect != jDirect {
			return iDirect
		}
		return infos[i].PID < infos[j].PID
	})

	var lastErr error
	for _, info := range infos {
		hd, err := OpenHidDevice(info)
		if err != nil {
			lastErr = err
			continue
		}

		isReceiver := strings.Contains(strings.ToLower(info.Product), "receiver") || info.PID == 0xC547
		var indices []byte
		if isReceiver {
			indices = []byte{0x01, 0x02, 0x03, 0x04, 0x05, 0x06}
		} else {
			indices = []byte{0xFF}
		}

		for _, devIdx := range indices {
			// IRoot (0x00) func 1 (0x10) = ping / getProtocolVersion
			ping, err := callRawRetry(hd, devIdx, 0x00, 0x10, []byte{0x00, 0x00, 0xAA}, 350, 1)
			if err != nil {
				lastErr = err
				continue
			}

			// Discover IFeatureSet (0x0001)
			fsResp, err := callRawRetry(hd, devIdx, 0x00, 0x00, []byte{0x00, 0x01}, 500, 1)
			if err != nil || fsResp[0] == 0 {
				continue
			}
			fsIdx := fsResp[0]
			cntResp, err := callRawRetry(hd, devIdx, fsIdx, 0x00, nil, 500, 1)
			if err != nil {
				continue
			}
			count := int(cntResp[0])
			feats := make(map[uint16]FeatureEntry, count)
			list := make([]FeatureEntry, 0, count)
			for i := 1; i <= count; i++ {
				r, err := callRawRetry(hd, devIdx, fsIdx, 0x10, []byte{byte(i)}, 500, 1)
				if err != nil {
					continue
				}
				e := FeatureEntry{
					ID:      be16(r[0], r[1]),
					Index:   byte(i),
					Type:    r[2],
					Version: r[3],
				}
				feats[e.ID] = e
				list = append(list, e)
			}

			conn := "USB-C 有线直连"
			if isReceiver {
				conn = fmt.Sprintf("LIGHTSPEED 无线 (通道 %d)", devIdx)
			}

			md := &MouseDevice{
				dev:         hd,
				devIdx:      devIdx,
				connection:  conn,
				protoVer:    fmt.Sprintf("%d.%d", ping[0], ping[1]),
				features:    feats,
				featureList: list,
			}
			md.name = md.readDeviceNameLocked()
			if md.name == "" {
				md.name = info.Product
			}
			md.readDeviceInfoLocked()
			return md, nil
		}
		hd.Close()
	}

	if lastErr != nil {
		return nil, fmt.Errorf("未检测到在线的 G304 X 鼠标（若鼠标正在休眠，请移动一下鼠标）: %v", lastErr)
	}
	return nil, errors.New("未检测到在线的 G304 X 鼠标")
}

func (m *MouseDevice) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.dev != nil {
		m.dev.Close()
		m.dev = nil
	}
}

func (m *MouseDevice) callFeatLocked(featID uint16, fnShifted byte, params []byte, timeoutMs uint32, retries int) ([16]byte, error) {
	fe, ok := m.features[featID]
	if !ok {
		return [16]byte{}, fmt.Errorf("设备不支持功能 0x%04X", featID)
	}
	return callRawRetry(m.dev, m.devIdx, fe.Index, fnShifted, params, timeoutMs, retries)
}

func (m *MouseDevice) readDeviceNameLocked() string {
	r, err := m.callFeatLocked(featDeviceName, 0x00, nil, 600, 1)
	if err != nil {
		return ""
	}
	nameLen := int(r[0])
	if nameLen <= 0 || nameLen > 64 {
		return ""
	}
	var out []byte
	for len(out) < nameLen {
		chunk, err := m.callFeatLocked(featDeviceName, 0x10, []byte{byte(len(out))}, 600, 1)
		if err != nil {
			break
		}
		out = append(out, chunk[:]...)
	}
	if len(out) > nameLen {
		out = out[:nameLen]
	}
	return strings.TrimRight(string(out), "\x00 ")
}

func (m *MouseDevice) readDeviceInfoLocked() {
	r, err := m.callFeatLocked(featDeviceFwVer, 0x00, nil, 600, 1)
	if err != nil {
		return
	}
	ecount := int(r[0])
	// bytes 1..4 = 4-byte Unit ID
	if r[1]|r[2]|r[3]|r[4] != 0 {
		m.unitID = fmt.Sprintf("%02X%02X%02X%02X", r[1], r[2], r[3], r[4])
	}
	// Read firmware entities (0 = main app MPM, 1 = bootloader BL2)
	for i := 0; i < ecount; i++ {
		e, err := m.callFeatLocked(featDeviceFwVer, 0x10, []byte{byte(i)}, 600, 1)
		if err != nil {
			continue
		}
		prefix := strings.TrimRight(string(e[1:4]), "\x00 ")
		ver := fmt.Sprintf("%s %02X.%02X.%04X", prefix, e[4], e[5], be16(e[6], e[7]))
		if e[0] == 0 && m.firmware == "" {
			m.firmware = ver
		} else if e[0] == 1 && m.bootloader == "" {
			m.bootloader = ver
		}
	}
	// Function 2 (0x20) = getSerialNumber (12-byte ASCII, supported on 0x0003 v4+)
	if sn, err := m.callFeatLocked(featDeviceFwVer, 0x20, nil, 600, 1); err == nil {
		var clean []byte
		for _, b := range sn[:12] {
			if b >= 32 && b < 127 {
				clean = append(clean, b)
			}
		}
		m.serialNum = strings.TrimSpace(string(clean))
	}
}

func (m *MouseDevice) readBatteryLocked(timeoutMs uint32, retries int) (int, byte) {
	if _, ok := m.features[featUnifiedBatt]; ok {
		if r, err := m.callFeatLocked(featUnifiedBatt, 0x10, nil, timeoutMs, retries); err == nil {
			pct := int(r[0])
			if pct >= 0 && pct <= 100 {
				return pct, r[2]
			}
		}
	}
	if _, ok := m.features[featBatteryStatus]; ok {
		if r, err := m.callFeatLocked(featBatteryStatus, 0x00, nil, timeoutMs, retries); err == nil {
			pct := int(r[0])
			if pct >= 0 && pct <= 100 {
				var chg byte
				if r[2]&0x01 != 0 {
					chg = 1
				}
				return pct, chg
			}
		}
	}
	return -1, 0
}

func (m *MouseDevice) readCurrentDPILocked(timeoutMs uint32, retries int) (uint16, error) {
	if _, ok := m.features[featExtAdjDPI]; ok {
		r, err := m.callFeatLocked(featExtAdjDPI, 0x50, []byte{0x00}, timeoutMs, retries)
		if err != nil {
			return 0, err
		}
		return be16(r[1], r[2]), nil
	}
	if _, ok := m.features[featAdjDPI]; ok {
		r, err := m.callFeatLocked(featAdjDPI, 0x20, []byte{0x00}, timeoutMs, retries)
		if err != nil {
			return 0, err
		}
		return be16(r[1], r[2]), nil
	}
	return 0, errors.New("设备不支持 DPI 读取")
}

func parseExtDpiRange(p [16]byte) DpiRange {
	// G304 X (0x2202 fn 2): [sensorIdx, paramIdx, 0x00, minHi, minLo, 0xE0|stepHi, stepLo, maxHi, maxLo, ...]
	var minV uint16 = 0xFFFF
	var maxV uint16 = 0
	var step uint16 = 50
	for off := 3; off+1 < len(p); off += 2 {
		v := be16(p[off], p[off+1])
		if v == 0 {
			break
		}
		if v >= 0xE000 {
			s := v & 0x1FFF
			if s > 0 {
				step = s
			}
		} else {
			if v < minV {
				minV = v
			}
			if v > maxV {
				maxV = v
			}
		}
	}
	if minV == 0xFFFF || maxV == 0 {
		return DpiRange{Min: 100, Max: 25600, Step: 50}
	}
	return DpiRange{Min: minV, Max: maxV, Step: step}
}

func (m *MouseDevice) readDPIRangeLocked() DpiRange {
	if _, ok := m.features[featExtAdjDPI]; ok {
		if r, err := m.callFeatLocked(featExtAdjDPI, 0x20, []byte{0x00}, 1000, 2); err == nil {
			return parseExtDpiRange(r)
		}
	}
	return DpiRange{Min: 100, Max: 25600, Step: 50}
}

func (m *MouseDevice) readCurrentReportRateLocked(timeoutMs uint32, retries int) int {
	if _, ok := m.features[featExtReportRate]; ok {
		if r, err := m.callFeatLocked(featExtReportRate, 0x20, nil, timeoutMs, retries); err == nil {
			return RateIndexToHz(r[0])
		}
	}
	return 1000
}

func (m *MouseDevice) readSectorLocked(sectorID uint16, size int) ([]byte, error) {
	data := make([]byte, size)
	for off := 0; off < size; off += 16 {
		readOff := off
		if readOff+16 > size {
			readOff = size - 16
		}
		params := []byte{
			byte(sectorID >> 8), byte(sectorID),
			byte(readOff >> 8), byte(readOff),
		}
		r, err := m.callFeatLocked(featOnboardProf, obReadSector, params, 1200, 2)
		if err != nil {
			return nil, fmt.Errorf("读取扇区 0x%04X (off=%d) 失败: %w", sectorID, readOff, err)
		}
		copy(data[readOff:readOff+16], r[:])
	}
	return data, nil
}

func (m *MouseDevice) writeSectorLocked(sectorID uint16, data []byte, size int) error {
	start := []byte{
		byte(sectorID >> 8), byte(sectorID),
		0x00, 0x00,
		byte(size >> 8), byte(size),
	}
	if _, err := m.callFeatLocked(featOnboardProf, obWriteStart, start, 1500, 2); err != nil {
		return fmt.Errorf("写入扇区起始失败: %w", err)
	}
	for off := 0; off < size; off += 16 {
		var chunk [16]byte
		n := size - off
		if n > 16 {
			n = 16
		}
		copy(chunk[:n], data[off:off+n])
		if _, err := m.callFeatLocked(featOnboardProf, obWriteData, chunk[:], 1500, 2); err != nil {
			return fmt.Errorf("写入扇区数据失败 (off=%d): %w", off, err)
		}
	}
	if _, err := m.callFeatLocked(featOnboardProf, obWriteEnd, nil, 1500, 2); err != nil {
		return fmt.Errorf("提交扇区写入失败: %w", err)
	}
	return nil
}

func (m *MouseDevice) ensureDirectoryLocked(size int) error {
	if dir, err := m.readSectorLocked(0x0000, size); err == nil {
		if crcOK(dir, size) && dir[0] == 0x00 && dir[1] == 0x01 && dir[2] != 0 {
			return nil
		}
	}
	dir := make([]byte, size)
	for i := range dir {
		dir[i] = 0xFF
	}
	dir[0] = 0x00
	dir[1] = 0x01
	dir[2] = 0x01 // enabled
	dir[3] = 0xFF
	crc := crcCCITT(dir[:size-2])
	dir[size-2] = byte(crc >> 8)
	dir[size-1] = byte(crc)
	return m.writeSectorLocked(0x0000, dir, size)
}

// ParseProfileFormat7 decodes a 255-byte G304 X LIGHTSPEED onboard profile sector.
func ParseProfileFormat7(sector []byte) ProfileConfig {
	var cfg ProfileConfig
	if len(sector) < fmt7OffButtons+ButtonSlotCount*4 {
		return cfg
	}
	cfg.WiredRateIdx = sector[fmt7OffWiredRate]
	cfg.WirelessRateIdx = sector[fmt7OffWirelessRate]
	cfg.DefaultDPIIndex = sector[fmt7OffDefaultDPI]
	cfg.ShiftDPIIndex = sector[fmt7OffShiftDPI]
	for i := 0; i < dpiSlots; i++ {
		off := fmt7OffDPISlots + i*fmt7DPISlotStride
		cfg.Slots[i] = le16(sector[off], sector[off+1])
		cfg.SlotsY[i] = le16(sector[off+2], sector[off+3])
	}
	cfg.PowerSaveSec = le16(sector[fmt7OffPowerSaveSec], sector[fmt7OffPowerSaveSec+1])
	cfg.DeepSleepSec = le16(sector[fmt7OffDeepSleepSec], sector[fmt7OffDeepSleepSec+1])
	for i := 0; i < ButtonSlotCount; i++ {
		off := fmt7OffButtons + i*4
		copy(cfg.Buttons[i][:], sector[off:off+4])
	}
	return cfg
}

// PatchProfileFormat7 updates DPI slots, report rates, and button bindings in-place
// while preserving all other firmware bytes, and updates the CRC-CCITT footer.
func PatchProfileFormat7(sector []byte, size int, cfg ProfileConfig) error {
	if size < fmt7OffButtons+ButtonSlotCount*4+2 || len(sector) < size {
		return errors.New("配置扇区大小异常")
	}
	hasEnabled := false
	for _, d := range cfg.Slots {
		if d > 0 {
			hasEnabled = true
			break
		}
	}
	if !hasEnabled {
		return errors.New("至少需要启用一个 DPI 档位")
	}

	sector[fmt7OffWiredRate] = cfg.WiredRateIdx
	sector[fmt7OffWirelessRate] = cfg.WirelessRateIdx

	// Write 5 DPI slots (supports independent X/Y DPI; if SlotsY[i] == 0, mirrors X)
	for i := 0; i < dpiSlots; i++ {
		off := fmt7OffDPISlots + i*fmt7DPISlotStride
		vx := cfg.Slots[i]
		vy := cfg.SlotsY[i]
		if vx == 0 {
			vy = 0
		} else if vy == 0 {
			vy = vx
		}
		sector[off] = byte(vx)
		sector[off+1] = byte(vx >> 8)
		sector[off+2] = byte(vy)
		sector[off+3] = byte(vy >> 8)
		// preserve sector[off+4] (LOD/flags)
	}
	if cfg.PowerSaveSec > 0 {
		sector[fmt7OffPowerSaveSec] = byte(cfg.PowerSaveSec)
		sector[fmt7OffPowerSaveSec+1] = byte(cfg.PowerSaveSec >> 8)
	}
	if cfg.DeepSleepSec > 0 {
		sector[fmt7OffDeepSleepSec] = byte(cfg.DeepSleepSec)
		sector[fmt7OffDeepSleepSec+1] = byte(cfg.DeepSleepSec >> 8)
	}

	// Ensure default & shift DPI indices point to enabled slots
	defIdx := int(cfg.DefaultDPIIndex)
	if defIdx >= dpiSlots || cfg.Slots[defIdx] == 0 {
		for i := 0; i < dpiSlots; i++ {
			if cfg.Slots[i] > 0 {
				defIdx = i
				break
			}
		}
	}
	sector[fmt7OffDefaultDPI] = byte(defIdx)

	shiftIdx := int(cfg.ShiftDPIIndex)
	if shiftIdx >= dpiSlots || cfg.Slots[shiftIdx] == 0 {
		shiftIdx = defIdx
	}
	sector[fmt7OffShiftDPI] = byte(shiftIdx)

	// Write 6 button bindings
	for i := 0; i < ButtonSlotCount; i++ {
		off := fmt7OffButtons + i*4
		copy(sector[off:off+4], cfg.Buttons[i][:])
	}

	crc := crcCCITT(sector[:size-2])
	sector[size-2] = byte(crc >> 8)
	sector[size-1] = byte(crc)
	return nil
}

func (m *MouseDevice) readProfileSectorLocked(size int) ([]byte, bool, error) {
	if sec, err := m.readSectorLocked(0x0001, size); err == nil && crcOK(sec, size) {
		return sec, false, nil
	}
	oob, err := m.readSectorLocked(0x0101, size)
	if err != nil {
		return nil, false, err
	}
	if crcOK(oob, size) || (oob[size-2] == 0xFF && oob[size-1] == 0xFF) {
		return oob, true, nil
	}
	return nil, false, errors.New("用户配置与出厂配置 CRC 均无效")
}

func (m *MouseDevice) ReadStatus() (MouseStatus, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	st := MouseStatus{
		Name:           m.name,
		Connection:     m.connection,
		Firmware:       m.firmware,
		Bootloader:     m.bootloader,
		SerialNumber:   m.serialNum,
		UnitID:         m.unitID,
		ProtocolVer:    m.protoVer,
		BatteryPercent: -1,
		ActiveSlot:     -1,
	}

	st.BatteryPercent, st.ChargingState = m.readBatteryLocked(1000, 2)
	dpi, err := m.readCurrentDPILocked(1000, 2)
	if err != nil {
		return st, fmt.Errorf("读取当前 DPI 失败: %w", err)
	}
	st.DPICurrent = dpi
	st.DPIRange = m.readDPIRangeLocked()
	st.CurrentRateHz = m.readCurrentReportRateLocked(800, 1)

	if _, ok := m.features[featOnboardProf]; ok {
		if desc, err := m.callFeatLocked(featOnboardProf, obGetDesc, nil, 1000, 2); err == nil {
			st.ProfileFormatID = desc[1]
			st.SectorSize = int(be16(desc[7], desc[8]))
			if mode, err := m.callFeatLocked(featOnboardProf, obGetMode, nil, 800, 1); err == nil {
				st.OnboardMode = mode[0]
			}
			if idx, err := m.callFeatLocked(featOnboardProf, obGetCurDpiIndex, nil, 800, 1); err == nil {
				if int(idx[0]) < dpiSlots {
					st.ActiveSlot = int(idx[0])
				}
			}
			if st.SectorSize >= 64 && st.SectorSize <= 1024 {
				if sec, fromOOB, err := m.readProfileSectorLocked(st.SectorSize); err == nil {
					st.Profile = ParseProfileFormat7(sec)
					// Decode any onboard macro sectors referenced by buttons
					for i := 0; i < ButtonSlotCount; i++ {
						if IsMacroAction(st.Profile.Buttons[i]) {
							page := uint16(st.Profile.Buttons[i][1])
							if mSec, mErr := m.readSectorLocked(page, st.SectorSize); mErr == nil && crcOK(mSec, st.SectorSize) {
								st.Profile.Macros[i] = DecodeMacroSector(mSec, st.SectorSize)
							}
						}
					}
					st.ProfileOK = true
					st.ProfileFromOOB = fromOOB
				}
			}
		}
	}
	return st, nil
}

func (m *MouseDevice) ReadFactoryProfile() (ProfileConfig, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	desc, err := m.callFeatLocked(featOnboardProf, obGetDesc, nil, 1000, 2)
	if err != nil {
		return ProfileConfig{}, err
	}
	size := int(be16(desc[7], desc[8]))
	oob, err := m.readSectorLocked(0x0101, size)
	if err != nil {
		return ProfileConfig{}, err
	}
	return ParseProfileFormat7(oob), nil
}

func (m *MouseDevice) PollState() (PollState, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	st := PollState{
		BatteryPercent: -1,
		ActiveSlot:     -1,
	}
	dpi, err := m.readCurrentDPILocked(500, 1)
	if err != nil {
		return st, err
	}
	st.DPICurrent = dpi
	st.BatteryPercent, st.ChargingState = m.readBatteryLocked(500, 0)
	st.CurrentRateHz = m.readCurrentReportRateLocked(500, 0)
	if _, ok := m.features[featOnboardProf]; ok {
		if mode, err := m.callFeatLocked(featOnboardProf, obGetMode, nil, 500, 0); err == nil {
			st.OnboardMode = mode[0]
		}
		if idx, err := m.callFeatLocked(featOnboardProf, obGetCurDpiIndex, nil, 500, 0); err == nil {
			if int(idx[0]) < dpiSlots {
				st.ActiveSlot = int(idx[0])
			}
		}
	}
	return st, nil
}

// WriteProfile writes DPI slots, report rates, and all 6 button bindings to onboard sector 0x0001
// and verifies via readback.
func (m *MouseDevice) WriteProfile(cfg ProfileConfig, activeSlot int) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	rng := m.readDPIRangeLocked()
	for i, d := range cfg.Slots {
		if d != 0 && !rng.IsValid(d) {
			return fmt.Errorf("第 %d 档 DPI 值 %d 无效（允许范围 %d–%d，步进 %d）", i+1, d, rng.Min, rng.Max, rng.Step)
		}
	}

	desc, err := m.callFeatLocked(featOnboardProf, obGetDesc, nil, 1000, 2)
	if err != nil {
		return fmt.Errorf("读取板载配置信息失败: %w", err)
	}
	size := int(be16(desc[7], desc[8]))
	if size < 64 || size > 1024 {
		return fmt.Errorf("不支持的扇区大小: %d", size)
	}

	sec, _, err := m.readProfileSectorLocked(size)
	if err != nil {
		return err
	}

	if activeSlot >= 0 && activeSlot < dpiSlots && cfg.Slots[activeSlot] > 0 {
		cfg.DefaultDPIIndex = byte(activeSlot)
	}
	if err := PatchProfileFormat7(sec, size, cfg); err != nil {
		return err
	}

	if err := m.ensureDirectoryLocked(size); err != nil {
		return fmt.Errorf("更新配置目录失败: %w", err)
	}

	// Write any macro sectors referenced by buttons before committing profile sector
	for i := 0; i < ButtonSlotCount; i++ {
		if IsMacroAction(cfg.Buttons[i]) && len(cfg.Macros[i]) > 0 {
			page := uint16(cfg.Buttons[i][1])
			mSec, mErr := EncodeMacroSector(cfg.Macros[i], size)
			if mErr != nil {
				return fmt.Errorf("编码按键 %d 宏数据失败: %w", i+1, mErr)
			}
			if mErr := m.writeSectorLocked(page, mSec, size); mErr != nil {
				return fmt.Errorf("写入按键 %d 宏扇区 0x%04X 失败: %w", i+1, page, mErr)
			}
		}
	}

	// Switch to onboard mode if currently in host mode
	if mode, err := m.callFeatLocked(featOnboardProf, obGetMode, nil, 800, 1); err == nil && mode[0] != modeOnboard {
		_, _ = m.callFeatLocked(featOnboardProf, obSetMode, []byte{modeOnboard}, 1000, 2)
	}

	if err := m.writeSectorLocked(0x0001, sec, size); err != nil {
		return err
	}

	// Activate profile 0x0001 and target DPI slot so changes take effect immediately
	_, _ = m.callFeatLocked(featOnboardProf, obSetCurProfile, []byte{0x00, 0x01}, 1000, 2)
	targetSlot := sec[fmt7OffDefaultDPI]
	_, _ = m.callFeatLocked(featOnboardProf, obSetCurDpiIndex, []byte{targetSlot}, 1000, 2)

	// Readback verify
	verify, err := m.readSectorLocked(0x0001, size)
	if err != nil {
		return fmt.Errorf("写入后回读校验失败: %w", err)
	}
	if !crcOK(verify, size) {
		return errors.New("写入后回读校验失败：CRC 不匹配")
	}
	got := ParseProfileFormat7(verify)
	if got.Slots != cfg.Slots || got.Buttons != cfg.Buttons || got.WiredRateIdx != cfg.WiredRateIdx || got.WirelessRateIdx != cfg.WirelessRateIdx {
		return errors.New("写入后回读校验失败：设备内容与预期不一致")
	}
	return nil
}

// SetActiveSlot switches the active onboard DPI slot (0..4).
func (m *MouseDevice) SetActiveSlot(slot int) (uint16, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if slot < 0 || slot >= dpiSlots {
		return 0, errors.New("档位索引超出范围")
	}
	desc, err := m.callFeatLocked(featOnboardProf, obGetDesc, nil, 1000, 2)
	if err != nil {
		return 0, err
	}
	size := int(be16(desc[7], desc[8]))
	sec, _, err := m.readProfileSectorLocked(size)
	if err != nil {
		return 0, err
	}
	cfg := ParseProfileFormat7(sec)
	if cfg.Slots[slot] == 0 {
		return 0, fmt.Errorf("第 %d 档已关闭，无法切换", slot+1)
	}

	if mode, err := m.callFeatLocked(featOnboardProf, obGetMode, nil, 800, 1); err == nil && mode[0] != modeOnboard {
		_, _ = m.callFeatLocked(featOnboardProf, obSetMode, []byte{modeOnboard}, 1000, 2)
	}
	if _, err := m.callFeatLocked(featOnboardProf, obSetCurDpiIndex, []byte{byte(slot)}, 1000, 2); err != nil {
		return 0, fmt.Errorf("切换 DPI 档位失败: %w", err)
	}
	time.Sleep(30 * time.Millisecond)
	cur, err := m.readCurrentDPILocked(800, 1)
	if err != nil {
		return cfg.Slots[slot], nil
	}
	return cur, nil
}

func (m *MouseDevice) Diagnostics() string {
	m.mu.Lock()
	defer m.mu.Unlock()

	var sb strings.Builder
	fmt.Fprintf(&sb, "Device      : %s (%s)\n", m.name, m.connection)
	fmt.Fprintf(&sb, "Protocol    : HID++ %s\n", m.protoVer)
	fmt.Fprintf(&sb, "Firmware    : %s\n", m.firmware)
	fmt.Fprintf(&sb, "PID         : 0x%04X\n", m.dev.Info.PID)
	fmt.Fprintf(&sb, "Features (%d):\n", len(m.featureList))
	for _, f := range m.featureList {
		fmt.Fprintf(&sb, "  [%2d] 0x%04X v%d (type=0x%02X)\n", f.Index, f.ID, f.Version, f.Type)
	}
	if _, ok := m.features[featOnboardProf]; ok {
		if desc, err := m.callFeatLocked(featOnboardProf, obGetDesc, nil, 1000, 2); err == nil {
			size := int(be16(desc[7], desc[8]))
			fmt.Fprintf(&sb, "OnboardDesc : memModel=%d profFmt=%d profCnt=%d btnCnt=%d secCnt=%d secSize=%d\n",
				desc[0], desc[1], desc[3], desc[5], desc[6], size)
			for _, sid := range []uint16{0x0000, 0x0001, 0x0101} {
				if sec, err := m.readSectorLocked(sid, size); err == nil {
					stored := be16(sec[size-2], sec[size-1])
					calc := crcCCITT(sec[:size-2])
					fmt.Fprintf(&sb, "Sector 0x%04X: CRC stored=0x%04X calc=0x%04X ok=%v head=% X\n",
						sid, stored, calc, stored == calc, sec[:16])
				}
			}
		}
	}
	return sb.String()
}
