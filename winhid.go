package main

import (
	"fmt"
	"strings"
	"syscall"
	"unsafe"
)

var (
	modSetupapi = syscall.NewLazyDLL("setupapi.dll")
	modHid      = syscall.NewLazyDLL("hid.dll")
	modKernel32 = syscall.NewLazyDLL("kernel32.dll")

	procSetupDiGetClassDevsW             = modSetupapi.NewProc("SetupDiGetClassDevsW")
	procSetupDiEnumDeviceInterfaces      = modSetupapi.NewProc("SetupDiEnumDeviceInterfaces")
	procSetupDiGetDeviceInterfaceDetailW = modSetupapi.NewProc("SetupDiGetDeviceInterfaceDetailW")
	procSetupDiDestroyDeviceInfoList     = modSetupapi.NewProc("SetupDiDestroyDeviceInfoList")

	procHidDGetHidGuid        = modHid.NewProc("HidD_GetHidGuid")
	procHidDGetAttributes     = modHid.NewProc("HidD_GetAttributes")
	procHidDGetPreparsedData  = modHid.NewProc("HidD_GetPreparsedData")
	procHidDFreePreparsedData = modHid.NewProc("HidD_FreePreparsedData")
	procHidPGetCaps           = modHid.NewProc("HidP_GetCaps")
	procHidDGetProductString  = modHid.NewProc("HidD_GetProductString")

	procCreateEventW        = modKernel32.NewProc("CreateEventW")
	procWaitForSingleObject = modKernel32.NewProc("WaitForSingleObject")
	procGetOverlappedResult = modKernel32.NewProc("GetOverlappedResult")
	procCancelIo            = modKernel32.NewProc("CancelIo")
	procReadFile            = modKernel32.NewProc("ReadFile")
	procWriteFile           = modKernel32.NewProc("WriteFile")
)

const (
	digcfPresent         = 0x02
	digcfDeviceInterface = 0x10
	fileFlagOverlapped   = 0x40000000
	errorIOPending       = 997
	waitObject0          = 0
	logitechVID          = 0x046D
)

type guid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

type spDeviceInterfaceData struct {
	cbSize             uint32
	interfaceClassGuid guid
	flags              uint32
	reserved           uintptr
}

type hiddAttributes struct {
	size          uint32
	vendorID      uint16
	productID     uint16
	versionNumber uint16
}

type hidpCaps struct {
	usage                     uint16
	usagePage                 uint16
	inputReportByteLength     uint16
	outputReportByteLength    uint16
	featureReportByteLength   uint16
	reserved                  [17]uint16
	numberLinkCollectionNodes uint16
	numberInputButtonCaps     uint16
	numberInputValueCaps      uint16
	numberInputDataIndices    uint16
	numberOutputButtonCaps    uint16
	numberOutputValueCaps     uint16
	numberOutputDataIndices   uint16
	numberFeatureButtonCaps   uint16
	numberFeatureValueCaps    uint16
	numberFeatureDataIndices  uint16
}

type HidDeviceInfo struct {
	Path      string
	VID       uint16
	PID       uint16
	UsagePage uint16
	Usage     uint16
	InputLen  uint16
	OutputLen uint16
	Product   string
}

// EnumerateLogitechHID returns all present Logitech vendor-defined HID++ long-report interfaces.
func EnumerateLogitechHID() []HidDeviceInfo {
	var hidGuid guid
	procHidDGetHidGuid.Call(uintptr(unsafe.Pointer(&hidGuid)))

	devInfo, _, _ := procSetupDiGetClassDevsW.Call(
		uintptr(unsafe.Pointer(&hidGuid)),
		0,
		0,
		digcfPresent|digcfDeviceInterface,
	)
	if devInfo == uintptr(syscall.InvalidHandle) || devInfo == 0 {
		return nil
	}
	defer procSetupDiDestroyDeviceInfoList.Call(devInfo)

	var results []HidDeviceInfo
	for idx := uint32(0); ; idx++ {
		var iface spDeviceInterfaceData
		iface.cbSize = uint32(unsafe.Sizeof(iface))
		ok, _, _ := procSetupDiEnumDeviceInterfaces.Call(
			devInfo,
			0,
			uintptr(unsafe.Pointer(&hidGuid)),
			uintptr(idx),
			uintptr(unsafe.Pointer(&iface)),
		)
		if ok == 0 {
			break
		}

		var reqSize uint32
		procSetupDiGetDeviceInterfaceDetailW.Call(
			devInfo,
			uintptr(unsafe.Pointer(&iface)),
			0,
			0,
			uintptr(unsafe.Pointer(&reqSize)),
			0,
		)
		if reqSize <= 4 {
			continue
		}

		buf := make([]byte, reqSize)
		// SP_DEVICE_INTERFACE_DETAIL_DATA_W.cbSize is 8 on 64-bit Windows, 6 on 32-bit.
		cbSize := uint32(8)
		if unsafe.Sizeof(uintptr(0)) == 4 {
			cbSize = 6
		}
		*(*uint32)(unsafe.Pointer(&buf[0])) = cbSize

		ok, _, _ = procSetupDiGetDeviceInterfaceDetailW.Call(
			devInfo,
			uintptr(unsafe.Pointer(&iface)),
			uintptr(unsafe.Pointer(&buf[0])),
			uintptr(reqSize),
			0,
			0,
		)
		if ok == 0 {
			continue
		}

		// Decode UTF-16LE device path starting at byte offset 4
		u16Len := (len(buf) - 4) / 2
		u16 := unsafe.Slice((*uint16)(unsafe.Pointer(&buf[4])), u16Len)
		path := syscall.UTF16ToString(u16)
		if !strings.Contains(strings.ToLower(path), "vid_046d") {
			continue
		}

		pathPtr, err := syscall.UTF16PtrFromString(path)
		if err != nil {
			continue
		}
		h, err := syscall.CreateFile(
			pathPtr,
			0,
			syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE,
			nil,
			syscall.OPEN_EXISTING,
			0,
			0,
		)
		if err != nil || h == syscall.InvalidHandle {
			continue
		}

		var attrs hiddAttributes
		attrs.size = uint32(unsafe.Sizeof(attrs))
		procHidDGetAttributes.Call(uintptr(h), uintptr(unsafe.Pointer(&attrs)))

		var ppd uintptr
		var caps hidpCaps
		if r, _, _ := procHidDGetPreparsedData.Call(uintptr(h), uintptr(unsafe.Pointer(&ppd))); r != 0 {
			procHidPGetCaps.Call(ppd, uintptr(unsafe.Pointer(&caps)))
			procHidDFreePreparsedData.Call(ppd)
		}

		var prodBuf [128]uint16
		var prod string
		if r, _, _ := procHidDGetProductString.Call(uintptr(h), uintptr(unsafe.Pointer(&prodBuf[0])), uintptr(len(prodBuf)*2)); r != 0 {
			prod = syscall.UTF16ToString(prodBuf[:])
		}
		syscall.CloseHandle(h)

		if attrs.vendorID == logitechVID && caps.usagePage == 0xFF00 && caps.outputReportByteLength >= 20 {
			results = append(results, HidDeviceInfo{
				Path:      path,
				VID:       attrs.vendorID,
				PID:       attrs.productID,
				UsagePage: caps.usagePage,
				Usage:     caps.usage,
				InputLen:  caps.inputReportByteLength,
				OutputLen: caps.outputReportByteLength,
				Product:   prod,
			})
		}
	}
	return results
}

type HidDevice struct {
	handle    syscall.Handle
	Info      HidDeviceInfo
	InputLen  int
	OutputLen int
}

func OpenHidDevice(info HidDeviceInfo) (*HidDevice, error) {
	pathPtr, err := syscall.UTF16PtrFromString(info.Path)
	if err != nil {
		return nil, err
	}
	h, err := syscall.CreateFile(
		pathPtr,
		syscall.GENERIC_READ|syscall.GENERIC_WRITE,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE,
		nil,
		syscall.OPEN_EXISTING,
		fileFlagOverlapped,
		0,
	)
	if err != nil || h == syscall.InvalidHandle {
		return nil, fmt.Errorf("CreateFile failed: %w", err)
	}
	return &HidDevice{
		handle:    h,
		Info:      info,
		InputLen:  int(info.InputLen),
		OutputLen: int(info.OutputLen),
	}, nil
}

func (d *HidDevice) Close() {
	if d.handle != 0 && d.handle != syscall.InvalidHandle {
		syscall.CloseHandle(d.handle)
		d.handle = 0
	}
}

func (d *HidDevice) Write(data []byte, timeoutMs uint32) error {
	var pkt [64]byte
	outLen := d.OutputLen
	if outLen > len(pkt) {
		outLen = len(pkt)
	}
	copy(pkt[:outLen], data)

	ev, _, _ := procCreateEventW.Call(0, 1, 0, 0)
	if ev == 0 {
		return fmt.Errorf("CreateEventW failed")
	}
	defer syscall.CloseHandle(syscall.Handle(ev))

	var ov syscall.Overlapped
	ov.HEvent = syscall.Handle(ev)
	var written uint32

	r, _, callErr := procWriteFile.Call(
		uintptr(d.handle),
		uintptr(unsafe.Pointer(&pkt[0])),
		uintptr(outLen),
		uintptr(unsafe.Pointer(&written)),
		uintptr(unsafe.Pointer(&ov)),
	)
	if r == 0 {
		if errno, ok := callErr.(syscall.Errno); !ok || errno != errorIOPending {
			return fmt.Errorf("WriteFile failed: %v", callErr)
		}
		waitRes, _, _ := procWaitForSingleObject.Call(ev, uintptr(timeoutMs))
		if waitRes != waitObject0 {
			procCancelIo.Call(uintptr(d.handle))
			return fmt.Errorf("WriteFile timeout")
		}
		ok, _, err2 := procGetOverlappedResult.Call(
			uintptr(d.handle),
			uintptr(unsafe.Pointer(&ov)),
			uintptr(unsafe.Pointer(&written)),
			0,
		)
		if ok == 0 {
			return fmt.Errorf("GetOverlappedResult(write) failed: %v", err2)
		}
	}
	return nil
}

func (d *HidDevice) Read(buf []byte, timeoutMs uint32) (int, bool) {
	ev, _, _ := procCreateEventW.Call(0, 1, 0, 0)
	if ev == 0 {
		return 0, false
	}
	defer syscall.CloseHandle(syscall.Handle(ev))

	var ov syscall.Overlapped
	ov.HEvent = syscall.Handle(ev)
	var got uint32

	r, _, callErr := procReadFile.Call(
		uintptr(d.handle),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf)),
		uintptr(unsafe.Pointer(&got)),
		uintptr(unsafe.Pointer(&ov)),
	)
	if r == 0 {
		if errno, ok := callErr.(syscall.Errno); !ok || errno != errorIOPending {
			return 0, false
		}
		waitRes, _, _ := procWaitForSingleObject.Call(ev, uintptr(timeoutMs))
		if waitRes != waitObject0 {
			procCancelIo.Call(uintptr(d.handle))
			return 0, false
		}
		ok, _, _ := procGetOverlappedResult.Call(
			uintptr(d.handle),
			uintptr(unsafe.Pointer(&ov)),
			uintptr(unsafe.Pointer(&got)),
			0,
		)
		if ok == 0 {
			return 0, false
		}
	}
	return int(got), true
}
