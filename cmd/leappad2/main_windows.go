// Hopper: Windows application shell. Everything visible is drawn
// by package ui into a pixel buffer; this file only owns the window.
package main

import (
	"fmt"
	"leapemu/dump"
	"leapemu/emu"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"leapemu/systems/flash"
	"leapemu/ui"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	comdlg32 = syscall.NewLazyDLL("comdlg32.dll")
	shell32x = syscall.NewLazyDLL("shell32.dll")

	pDragAcceptFiles = shell32x.NewProc("DragAcceptFiles")
	pDragQueryFileW  = shell32x.NewProc("DragQueryFileW")
	pDragQueryPoint  = shell32x.NewProc("DragQueryPoint")
	pDragFinish      = shell32x.NewProc("DragFinish")

	pRegisterClassExW   = user32.NewProc("RegisterClassExW")
	pCreateWindowExW    = user32.NewProc("CreateWindowExW")
	pDefWindowProcW     = user32.NewProc("DefWindowProcW")
	pGetMessageW        = user32.NewProc("GetMessageW")
	pTranslateMessage   = user32.NewProc("TranslateMessage")
	pDispatchMessageW   = user32.NewProc("DispatchMessageW")
	pPostQuitMessage    = user32.NewProc("PostQuitMessage")
	pBeginPaint         = user32.NewProc("BeginPaint")
	pEndPaint           = user32.NewProc("EndPaint")
	pInvalidateRect     = user32.NewProc("InvalidateRect")
	pSetTimer           = user32.NewProc("SetTimer")
	pLoadCursorW        = user32.NewProc("LoadCursorW")
	pSetCursor          = user32.NewProc("SetCursor")
	pGetCursorPos       = user32.NewProc("GetCursorPos")
	pLoadIconW          = user32.NewProc("LoadIconW")
	pAdjustWindowRect   = user32.NewProc("AdjustWindowRect")
	pGetClientRect      = user32.NewProc("GetClientRect")
	pSetProcessDPIAware = user32.NewProc("SetProcessDPIAware")
	pGetDC              = user32.NewProc("GetDC")
	pReleaseDC          = user32.NewProc("ReleaseDC")
	pMessageBoxW        = user32.NewProc("MessageBoxW")
	pDestroyWindow      = user32.NewProc("DestroyWindow")
	pEnumDisplaySetW    = user32.NewProc("EnumDisplaySettingsW")
	pSetFocus           = user32.NewProc("SetFocus")
	pGetDeviceCaps      = gdi32.NewProc("GetDeviceCaps")
	pSetDIBitsToDevice  = gdi32.NewProc("SetDIBitsToDevice")
	pGetModuleHandleW   = kernel32.NewProc("GetModuleHandleW")
	pGetOpenFileNameW   = comdlg32.NewProc("GetOpenFileNameW")
	pGetSystemMetrics   = user32.NewProc("GetSystemMetrics")
	pSetCapture         = user32.NewProc("SetCapture")
	pReleaseCapture     = user32.NewProc("ReleaseCapture")
	pSetWindowLongPtrW  = user32.NewProc("SetWindowLongPtrW")
	pSetWindowPos       = user32.NewProc("SetWindowPos")
	pGetWindowRect      = user32.NewProc("GetWindowRect")
	pMonitorFromWindow  = user32.NewProc("MonitorFromWindow")
	pGetMonitorInfoW    = user32.NewProc("GetMonitorInfoW")
	pShowWindow         = user32.NewProc("ShowWindow")
	pSetForegroundWnd   = user32.NewProc("SetForegroundWindow")
	pSetWindowTextW     = user32.NewProc("SetWindowTextW")
	pIsIconic           = user32.NewProc("IsIconic")
	pSendMessageW       = user32.NewProc("SendMessageW")
	pCreateIconFromRes  = user32.NewProc("CreateIconFromResourceEx")
	pScreenToClient     = user32.NewProc("ScreenToClient")
	shell32             = syscall.NewLazyDLL("shell32.dll")
	pShellExecuteW      = shell32.NewProc("ShellExecuteW")
	pSHBrowseForFolderW = shell32.NewProc("SHBrowseForFolderW")
	pSHGetPathFromIDLW  = shell32.NewProc("SHGetPathFromIDListW")
	ole32               = syscall.NewLazyDLL("ole32.dll")
	pCoTaskMemFree      = ole32.NewProc("CoTaskMemFree")
	pCoInitializeEx     = ole32.NewProc("CoInitializeEx")
	pSHGetFolderPathW   = shell32.NewProc("SHGetFolderPathW")
	pCreateMutexW       = kernel32.NewProc("CreateMutexW")
	pFindWindowW        = user32.NewProc("FindWindowW")
	dwmapi              = syscall.NewLazyDLL("dwmapi.dll")
	pDwmFlush           = dwmapi.NewProc("DwmFlush")
	pDwmTimingInfo      = dwmapi.NewProc("DwmGetCompositionTimingInfo")
)

const (
	wmDestroy       = 0x0002
	wmSize          = 0x0005
	wmPaint         = 0x000F
	wmClose         = 0x0010
	wmEraseBkgnd    = 0x0014
	wmGetMinMaxInfo = 0x0024
	wmKeyDown       = 0x0100
	wmKeyUp         = 0x0101
	wmSysKeyDown    = 0x0104
	wmSysKeyUp      = 0x0105
	wmChar          = 0x0102
	wmTimer         = 0x0113
	wmMouseMove     = 0x0200
	wmLButtonDown   = 0x0201
	wmLButtonUp     = 0x0202
	wmMouseWheel    = 0x020A
	wmRButtonDown   = 0x0204
	wmRButtonUp     = 0x0205
	wmSetCursor     = 0x0020
	wmSetIcon       = 0x0080
)

type wndClassEx struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type point struct{ x, y int32 }
type rect struct{ left, top, right, bottom int32 }

type msg struct {
	hwnd     uintptr
	message  uint32
	wParam   uintptr
	lParam   uintptr
	time     uint32
	pt       point
	lPrivate uint32
}

type paintStruct struct {
	hdc         uintptr
	fErase      int32
	rcPaint     rect
	fRestore    int32
	fIncUpdate  int32
	rgbReserved [32]byte
}

type bitmapInfoHeader struct {
	biSize          uint32
	biWidth         int32
	biHeight        int32
	biPlanes        uint16
	biBitCount      uint16
	biCompression   uint32
	biSizeImage     uint32
	biXPelsPerMeter int32
	biYPelsPerMeter int32
	biClrUsed       uint32
	biClrImportant  uint32
}

type openFileName struct {
	lStructSize       uint32
	hwndOwner         uintptr
	hInstance         uintptr
	lpstrFilter       *uint16
	lpstrCustomFilter *uint16
	nMaxCustFilter    uint32
	nFilterIndex      uint32
	lpstrFile         *uint16
	nMaxFile          uint32
	lpstrFileTitle    *uint16
	nMaxFileTitle     uint32
	lpstrInitialDir   *uint16
	lpstrTitle        *uint16
	flags             uint32
	nFileOffset       uint16
	nFileExtension    uint16
	lpstrDefExt       *uint16
	lCustData         uintptr
	lpfnHook          uintptr
	lpTemplateName    *uint16
	pvReserved        uintptr
	dwReserved        uint32
	flagsEx           uint32
}

var (
	app      *ui.App
	scale    = 1.0
	hInst    uintptr
	hwndMain uintptr
	hwndPlay uintptr
	appIcon  uintptr
)

// One of these per window: its drawing surface and repaint bookkeeping.
type surface struct {
	canvas    *ui.Canvas
	lastStamp uint64
	forceDraw bool
}

var mainSurf, playSurf = surface{forceDraw: true}, surface{forceDraw: true}

type monitorInfo struct {
	cbSize    uint32
	rcMonitor rect
	rcWork    rect
	dwFlags   uint32
}

const windowedStyle = 0x00CF0000 // WS_OVERLAPPEDWINDOW

var savedRect rect

// toggleFullscreen switches the play window between a normal window and a
// borderless one covering the monitor it is on.
func toggleFullscreen() {
	if hwndPlay == 0 {
		return
	}
	const gwlStyle = ^uintptr(15) // -16
	if !app.Fullscreen {
		pGetWindowRect.Call(hwndPlay, uintptr(unsafe.Pointer(&savedRect)))
		mon, _, _ := pMonitorFromWindow.Call(hwndPlay, 2) // nearest
		mi := monitorInfo{}
		mi.cbSize = uint32(unsafe.Sizeof(mi))
		if r, _, _ := pGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); r == 0 {
			return
		}
		app.Fullscreen = true
		pSetWindowLongPtrW.Call(hwndPlay, gwlStyle, 0x90000000) // WS_POPUP | WS_VISIBLE
		pSetWindowPos.Call(hwndPlay, 0, uintptr(mi.rcMonitor.left), uintptr(mi.rcMonitor.top),
			uintptr(mi.rcMonitor.right-mi.rcMonitor.left), uintptr(mi.rcMonitor.bottom-mi.rcMonitor.top), 0x0224)
	} else {
		app.Fullscreen = false
		pSetWindowLongPtrW.Call(hwndPlay, gwlStyle, windowedStyle|0x10000000)
		pSetWindowPos.Call(hwndPlay, 0, uintptr(savedRect.left), uintptr(savedRect.top),
			uintptr(savedRect.right-savedRect.left), uintptr(savedRect.bottom-savedRect.top), 0x0224)
	}
	playSurf.forceDraw = true
}

func utf16(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }

func messageBox(text string) {
	pMessageBoxW.Call(hwndMain, uintptr(unsafe.Pointer(utf16(text))), uintptr(unsafe.Pointer(utf16(ui.AppName))), 0x10)
}

// pickFile shows the open-file dialog. filters are pairs of description
// and pattern ("Packages", "*.lfp;*.zip").
func pickFile(title string, filters []string) string {
	buf := make([]uint16, 1024)
	filter := []uint16{}
	for _, part := range filters {
		u, _ := syscall.UTF16FromString(part)
		filter = append(filter, u...)
	}
	filter = append(filter, 0)
	ofn := openFileName{
		hwndOwner:   hwndMain,
		lpstrFilter: &filter[0],
		lpstrFile:   &buf[0],
		nMaxFile:    uint32(len(buf)),
		lpstrTitle:  utf16(title),
		flags:       0x00080000 | 0x00001000 | 0x00000800 | 0x00000008, // EXPLORER | FILEMUSTEXIST | PATHMUSTEXIST | NOCHANGEDIR
	}
	ofn.lStructSize = uint32(unsafe.Sizeof(ofn))
	r, _, _ := pGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	if r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

type browseInfo struct {
	hwndOwner      uintptr
	pidlRoot       uintptr
	pszDisplayName *uint16
	lpszTitle      *uint16
	ulFlags        uint32
	lpfn           uintptr
	lParam         uintptr
	iImage         int32
}

// pickFolder shows the folder dialog.
func pickFolder(title string) string {
	pCoInitializeEx.Call(0, 2) // apartment-threaded, as the dialog needs
	name := make([]uint16, 260)
	bi := browseInfo{
		hwndOwner:      hwndMain,
		pszDisplayName: &name[0],
		lpszTitle:      utf16(title),
		ulFlags:        0x0001 | 0x0040, // RETURNONLYFSDIRS | NEWDIALOGSTYLE
	}
	pidl, _, _ := pSHBrowseForFolderW.Call(uintptr(unsafe.Pointer(&bi)))
	if pidl == 0 {
		return ""
	}
	defer pCoTaskMemFree.Call(pidl)
	buf := make([]uint16, 1024)
	if r, _, _ := pSHGetPathFromIDLW.Call(pidl, uintptr(unsafe.Pointer(&buf[0]))); r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

// installUpdate swaps a downloaded and checked program in for this one and
// starts it. Windows lets a running program be renamed, not overwritten, so
// this one moves aside (it is deleted on the next start).
func installUpdate(newProgram string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	old := filepath.Join(filepath.Dir(exe), ui.AppName+".old.exe")
	os.Remove(old)
	if err := os.Rename(exe, old); err != nil {
		return err
	}
	if err := os.Rename(newProgram, exe); err != nil {
		os.Rename(old, exe) // put things back
		return err
	}
	app.PowerOff() // saves the tablet's storage
	if r, _, _ := pShellExecuteW.Call(0, uintptr(unsafe.Pointer(utf16("open"))), uintptr(unsafe.Pointer(utf16(exe))), 0, 0, 1); r <= 32 {
		messageBox("Hopper was updated. Start it again from its shortcut.")
	}
	os.Exit(0)
	return nil
}

// openURL opens a web page in the default browser (https only).
func openURL(u string) {
	if !strings.HasPrefix(u, "https://") {
		return
	}
	pShellExecuteW.Call(hwndMain, uintptr(unsafe.Pointer(utf16("open"))), uintptr(unsafe.Pointer(utf16(u))), 0, 0, 1)
}

// bringForward shows a window, restoring it if minimised.
func bringForward(hwnd uintptr) {
	if r, _, _ := pIsIconic.Call(hwnd); r != 0 {
		pShowWindow.Call(hwnd, 9) // SW_RESTORE
	} else {
		pShowWindow.Call(hwnd, 5) // SW_SHOW
	}
	pSetForegroundWnd.Call(hwnd)
}

// openPlay creates the play window (or brings the existing one forward).
func openPlay(title string) {
	caption := ui.AppName + " - " + title
	if hwndPlay != 0 {
		pSetWindowTextW.Call(hwndPlay, uintptr(unsafe.Pointer(utf16(caption))))
		bringForward(hwndPlay)
		return
	}
	// Sized for the picture as it is turned now, plus the control bar.
	cw, ch := int32(720*scale), int32((408+62)*scale)
	if app.Sess != nil && app.Sess.Upright() {
		cw, ch = int32(720*scale), int32((540+62)*scale) // a 4:3 picture
	} else if app.Set.Rotate&1 != 0 {
		cw, ch = int32(480*scale), int32((760+62)*scale)
	}
	sh, _, _ := pGetSystemMetrics.Call(1)
	if maxH := int32(sh) * 85 / 100; sh > 0 && ch > maxH {
		cw, ch = cw*maxH/ch, maxH
	}
	rc := rect{0, 0, cw, ch}
	pAdjustWindowRect.Call(uintptr(unsafe.Pointer(&rc)), windowedStyle, 0)
	const useDefault = 0x80000000
	h, _, _ := pCreateWindowExW.Call(0, uintptr(unsafe.Pointer(utf16("HopperPlayWindow"))), uintptr(unsafe.Pointer(utf16(caption))),
		windowedStyle|0x10000000, useDefault, useDefault, uintptr(rc.right-rc.left), uintptr(rc.bottom-rc.top), 0, 0, hInst, 0)
	if h == 0 {
		return
	}
	hwndPlay = h
	playSurf = surface{forceDraw: true}
	var cr rect
	pGetClientRect.Call(h, uintptr(unsafe.Pointer(&cr)))
	if cr.right > 0 && cr.bottom > 0 {
		playSurf.canvas = ui.NewCanvas(int(cr.right), int(cr.bottom))
	}
	pSetTimer.Call(h, 1, 16, 0)
	pSetForegroundWnd.Call(h)
	app.PlayOpened()
}

func closePlay() {
	if hwndPlay != 0 {
		pDestroyWindow.Call(hwndPlay)
	}
}

func openFolder(path string) {
	pShellExecuteW.Call(hwndMain, uintptr(unsafe.Pointer(utf16("open"))), uintptr(unsafe.Pointer(utf16(path))), 0, 0, 1)
}

func guard() {
	if r := recover(); r != nil {
		report := fmt.Sprintf("%v\n\n%s", r, debug.Stack())
		os.WriteFile(filepath.Join(dataDir(), "crash.log"), []byte(report), 0o644)
		messageBox(fmt.Sprintf("%s hit a problem and has to close.\n\n%v\n\nDetails were saved to crash.log in %s.", ui.AppName, r, dataDir()))
		os.Exit(1)
	}
}

func paint(hwnd uintptr, sf *surface, stamp func() uint64, draw func(*ui.Canvas)) {
	var ps paintStruct
	hdc, _, _ := pBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	if c := sf.canvas; c != nil {
		sf.lastStamp, sf.forceDraw = stamp(), false
		if sf == &playSurf {
			app.GPUScale = !presentOff && presentErr == "" && scaleErr == "" && app.GPUPresent() && os.Getenv("HOPPER_GPUSCALE") != "0"
		}
		draw(c)
		if sf == &playSurf && app.GPUPic.Valid && presentScaledPlay(hwnd, &app.GPUPic, c.W, c.H) {
			pEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
			return
		}
		if sf == &playSurf && app.GPUPic.Valid {
			// the card couldn't enlarge it: drawn again on the canvas
			app.GPUScale = false
			draw(c)
		}
		if sf == &playSurf && presentPlay(hwnd, c.Pix, c.W, c.H) {
			pEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
			return
		}
		bi := bitmapInfoHeader{biWidth: int32(c.W), biHeight: -int32(c.H), biPlanes: 1, biBitCount: 32}
		bi.biSize = uint32(unsafe.Sizeof(bi))
		pSetDIBitsToDevice.Call(hdc, 0, 0, uintptr(c.W), uintptr(c.H), 0, 0, 0, uintptr(c.H),
			uintptr(unsafe.Pointer(&c.Pix[0])), uintptr(unsafe.Pointer(&bi)), 0)
	}
	pEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
}

func keyMsg(m, wp, lp uintptr) bool {
	// Bit 30 of lParam marks keyboard auto-repeat.
	down := m == wmKeyDown || m == wmSysKeyDown
	if app.KeyEvent(uint32(wp), down, down && lp&(1<<30) != 0) {
		mainSurf.forceDraw, playSurf.forceDraw = true, true
		return true
	}
	return false
}

// wndProc is the library window.
func wndProc(hwnd, m, wp, lp uintptr) (ret uintptr) {
	defer guard()
	x, y := int(int16(lp&0xffff)), int(int16((lp>>16)&0xffff))
	switch uint32(m) {
	case wmEraseBkgnd:
		return 1
	case wmGetMinMaxInfo:
		mm := (*[10]int32)(unsafe.Pointer(lp))
		mm[6], mm[7] = int32(900*scale), int32(600*scale) // ptMinTrackSize
		return 0
	case wmSize:
		if w, h := int(lp&0xffff), int((lp>>16)&0xffff); w > 0 && h > 0 {
			mainSurf.canvas = ui.NewCanvas(w, h)
			mainSurf.forceDraw = true
		}
		return 0
	case wmTimer:
		if st := app.Stamp(); st != mainSurf.lastStamp || mainSurf.forceDraw {
			pInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0
	case wmMouseMove:
		app.MouseMove(x, y)
		return 0
	case wmMouseWheel:
		app.Wheel(int(int16(wp >> 16)))
		mainSurf.forceDraw = true
		return 0
	case wmLButtonUp:
		app.MouseUp(x, y)
		mainSurf.forceDraw = true
		return 0
	case wmKeyDown, wmKeyUp, wmSysKeyDown, wmSysKeyUp:
		if keyMsg(m, wp, lp) {
			return 0
		}
	case 0x0233: // WM_DROPFILES: a file dropped on the window (a picture for a game)
		var pt struct{ X, Y int32 }
		pDragQueryPoint.Call(wp, uintptr(unsafe.Pointer(&pt)))
		buf := make([]uint16, 1024)
		n, _, _ := pDragQueryFileW.Call(wp, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		pDragFinish.Call(wp)
		if n > 0 {
			app.DropFile(syscall.UTF16ToString(buf[:n]), int(pt.X), int(pt.Y))
			mainSurf.forceDraw = true
			pInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0
	case wmLButtonDown:
		pSetFocus.Call(hwnd)
		app.MouseDown(x, y)
		mainSurf.forceDraw = true
		pInvalidateRect.Call(hwnd, 0, 0)
		return 0
	case wmChar:
		app.Char(rune(wp))
		mainSurf.forceDraw = true // (the search shows what was typed at once)
		return 0
	case wmPaint:
		paint(hwnd, &mainSurf, app.Stamp, app.Draw)
		return 0
	case wmClose:
		app.PowerOff()
		pDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, m, wp, lp)
	return r
}

// setPointer gives the mouse over a Flash game's picture the pointer the
// game wants; false leaves it the window's arrow.
func setPointer(hwnd uintptr) bool {
	var pt struct{ X, Y int32 }
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	pScreenToClient.Call(hwnd, uintptr(unsafe.Pointer(&pt)))
	id := uintptr(0)
	switch app.PlayPointer(int(pt.X), int(pt.Y)) {
	case flash.PointerArrow:
		return false
	case flash.PointerHand:
		id = 32649 // IDC_HAND
	case flash.PointerText:
		id = 32513 // IDC_IBEAM
	}
	cursor := uintptr(0) // none
	if id != 0 {
		cursor, _, _ = pLoadCursorW.Call(0, id)
	}
	pSetCursor.Call(cursor)
	return true
}

// playProc is the window a game runs in.
func playProc(hwnd, m, wp, lp uintptr) (ret uintptr) {
	defer guard()
	x, y := int(int16(lp&0xffff)), int(int16((lp>>16)&0xffff))
	switch uint32(m) {
	case wmEraseBkgnd:
		return 1
	case wmGetMinMaxInfo:
		if app != nil && app.Fullscreen {
			break
		}
		mm := (*[10]int32)(unsafe.Pointer(lp))
		mm[6], mm[7] = int32(360*scale), int32(320*scale)
		return 0
	case wmSize:
		if w, h := int(lp&0xffff), int((lp>>16)&0xffff); w > 0 && h > 0 {
			playSurf.canvas = ui.NewCanvas(w, h)
			playSurf.forceDraw = true
		}
		return 0
	case wmTimer:
		if st := app.PlayStamp(); st != playSurf.lastStamp || playSurf.forceDraw {
			pInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0
	case wmMouseMove:
		app.PlayMouseMove(x, y)
		return 0
	case wmMouseWheel:
		app.PlayWheel(int(int16(wp >> 16)))
		return 0
	case wmRButtonDown, wmRButtonUp:
		app.PlayRight(x, y, m == wmRButtonDown)
		return 0
	case wmSetCursor:
		if lp&0xffff == 1 && setPointer(hwnd) { // over the window's inside
			return 1
		}
	case wmLButtonUp:
		pReleaseCapture.Call()
		app.PlayMouseUp(x, y)
		playSurf.forceDraw = true
		return 0
	case wmLButtonDown:
		pSetFocus.Call(hwnd)
		pSetCapture.Call(hwnd)
		app.PlayMouseDown(x, y)
		playSurf.forceDraw = true
		pInvalidateRect.Call(hwnd, 0, 0)
		return 0
	case wmKeyDown, wmKeyUp, wmSysKeyDown, wmSysKeyUp:
		if keyMsg(m, wp, lp) {
			return 0
		}
	case wmChar:
		app.PlayChar(rune(wp)) // typing into a game's text field
		playSurf.forceDraw = true
		return 0
	case wmPaint:
		t0 := time.Now()
		paint(hwnd, &playSurf, app.PlayStamp, app.DrawPlay)
		if sess := app.Sess; sess != nil {
			sess.Painted(time.Since(t0))
		}
		return 0
	case wmClose:
		pDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		// Closing the game's window switches the tablet off (and saves it).
		closePresenter()
		hwndPlay = 0
		app.Fullscreen = false
		app.PlayClosed()
		mainSurf.forceDraw = true
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, m, wp, lp)
	return r
}

func appDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(exe)
}

// dataDir is where Hopper keeps firmware, games, storage and settings.
// A Hopper folder that already holds them (a copy unzipped by hand, like the
// owner's Desktop folder) keeps using itself. An installed Hopper keeps them
// in Documents\Hopper, so installing an update never touches them.
func dataDir() string {
	exe := appDir()
	for _, n := range []string{"portable.txt", "settings.json", "Firmware", "Storage"} {
		if _, err := os.Stat(filepath.Join(exe, n)); err == nil {
			return exe
		}
	}
	buf := make([]uint16, 260)
	docs := ""
	if r, _, _ := pSHGetFolderPathW.Call(0, 5, 0, 0, uintptr(unsafe.Pointer(&buf[0]))); r == 0 { // CSIDL_PERSONAL
		docs = syscall.UTF16ToString(buf)
	}
	if docs == "" {
		docs = filepath.Join(os.Getenv("USERPROFILE"), "Documents")
	}
	dir := filepath.Join(docs, ui.AppName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return exe
	}
	return dir
}

func main() {
	// Hopper run as administrator for one MobiGo USB step (the Dump page
	// starts it so; Windows lets only administrators use the drive that way)
	if len(os.Args) > 1 && os.Args[1] == "--mobigo-usb" {
		os.Exit(dump.MobiGoHelperMain(os.Args[2:]))
	}
	runtime.LockOSThread()
	dir := dataDir()
	// One Hopper at a time per data folder: two would write the same
	// tablet storage. A second start brings the first one forward.
	h := fnv32(strings.ToLower(dir))
	_, _, e := pCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(utf16(fmt.Sprintf("Local\\HopperData-%08x", h)))))
	if e == syscall.Errno(183) { // ERROR_ALREADY_EXISTS
		if w, _, _ := pFindWindowW.Call(uintptr(unsafe.Pointer(utf16("HopperLibraryWindow"))), 0); w != 0 {
			bringForward(w)
		}
		return
	}
	defer guard()

	pSetProcessDPIAware.Call()
	hdc, _, _ := pGetDC.Call(0)
	dpi, _, _ := pGetDeviceCaps.Call(hdc, 88)
	pReleaseDC.Call(0, hdc)
	switch {
	case dpi >= 168:
		scale = 2
	case dpi >= 132:
		scale = 1.5
	}

	app = ui.NewApp(dir, scale)
	app.ProgramDir = appDir()
	app.InstallUpdate = installUpdate
	app.Uninstall = uninstall
	// leftovers of an earlier update
	os.Remove(filepath.Join(appDir(), ui.AppName+".old.exe"))
	os.Remove(filepath.Join(appDir(), ui.AppName+".download"))
	app.PickFile = pickFile
	app.PickFolder = pickFolder
	app.OpenURL = openURL
	app.ToggleFullscreen = toggleFullscreen
	app.OpenPlay = openPlay
	app.ClosePlay = closePlay
	app.ShowMain = func() { bringForward(hwndMain); mainSurf.forceDraw = true }
	app.OpenFolder = openFolder
	startAudio()
	startMic()
	startPad()

	hInst, _, _ = pGetModuleHandleW.Call(0)
	cursor, _, _ := pLoadCursorW.Call(0, 32512)
	// The window icon is the mascot, made at start-up; a copy is kept next to
	// the program as Hopper.ico for shortcuts.
	if png := ui.IconPNG(64); len(png) > 0 {
		appIcon, _, _ = pCreateIconFromRes.Call(uintptr(unsafe.Pointer(&png[0])), uintptr(len(png)), 1, 0x00030000, 64, 64, 0)
	}
	if appIcon == 0 {
		appIcon, _, _ = pLoadIconW.Call(0, 32512)
	}
	writeIco(filepath.Join(appDir(), ui.AppName+".ico"))
	for _, cl := range []struct {
		name string
		proc func(hwnd, m, wp, lp uintptr) uintptr
	}{{"HopperLibraryWindow", wndProc}, {"HopperPlayWindow", playProc}} {
		wc := wndClassEx{
			style:         0x0003, // CS_HREDRAW | CS_VREDRAW
			lpfnWndProc:   syscall.NewCallback(cl.proc),
			hInstance:     hInst,
			hIcon:         appIcon,
			hCursor:       cursor,
			lpszClassName: utf16(cl.name),
			hIconSm:       appIcon,
		}
		wc.cbSize = uint32(unsafe.Sizeof(wc))
		if r, _, err := pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
			panic(fmt.Sprintf("could not register the window class: %v", err))
		}
	}
	const style = windowedStyle
	cw, ch := int32(1180*scale), int32(740*scale)
	sw, _, _ := pGetSystemMetrics.Call(0)
	sh, _, _ := pGetSystemMetrics.Call(1)
	if maxW := int32(sw) * 92 / 100; sw > 0 && cw > maxW {
		cw = maxW
	}
	if maxH := int32(sh) * 85 / 100; sh > 0 && ch > maxH {
		ch = maxH
	}
	rc := rect{0, 0, cw, ch}
	pAdjustWindowRect.Call(uintptr(unsafe.Pointer(&rc)), style, 0)
	const useDefault = 0x80000000
	hwnd, _, err := pCreateWindowExW.Call(0, uintptr(unsafe.Pointer(utf16("HopperLibraryWindow"))), uintptr(unsafe.Pointer(utf16(ui.AppName))),
		style|0x10000000, useDefault, useDefault, uintptr(rc.right-rc.left), uintptr(rc.bottom-rc.top), 0, 0, hInst, 0)
	if hwnd == 0 {
		panic(fmt.Sprintf("could not create the window: %v", err))
	}
	hwndMain = hwnd
	pDragAcceptFiles.Call(hwnd, 1) // pictures can be dropped onto game tiles
	var cr rect
	pGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&cr)))
	if mainSurf.canvas == nil && cr.right > 0 && cr.bottom > 0 {
		mainSurf.canvas = ui.NewCanvas(int(cr.right), int(cr.bottom))
	}
	pSetTimer.Call(hwnd, 1, 16, 0)
	// Show each new picture from the tablet at the start of one of the
	// monitor's own refreshes: DwmFlush waits for the desktop compositor's
	// next frame, so pictures arrive on an even beat with no tearing, and a
	// 30-frame game shows each of its frames for exactly two refreshes. The
	// game itself runs at its own speed; only the showing is timed. Without
	// the compositor (or if it refuses), the tablet's frame clock is used.
	go func() {
		compositor := pDwmFlush.Find() == nil
		var rateAt time.Time
		for {
			if time.Since(rateAt) > time.Second {
				// the monitor the window is on, now (it may have been
				// moved to another): its refresh rate, for Auto
				rateAt = time.Now()
				w := hwndPlay
				if w == 0 {
					w = hwndMain
				}
				emu.SetMonitorHz(monitorRate(w))
			}
			if compositor && hwndPlay != 0 && app.Sess != nil {
				t0 := time.Now()
				if r, _, _ := pDwmFlush.Call(); r != 0 {
					compositor = false
					continue
				}
				if time.Since(t0) < time.Millisecond {
					// nothing to wait for: the compositor isn't composing
					// (a borderless full-screen window can bypass it), so
					// DwmFlush returns at once; don't spin a core on it
					time.Sleep(time.Millisecond)
				}
				if count, hz := dwmRefresh(); app.NewFrameCounted(count, hz) {
					pInvalidateRect.Call(hwndPlay, 0, 0)
				}
				continue
			}
			if app.FrameTick(100*time.Millisecond) && hwndPlay != 0 {
				pInvalidateRect.Call(hwndPlay, 0, 0)
			}
		}
	}()

	var m msg
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	app.PowerOff()
}

// writeIco saves the mascot as an .ico file (PNG-compressed, 256 pixels).
func writeIco(path string) {
	png := ui.IconPNG(256)
	if len(png) == 0 {
		return
	}
	hdr := []byte{0, 0, 1, 0, 1, 0, // reserved, type 1 (icon), one image
		0, 0, 0, 0, 1, 0, 32, 0, // 256 x 256 (0 means 256), no palette, 1 plane, 32 bits
		byte(len(png)), byte(len(png) >> 8), byte(len(png) >> 16), byte(len(png) >> 24),
		22, 0, 0, 0} // image data starts after this 22-byte header
	os.WriteFile(path, append(hdr, png...), 0o644)
}

func fnv32(s string) uint32 {
	h := uint32(2166136261)
	for i := 0; i < len(s); i++ {
		h = (h ^ uint32(s[i])) * 16777619
	}
	return h
}

// dwmRefresh asks the desktop compositor which of the monitor's refreshes
// this is and the monitor's rate (DWM_TIMING_INFO's cRefresh and
// rateRefresh); 0, 0 when it won't say.
var dwmInfoSize uint32

func dwmRefresh() (uint64, float64) {
	if pDwmTimingInfo.Find() != nil || dwmInfoSize == 1 {
		return 0, 0
	}
	var buf [512]byte // DWM_TIMING_INFO, packed: cbSize 0, rateRefresh 4, cRefresh 36
	sizes := []uint32{dwmInfoSize}
	if dwmInfoSize == 0 {
		sizes = []uint32{292, 300, 296, 288, 304}
	}
	for _, n := range sizes {
		*(*uint32)(unsafe.Pointer(&buf[0])) = n
		if r, _, _ := pDwmTimingInfo.Call(0, uintptr(unsafe.Pointer(&buf[0]))); int32(r) >= 0 {
			dwmInfoSize = n
			num := *(*uint32)(unsafe.Pointer(&buf[4]))
			den := *(*uint32)(unsafe.Pointer(&buf[8]))
			count := *(*uint64)(unsafe.Pointer(&buf[36]))
			if den == 0 || num == 0 {
				return 0, 0
			}
			return count, float64(num) / float64(den)
		}
	}
	if dwmInfoSize == 0 {
		dwmInfoSize = 1 // none accepted: don't ask again
	}
	return 0, 0
}

// monitorRate is the refresh rate of the monitor the window is mostly on,
// as Windows has it set (whole hertz), or 0 when it won't say.
func monitorRate(hwnd uintptr) float64 {
	if hwnd == 0 || pMonitorFromWindow.Find() != nil || pGetMonitorInfoW.Find() != nil || pEnumDisplaySetW.Find() != nil {
		return 0
	}
	mon, _, _ := pMonitorFromWindow.Call(hwnd, 2) // MONITOR_DEFAULTTONEAREST
	if mon == 0 {
		return 0
	}
	// MONITORINFOEXW: cbSize, rcMonitor, rcWork, dwFlags, szDevice[32]
	var mi [104]byte
	*(*uint32)(unsafe.Pointer(&mi[0])) = uint32(len(mi))
	if r, _, _ := pGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi[0]))); r == 0 {
		return 0
	}
	// DEVMODEW (220 bytes): dmSize at 68, dmDisplayFrequency at 184
	var dm [220]byte
	*(*uint16)(unsafe.Pointer(&dm[68])) = uint16(len(dm))
	const enumCurrentSettings = 0xFFFFFFFF
	if r, _, _ := pEnumDisplaySetW.Call(uintptr(unsafe.Pointer(&mi[40])), enumCurrentSettings, uintptr(unsafe.Pointer(&dm[0]))); r == 0 {
		return 0
	}
	hz := *(*uint32)(unsafe.Pointer(&dm[184]))
	if hz <= 1 || hz > 1000 { // 0 and 1: "the hardware's default"
		return 0
	}
	return float64(hz)
}
