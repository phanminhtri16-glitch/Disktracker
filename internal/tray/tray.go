package tray

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	shell32             = windows.NewLazySystemDLL("shell32.dll")
	user32              = windows.NewLazySystemDLL("user32.dll")
	kernel32            = windows.NewLazySystemDLL("kernel32.dll")
	procShellNotifyIcon = shell32.NewProc("Shell_NotifyIconW")
	procCreatePopupMenu = user32.NewProc("CreatePopupMenu")
	procAppendMenuW     = user32.NewProc("AppendMenuW")
	procTrackPopupMenu  = user32.NewProc("TrackPopupMenu")
	procDestroyMenu     = user32.NewProc("DestroyMenu")
	procGetCursorPos    = user32.NewProc("GetCursorPos")
	procSetForeground   = user32.NewProc("SetForegroundWindow")
	procShowWindow      = user32.NewProc("ShowWindow")
	procPostMessageW    = user32.NewProc("PostMessageW")
	procCreateWindowExW = user32.NewProc("CreateWindowExW")
	procDestroyWindow   = user32.NewProc("DestroyWindow")
	procGetModuleHandle = kernel32.NewProc("GetModuleHandleW")
)

const (
	NIM_ADD     = 0x00000000
	NIM_MODIFY  = 0x00000001
	NIM_DELETE  = 0x00000002
	NIF_MESSAGE = 0x00000001
	NIF_ICON    = 0x00000002
	NIF_TIP     = 0x00000004

	WM_LBUTTONUP = 0x0202
	WM_RBUTTONUP = 0x0205
	WM_APP_TRAY  = 0x8000 + 1

	MF_STRING       = 0x00000000
	MF_SEPARATOR    = 0x00000800
	TPM_LEFTALIGN   = 0x0000
	TPM_RIGHTBUTTON = 0x0002
	TPM_BOTTOMALIGN = 0x0020
	TPM_RETURNCMD   = 0x0100

	CmdOpen  = 1001
	CmdPause = 1002
	CmdClear = 1003
	CmdExit  = 1004
)

type NOTIFYICONDATAW struct {
	CbSize           uint32
	HWnd             windows.Handle
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            windows.Handle
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	UVersion         uint32
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
	GuidItem         windows.GUID
	HBalloonIcon     windows.Handle
}

type point struct {
	X, Y int32
}

// Icon manages the Windows System Tray icon and its right-click context menu.
type Icon struct {
	hwnd     windows.Handle
	menuHwnd windows.Handle
	hico     windows.Handle
	uid      uint32
}

// NewIcon registers the system tray icon attached to hwnd.
func NewIcon(hwnd, hIcon windows.Handle, tooltip string) *Icon {
	hInst, _, _ := procGetModuleHandle.Call(0)
	cls, _ := windows.UTF16PtrFromString("Static")
	title, _ := windows.UTF16PtrFromString("")
	// 0x0 helper window ensures SetForegroundWindow succeeds on Win11 tray overflow.
	mHwnd, _, _ := procCreateWindowExW.Call(
		0x00000088, // WS_EX_TOPMOST | WS_EX_TOOLWINDOW
		uintptr(unsafe.Pointer(cls)),
		uintptr(unsafe.Pointer(title)),
		0x80000000, // WS_POPUP
		0, 0, 0, 0,
		0, 0, hInst, 0,
	)

	ic := &Icon{
		hwnd:     hwnd,
		menuHwnd: windows.Handle(mHwnd),
		hico:     hIcon,
		uid:      1,
	}
	nid := ic.makeNID(tooltip)
	nid.UFlags = NIF_MESSAGE | NIF_ICON | NIF_TIP
	_, _, _ = procShellNotifyIcon.Call(NIM_ADD, uintptr(unsafe.Pointer(&nid)))
	return ic
}

// SetTooltip updates the hover tooltip text.
func (ic *Icon) SetTooltip(tooltip string) {
	nid := ic.makeNID(tooltip)
	nid.UFlags = NIF_TIP
	_, _, _ = procShellNotifyIcon.Call(NIM_MODIFY, uintptr(unsafe.Pointer(&nid)))
}

// Remove removes the icon from the system tray.
func (ic *Icon) Remove() {
	nid := NOTIFYICONDATAW{
		CbSize: uint32(unsafe.Sizeof(NOTIFYICONDATAW{})),
		HWnd:   ic.hwnd,
		UID:    ic.uid,
	}
	_, _, _ = procShellNotifyIcon.Call(NIM_DELETE, uintptr(unsafe.Pointer(&nid)))
	if ic.menuHwnd != 0 {
		_, _, _ = procDestroyWindow.Call(uintptr(ic.menuHwnd))
		ic.menuHwnd = 0
	}
}

// ShowContextMenu displays the native right-click tray menu and returns the chosen command ID.
func (ic *Icon) ShowContextMenu(paused bool) uint32 {
	hMenu, _, _ := procCreatePopupMenu.Call()
	if hMenu == 0 {
		return 0
	}
	defer procDestroyMenu.Call(hMenu)

	appendItem := func(flags uintptr, id uintptr, text string) {
		var ptr uintptr
		if text != "" {
			u16, _ := windows.UTF16PtrFromString(text)
			ptr = uintptr(unsafe.Pointer(u16))
		}
		_, _, _ = procAppendMenuW.Call(hMenu, flags, id, ptr)
	}

	appendItem(MF_STRING, CmdOpen, "Open DiskTracker")
	if paused {
		appendItem(MF_STRING, CmdPause, "Resume Monitoring")
	} else {
		appendItem(MF_STRING, CmdPause, "Pause Monitoring")
	}
	appendItem(MF_STRING, CmdClear, "Clear Logs")
	appendItem(MF_SEPARATOR, 0, "")
	appendItem(MF_STRING, CmdExit, "Exit")

	var pt point
	_, _, _ = procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))

	target := ic.menuHwnd
	if target == 0 {
		target = ic.hwnd
	}
	_, _, _ = procShowWindow.Call(uintptr(target), 5) // SW_SHOW
	_, _, _ = procSetForeground.Call(uintptr(target))

	cmd, _, _ := procTrackPopupMenu.Call(
		hMenu,
		TPM_LEFTALIGN|TPM_BOTTOMALIGN|TPM_RIGHTBUTTON|TPM_RETURNCMD,
		uintptr(pt.X),
		uintptr(pt.Y),
		0,
		uintptr(target),
		0,
	)
	_, _, _ = procPostMessageW.Call(uintptr(target), 0, 0, 0) // WM_NULL per KB135788
	_, _, _ = procShowWindow.Call(uintptr(target), 0)        // SW_HIDE
	return uint32(cmd)
}

func (ic *Icon) makeNID(tooltip string) NOTIFYICONDATAW {
	var nid NOTIFYICONDATAW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = ic.hwnd
	nid.UID = ic.uid
	nid.UCallbackMessage = WM_APP_TRAY
	nid.HIcon = ic.hico
	copyUTF16(nid.SzTip[:], tooltip)
	return nid
}

func copyUTF16(dst []uint16, s string) {
	u16, err := windows.UTF16FromString(s)
	if err != nil {
		return
	}
	n := len(u16)
	if n > len(dst) {
		n = len(dst)
		u16[n-1] = 0
	}
	copy(dst, u16[:n])
}
