package main

import "math"

type ItemKind int

const (
	Ball ItemKind = iota
	Seed
)

// Item is a toy or a treat lying around on the desktop.
type Item struct {
	ID       int
	Kind     ItemKind
	X, Y     float64
	VX, VY   float64
	Angle    float64
	Age      float64
	quiet    float64
	Resting  bool
	Dragging bool
	Gone     bool
	claimed  *Bird
}

const ballRadius = 14.0

func (w *World) AddItem(kind ItemKind, x, y float64) *Item {
	n := 0
	for _, it := range w.Items {
		if it.Kind == kind {
			n++
		}
	}
	if (kind == Ball && n >= 1) || (kind == Seed && n >= 6) {
		for _, it := range w.Items {
			if it.Kind == kind {
				it.Gone = true
				break
			}
		}
	}
	w.nextItemID++
	it := &Item{ID: w.nextItemID, Kind: kind, X: x, Y: y}
	w.Items = append(w.Items, it)
	return it
}

func (w *World) ThrowBall() {
	it := w.AddItem(Ball, w.Env.CX, w.Env.CY-30*w.Opt.Scale)
	it.VX = rnd(-260, 260) * w.Opt.Scale
	it.VY = -rnd(100, 300) * w.Opt.Scale
	for _, b := range w.Birds {
		b.sleeping = false
		b.interrupt(chirp(SndSurprise, "bang"), playBall(it, 5))
	}
}

func (w *World) GiveTreat() {
	for i, b := range w.Birds {
		it := w.AddItem(Seed, w.Env.CX+(float64(i)*2-1)*18*w.Opt.Scale, w.Env.CY-10*w.Opt.Scale)
		it.claimed = b
		b.sleeping = false
		b.interrupt(chirp(SndHappy, "note"), eatSeed(it))
	}
}

func (it *Item) radius(s float64) float64 {
	if it.Kind == Ball {
		return ballRadius * s
	}
	return 5 * s
}

func (it *Item) update(w *World, dt float64) {
	it.Age += dt
	s := w.Opt.Scale
	if it.Dragging {
		it.quiet = 0
		return
	}
	prevY := it.Y
	it.VY += 900 * s * dt
	it.X += it.VX * dt
	it.Y += it.VY * dt
	it.Angle += it.VX * dt / (ballRadius * s)
	it.Resting = false

	floor := w.floorAt(it.X, it.Y)
	r := it.radius(s)
	if it.X < floor.X0+r {
		it.X, it.VX = floor.X0+r, math.Abs(it.VX)*0.7
	}
	if it.X > floor.X1-r {
		it.X, it.VX = floor.X1-r, -math.Abs(it.VX)*0.7
	}
	ground := floor.Y
	for _, p := range w.Env.Platforms {
		if !p.Floor() && !w.Opt.TaskbarOnly && it.X >= p.X0 && it.X <= p.X1 && prevY <= p.Y+1 && it.Y >= p.Y && p.Y < ground {
			ground = p.Y
		}
	}
	if it.Y >= ground && it.VY >= 0 {
		it.Y = ground
		if it.Kind == Ball && it.VY > 90*s {
			it.VY = -it.VY * 0.6
		} else {
			it.VY = 0
			it.Resting = true
		}
		it.VX *= math.Pow(map[bool]float64{true: 0.02, false: 0.45}[it.Kind == Seed], dt)
	}
	if math.Abs(it.VX) < 8*s && it.Resting {
		it.VX = 0
		it.quiet += dt
	} else {
		it.quiet = 0
	}
	if it.quiet > 25 || it.Age > 90 {
		it.Gone = true
	}
}
