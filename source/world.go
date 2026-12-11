package main

import (
	"math"
	"math/rand/v2"
)

type Rect struct{ L, T, R, B float64 }

func (r Rect) Has(x, y float64) bool { return x >= r.L && x < r.R && y >= r.T && y < r.B }

// Platform is something a bird can stand on: the top of the taskbar or the top of a window.
type Platform struct {
	ID        int64 // floors are negative, windows are their handle
	X0, X1, Y float64
	Left      float64 // window's left edge, so birds ride along when it moves
}

func (p Platform) Floor() bool { return p.ID < 0 }

// Env is everything the birds can sense about the desktop.
type Env struct {
	Monitors  []Rect // full monitor rectangles
	Platforms []Platform
	CX, CY    float64 // mouse cursor
	IdleSec   float64 // time since the last keyboard or mouse input
	Hour      int
}

type Options struct {
	Scale       float64
	Chase       bool
	TaskbarOnly bool
}

type Sound int

const (
	SndChirp Sound = iota
	SndHappy
	SndSurprise
	SndSleepy
)

type World struct {
	Env    Env
	Opt    Options
	Birds  []*Bird
	Items  []*Item
	Sounds []Sound
	Time   float64

	cursorSpeed    float64
	cursorStill    float64
	lastCX, lastCY float64
	wasAway        bool
	nextItemID     int
}

func NewWorld(opt Options, env Env) *World {
	w := &World{Opt: opt, Env: env, lastCX: env.CX, lastCY: env.CY}
	floor := w.mainFloor()
	width := floor.X1 - floor.X0
	for i, name := range []string{"Sunny", "Pepper"} {
		b := newBird(i, name)
		b.x = floor.X0 + width*(0.55+0.2*float64(i))
		b.y = -80
		if len(env.Monitors) > 0 {
			b.y = env.Monitors[0].T + (env.Monitors[0].B-env.Monitors[0].T)*0.25
		}
		b.facing, b.turn = -1, -1
		w.Birds = append(w.Birds, b)
		// they flutter in from above when the app starts
		b.interrupt(flyToPlatform(floor.ID, b.x-floor.Left), act("look", 0.6), chirp(SndChirp, "note"))
		b.air = true
	}
	return w
}

func (w *World) mainFloor() Platform {
	for _, p := range w.Env.Platforms {
		if p.Floor() {
			return p
		}
	}
	return Platform{ID: -1, X0: 0, X1: 1920, Y: 1040}
}

func (w *World) platform(id int64, x float64) (Platform, bool) {
	var near Platform
	found := false
	for _, p := range w.Env.Platforms {
		if p.ID != id {
			continue
		}
		if x >= p.X0-2 && x <= p.X1+2 {
			return p, true
		}
		if !found {
			near, found = p, true
		}
	}
	return near, false
}

// floorAt returns the taskbar under (or closest to) the given point.
func (w *World) floorAt(x, y float64) Platform {
	best, bd := w.mainFloor(), math.Inf(1)
	for _, p := range w.Env.Platforms {
		if !p.Floor() {
			continue
		}
		d := math.Max(0, math.Max(p.X0-x, x-p.X1))*4 + math.Abs(p.Y-y)
		if d < bd {
			best, bd = p, d
		}
	}
	return best
}

func (w *World) say(s Sound) { w.Sounds = append(w.Sounds, s) }

// userBusy is true while someone is typing: input arrives but the mouse stays put.
func (w *World) userBusy() bool { return w.Env.IdleSec < 2 && w.cursorStill > 2.5 }

func (w *World) night() bool { return w.Env.Hour >= 23 || w.Env.Hour < 6 }

func (w *World) Update(dt float64) {
	dt = math.Min(dt, 0.1)
	w.Time += dt
	moved := math.Hypot(w.Env.CX-w.lastCX, w.Env.CY-w.lastCY)
	w.lastCX, w.lastCY = w.Env.CX, w.Env.CY
	w.cursorSpeed += (moved/dt - w.cursorSpeed) * math.Min(1, dt*4)
	if moved < 1 {
		w.cursorStill += dt
	} else {
		w.cursorStill = 0
	}

	if w.Env.IdleSec > 180 {
		w.wasAway = true
	} else if w.wasAway && w.Env.IdleSec < 2 {
		w.wasAway = false
		w.Greet()
	}

	for _, it := range w.Items {
		it.update(w, dt)
	}
	for _, b := range w.Birds {
		b.update(w, dt)
	}
	w.separate(dt)
	live := w.Items[:0]
	for _, it := range w.Items {
		if !it.Gone {
			live = append(live, it)
		}
	}
	w.Items = live
}

// separate shuffles resting birds apart so they never sit inside each other.
func (w *World) separate(dt float64) {
	if len(w.Birds) < 2 {
		return
	}
	a, b := w.Birds[0], w.Birds[1]
	s := w.Opt.Scale
	d := b.x - a.x
	if a.air || b.air || a.plat != b.plat || math.Abs(d) >= 50*s || !a.resting() || !b.resting() {
		return
	}
	dir := 1.0
	if d < 0 {
		dir = -1
	}
	for i, o := range []*Bird{a, b} {
		p, ok := w.platform(o.plat, o.x)
		if ok {
			o.x = clamp(o.x+(float64(i)*2-1)*dir*28*s*dt, p.X0+10*s, p.X1-10*s)
		}
	}
}

func (b *Bird) resting() bool {
	switch b.anim {
	case "walk", "run", "fly", "crouch":
		return false
	}
	return !b.dragging
}

// Greet makes the birds welcome you back.
func (w *World) Greet() {
	for _, b := range w.Birds {
		if b.dragging || b.air {
			continue
		}
		if b.sleeping {
			b.interrupt(wakeUp()...)
		} else {
			b.interrupt(face(func(w *World) float64 { return w.Env.CX }), chirp(SndHappy, "heart"), jump(0, 26), act("happy", 1.0))
		}
	}
}

// CallHere flies both birds to the taskbar under the mouse.
func (w *World) CallHere() {
	f := w.floorAt(w.Env.CX, w.Env.CY)
	for i, b := range w.Birds {
		off := (float64(i)*2 - 1) * 55 * w.Opt.Scale
		x := clamp(w.Env.CX+off, f.X0+40*w.Opt.Scale, f.X1-40*w.Opt.Scale)
		b.sleeping = false
		b.interrupt(goTo(f.ID, x-f.Left, true), face(func(w *World) float64 { return w.Env.CX }), chirp(SndHappy, "heart"), act("look", 1.5))
	}
}

func (w *World) SleepAll() {
	for _, b := range w.Birds {
		b.interrupt(goToSleep(w, b)...)
	}
}

func (w *World) WakeAll() {
	for _, b := range w.Birds {
		b.energy = 1
		if b.sleeping {
			b.interrupt(wakeUp()...)
		}
	}
}

func (w *World) ChaseNow() {
	for _, b := range w.Birds {
		b.sleeping = false
		b.interrupt(chirp(SndSurprise, "bang"), chaseCursor(7+rand.Float64()*3))
	}
}

func clamp(v, lo, hi float64) float64 {
	if hi < lo {
		return (lo + hi) / 2
	}
	return math.Max(lo, math.Min(hi, v))
}

func rnd(lo, hi float64) float64 { return lo + rand.Float64()*(hi-lo) }

func chance(p float64) bool { return rand.Float64() < p }
