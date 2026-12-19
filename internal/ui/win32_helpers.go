package ui

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	dwmapi   = windows.NewLazySystemDLL("dwmapi.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procRegisterClassExW            = user32.NewProc("RegisterClassExW")
	procCreateWindowExW             = user32.NewProc("CreateWindowExW")
	procDefWindowProcW              = user32.NewProc("DefWindowProcW")
	procGetMessageW                 = user32.NewProc("GetMessageW")
	procTranslateMessage            = user32.NewProc("TranslateMessage")
	procDispatchMessageW            = user32.NewProc("DispatchMessageW")
	procPostQuitMessage             = user32.NewProc("PostQuitMessage")
	procPostMessageW                = user32.NewProc("PostMessageW")
	procShowWindow                  = user32.NewProc("ShowWindow")
	procIsWindowVisible             = user32.NewProc("IsWindowVisible")
	procSetForegroundWindow         = user32.NewProc("SetForegroundWindow")
	procUpdateWindow                = user32.NewProc("UpdateWindow")
	procInvalidateRect              = user32.NewProc("InvalidateRect")
	procBeginPaint                  = user32.NewProc("BeginPaint")
	procEndPaint                    = user32.NewProc("EndPaint")
	procGetClientRect               = user32.NewProc("GetClientRect")
	procSetWindowPos                = user32.NewProc("SetWindowPos")
	procSystemParametersInfoW       = user32.NewProc("SystemParametersInfoW")
	procLoadCursorW                 = user32.NewProc("LoadCursorW")
	procLoadImageW                  = user32.NewProc("LoadImageW")
	procSetProcessDpiAwarenessCtx   = user32.NewProc("SetProcessDpiAwarenessContext")
	procGetDpiForWindow             = user32.NewProc("GetDpiForWindow")
	procFillRect                    = user32.NewProc("FillRect")
	procDrawTextW                   = user32.NewProc("DrawTextW")
	procCreateIconIndirect          = user32.NewProc("CreateIconIndirect")
	procDestroyIcon                 = user32.NewProc("DestroyIcon")
	procTrackMouseEvent             = user32.NewProc("TrackMouseEvent")
	procGetDC                       = user32.NewProc("GetDC")
	procReleaseDC                   = user32.NewProc("ReleaseDC")

	procCreateCompatibleDC          = gdi32.NewProc("CreateCompatibleDC")
	procCreateCompatibleBitmap      = gdi32.NewProc("CreateCompatibleBitmap")
	procSelectObject                = gdi32.NewProc("SelectObject")
	procDeleteObject                = gdi32.NewProc("DeleteObject")
	procDeleteDC                    = gdi32.NewProc("DeleteDC")
	procBitBlt                      = gdi32.NewProc("BitBlt")
	procCreateSolidBrush            = gdi32.NewProc("CreateSolidBrush")
	procCreatePen                   = gdi32.NewProc("CreatePen")
	procRoundRect                   = gdi32.NewProc("RoundRect")
	procEllipse                     = gdi32.NewProc("Ellipse")
	procArc                         = gdi32.NewProc("Arc")
	procPolygon                     = gdi32.NewProc("Polygon")
	procSetBkMode                   = gdi32.NewProc("SetBkMode")
	procSetTextColor                = gdi32.NewProc("SetTextColor")
	procCreateFontW                 = gdi32.NewProc("CreateFontW")
	procCreateDIBSection            = gdi32.NewProc("CreateDIBSection")

	procDwmSetWindowAttribute       = dwmapi.NewProc("DwmSetWindowAttribute")
	procShellExecuteW               = shell32.NewProc("ShellExecuteW")
	procGetProcessMemoryInfo        = kernel32.NewProc("K32GetProcessMemoryInfo")
	procEmptyWorkingSet             = kernel32.NewProc("K32EmptyWorkingSet")
)

const (
	WS_POPUP        = 0x80000000
	WS_CLIPCHILDREN = 0x02000000
	WS_EX_TOPMOST   = 0x00000008
	WS_EX_TOOLWINDOW = 0x00000080

	SW_HIDE = 0
	SW_SHOW = 5

	WM_CREATE        = 0x0001
	WM_DESTROY       = 0x0002
	WM_PAINT         = 0x000F
	WM_CLOSE         = 0x0010
	WM_SETTINGCHANGE = 0x001A
	WM_ERASEBKGND    = 0x0014
	WM_NCHITTEST     = 0x0084
	WM_MOUSEMOVE     = 0x0200
	WM_LBUTTONDOWN   = 0x0201
	WM_LBUTTONUP     = 0x0202
	WM_MOUSEWHEEL    = 0x020A
	WM_MOUSELEAVE    = 0x02A3
	WM_APP           = 0x8000

	HTCLIENT  = 1
	HTCAPTION = 2

	SPI_GETWORKAREA = 0x0030
	SWP_NOSIZE      = 0x0001
	SWP_NOZORDER    = 0x0004
	SWP_SHOWWINDOW  = 0x0040

	IDC_ARROW = 32512
	IDC_HAND  = 32649

	SRCCOPY     = 0x00CC0020
	TRANSPARENT = 1
	PS_SOLID    = 0

	DT_LEFT        = 0x00000000
	DT_CENTER      = 0x00000001
	DT_RIGHT       = 0x00000002
	DT_VCENTER     = 0x00000004
	DT_SINGLELINE  = 0x00000020
	DT_END_ELLIPSIS = 0x00008000
	DT_NOPREFIX    = 0x00000800

	FW_NORMAL   = 400
	FW_SEMIBOLD = 600
	FW_BOLD     = 700

	CLEARTYPE_QUALITY = 5
	DWMWA_USE_IMMERSIVE_DARK_MODE    = 20
	DWMWA_WINDOW_CORNER_PREFERENCE   = 33
	DWMWCP_ROUND                     = 2

	TME_LEAVE = 0x00000002
)

type RECT struct {
	Left, Top, Right, Bottom int32
}

type POINT struct {
	X, Y int32
}

type MSG struct {
	HWND    windows.Handle
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      POINT
}

type WNDCLASSEXW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     windows.Handle
	HIcon         windows.Handle
	HCursor       windows.Handle
	HbrBackground windows.Handle
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       windows.Handle
}

type PAINTSTRUCT struct {
	HDC         windows.Handle
	FErase      int32
	RcPaint     RECT
	FRestore    int32
	FIncUpdate  int32
	RgbReserved [32]byte
}

type TRACKMOUSEEVENT struct {
	CbSize      uint32
	DwFlags     uint32
	HwndTrack   windows.Handle
	DwHoverTime uint32
}

type BITMAPINFOHEADER struct {
	BiSize          uint32
	BiWidth         int32
	BiHeight        int32
	BiPlanes        uint16
	BiBitCount      uint16
	BiCompression   uint32
	BiSizeImage     uint32
	BiXPelsPerMeter int32
	BiYPelsPerMeter int32
	BiClrUsed       uint32
	BiClrImportant  uint32
}

type ICONINFO struct {
	FIcon    int32
	XHotspot uint32
	YHotspot uint32
	HbmMask  windows.Handle
	HbmColor windows.Handle
}

type PROCESS_MEMORY_COUNTERS struct {
	Cb                         uint32
	PageFaultCount             uint32
	PeakWorkingSetSize         uintptr
	WorkingSetSize             uintptr
	QuotaPeakPagedPoolUsage    uintptr
	QuotaPagedPoolUsage        uintptr
	QuotaPeakNonPagedPoolUsage uintptr
	QuotaNonPagedPoolUsage     uintptr
	PagefileUsage              uintptr
	PeakPagefileUsage          uintptr
}

// EnableDPIAwareness configures Per-Monitor V2 DPI awareness for crisp text.
func EnableDPIAwareness() {
	const perMonitorV2 = ^uintptr(3) // -4
	_, _, _ = procSetProcessDpiAwarenessCtx.Call(perMonitorV2)
}

// GetWindowDPI returns the DPI for a window (default 96).
func GetWindowDPI(hwnd windows.Handle) int32 {
	r, _, _ := procGetDpiForWindow.Call(uintptr(hwnd))
	if r == 0 {
		return 96
	}
	return int32(r)
}

// SetRoundedCorners applies Windows 11 DWM rounded corners and dark/light frame hint.
func SetRoundedCorners(hwnd windows.Handle, dark bool) {
	pref := uint32(DWMWCP_ROUND)
	_, _, _ = procDwmSetWindowAttribute.Call(
		uintptr(hwnd),
		DWMWA_WINDOW_CORNER_PREFERENCE,
		uintptr(unsafe.Pointer(&pref)),
		unsafe.Sizeof(pref),
	)
	var useDark uint32
	if dark {
		useDark = 1
	}
	_, _, _ = procDwmSetWindowAttribute.Call(
		uintptr(hwnd),
		DWMWA_USE_IMMERSIVE_DARK_MODE,
		uintptr(unsafe.Pointer(&useDark)),
		unsafe.Sizeof(useDark),
	)
}

// OpenInExplorer opens the specified folder path in Windows Explorer.
func OpenInExplorer(folderPath string) {
	verb, _ := windows.UTF16PtrFromString("open")
	pathPtr, _ := windows.UTF16PtrFromString(folderPath)
	_, _, _ = procShellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(pathPtr)),
		0,
		0,
		SW_SHOW,
	)
}

// TrimWorkingSet releases unused physical pages back to Windows to keep RAM <= 20 MB.
func TrimWorkingSet() {
	h := windows.CurrentProcess()
	_, _, _ = procEmptyWorkingSet.Call(uintptr(h))
}

// CurrentWorkingSetMB returns the current process WorkingSet in megabytes.
func CurrentWorkingSetMB() float64 {
	var pmc PROCESS_MEMORY_COUNTERS
	pmc.Cb = uint32(unsafe.Sizeof(pmc))
	h := windows.CurrentProcess()
	r, _, _ := procGetProcessMemoryInfo.Call(
		uintptr(h),
		uintptr(unsafe.Pointer(&pmc)),
		uintptr(pmc.Cb),
	)
	if r == 0 {
		return 0
	}
	return float64(pmc.WorkingSetSize) / (1024.0 * 1024.0)
}

// CreateAppIcon loads the embedded Windows icon resource (ID 1), falling back to a generated icon.
func CreateAppIcon() windows.Handle {
	hInst, _, _ := kernel32.NewProc("GetModuleHandleW").Call(0)
	const (
		IMAGE_ICON     = 1
		LR_DEFAULTSIZE = 0x00000040
		LR_SHARED      = 0x00008000
	)
	hLoaded, _, _ := procLoadImageW.Call(hInst, 1, IMAGE_ICON, 0, 0, LR_DEFAULTSIZE|LR_SHARED)
	if hLoaded != 0 {
		return windows.Handle(hLoaded)
	}
	return createFallbackAppIcon()
}

// createFallbackAppIcon generates a 32x32 ARGB icon in memory if no resource icon is embedded.
func createFallbackAppIcon() windows.Handle {
	const size = 32
	var bmi BITMAPINFOHEADER
	bmi.BiSize = uint32(unsafe.Sizeof(bmi))
	bmi.BiWidth = size
	bmi.BiHeight = -size
	bmi.BiPlanes = 1
	bmi.BiBitCount = 32

	hdcScreen, _, _ := procGetDC.Call(0)
	defer procReleaseDC.Call(0, hdcScreen)

	var bits unsafe.Pointer
	hColor, _, _ := procCreateDIBSection.Call(
		hdcScreen,
		uintptr(unsafe.Pointer(&bmi)),
		0,
		uintptr(unsafe.Pointer(&bits)),
		0,
		0,
	)
	if hColor == 0 || bits == nil {
		return 0
	}
	defer procDeleteObject.Call(hColor)

	pixels := unsafe.Slice((*uint32)(bits), size*size)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			// Rounded square background (#2563EB -> 0xFF2563EB in BGRA: A=FF, R=25, G=63, B=EB)
			dx := x - size/2
			dy := y - size/2
			if absInt(dx) <= 13 && absInt(dy) <= 13 && !(absInt(dx) >= 12 && absInt(dy) >= 12) {
				pixels[y*size+x] = 0xFF2563EB
			} else {
				pixels[y*size+x] = 0x00000000
			}
		}
	}
	// Draw a white drive platter / bar inside
	for y := 10; y <= 21; y++ {
		for x := 8; x <= 23; x++ {
			if y == 10 || y == 21 || x == 8 || x == 23 || y == 17 {
				pixels[y*size+x] = 0xFFFFFFFF
			}
		}
	}
	// Green status dot on bottom-right of drive
	for y := 18; y <= 20; y++ {
		for x := 19; x <= 21; x++ {
			pixels[y*size+x] = 0xFF34D399
		}
	}

	var maskBits unsafe.Pointer
	hMask, _, _ := procCreateDIBSection.Call(
		hdcScreen,
		uintptr(unsafe.Pointer(&bmi)),
		0,
		uintptr(unsafe.Pointer(&maskBits)),
		0,
		0,
	)
	if hMask == 0 {
		return 0
	}
	defer procDeleteObject.Call(hMask)

	ii := ICONINFO{
		FIcon:    1,
		HbmMask:  windows.Handle(hMask),
		HbmColor: windows.Handle(hColor),
	}
	hIcon, _, _ := procCreateIconIndirect.Call(uintptr(unsafe.Pointer(&ii)))
	return windows.Handle(hIcon)
}

func DestroyAppIcon(h windows.Handle) {
	if h != 0 {
		_, _, _ = procDestroyIcon.Call(uintptr(h))
	}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func RunMessageLoop() {
	var msg MSG
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

func PostCustomMessage(hwnd windows.Handle, msg uint32, wp, lp uintptr) {
	if hwnd != 0 {
		_, _, _ = procPostMessageW.Call(uintptr(hwnd), uintptr(msg), wp, lp)
	}
}

func CreateUIFont(height int32, weight int32) windows.Handle {
	face, _ := windows.UTF16PtrFromString("Segoe UI")
	h, _, _ := procCreateFontW.Call(
		uintptr(height),
		0, 0, 0,
		uintptr(weight),
		0, 0, 0,
		1, // DEFAULT_CHARSET
		0, 0,
		CLEARTYPE_QUALITY,
		0,
		uintptr(unsafe.Pointer(face)),
	)
	return windows.Handle(h)
}

func DrawTextLine(hdc windows.Handle, text string, rc *RECT, color uint32, flags uint32) {
	u16, err := syscall.UTF16FromString(text)
	if err != nil || len(u16) == 0 {
		return
	}
	_, _, _ = procSetTextColor.Call(uintptr(hdc), uintptr(color))
	_, _, _ = procDrawTextW.Call(
		uintptr(hdc),
		uintptr(unsafe.Pointer(&u16[0])),
		uintptr(len(u16)-1),
		uintptr(unsafe.Pointer(rc)),
		uintptr(flags),
	)
}
