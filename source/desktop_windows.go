package main

import (
	"math"
	"syscall"
	"unsafe"
)

// desktop reads monitors, the taskbar edge and window tops.
type desktop struct {
	monitors []Rect
	works    []Rect
	windows  []winInfo
	class    string
}

type winInfo struct {
	hwnd      uintptr
	r         Rect
	perchable bool
}

var scan *desktop

var monitorCallback = syscall.NewCallback(func(hmon, hdc, lprc, data uintptr) uintptr {
	mi := monitorInfo{}
	mi.Size = uint32(unsafe.Sizeof(mi))
	if ok, _, _ := pGetMonitorInfo.Call(hmon, uintptr(unsafe.Pointer(&mi))); ok != 0 {
		m, k := toRect(mi.Monitor), toRect(mi.Work)
		if mi.Flags&1 != 0 { // primary first
			scan.monitors = append([]Rect{m}, scan.monitors...)
			scan.works = append([]Rect{k}, scan.works...)
		} else {
			scan.monitors = append(scan.monitors, m)
			scan.works = append(scan.works, k)
		}
	}
	return 1
})

var windowCallback = syscall.NewCallback(func(hwnd, data uintptr) uintptr {
	if v, _, _ := pIsWindowVisible.Call(hwnd); v == 0 {
		return 1
	}
	if v, _, _ := pIsIconic.Call(hwnd); v != 0 {
		return 1
	}
	var cloaked uint32
	pDwmGetWindowAttribute.Call(hwnd, 14, uintptr(unsafe.Pointer(&cloaked)), 4)
	if cloaked != 0 {
		return 1
	}
	ex, _, _ := pGetWindowLongPtr.Call(hwnd, ^uintptr(19))
	if ex&wsExTransp != 0 {
		return 1 // invisible overlays
	}
	switch className(hwnd) {
	case scan.class, "Progman", "WorkerW", "Shell_TrayWnd", "Shell_SecondaryTrayWnd":
		return 1
	}
	var r rect
	if hr, _, _ := pDwmGetWindowAttribute.Call(hwnd, 9, uintptr(unsafe.Pointer(&r)), unsafe.Sizeof(r)); hr != 0 {
		pGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	}
	if r.R-r.L < 40 || r.B-r.T < 40 {
		return 1
	}
	title, _, _ := pGetWindowTextLength.Call(hwnd)
	zoomed, _, _ := pIsZoomed.Call(hwnd)
	scan.windows = append(scan.windows, winInfo{hwnd, toRect(r), title > 0 && zoomed == 0 && ex&wsExToolWindow == 0})
	return keepGoing(scan.windows)
})

// stop enumerating if there is an absurd number of windows
func keepGoing(w []winInfo) uintptr {
	if len(w) >= 300 {
		return 0
	}
	return 1
}

func toRect(r rect) Rect { return Rect{float64(r.L), float64(r.T), float64(r.R), float64(r.B)} }

func className(hwnd uintptr) string {
	var buf [128]uint16
	pGetClassName.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), 128)
	return syscall.UTF16ToString(buf[:])
}

// platforms returns the floor of every monitor plus the visible parts of window tops.
func (d *desktop) platforms(scale, dpi float64, taskbarOnly bool) []Platform {
	scan = d
	d.monitors, d.works, d.windows = d.monitors[:0], d.works[:0], d.windows[:0]
	pEnumDisplayMonitors.Call(0, 0, monitorCallback, 0)
	var out []Platform
	for i, w := range d.works {
		out = append(out, Platform{ID: -int64(i + 1), X0: w.L, X1: w.R, Y: w.B, Left: w.L})
	}
	if taskbarOnly {
		return out
	}
	pEnumWindows.Call(windowCallback, 0) // front to back
	for i, w := range d.windows {
		if !w.perchable || w.r.R-w.r.L < 260*scale {
			continue
		}
		y := w.r.T
		onScreen := false
		var work Rect
		mid := (w.r.L + w.r.R) / 2
		for _, k := range d.works {
			if mid >= k.L && mid < k.R && y > k.T+80*scale && y < k.B-90*scale {
				onScreen, work = true, k
			}
		}
		if !onScreen {
			continue
		}
		// keep clear of the minimise / maximise / close buttons
		segs := [][2]float64{{math.Max(w.r.L+30*scale, work.L), math.Min(w.r.R-150*dpi-30*scale, work.R)}}
		for _, above := range d.windows[:i] {
			a := above.r
			if y < a.T || y >= a.B {
				continue
			}
			var next [][2]float64
			for _, s := range segs {
				if a.R <= s[0] || a.L >= s[1] {
					next = append(next, s)
					continue
				}
				if a.L > s[0] {
					next = append(next, [2]float64{s[0], a.L})
				}
				if a.R < s[1] {
					next = append(next, [2]float64{a.R, s[1]})
				}
			}
			segs = next
		}
		for _, s := range segs {
			if s[1]-s[0] >= 80*scale {
				out = append(out, Platform{ID: int64(w.hwnd), X0: s[0], X1: s[1], Y: y, Left: w.r.L})
			}
		}
	}
	return out
}

// fullscreenMonitor returns the monitor covered by a game, video or slideshow.
func (d *desktop) fullscreenMonitor() (Rect, bool) {
	fg, _, _ := pGetForegroundWindow.Call()
	if fg == 0 {
		return Rect{}, false
	}
	switch className(fg) {
	case d.class, "Progman", "WorkerW", "Shell_TrayWnd", "XamlExplorerHostIslandWindow", "ForegroundStaging":
		return Rect{}, false
	}
	style, _, _ := pGetWindowLongPtr.Call(fg, ^uintptr(15)) // GWL_STYLE (-16)
	if z, _, _ := pIsZoomed.Call(fg); z != 0 && style&0x00C00000 == 0x00C00000 {
		return Rect{}, false // just a maximised window
	}
	var r rect
	pGetWindowRect.Call(fg, uintptr(unsafe.Pointer(&r)))
	w := toRect(r)
	for _, m := range d.monitors {
		if w.L <= m.L && w.T <= m.T && w.R >= m.R && w.B >= m.B {
			return m, true
		}
	}
	return Rect{}, false
}
