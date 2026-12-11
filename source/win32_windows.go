package main

import (
	"syscall"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	advapi32 = syscall.NewLazyDLL("advapi32.dll")
	dwmapi   = syscall.NewLazyDLL("dwmapi.dll")
	winmm    = syscall.NewLazyDLL("winmm.dll")

	pRegisterClassEx       = user32.NewProc("RegisterClassExW")
	pCreateWindowEx        = user32.NewProc("CreateWindowExW")
	pDefWindowProc         = user32.NewProc("DefWindowProcW")
	pDestroyWindow         = user32.NewProc("DestroyWindow")
	pGetMessage            = user32.NewProc("GetMessageW")
	pTranslateMessage      = user32.NewProc("TranslateMessage")
	pDispatchMessage       = user32.NewProc("DispatchMessageW")
	pPostQuitMessage       = user32.NewProc("PostQuitMessage")
	pPostMessage           = user32.NewProc("PostMessageW")
	pSetTimer              = user32.NewProc("SetTimer")
	pShowWindow            = user32.NewProc("ShowWindow")
	pUpdateLayeredWindow   = user32.NewProc("UpdateLayeredWindow")
	pSetWindowPos          = user32.NewProc("SetWindowPos")
	pGetCursorPos          = user32.NewProc("GetCursorPos")
	pSetCapture            = user32.NewProc("SetCapture")
	pReleaseCapture        = user32.NewProc("ReleaseCapture")
	pGetAsyncKeyState      = user32.NewProc("GetAsyncKeyState")
	pGetSystemMetrics      = user32.NewProc("GetSystemMetrics")
	pGetLastInputInfo      = user32.NewProc("GetLastInputInfo")
	pEnumWindows           = user32.NewProc("EnumWindows")
	pEnumDisplayMonitors   = user32.NewProc("EnumDisplayMonitors")
	pGetMonitorInfo        = user32.NewProc("GetMonitorInfoW")
	pIsWindowVisible       = user32.NewProc("IsWindowVisible")
	pIsIconic              = user32.NewProc("IsIconic")
	pIsZoomed              = user32.NewProc("IsZoomed")
	pGetWindowTextLength   = user32.NewProc("GetWindowTextLengthW")
	pGetWindowLongPtr      = user32.NewProc("GetWindowLongPtrW")
	pSetWindowLongPtr      = user32.NewProc("SetWindowLongPtrW")
	pGetWindowRect         = user32.NewProc("GetWindowRect")
	pGetClassName          = user32.NewProc("GetClassNameW")
	pGetForegroundWindow   = user32.NewProc("GetForegroundWindow")
	pSetForegroundWindow   = user32.NewProc("SetForegroundWindow")
	pCreatePopupMenu       = user32.NewProc("CreatePopupMenu")
	pAppendMenu            = user32.NewProc("AppendMenuW")
	pTrackPopupMenu        = user32.NewProc("TrackPopupMenu")
	pDestroyMenu           = user32.NewProc("DestroyMenu")
	pLoadCursor            = user32.NewProc("LoadCursorW")
	pLoadIcon              = user32.NewProc("LoadIconW")
	pRegisterHotKey        = user32.NewProc("RegisterHotKey")
	pRegisterWindowMessage = user32.NewProc("RegisterWindowMessageW")
	pSetDpiAwarenessCtx    = user32.NewProc("SetProcessDpiAwarenessContext")
	pSetProcessDPIAware    = user32.NewProc("SetProcessDPIAware")
	pGetDpiForSystem       = user32.NewProc("GetDpiForSystem")
	pGetDC                 = user32.NewProc("GetDC")
	pReleaseDC             = user32.NewProc("ReleaseDC")
	pMessageBox            = user32.NewProc("MessageBoxW")

	pCreateCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
	pCreateDIBSection   = gdi32.NewProc("CreateDIBSection")
	pSelectObject       = gdi32.NewProc("SelectObject")
	pDeleteObject       = gdi32.NewProc("DeleteObject")
	pDeleteDC           = gdi32.NewProc("DeleteDC")

	pShellNotifyIcon = shell32.NewProc("Shell_NotifyIconW")

	pGetModuleHandle = kernel32.NewProc("GetModuleHandleW")
	pCreateMutex     = kernel32.NewProc("CreateMutexW")
	pGetTickCount    = kernel32.NewProc("GetTickCount")

	pRegSetKeyValue    = advapi32.NewProc("RegSetKeyValueW")
	pRegDeleteKeyValue = advapi32.NewProc("RegDeleteKeyValueW")
	pRegGetValue       = advapi32.NewProc("RegGetValueW")

	pDwmGetWindowAttribute = dwmapi.NewProc("DwmGetWindowAttribute")
	pPlaySound             = winmm.NewProc("PlaySoundW")
)

type point struct{ X, Y int32 }
type size struct{ CX, CY int32 }
type rect struct{ L, T, R, B int32 }

type wndClassEx struct {
	Size, Style                        uint32
	WndProc                            uintptr
	ClsExtra, WndExtra                 int32
	Instance, Icon, Cursor, Background uintptr
	MenuName, ClassName                *uint16
	IconSm                             uintptr
}

type msg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
	Private uint32
}

type monitorInfo struct {
	Size          uint32
	Monitor, Work rect
	Flags         uint32
}

type bitmapInfoHeader struct {
	Size                         uint32
	Width, Height                int32
	Planes, BitCount             uint16
	Compression, SizeImage       uint32
	XPelsPerMeter, YPelsPerMeter int32
	ClrUsed, ClrImportant        uint32
}

type blendFunction struct{ Op, Flags, Alpha, Format byte }

type lastInputInfo struct{ Size, Time uint32 }

type notifyIconData struct {
	Size             uint32
	Wnd              uintptr
	ID, Flags        uint32
	CallbackMessage  uint32
	Icon             uintptr
	Tip              [128]uint16
	State, StateMask uint32
	Info             [256]uint16
	Version          uint32
	InfoTitle        [64]uint16
	InfoFlags        uint32
	GUID             [16]byte
	BalloonIcon      uintptr
}

func utf16ptr(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

// layer is one transparent, click-through-where-empty, always-on-top window.
type layer struct {
	hwnd         uintptr
	dc, bmp, old uintptr
	pix          []byte
	canvas       *Canvas
	x, y         int32
	last         []byte
	visible      bool
}

const (
	wsPopup        = 0x80000000
	wsExLayered    = 0x00080000
	wsExTransp     = 0x00000020
	wsExTopmost    = 0x00000008
	wsExToolWindow = 0x00000080
	wsExNoActivate = 0x08000000

	swpNoSize     = 0x0001
	swpNoMove     = 0x0002
	swpNoActivate = 0x0010
)

func newLayer(class *uint16, instance uintptr, w, h int, ghost bool) *layer {
	ex := uintptr(wsExLayered | wsExTopmost | wsExToolWindow | wsExNoActivate)
	if ghost {
		ex |= wsExTransp
	}
	hwnd, _, _ := pCreateWindowEx.Call(ex, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(utf16ptr("Parrot Pals"))), wsPopup,
		0, 0, uintptr(w), uintptr(h), 0, 0, instance, 0)
	l := &layer{hwnd: hwnd, canvas: NewCanvas(w, h), last: make([]byte, w*h*4)}
	screen, _, _ := pGetDC.Call(0)
	l.dc, _, _ = pCreateCompatibleDC.Call(screen)
	pReleaseDC.Call(0, screen)
	bi := bitmapInfoHeader{Width: int32(w), Height: -int32(h), Planes: 1, BitCount: 32}
	bi.Size = uint32(unsafe.Sizeof(bi))
	var bits unsafe.Pointer
	l.bmp, _, _ = pCreateDIBSection.Call(l.dc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if l.bmp != 0 && bits != nil {
		l.pix = unsafe.Slice((*byte)(bits), w*h*4)
		l.old, _, _ = pSelectObject.Call(l.dc, l.bmp)
	}
	return l
}

// present pushes the canvas to the screen at (x,y), skipping work if nothing changed.
func (l *layer) present(x, y int32) {
	if l.pix == nil {
		return
	}
	same := string(l.last) == string(l.canvas.Pix)
	if same && x == l.x && y == l.y && l.visible {
		return
	}
	if !same {
		copy(l.last, l.canvas.Pix)
		copy(l.pix, l.canvas.Pix)
	}
	l.x, l.y = x, y
	dst, src := point{x, y}, point{}
	sz := size{int32(l.canvas.W), int32(l.canvas.H)}
	blend := blendFunction{Alpha: 255, Format: 1}
	pUpdateLayeredWindow.Call(l.hwnd, 0, uintptr(unsafe.Pointer(&dst)), uintptr(unsafe.Pointer(&sz)), l.dc, uintptr(unsafe.Pointer(&src)), 0, uintptr(unsafe.Pointer(&blend)), 2)
	if !l.visible {
		pShowWindow.Call(l.hwnd, 8) // SW_SHOWNA: never take focus
		l.visible = true
	}
}

func (l *layer) hide() {
	if l.visible {
		pShowWindow.Call(l.hwnd, 0)
		l.visible = false
	}
}

func (l *layer) raise() {
	pSetWindowPos.Call(l.hwnd, ^uintptr(0), 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
}

func (l *layer) setGhost(on bool) {
	idx := ^uintptr(19) // GWL_EXSTYLE (-20)
	ex, _, _ := pGetWindowLongPtr.Call(l.hwnd, idx)
	if on {
		ex |= wsExTransp
	} else {
		ex &^= wsExTransp
	}
	pSetWindowLongPtr.Call(l.hwnd, idx, ex)
}

func (l *layer) destroy() {
	pDestroyWindow.Call(l.hwnd)
	if l.bmp != 0 {
		pSelectObject.Call(l.dc, l.old)
		pDeleteObject.Call(l.bmp)
	}
	pDeleteDC.Call(l.dc)
}
