package ui

import (
	"fmt"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"disktracker/internal/monitor"
	"disktracker/internal/storage"
	"disktracker/internal/theme"
	"disktracker/internal/tray"

	"golang.org/x/sys/windows"
)

const (
	WM_APP_REFRESH = WM_APP + 2

	baseWidth  = 460
	baseHeight = 520

	DT_PATH_ELLIPSIS = 0x00004000
	NULL_BRUSH       = 5
)

var (
	procGetWindowRect    = user32.NewProc("GetWindowRect")
	procGetSystemMetrics = user32.NewProc("GetSystemMetrics")
	procGetStockObject   = gdi32.NewProc("GetStockObject")
)

type cardHit struct {
	rect   RECT
	folder string
}

type eyeHit struct {
	rect    RECT
	eventID string
}

// Popup is the centered, draggable Win32 window displaying C:\ status and >= 500 MiB logs.
type Popup struct {
	hwnd    windows.Handle
	hIcon   windows.Handle
	tray    *tray.Icon
	store   *storage.Store
	cfg     *storage.ConfigStore
	watcher *monitor.Watcher
	palette theme.Palette

	dpi           int32
	scrollY       int32
	maxScroll     int32
	detailEventID string

	hoverCard      int
	hoverEye       int
	hoverFile      int
	hoverClose     bool
	hoverClear     bool
	hoverRefresh   bool
	hoverFolderBtn bool
	hoverPause     bool
	hoverTheme     bool
	hoverBack      bool
	trackingMove   bool

	closeRect     RECT
	pauseRect     RECT
	themeRect     RECT
	folderBtnRect RECT
	refreshRect   RECT
	clearRect     RECT
	backRect      RECT
	cardHits      []cardHit
	eyeHits       []eyeHit
	fileHits      []cardHit
	lastTooltip   string

	onExit func()
}

var activePopup *Popup

// NewPopup creates (initially hidden) the centered popup window and registers the tray icon.
func NewPopup(store *storage.Store, cfg *storage.ConfigStore, watcher *monitor.Watcher, onExit func()) (*Popup, error) {
	EnableDPIAwareness()

	p := &Popup{
		store:     store,
		cfg:       cfg,
		watcher:   watcher,
		palette:   theme.Resolve(cfg.ThemeMode()),
		hoverCard: -1,
		hoverEye:  -1,
		hoverFile: -1,
		onExit:    onExit,
	}
	activePopup = p

	hInst, _, _ := kernel32.NewProc("GetModuleHandleW").Call(0)
	p.hIcon = CreateAppIcon()

	className, _ := windows.UTF16PtrFromString("DiskTrackerPopupClass")
	cursor, _, _ := procLoadCursorW.Call(0, IDC_ARROW)

	wc := WNDCLASSEXW{
		CbSize:        uint32(unsafe.Sizeof(WNDCLASSEXW{})),
		Style:         0x0003, // CS_HREDRAW | CS_VREDRAW
		LpfnWndProc:   syscall.NewCallback(popupWndProc),
		HInstance:     windows.Handle(hInst),
		HIcon:         p.hIcon,
		HCursor:       windows.Handle(cursor),
		LpszClassName: className,
	}
	atom, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	if atom == 0 {
		return nil, fmt.Errorf("RegisterClassExW failed: %w", err)
	}

	title, _ := windows.UTF16PtrFromString("DiskTracker")
	hwnd, _, err := procCreateWindowExW.Call(
		WS_EX_TOPMOST|WS_EX_TOOLWINDOW,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(title)),
		WS_POPUP|WS_CLIPCHILDREN,
		0, 0, baseWidth, baseHeight,
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		return nil, fmt.Errorf("CreateWindowExW failed: %w", err)
	}

	p.hwnd = windows.Handle(hwnd)
	p.dpi = GetWindowDPI(p.hwnd)
	SetRoundedCorners(p.hwnd, p.palette.IsDark)
	p.centerOnWorkArea()

	p.tray = tray.NewIcon(p.hwnd, p.hIcon, "DiskTracker — Monitoring C:\\")
	return p, nil
}

// Handle returns the underlying Win32 HWND.
func (p *Popup) Handle() windows.Handle {
	return p.hwnd
}

// Refresh triggers a thread-safe repaint and tray tooltip update.
func (p *Popup) Refresh() {
	if p.hwnd != 0 {
		PostCustomMessage(p.hwnd, WM_APP_REFRESH, 0, 0)
	}
}

// Toggle centers (if hidden) and shows or hides the popup.
func (p *Popup) Toggle() {
	vis, _, _ := procIsWindowVisible.Call(uintptr(p.hwnd))
	if vis != 0 {
		_, _, _ = procShowWindow.Call(uintptr(p.hwnd), SW_HIDE)
		TrimWorkingSet()
		return
	}
	p.Show()
}

// Show centers the popup on the primary work area and brings it to front.
func (p *Popup) Show() {
	p.palette = theme.Resolve(p.cfg.ThemeMode())
	SetRoundedCorners(p.hwnd, p.palette.IsDark)
	p.centerOnWorkArea()
	_, _, _ = procShowWindow.Call(uintptr(p.hwnd), SW_SHOW)
	_, _, _ = procSetForegroundWindow.Call(uintptr(p.hwnd))
	_, _, _ = procInvalidateRect.Call(uintptr(p.hwnd), 0, 0)
	_, _, _ = procUpdateWindow.Call(uintptr(p.hwnd))
}

// Cleanup removes the tray icon and releases GDI resources.
func (p *Popup) Cleanup() {
	if p.tray != nil {
		p.tray.Remove()
	}
	DestroyAppIcon(p.hIcon)
}

func (p *Popup) scale(px int32) int32 {
	if p.dpi <= 0 {
		return px
	}
	return (px * p.dpi) / 96
}

func (p *Popup) centerOnWorkArea() {
	p.dpi = GetWindowDPI(p.hwnd)
	w := p.scale(baseWidth)
	h := p.scale(baseHeight)

	var wa RECT
	r, _, _ := procSystemParametersInfoW.Call(SPI_GETWORKAREA, 0, uintptr(unsafe.Pointer(&wa)), 0)
	var x, y int32
	if r != 0 {
		x = wa.Left + (wa.Right-wa.Left-w)/2
		y = wa.Top + (wa.Bottom-wa.Top-h)/2
	} else {
		sw, _, _ := procGetSystemMetrics.Call(0)
		sh, _, _ := procGetSystemMetrics.Call(1)
		x = (int32(sw) - w) / 2
		y = (int32(sh) - h) / 2
	}
	_, _, _ = procSetWindowPos.Call(uintptr(p.hwnd), 0, uintptr(x), uintptr(y), uintptr(w), uintptr(h), SWP_NOZORDER)
}

func popupWndProc(hwnd windows.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	p := activePopup
	if p == nil {
		r, _, _ := procDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
		return r
	}

	switch msg {
	case WM_ERASEBKGND:
		return 1

	case WM_SETTINGCHANGE:
		if p.cfg.ThemeMode() == theme.ModeAuto {
			p.palette = theme.Resolve(theme.ModeAuto)
			SetRoundedCorners(hwnd, p.palette.IsDark)
			_, _, _ = procInvalidateRect.Call(uintptr(hwnd), 0, 0)
		}
		return 0

	case WM_APP_REFRESH:
		snap := p.watcher.Snapshot()
		tip := fmt.Sprintf("DiskTracker — C:\\ Free: %s", formatBytes(snap.FreeBytes))
		if snap.Paused {
			tip = "DiskTracker — Paused"
		}
		if p.tray != nil && tip != p.lastTooltip {
			p.tray.SetTooltip(tip)
			p.lastTooltip = tip
		}
		if vis, _, _ := procIsWindowVisible.Call(uintptr(hwnd)); vis != 0 {
			_, _, _ = procInvalidateRect.Call(uintptr(hwnd), 0, 0)
		}
		return 0

	case tray.WM_APP_TRAY:
		switch uint32(lParam) {
		case tray.WM_LBUTTONUP:
			p.Toggle()
		case tray.WM_RBUTTONUP:
			cmd := p.tray.ShowContextMenu(p.watcher.IsPaused())
			switch cmd {
			case tray.CmdOpen:
				p.Show()
			case tray.CmdPause:
				p.watcher.SetPaused(!p.watcher.IsPaused())
				p.Refresh()
			case tray.CmdClear:
				_ = p.store.Clear()
				p.scrollY = 0
				p.Refresh()
			case tray.CmdExit:
				p.Cleanup()
				if p.onExit != nil {
					p.onExit()
				}
				_, _, _ = procPostQuitMessage.Call(0)
			}
		}
		return 0

	case WM_NCHITTEST:
		sx := int32(int16(lParam & 0xFFFF))
		sy := int32(int16((lParam >> 16) & 0xFFFF))
		var wr RECT
		_, _, _ = procGetWindowRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&wr)))
		cx := sx - wr.Left
		cy := sy - wr.Top
		headerH := p.scale(48)
		if cy >= 0 && cy <= headerH && !ptInRect(cx, cy, p.closeRect) && !ptInRect(cx, cy, p.pauseRect) && !ptInRect(cx, cy, p.themeRect) {
			return HTCAPTION
		}
		return HTCLIENT

	case WM_MOUSEMOVE:
		if !p.trackingMove {
			tme := TRACKMOUSEEVENT{
				CbSize:    uint32(unsafe.Sizeof(TRACKMOUSEEVENT{})),
				DwFlags:   TME_LEAVE,
				HwndTrack: hwnd,
			}
			_, _, _ = procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
			p.trackingMove = true
		}
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))
		p.updateHover(x, y)
		return 0

	case WM_MOUSELEAVE:
		p.trackingMove = false
		if p.hoverCard != -1 || p.hoverEye != -1 || p.hoverFile != -1 || p.hoverClose || p.hoverClear || p.hoverRefresh || p.hoverFolderBtn || p.hoverPause || p.hoverTheme || p.hoverBack {
			p.hoverCard = -1
			p.hoverEye = -1
			p.hoverFile = -1
			p.hoverClose = false
			p.hoverClear = false
			p.hoverRefresh = false
			p.hoverFolderBtn = false
			p.hoverPause = false
			p.hoverTheme = false
			p.hoverBack = false
			_, _, _ = procInvalidateRect.Call(uintptr(hwnd), 0, 0)
		}
		return 0

	case WM_LBUTTONUP:
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))
		p.handleClick(x, y)
		return 0

	case WM_MOUSEWHEEL:
		delta := int32(int16((wParam >> 16) & 0xFFFF))
		step := p.scale(40)
		if delta > 0 {
			p.scrollY -= step
		} else {
			p.scrollY += step
		}
		if p.scrollY < 0 {
			p.scrollY = 0
		}
		if p.scrollY > p.maxScroll {
			p.scrollY = p.maxScroll
		}
		_, _, _ = procInvalidateRect.Call(uintptr(hwnd), 0, 0)
		return 0

	case WM_PAINT:
		p.paint(hwnd)
		return 0

	case WM_CLOSE:
		_, _, _ = procShowWindow.Call(uintptr(hwnd), SW_HIDE)
		TrimWorkingSet()
		return 0

	case WM_DESTROY:
		p.Cleanup()
		_, _, _ = procPostQuitMessage.Call(0)
		return 0
	}

	r, _, _ := procDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}

func (p *Popup) updateHover(x, y int32) {
	newClose := ptInRect(x, y, p.closeRect)
	newPause := ptInRect(x, y, p.pauseRect)
	newTheme := ptInRect(x, y, p.themeRect)
	newFolder := ptInRect(x, y, p.folderBtnRect)
	newRefresh := ptInRect(x, y, p.refreshRect)
	newClear := ptInRect(x, y, p.clearRect)
	newBack := p.detailEventID != "" && ptInRect(x, y, p.backRect)

	newEye := -1
	newCard := -1
	newFile := -1
	if p.detailEventID != "" {
		for i, f := range p.fileHits {
			if ptInRect(x, y, f.rect) {
				newFile = i
				break
			}
		}
	} else {
		for i, e := range p.eyeHits {
			if ptInRect(x, y, e.rect) {
				newEye = i
				break
			}
		}
		if newEye == -1 {
			for i, c := range p.cardHits {
				if ptInRect(x, y, c.rect) {
					newCard = i
					break
				}
			}
		}
	}

	if newClose != p.hoverClose || newPause != p.hoverPause || newTheme != p.hoverTheme ||
		newFolder != p.hoverFolderBtn || newRefresh != p.hoverRefresh || newClear != p.hoverClear ||
		newBack != p.hoverBack || newEye != p.hoverEye || newCard != p.hoverCard || newFile != p.hoverFile {
		p.hoverClose = newClose
		p.hoverPause = newPause
		p.hoverTheme = newTheme
		p.hoverFolderBtn = newFolder
		p.hoverRefresh = newRefresh
		p.hoverClear = newClear
		p.hoverBack = newBack
		p.hoverEye = newEye
		p.hoverCard = newCard
		p.hoverFile = newFile
		_, _, _ = procInvalidateRect.Call(uintptr(p.hwnd), 0, 0)
	}
}

func (p *Popup) handleClick(x, y int32) {
	if ptInRect(x, y, p.closeRect) {
		_, _, _ = procShowWindow.Call(uintptr(p.hwnd), SW_HIDE)
		TrimWorkingSet()
		return
	}
	if ptInRect(x, y, p.themeRect) {
		next := theme.NextMode(p.cfg.ThemeMode())
		_ = p.cfg.SetThemeMode(next)
		p.palette = theme.Resolve(next)
		SetRoundedCorners(p.hwnd, p.palette.IsDark)
		_, _, _ = procInvalidateRect.Call(uintptr(p.hwnd), 0, 0)
		return
	}
	if ptInRect(x, y, p.pauseRect) {
		p.watcher.SetPaused(!p.watcher.IsPaused())
		p.Refresh()
		return
	}
	if ptInRect(x, y, p.folderBtnRect) {
		OpenInExplorer(p.store.Dir())
		return
	}
	if ptInRect(x, y, p.refreshRect) {
		_ = p.store.Reload()
		p.watcher.RefreshNow()
		_, _, _ = procInvalidateRect.Call(uintptr(p.hwnd), 0, 0)
		return
	}
	if ptInRect(x, y, p.clearRect) {
		_ = p.store.Clear()
		p.detailEventID = ""
		p.scrollY = 0
		p.Refresh()
		return
	}

	if p.detailEventID != "" {
		if ptInRect(x, y, p.backRect) {
			p.detailEventID = ""
			p.scrollY = 0
			_, _, _ = procInvalidateRect.Call(uintptr(p.hwnd), 0, 0)
			return
		}
		for _, f := range p.fileHits {
			if ptInRect(x, y, f.rect) {
				if strings.HasPrefix(strings.ToUpper(f.folder), `C:\`) {
					OpenInExplorer(f.folder)
				}
				return
			}
		}
		return
	}

	for _, e := range p.eyeHits {
		if ptInRect(x, y, e.rect) {
			p.detailEventID = e.eventID
			p.scrollY = 0
			_, _, _ = procInvalidateRect.Call(uintptr(p.hwnd), 0, 0)
			return
		}
	}
	for _, c := range p.cardHits {
		if ptInRect(x, y, c.rect) {
			if strings.HasPrefix(strings.ToUpper(c.folder), `C:\`) {
				OpenInExplorer(c.folder)
			}
			return
		}
	}
}

func (p *Popup) paint(hwnd windows.Handle) {
	var ps PAINTSTRUCT
	hdcScreen, _, _ := procBeginPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
	if hdcScreen == 0 {
		return
	}
	defer procEndPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))

	var rc RECT
	_, _, _ = procGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&rc)))
	w := rc.Right - rc.Left
	h := rc.Bottom - rc.Top
	if w <= 0 || h <= 0 {
		return
	}

	// Double-buffer in memory DC to eliminate flicker.
	memDC, _, _ := procCreateCompatibleDC.Call(hdcScreen)
	memBmp, _, _ := procCreateCompatibleBitmap.Call(hdcScreen, uintptr(w), uintptr(h))
	oldBmp, _, _ := procSelectObject.Call(memDC, memBmp)
	defer func() {
		_, _, _ = procSelectObject.Call(memDC, oldBmp)
		_, _, _ = procDeleteObject.Call(memBmp)
		_, _, _ = procDeleteDC.Call(memDC)
	}()

	hdc := windows.Handle(memDC)
	_, _, _ = procSetBkMode.Call(uintptr(hdc), TRANSPARENT)

	pal := p.palette
	fillSolid(hdc, rc, pal.Bg)
	drawBorder(hdc, rc, pal.Border)

	pad := p.scale(16)
	headerH := p.scale(48)

	// Fonts
	fTitle := CreateUIFont(-p.scale(15), FW_BOLD)
	fBody := CreateUIFont(-p.scale(13), FW_SEMIBOLD)
	fSub := CreateUIFont(-p.scale(12), FW_NORMAL)
	fSmall := CreateUIFont(-p.scale(11), FW_NORMAL)
	defer func() {
		_, _, _ = procDeleteObject.Call(uintptr(fTitle))
		_, _, _ = procDeleteObject.Call(uintptr(fBody))
		_, _, _ = procDeleteObject.Call(uintptr(fSub))
		_, _, _ = procDeleteObject.Call(uintptr(fSmall))
	}()

	// 1. Header (draggable)
	oldFont, _, _ := procSelectObject.Call(uintptr(hdc), uintptr(fTitle))
	defer procSelectObject.Call(uintptr(hdc), oldFont)

	titleRC := RECT{Left: pad, Top: 0, Right: w - p.scale(206), Bottom: headerH}
	DrawTextLine(hdc, "DiskTracker  ·  C:\\", &titleRC, pal.TextPrimary, DT_LEFT|DT_VCENTER|DT_SINGLELINE|DT_NOPREFIX)

	snap := p.watcher.Snapshot()

	// Theme toggle pill (Auto / Dark / Light)
	p.themeRect = RECT{Left: w - p.scale(196), Top: p.scale(12), Right: w - p.scale(124), Bottom: p.scale(36)}
	themeBg := pal.Surface
	if p.hoverTheme {
		themeBg = pal.SurfaceHover
	}
	drawRoundedBox(hdc, p.themeRect, themeBg, pal.Border, p.scale(10))
	_, _, _ = procSelectObject.Call(uintptr(hdc), uintptr(fSmall))
	DrawTextLine(hdc, "Theme: "+theme.Label(p.cfg.ThemeMode()), &p.themeRect, pal.TextSecondary, DT_CENTER|DT_VCENTER|DT_SINGLELINE)

	// Pause / Active pill
	p.pauseRect = RECT{Left: w - p.scale(116), Top: p.scale(12), Right: w - p.scale(48), Bottom: p.scale(36)}
	pauseBg := pal.DecreaseBg
	pauseFg := pal.DecreaseFg
	pauseLabel := "Active"
	if snap.Paused {
		pauseBg = pal.IncreaseBg
		pauseFg = pal.IncreaseFg
		pauseLabel = "Paused"
	}
	if p.hoverPause {
		pauseBg = pal.SurfaceHover
	}
	drawRoundedBox(hdc, p.pauseRect, pauseBg, pal.Border, p.scale(10))
	_, _, _ = procSelectObject.Call(uintptr(hdc), uintptr(fSmall))
	DrawTextLine(hdc, pauseLabel, &p.pauseRect, pauseFg, DT_CENTER|DT_VCENTER|DT_SINGLELINE)

	// Close (Hide to tray) button
	p.closeRect = RECT{Left: w - p.scale(40), Top: p.scale(12), Right: w - pad, Bottom: p.scale(36)}
	if p.hoverClose {
		drawRoundedBox(hdc, p.closeRect, pal.SurfaceHover, pal.Border, p.scale(8))
	}
	_, _, _ = procSelectObject.Call(uintptr(hdc), uintptr(fBody))
	DrawTextLine(hdc, "×", &p.closeRect, pal.TextSecondary, DT_CENTER|DT_VCENTER|DT_SINGLELINE)

	// 2. Drive C:\ Summary Card
	summaryRC := RECT{Left: pad, Top: headerH, Right: w - pad, Bottom: headerH + p.scale(72)}
	drawRoundedBox(hdc, summaryRC, pal.Surface, pal.Border, p.scale(10))

	_, _, _ = procSelectObject.Call(uintptr(hdc), uintptr(fBody))
	freeText := fmt.Sprintf("Free: %s / %s", formatBytes(snap.FreeBytes), formatBytes(snap.TotalBytes))
	line1 := RECT{Left: summaryRC.Left + p.scale(12), Top: summaryRC.Top + p.scale(10), Right: summaryRC.Right - p.scale(12), Bottom: summaryRC.Top + p.scale(28)}
	DrawTextLine(hdc, freeText, &line1, pal.TextPrimary, DT_LEFT|DT_VCENTER|DT_SINGLELINE)

	// Usage bar
	barRC := RECT{Left: summaryRC.Left + p.scale(12), Top: summaryRC.Top + p.scale(34), Right: summaryRC.Right - p.scale(12), Bottom: summaryRC.Top + p.scale(42)}
	drawRoundedBox(hdc, barRC, pal.BarBg, pal.BarBg, p.scale(4))
	if snap.TotalBytes > 0 {
		fillW := int32(float64(barRC.Right-barRC.Left) * (float64(snap.UsedBytes) / float64(snap.TotalBytes)))
		if fillW < p.scale(6) {
			fillW = p.scale(6)
		}
		fillRC := RECT{Left: barRC.Left, Top: barRC.Top, Right: barRC.Left + fillW, Bottom: barRC.Bottom}
		drawRoundedBox(hdc, fillRC, pal.BarFill, pal.BarFill, p.scale(4))
	}

	_, _, _ = procSelectObject.Call(uintptr(hdc), uintptr(fSmall))
	cycleText := fmt.Sprintf("Cycle delta: %s  (logs trigger at ±500 MB)", formatSignedBytes(snap.CycleDeltaBytes))
	line2 := RECT{Left: summaryRC.Left + p.scale(12), Top: summaryRC.Top + p.scale(48), Right: summaryRC.Right - p.scale(12), Bottom: summaryRC.Top + p.scale(66)}
	DrawTextLine(hdc, cycleText, &line2, pal.TextSecondary, DT_LEFT|DT_VCENTER|DT_SINGLELINE|DT_END_ELLIPSIS)

	// 3. Log List or Detail View Area
	listTop := summaryRC.Bottom + p.scale(12)
	footerH := p.scale(46)
	listBottom := h - footerH

	events := p.store.List()
	p.cardHits = p.cardHits[:0]
	p.eyeHits = p.eyeHits[:0]
	p.fileHits = p.fileHits[:0]

	var detailEv *monitor.FluctuationEvent
	if p.detailEventID != "" {
		for i := range events {
			if events[i].ID == p.detailEventID {
				detailEv = &events[i]
				break
			}
		}
		if detailEv == nil {
			p.detailEventID = ""
		}
	}

	if detailEv != nil {
		p.paintDetailView(hdc, pal, pad, w, listTop, listBottom, detailEv, fBody, fSmall)
	} else {
		p.paintLogList(hdc, pal, pad, w, listTop, listBottom, events, fBody, fSmall)
	}

	// 4. Footer
	footerTop := h - footerH
	footerBgRC := RECT{Left: 1, Top: footerTop, Right: w - 1, Bottom: h - 1}
	fillSolid(hdc, footerBgRC, pal.Bg)

	_, _, _ = procSelectObject.Call(uintptr(hdc), uintptr(fSmall))
	ramMB := CurrentWorkingSetMB()
	statsText := fmt.Sprintf("%d logs (>= 500 MB)  ·  RAM: %.1f MB", len(events), ramMB)
	statsRC := RECT{Left: pad, Top: footerTop, Right: w - p.scale(224), Bottom: h}
	DrawTextLine(hdc, statsText, &statsRC, pal.TextMuted, DT_LEFT|DT_VCENTER|DT_SINGLELINE|DT_END_ELLIPSIS)

	// Folder icon button ("mục chứa logs")
	p.folderBtnRect = RECT{Left: w - p.scale(216), Top: footerTop + p.scale(10), Right: w - p.scale(186), Bottom: h - p.scale(10)}
	folderBg := pal.Surface
	folderFg := pal.TextSecondary
	if p.hoverFolderBtn {
		folderBg = pal.SurfaceHover
		folderFg = pal.Accent
	}
	drawRoundedBox(hdc, p.folderBtnRect, folderBg, pal.Border, p.scale(6))
	drawFolderIcon(hdc, p.folderBtnRect, folderFg, folderBg, p.scale)

	p.refreshRect = RECT{Left: w - p.scale(178), Top: footerTop + p.scale(10), Right: w - p.scale(108), Bottom: h - p.scale(10)}
	refreshBg := pal.Surface
	if p.hoverRefresh {
		refreshBg = pal.SurfaceHover
	}
	drawRoundedBox(hdc, p.refreshRect, refreshBg, pal.Border, p.scale(6))
	DrawTextLine(hdc, "Refresh", &p.refreshRect, pal.Accent, DT_CENTER|DT_VCENTER|DT_SINGLELINE)

	p.clearRect = RECT{Left: w - p.scale(100), Top: footerTop + p.scale(10), Right: w - pad, Bottom: h - p.scale(10)}
	clearBg := pal.Surface
	if p.hoverClear {
		clearBg = pal.SurfaceHover
	}
	drawRoundedBox(hdc, p.clearRect, clearBg, pal.Border, p.scale(6))
	DrawTextLine(hdc, "Clear Logs", &p.clearRect, pal.Danger, DT_CENTER|DT_VCENTER|DT_SINGLELINE)

	// Hover tooltip for folder icon
	if p.hoverFolderBtn {
		tipW := p.scale(106)
		tipH := p.scale(24)
		cx := (p.folderBtnRect.Left + p.folderBtnRect.Right) / 2
		tipLeft := cx - tipW/2
		if tipLeft < pad {
			tipLeft = pad
		}
		tipRC := RECT{
			Left:   tipLeft,
			Top:    p.folderBtnRect.Top - tipH - p.scale(6),
			Right:  tipLeft + tipW,
			Bottom: p.folderBtnRect.Top - p.scale(6),
		}
		drawRoundedBox(hdc, tipRC, pal.SurfaceHover, pal.Accent, p.scale(6))
		_, _, _ = procSelectObject.Call(uintptr(hdc), uintptr(fSmall))
		DrawTextLine(hdc, "mục chứa logs", &tipRC, pal.TextPrimary, DT_CENTER|DT_VCENTER|DT_SINGLELINE)
	}

	_, _, _ = procBitBlt.Call(hdcScreen, 0, 0, uintptr(w), uintptr(h), memDC, 0, 0, SRCCOPY)
}

func (p *Popup) paintLogList(hdc windows.Handle, pal theme.Palette, pad, w, listTop, listBottom int32, events []monitor.FluctuationEvent, fBody, fSmall windows.Handle) {
	cardH := p.scale(74)
	cardGap := p.scale(8)
	totalContentH := int32(len(events))*(cardH+cardGap) - cardGap
	if totalContentH < 0 {
		totalContentH = 0
	}
	viewH := listBottom - listTop
	p.maxScroll = totalContentH - viewH
	if p.maxScroll < 0 {
		p.maxScroll = 0
	}
	if p.scrollY > p.maxScroll {
		p.scrollY = p.maxScroll
	}

	if len(events) == 0 {
		emptyRC := RECT{Left: pad, Top: listTop + p.scale(40), Right: w - pad, Bottom: listTop + p.scale(120)}
		_, _, _ = procSelectObject.Call(uintptr(hdc), uintptr(fBody))
		DrawTextLine(hdc, "No >= 500 MB fluctuations recorded yet", &emptyRC, pal.TextSecondary, DT_CENTER|DT_SINGLELINE)
		emptySub := RECT{Left: pad, Top: listTop + p.scale(66), Right: w - pad, Bottom: listTop + p.scale(110)}
		_, _, _ = procSelectObject.Call(uintptr(hdc), uintptr(fSmall))
		DrawTextLine(hdc, "Minor changes (< 500 MB) are automatically discarded.", &emptySub, pal.TextMuted, DT_CENTER|DT_SINGLELINE)
		return
	}

	for i, ev := range events {
		cy := listTop + int32(i)*(cardH+cardGap) - p.scrollY
		if cy+cardH < listTop || cy > listBottom {
			continue
		}
		cardRC := RECT{Left: pad, Top: cy, Right: w - pad, Bottom: cy + cardH}
		bg := pal.Surface
		if p.hoverCard == len(p.cardHits) {
			bg = pal.SurfaceHover
		}
		drawRoundedBox(hdc, cardRC, bg, pal.Border, p.scale(8))

		// Badge (+572.4 MB / -511.8 MB)
		badgeBg := pal.IncreaseBg
		badgeFg := pal.IncreaseFg
		if ev.Direction == monitor.DirectionDecrease {
			badgeBg = pal.DecreaseBg
			badgeFg = pal.DecreaseFg
		}
		badgeRC := RECT{Left: cardRC.Left + p.scale(10), Top: cardRC.Top + p.scale(10), Right: cardRC.Left + p.scale(92), Bottom: cardRC.Top + p.scale(32)}
		drawRoundedBox(hdc, badgeRC, badgeBg, badgeBg, p.scale(6))
		_, _, _ = procSelectObject.Call(uintptr(hdc), uintptr(fSmall))
		DrawTextLine(hdc, formatSignedBytes(ev.DeltaBytes), &badgeRC, badgeFg, DT_CENTER|DT_VCENTER|DT_SINGLELINE)

		// Eye icon button (top-right of card)
		eyeRC := RECT{Left: cardRC.Right - p.scale(34), Top: cardRC.Top + p.scale(9), Right: cardRC.Right - p.scale(10), Bottom: cardRC.Top + p.scale(31)}
		eyeBg := bg
		eyeFg := pal.TextSecondary
		if p.hoverEye == len(p.eyeHits) {
			eyeBg = pal.SurfaceHover
			eyeFg = pal.Accent
		}
		drawRoundedBox(hdc, eyeRC, eyeBg, pal.Border, p.scale(6))
		drawEyeIcon(hdc, eyeRC, eyeFg, eyeBg, p.scale)

		// Timestamp (left of Eye button)
		timeRC := RECT{Left: badgeRC.Right + p.scale(8), Top: cardRC.Top + p.scale(10), Right: eyeRC.Left - p.scale(8), Bottom: cardRC.Top + p.scale(32)}
		DrawTextLine(hdc, ev.Timestamp.Local().Format("2006-01-02 15:04:05"), &timeRC, pal.TextMuted, DT_RIGHT|DT_VCENTER|DT_SINGLELINE)

		// Primary Folder (clickable)
		_, _, _ = procSelectObject.Call(uintptr(hdc), uintptr(fBody))
		folderRC := RECT{Left: cardRC.Left + p.scale(10), Top: cardRC.Top + p.scale(34), Right: cardRC.Right - p.scale(10), Bottom: cardRC.Top + p.scale(52)}
		DrawTextLine(hdc, ev.PrimaryFolder, &folderRC, pal.Accent, DT_LEFT|DT_VCENTER|DT_SINGLELINE|DT_END_ELLIPSIS|DT_NOPREFIX)

		// Cause Summary
		_, _, _ = procSelectObject.Call(uintptr(hdc), uintptr(fSmall))
		causeRC := RECT{Left: cardRC.Left + p.scale(10), Top: cardRC.Top + p.scale(52), Right: cardRC.Right - p.scale(10), Bottom: cardRC.Top + p.scale(68)}
		DrawTextLine(hdc, ev.CauseSummary, &causeRC, pal.TextSecondary, DT_LEFT|DT_VCENTER|DT_SINGLELINE|DT_END_ELLIPSIS|DT_NOPREFIX)

		p.cardHits = append(p.cardHits, cardHit{rect: cardRC, folder: ev.PrimaryFolder})
		p.eyeHits = append(p.eyeHits, eyeHit{rect: eyeRC, eventID: ev.ID})
	}
}

func (p *Popup) paintDetailView(hdc windows.Handle, pal theme.Palette, pad, w, listTop, listBottom int32, ev *monitor.FluctuationEvent, fBody, fSmall windows.Handle) {
	// Back button + summary bar
	p.backRect = RECT{Left: pad, Top: listTop, Right: pad + p.scale(72), Bottom: listTop + p.scale(28)}
	backBg := pal.Surface
	if p.hoverBack {
		backBg = pal.SurfaceHover
	}
	drawRoundedBox(hdc, p.backRect, backBg, pal.Border, p.scale(6))
	_, _, _ = procSelectObject.Call(uintptr(hdc), uintptr(fSmall))
	DrawTextLine(hdc, "← Back", &p.backRect, pal.TextPrimary, DT_CENTER|DT_VCENTER|DT_SINGLELINE)

	badgeBg := pal.IncreaseBg
	badgeFg := pal.IncreaseFg
	if ev.Direction == monitor.DirectionDecrease {
		badgeBg = pal.DecreaseBg
		badgeFg = pal.DecreaseFg
	}
	badgeRC := RECT{Left: p.backRect.Right + p.scale(8), Top: listTop + p.scale(2), Right: p.backRect.Right + p.scale(86), Bottom: listTop + p.scale(26)}
	drawRoundedBox(hdc, badgeRC, badgeBg, badgeBg, p.scale(6))
	DrawTextLine(hdc, formatSignedBytes(ev.DeltaBytes), &badgeRC, badgeFg, DT_CENTER|DT_VCENTER|DT_SINGLELINE)

	hdrInfoRC := RECT{Left: badgeRC.Right + p.scale(8), Top: listTop, Right: w - pad, Bottom: listTop + p.scale(28)}
	DrawTextLine(hdc, ev.PrimaryFolder, &hdrInfoRC, pal.Accent, DT_LEFT|DT_VCENTER|DT_SINGLELINE|DT_END_ELLIPSIS|DT_NOPREFIX)

	filesTop := listTop + p.scale(36)
	files := ev.TopFiles
	if len(files) == 0 {
		p.maxScroll = 0
		p.scrollY = 0
		emptyRC := RECT{Left: pad, Top: filesTop + p.scale(36), Right: w - pad, Bottom: filesTop + p.scale(66)}
		_, _, _ = procSelectObject.Call(uintptr(hdc), uintptr(fBody))
		DrawTextLine(hdc, "No file-level details recorded for this log", &emptyRC, pal.TextSecondary, DT_CENTER|DT_SINGLELINE)
		emptySub := RECT{Left: pad, Top: filesTop + p.scale(62), Right: w - pad, Bottom: filesTop + p.scale(90)}
		_, _, _ = procSelectObject.Call(uintptr(hdc), uintptr(fSmall))
		DrawTextLine(hdc, "Older log or protected system folder.", &emptySub, pal.TextMuted, DT_CENTER|DT_SINGLELINE)
		return
	}

	rowH := p.scale(52)
	rowGap := p.scale(6)
	totalH := int32(len(files))*(rowH+rowGap) - rowGap
	if totalH < 0 {
		totalH = 0
	}
	viewH := listBottom - filesTop
	p.maxScroll = totalH - viewH
	if p.maxScroll < 0 {
		p.maxScroll = 0
	}
	if p.scrollY > p.maxScroll {
		p.scrollY = p.maxScroll
	}

	for i, fc := range files {
		ry := filesTop + int32(i)*(rowH+rowGap) - p.scrollY
		if ry+rowH < filesTop || ry > listBottom {
			continue
		}
		rowRC := RECT{Left: pad, Top: ry, Right: w - pad, Bottom: ry + rowH}
		bg := pal.Surface
		if p.hoverFile == len(p.fileHits) {
			bg = pal.SurfaceHover
		}
		drawRoundedBox(hdc, rowRC, bg, pal.Border, p.scale(8))

		// Action badge (Created / Modified / Deleted)
		actBg := pal.IncreaseBg
		actFg := pal.IncreaseFg
		actLabel := "+ Created"
		switch fc.Action {
		case monitor.ActionDeleted:
			actBg = pal.DecreaseBg
			actFg = pal.DecreaseFg
			actLabel = "- Deleted"
		case monitor.ActionModified:
			actBg = pal.SurfaceHover
			actFg = pal.Accent
			actLabel = "~ Modified"
		}
		actRC := RECT{Left: rowRC.Left + p.scale(10), Top: rowRC.Top + p.scale(8), Right: rowRC.Left + p.scale(82), Bottom: rowRC.Top + p.scale(26)}
		drawRoundedBox(hdc, actRC, actBg, actBg, p.scale(5))
		_, _, _ = procSelectObject.Call(uintptr(hdc), uintptr(fSmall))
		DrawTextLine(hdc, actLabel, &actRC, actFg, DT_CENTER|DT_VCENTER|DT_SINGLELINE)

		// Size delta
		sizeText := formatSignedBytes(fc.DeltaBytes)
		if fc.DeltaBytes == 0 && fc.Action == monitor.ActionDeleted {
			sizeText = "size unknown"
		}
		sizeRC := RECT{Left: actRC.Right + p.scale(8), Top: rowRC.Top + p.scale(8), Right: rowRC.Right - p.scale(10), Bottom: rowRC.Top + p.scale(26)}
		DrawTextLine(hdc, sizeText, &sizeRC, pal.TextSecondary, DT_RIGHT|DT_VCENTER|DT_SINGLELINE)

		// File path
		_, _, _ = procSelectObject.Call(uintptr(hdc), uintptr(fSmall))
		pathRC := RECT{Left: rowRC.Left + p.scale(10), Top: rowRC.Top + p.scale(28), Right: rowRC.Right - p.scale(10), Bottom: rowRC.Top + p.scale(46)}
		DrawTextLine(hdc, fc.Path, &pathRC, pal.TextPrimary, DT_LEFT|DT_VCENTER|DT_SINGLELINE|DT_PATH_ELLIPSIS|DT_NOPREFIX)

		p.fileHits = append(p.fileHits, cardHit{rect: rowRC, folder: filepath.Dir(fc.Path)})
	}
}

func drawEyeIcon(hdc windows.Handle, rc RECT, fgColor, bgColor uint32, scale func(int32) int32) {
	cx := (rc.Left + rc.Right) / 2
	cy := (rc.Top + rc.Bottom) / 2
	rx := scale(7)
	ry := scale(4)
	if rx < 4 {
		rx = 4
	}
	if ry < 3 {
		ry = 3
	}

	pen, _, _ := procCreatePen.Call(PS_SOLID, 1, uintptr(fgColor))
	nullBr, _, _ := procGetStockObject.Call(NULL_BRUSH)
	oldPen, _, _ := procSelectObject.Call(uintptr(hdc), pen)
	oldBr, _, _ := procSelectObject.Call(uintptr(hdc), nullBr)
	_, _, _ = procEllipse.Call(uintptr(hdc), uintptr(cx-rx), uintptr(cy-ry), uintptr(cx+rx), uintptr(cy+ry))
	_, _, _ = procSelectObject.Call(uintptr(hdc), oldBr)
	_, _, _ = procSelectObject.Call(uintptr(hdc), oldPen)
	_, _, _ = procDeleteObject.Call(pen)

	// Pupil dot
	pr := scale(2)
	if pr < 2 {
		pr = 2
	}
	brPupil, _, _ := procCreateSolidBrush.Call(uintptr(fgColor))
	penPupil, _, _ := procCreatePen.Call(PS_SOLID, 1, uintptr(fgColor))
	oldBr2, _, _ := procSelectObject.Call(uintptr(hdc), brPupil)
	oldPen2, _, _ := procSelectObject.Call(uintptr(hdc), penPupil)
	_, _, _ = procEllipse.Call(uintptr(hdc), uintptr(cx-pr), uintptr(cy-pr), uintptr(cx+pr+1), uintptr(cy+pr+1))
	_, _, _ = procSelectObject.Call(uintptr(hdc), oldBr2)
	_, _, _ = procSelectObject.Call(uintptr(hdc), oldPen2)
	_, _, _ = procDeleteObject.Call(brPupil)
	_, _, _ = procDeleteObject.Call(penPupil)
	_ = bgColor
}

func drawFolderIcon(hdc windows.Handle, rc RECT, fgColor, bgColor uint32, scale func(int32) int32) {
	cx := (rc.Left + rc.Right) / 2
	cy := (rc.Top + rc.Bottom) / 2

	tab := RECT{Left: cx - scale(7), Top: cy - scale(5), Right: cx - scale(1), Bottom: cy - scale(2)}
	body := RECT{Left: cx - scale(7), Top: cy - scale(3), Right: cx + scale(7), Bottom: cy + scale(6)}

	brFg, _, _ := procCreateSolidBrush.Call(uintptr(fgColor))
	_, _, _ = procFillRect.Call(uintptr(hdc), uintptr(unsafe.Pointer(&tab)), brFg)
	_, _, _ = procDeleteObject.Call(brFg)

	drawRoundedBox(hdc, body, bgColor, fgColor, scale(2))
}

func fillSolid(hdc windows.Handle, rc RECT, color uint32) {
	br, _, _ := procCreateSolidBrush.Call(uintptr(color))
	_, _, _ = procFillRect.Call(uintptr(hdc), uintptr(unsafe.Pointer(&rc)), br)
	_, _, _ = procDeleteObject.Call(br)
}

func drawBorder(hdc windows.Handle, rc RECT, color uint32) {
	br, _, _ := procCreateSolidBrush.Call(uintptr(color))
	top := RECT{rc.Left, rc.Top, rc.Right, rc.Top + 1}
	bot := RECT{rc.Left, rc.Bottom - 1, rc.Right, rc.Bottom}
	lft := RECT{rc.Left, rc.Top, rc.Left + 1, rc.Bottom}
	rgt := RECT{rc.Right - 1, rc.Top, rc.Right, rc.Bottom}
	_, _, _ = procFillRect.Call(uintptr(hdc), uintptr(unsafe.Pointer(&top)), br)
	_, _, _ = procFillRect.Call(uintptr(hdc), uintptr(unsafe.Pointer(&bot)), br)
	_, _, _ = procFillRect.Call(uintptr(hdc), uintptr(unsafe.Pointer(&lft)), br)
	_, _, _ = procFillRect.Call(uintptr(hdc), uintptr(unsafe.Pointer(&rgt)), br)
	_, _, _ = procDeleteObject.Call(br)
}

func drawRoundedBox(hdc windows.Handle, rc RECT, fillColor, borderColor uint32, radius int32) {
	br, _, _ := procCreateSolidBrush.Call(uintptr(fillColor))
	pen, _, _ := procCreatePen.Call(PS_SOLID, 1, uintptr(borderColor))
	oldBr, _, _ := procSelectObject.Call(uintptr(hdc), br)
	oldPen, _, _ := procSelectObject.Call(uintptr(hdc), pen)
	_, _, _ = procRoundRect.Call(
		uintptr(hdc),
		uintptr(rc.Left),
		uintptr(rc.Top),
		uintptr(rc.Right),
		uintptr(rc.Bottom),
		uintptr(radius),
		uintptr(radius),
	)
	_, _, _ = procSelectObject.Call(uintptr(hdc), oldBr)
	_, _, _ = procSelectObject.Call(uintptr(hdc), oldPen)
	_, _, _ = procDeleteObject.Call(br)
	_, _, _ = procDeleteObject.Call(pen)
}

func ptInRect(x, y int32, rc RECT) bool {
	return x >= rc.Left && x <= rc.Right && y >= rc.Top && y <= rc.Bottom
}

func formatBytes(b uint64) string {
	const gib = 1024.0 * 1024.0 * 1024.0
	const mib = 1024.0 * 1024.0
	if float64(b) >= gib {
		return fmt.Sprintf("%.2f GB", float64(b)/gib)
	}
	return fmt.Sprintf("%.1f MB", float64(b)/mib)
}

func formatSignedBytes(b int64) string {
	sign := "+"
	abs := b
	if b < 0 {
		sign = "-"
		abs = -b
	}
	const gib = 1024.0 * 1024.0 * 1024.0
	const mib = 1024.0 * 1024.0
	if float64(abs) >= gib {
		return fmt.Sprintf("%s%.2f GB", sign, float64(abs)/gib)
	}
	return fmt.Sprintf("%s%.1f MB", sign, float64(abs)/mib)
}
