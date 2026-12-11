package main

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"syscall"
	"time"
	"unsafe"
)

type settings struct {
	Size        int  `json:"size"` // 0 small, 1 medium, 2 large
	Sound       bool `json:"sound"`
	Chase       bool `json:"chase"`
	TaskbarOnly bool `json:"taskbarOnly"`
	Ghost       bool `json:"ghost"`
	HideFull    bool `json:"hideOnFullscreen"`
}

var sizes = []float64{0.9, 1.2, 1.7}

const (
	wmDestroy       = 0x0002
	wmMouseActivate = 0x0021
	wmTimer         = 0x0113
	wmMouseMove     = 0x0200
	wmLButtonDown   = 0x0201
	wmLButtonUp     = 0x0202
	wmRButtonUp     = 0x0205
	wmHotkey        = 0x0312
	wmTray          = 0x8001

	idCall = iota + 100
	idTreat
	idBall
	idChaseNow
	idSleep
	idWake
	idSmall
	idMedium
	idLarge
	idChase
	idTaskbar
	idSound
	idFull
	idGhost
	idStartup
	idHide
	idQuit
)

type app struct {
	cfg      settings
	cfgPath  string
	world    *World
	desk     desktop
	instance uintptr
	class    *uint16
	ctrl     uintptr
	dpi      float64

	birds []*layer
	items map[int]*layer

	hidden    bool
	menuOpen  bool
	full      Rect
	isFull    bool
	lastTick  time.Time
	scanIn    float64
	raiseIn   float64
	icon      uintptr
	taskbarUp uint32
	sounds    [4][]byte
	soundWait float64

	// mouse button state on a bird or the ball
	press      *Bird
	pressItem  *Item
	pressAt    point
	dragging   bool
	lastMove   point
	lastMoveOn uintptr
}

var a *app

func (a *app) scale() float64 { return sizes[a.cfg.Size] * a.dpi }

func main() {
	runtime.LockOSThread()
	if pSetDpiAwarenessCtx.Find() == nil {
		pSetDpiAwarenessCtx.Call(^uintptr(3)) // per monitor aware v2
	} else {
		pSetProcessDPIAware.Call()
	}
	_, _, err := pCreateMutex.Call(0, 0, uintptr(unsafe.Pointer(utf16ptr("ParrotPals.SingleInstance"))))
	if err == syscall.ERROR_ALREADY_EXISTS {
		return
	}
	if err := loadSprites(); err != nil {
		pMessageBox.Call(0, uintptr(unsafe.Pointer(utf16ptr(err.Error()))), uintptr(unsafe.Pointer(utf16ptr("Parrot Pals"))), 0x10)
		return
	}

	a = &app{items: map[int]*layer{}, dpi: 1}
	a.cfg = settings{Size: 1, Chase: true, HideFull: true}
	if dir, err := os.UserConfigDir(); err == nil {
		a.cfgPath = filepath.Join(dir, "ParrotPals", "settings.json")
		if data, err := os.ReadFile(a.cfgPath); err == nil {
			json.Unmarshal(data, &a.cfg)
		}
	}
	if a.cfgPath != "" {
		os.MkdirAll(filepath.Dir(a.cfgPath), 0o755)
		if log, err := os.OpenFile(filepath.Join(filepath.Dir(a.cfgPath), "crash.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
			debug.SetCrashOutput(log, debug.CrashOptions{})
		}
	}
	a.cfg.Size = max(0, min(a.cfg.Size, 2))
	if pGetDpiForSystem.Find() == nil {
		d, _, _ := pGetDpiForSystem.Call()
		a.dpi = math.Max(1, float64(d)/96)
	}
	for i := range a.sounds {
		a.sounds[i] = synthWAV(Sound(i))
	}

	a.instance, _, _ = pGetModuleHandle.Call(0)
	a.class = utf16ptr("ParrotPalsWindow")
	a.desk.class = "ParrotPalsWindow"
	a.icon, _, _ = pLoadIcon.Call(a.instance, 1)
	if a.icon == 0 {
		a.icon, _, _ = pLoadIcon.Call(0, 32512)
	}
	hand, _, _ := pLoadCursor.Call(0, 32649)
	wc := wndClassEx{WndProc: syscall.NewCallback(wndProc), Instance: a.instance, ClassName: a.class, Cursor: hand, Icon: a.icon}
	wc.Size = uint32(unsafe.Sizeof(wc))
	if r, _, err := pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		pMessageBox.Call(0, uintptr(unsafe.Pointer(utf16ptr("Could not start: "+err.Error()))), uintptr(unsafe.Pointer(utf16ptr("Parrot Pals"))), 0x10)
		return
	}
	a.ctrl, _, _ = pCreateWindowEx.Call(wsExToolWindow, uintptr(unsafe.Pointer(a.class)), uintptr(unsafe.Pointer(utf16ptr("Parrot Pals"))), wsPopup, 0, 0, 0, 0, 0, 0, a.instance, 0)
	r, _, _ := pRegisterWindowMessage.Call(uintptr(unsafe.Pointer(utf16ptr("TaskbarCreated"))))
	a.taskbarUp = uint32(r)

	env := Env{}
	a.sense(&env, true)
	a.world = NewWorld(a.options(), env)
	a.makeBirdLayers()
	a.tray(0)
	a.balloon("Sunny and Pepper have moved in", "Click, drag or stroke them. Right-click for treats and settings. Ctrl+Alt+P hides them.")
	pRegisterHotKey.Call(a.ctrl, 1, 0x0001|0x0002|0x4000, 'P') // Ctrl+Alt+P

	a.lastTick = time.Now()
	pSetTimer.Call(a.ctrl, 1, 15, 0)
	var m msg
	for {
		r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func (a *app) options() Options {
	return Options{Scale: a.scale(), Chase: a.cfg.Chase, TaskbarOnly: a.cfg.TaskbarOnly}
}

func (a *app) save() {
	if a.cfgPath == "" {
		return
	}
	os.MkdirAll(filepath.Dir(a.cfgPath), 0o755)
	data, _ := json.MarshalIndent(a.cfg, "", "  ")
	os.WriteFile(a.cfgPath, data, 0o644)
}

func (a *app) makeBirdLayers() {
	for _, l := range a.birds {
		l.destroy()
	}
	for id, l := range a.items {
		l.destroy()
		delete(a.items, id)
	}
	a.birds = nil
	s := a.scale()
	for range a.world.Birds {
		a.birds = append(a.birds, newLayer(a.class, a.instance, int(canvasW*s), int(canvasH*s), a.cfg.Ghost))
	}
}

// sense refreshes what the birds know about the desktop.
func (a *app) sense(env *Env, rescan bool) {
	var p point
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	env.CX, env.CY = float64(p.X), float64(p.Y)
	li := lastInputInfo{Size: 8}
	if ok, _, _ := pGetLastInputInfo.Call(uintptr(unsafe.Pointer(&li))); ok != 0 {
		now, _, _ := pGetTickCount.Call()
		env.IdleSec = float64(uint32(now)-li.Time) / 1000
	}
	env.Hour = time.Now().Hour()
	if rescan {
		env.Platforms = a.desk.platforms(a.scale(), a.dpi, a.cfg.TaskbarOnly)
		env.Monitors = append([]Rect(nil), a.desk.monitors...)
		a.full, a.isFull = a.desk.fullscreenMonitor()
	}
}

func (a *app) tick() {
	now := time.Now()
	dt := now.Sub(a.lastTick).Seconds()
	a.lastTick = now
	if dt <= 0 {
		return
	}
	dt = math.Min(dt, 0.1)
	a.scanIn -= dt
	rescan := a.scanIn <= 0
	if rescan {
		a.scanIn = 0.1
	}
	a.sense(&a.world.Env, rescan)

	// the button may be released while we are not looking (e.g. a UAC prompt)
	if a.press != nil || a.pressItem != nil {
		vk := uintptr(1)
		if swapped, _, _ := pGetSystemMetrics.Call(23); swapped != 0 {
			vk = 2
		}
		if st, _, _ := pGetAsyncKeyState.Call(vk); st&0x8000 == 0 {
			a.buttonUp()
		} else {
			a.dragCheck()
		}
	}
	if a.hidden {
		a.world.Sounds = a.world.Sounds[:0]
		return
	}
	a.world.Update(dt)

	a.soundWait -= dt
	if len(a.world.Sounds) > 0 {
		if a.cfg.Sound && a.soundWait <= 0 && !(a.isFull && a.cfg.HideFull) {
			wav := a.sounds[a.world.Sounds[0]]
			pPlaySound.Call(uintptr(unsafe.Pointer(&wav[0])), 0, 0x0001|0x0004|0x0002) // async, memory, no default
			a.soundWait = 0.5
		}
		a.world.Sounds = a.world.Sounds[:0]
	}

	s := a.scale()
	covered := func(x, y float64) bool { return a.cfg.HideFull && a.isFull && a.full.Has(x, y-10) }
	for i, b := range a.world.Birds {
		l := a.birds[i]
		if covered(b.x, b.y) && !b.dragging {
			l.hide()
			continue
		}
		b.Render(l.canvas, s)
		l.present(int32(math.Round(b.x-anchorX*s)), int32(math.Round(b.y-anchorY*s)))
	}

	alive := map[int]bool{}
	for _, it := range a.world.Items {
		alive[it.ID] = true
		l := a.items[it.ID]
		side := int(40 * s)
		if l == nil {
			l = newLayer(a.class, a.instance, side, side, a.cfg.Ghost)
			a.items[it.ID] = l
		}
		if covered(it.X, it.Y) {
			l.hide()
			continue
		}
		l.canvas.Clear()
		r := it.radius(s)
		mid := float64(side) / 2
		if it.Kind == Ball {
			l.canvas.Ball(mid, mid, r, it.Angle)
		} else {
			l.canvas.Glyph("seed", mid, mid, 2*s, 1)
		}
		l.present(int32(math.Round(it.X-mid)), int32(math.Round(it.Y-r-mid)))
	}
	for id, l := range a.items {
		if !alive[id] {
			l.destroy()
			delete(a.items, id)
		}
	}

	// stay above the taskbar and other topmost windows
	a.raiseIn -= dt
	if a.raiseIn <= 0 && !a.menuOpen {
		a.raiseIn = 0.5
		for _, l := range a.items {
			l.raise()
		}
		for _, l := range a.birds {
			l.raise()
		}
	}
}

func (a *app) hit(hwnd uintptr) (*Bird, *Item) {
	for i, l := range a.birds {
		if l.hwnd == hwnd {
			return a.world.Birds[i], nil
		}
	}
	for id, l := range a.items {
		if l.hwnd == hwnd {
			for _, it := range a.world.Items {
				if it.ID == id {
					return nil, it
				}
			}
		}
	}
	return nil, nil
}

func (a *app) dragCheck() {
	var p point
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	if !a.dragging && math.Hypot(float64(p.X-a.pressAt.X), float64(p.Y-a.pressAt.Y)) > 6*a.dpi {
		a.dragging = true
		a.world.Env.CX, a.world.Env.CY = float64(p.X), float64(p.Y)
		if a.press != nil {
			a.press.Grab(a.world)
		} else if a.pressItem != nil {
			a.pressItem.Dragging = true
		}
	}
	if a.dragging && a.pressItem != nil {
		it := a.pressItem
		x, y := float64(p.X), float64(p.Y)+it.radius(a.scale())
		it.VX += ((x-it.X)*40 - it.VX) * 0.35
		it.VY += ((y-it.Y)*40 - it.VY) * 0.35
		it.X, it.Y, it.Age = x, y, 0
	}
}

func (a *app) buttonUp() {
	b, it, dragged := a.press, a.pressItem, a.dragging
	a.press, a.pressItem, a.dragging = nil, nil, false
	pReleaseCapture.Call()
	switch {
	case b != nil && dragged:
		b.Release(a.world)
	case b != nil:
		b.Click(a.world)
	case it != nil && dragged:
		it.Dragging = false
	case it != nil && it.Kind == Ball:
		it.VY = -420 * a.scale()
		it.VX = rnd(-200, 200) * a.scale()
	}
}

func wndProc(hwnd, message, wparam, lparam uintptr) uintptr {
	m := uint32(message)
	switch {
	case m == wmMouseActivate:
		return 3 // MA_NOACTIVATE: your current window keeps focus
	case m == wmTimer:
		a.tick()
		return 0
	case m == wmLButtonDown:
		a.press, a.pressItem = a.hit(hwnd)
		a.dragging = false
		pGetCursorPos.Call(uintptr(unsafe.Pointer(&a.pressAt)))
		pSetCapture.Call(hwnd)
		return 0
	case m == wmLButtonUp:
		if a.press != nil || a.pressItem != nil {
			a.buttonUp()
		}
		return 0
	case m == wmMouseMove:
		var p point
		pGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
		if a.press == nil && a.pressItem == nil && a.lastMoveOn == hwnd {
			if b, _ := a.hit(hwnd); b != nil {
				d := math.Hypot(float64(p.X-a.lastMove.X), float64(p.Y-a.lastMove.Y))
				if d < 80*a.dpi {
					b.Stroke(a.world, d)
				}
			}
		}
		a.lastMove, a.lastMoveOn = p, hwnd
		return 0
	case m == wmRButtonUp:
		a.menu()
		return 0
	case m == wmTray:
		if l := uint32(lparam); l == wmRButtonUp || l == wmLButtonUp {
			a.menu()
		}
		return 0
	case m == wmHotkey:
		a.setHidden(!a.hidden)
		return 0
	case m == wmDestroy && hwnd == a.ctrl:
		pPostQuitMessage.Call(0)
		return 0
	case a != nil && a.taskbarUp != 0 && m == a.taskbarUp && hwnd == a.ctrl:
		a.tray(0) // Explorer restarted
	}
	r, _, _ := pDefWindowProc.Call(hwnd, message, wparam, lparam)
	return r
}

func (a *app) setHidden(h bool) {
	a.hidden = h
	if h {
		for _, l := range a.birds {
			l.hide()
		}
		for _, l := range a.items {
			l.hide()
		}
	}
}

func (a *app) menu() {
	if a.menuOpen {
		return
	}
	menu, _, _ := pCreatePopupMenu.Call()
	add := func(id int, text string, checked bool) {
		flags := uintptr(0)
		if checked {
			flags = 0x8
		}
		pAppendMenu.Call(menu, flags, uintptr(id), uintptr(unsafe.Pointer(utf16ptr(text))))
	}
	sep := func() { pAppendMenu.Call(menu, 0x800, 0, 0) }
	var cursor point
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&cursor)))
	add(idCall, "Come here", false)
	add(idTreat, "Give a treat", false)
	add(idBall, "Throw a ball", false)
	add(idChaseNow, "Chase my mouse", false)
	add(idSleep, "Nap time", false)
	add(idWake, "Wake up", false)
	sep()
	add(idSmall, "Small", a.cfg.Size == 0)
	add(idMedium, "Medium", a.cfg.Size == 1)
	add(idLarge, "Large", a.cfg.Size == 2)
	sep()
	add(idChase, "Chase the mouse on their own", a.cfg.Chase)
	add(idTaskbar, "Stay on the taskbar", a.cfg.TaskbarOnly)
	add(idSound, "Chirp sounds", a.cfg.Sound)
	add(idFull, "Hide during fullscreen apps", a.cfg.HideFull)
	add(idGhost, "Click-through (don't catch my mouse)", a.cfg.Ghost)
	add(idStartup, "Start with Windows", startsWithWindows())
	sep()
	if a.hidden {
		add(idHide, "Show parrots\tCtrl+Alt+P", false)
	} else {
		add(idHide, "Hide parrots\tCtrl+Alt+P", false)
	}
	add(idQuit, "Quit", false)

	a.menuOpen = true
	previous, _, _ := pGetForegroundWindow.Call()
	pSetForegroundWindow.Call(a.ctrl)
	cmd, _, _ := pTrackPopupMenu.Call(menu, 0x0100|0x0080|0x0002, uintptr(cursor.X), uintptr(cursor.Y), 0, a.ctrl, 0)
	pPostMessage.Call(a.ctrl, 0, 0, 0)
	pDestroyMenu.Call(menu)
	a.menuOpen = false
	// hand the keyboard back to whatever you were using
	if now, _, _ := pGetForegroundWindow.Call(); now == a.ctrl && previous != 0 {
		pSetForegroundWindow.Call(previous)
	}
	if cmd == 0 {
		return
	}
	// act where the menu was opened, not where the menu item was
	a.world.Env.CX, a.world.Env.CY = float64(cursor.X), float64(cursor.Y)
	switch int(cmd) {
	case idCall, idTreat, idBall, idChaseNow, idSleep, idWake:
		a.setHidden(false)
		switch int(cmd) {
		case idCall:
			a.world.CallHere()
		case idTreat:
			a.world.GiveTreat()
		case idBall:
			a.world.ThrowBall()
		case idChaseNow:
			a.world.ChaseNow()
		case idSleep:
			a.world.SleepAll()
		case idWake:
			a.world.WakeAll()
		}
		return
	case idSmall, idMedium, idLarge:
		a.cfg.Size = int(cmd) - idSmall
		a.world.Opt = a.options()
		a.makeBirdLayers()
		a.scanIn = 0
	case idChase:
		a.cfg.Chase = !a.cfg.Chase
	case idTaskbar:
		a.cfg.TaskbarOnly = !a.cfg.TaskbarOnly
		a.scanIn = 0
	case idSound:
		a.cfg.Sound = !a.cfg.Sound
	case idFull:
		a.cfg.HideFull = !a.cfg.HideFull
	case idGhost:
		a.cfg.Ghost = !a.cfg.Ghost
		for _, l := range a.birds {
			l.setGhost(a.cfg.Ghost)
		}
		for _, l := range a.items {
			l.setGhost(a.cfg.Ghost)
		}
	case idStartup:
		setStartWithWindows(!startsWithWindows())
	case idHide:
		a.setHidden(!a.hidden)
	case idQuit:
		a.save()
		a.tray(2)
		pDestroyWindow.Call(a.ctrl)
		return
	}
	a.world.Opt = a.options()
	a.save()
}

// ---- tray icon

func (a *app) trayData() notifyIconData {
	d := notifyIconData{Wnd: a.ctrl, ID: 1}
	d.Size = uint32(unsafe.Sizeof(d))
	return d
}

func (a *app) tray(op uintptr) {
	d := a.trayData()
	d.Flags = 1 | 2 | 4 // message, icon, tip
	d.CallbackMessage = wmTray
	d.Icon = a.icon
	copy(d.Tip[:], syscall.StringToUTF16("Parrot Pals - Sunny & Pepper"))
	pShellNotifyIcon.Call(op, uintptr(unsafe.Pointer(&d)))
}

func (a *app) balloon(title, text string) {
	if _, err := os.Stat(a.cfgPath); err == nil {
		return // only on the very first run
	}
	d := a.trayData()
	d.Flags = 0x10
	copy(d.InfoTitle[:63], syscall.StringToUTF16(title))
	copy(d.Info[:255], syscall.StringToUTF16(text))
	d.InfoFlags = 1
	pShellNotifyIcon.Call(1, uintptr(unsafe.Pointer(&d)))
	a.save()
}

// ---- start with Windows

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`
const hkcu = uintptr(0x80000001)

func startsWithWindows() bool {
	var n uint32
	r, _, _ := pRegGetValue.Call(hkcu, uintptr(unsafe.Pointer(utf16ptr(runKey))), uintptr(unsafe.Pointer(utf16ptr("ParrotPals"))), 2, 0, 0, uintptr(unsafe.Pointer(&n)))
	return r == 0
}

func setStartWithWindows(on bool) {
	if !on {
		pRegDeleteKeyValue.Call(hkcu, uintptr(unsafe.Pointer(utf16ptr(runKey))), uintptr(unsafe.Pointer(utf16ptr("ParrotPals"))))
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	val := syscall.StringToUTF16(`"` + exe + `"`)
	pRegSetKeyValue.Call(hkcu, uintptr(unsafe.Pointer(utf16ptr(runKey))), uintptr(unsafe.Pointer(utf16ptr("ParrotPals"))), 1, uintptr(unsafe.Pointer(&val[0])), uintptr(len(val)*2))
}
