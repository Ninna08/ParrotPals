package main

import (
	"math"
	"math/rand/v2"
)

// step is one piece of a plan. It returns true when finished. b.t is the time spent in it.
type step func(w *World, b *Bird, dt float64) bool

type particle struct {
	kind                   string
	x, y, vx, vy, age, ttl float64
}

type Bird struct {
	Index int
	Name  string

	x, y     float64 // feet position on screen, in pixels
	plat     int64
	platLeft float64
	air      bool
	dragging bool
	sleeping bool

	facing int     // 1 right, -1 left
	turn   float64 // eases toward facing, for a soft turn-around

	anim       string
	frame      int
	sprite     int
	prevSprite int
	fade       float64 // 0..1 cross-fade from prevSprite
	fadeLen    float64

	sx, sy, tilt, lift float64
	squash             float64

	plan []step
	t    float64
	data [6]float64 // scratch for the current step

	energy    float64
	breath    float64
	blinkIn   float64
	blinkT    float64
	chaseWait float64
	pet       float64
	clicks    float64
	particles []particle
	zIn       float64
	vx, vy    float64
	dragDX    float64
	dragDY    float64
}

func newBird(i int, name string) *Bird {
	b := &Bird{Index: i, Name: name, facing: 1, turn: 1, energy: rnd(0.8, 1), blinkIn: rnd(1, 4), chaseWait: rnd(20, 45)}
	b.anim, b.sprite = "idle", animTable[i]["idle"][0]
	b.prevSprite = b.sprite
	b.sx, b.sy = 1, 1
	b.breath = float64(i) * 1.7
	return b
}

// lively is each bird's personality: Sunny is the energetic one, Pepper the mellow one.
func (b *Bird) lively() float64 {
	if b.Index == 0 {
		return 1.25
	}
	return 0.8
}

func (b *Bird) interrupt(steps ...step) {
	b.plan = steps
	b.t = 0
	b.data = [6]float64{}
}

func (b *Bird) pose(anim string, frame int) {
	ids := animTable[b.Index][anim]
	frame = ((frame % len(ids)) + len(ids)) % len(ids)
	id := ids[frame]
	if id != b.sprite {
		// Moving wings and legs swap cleanly; only calm poses cross-fade, to avoid ghosting.
		length := 0.11
		switch anim {
		case "run", "fly":
			length = 0
		case "walk", "play", "happy", "stretch", "blink":
			length = 0.045
		}
		if b.anim == "fly" || b.anim == "run" || b.anim == "blink" {
			length = min(length, 0.045)
		}
		b.prevSprite, b.sprite, b.fade, b.fadeLen = b.sprite, id, 0, length
	}
	b.anim, b.frame = anim, frame
}

func (b *Bird) look(x float64) {
	if x > b.x+3 {
		b.facing = 1
	} else if x < b.x-3 {
		b.facing = -1
	}
}

func (b *Bird) emit(kind string, n int, s float64) {
	for i := 0; i < n; i++ {
		b.particles = append(b.particles, particle{
			kind: kind,
			x:    float64(b.facing)*14*s + rnd(-16, 16)*s,
			y:    -62*s - rnd(0, 10)*s - float64(i)*9*s,
			vx:   rnd(-8, 8) * s,
			vy:   -rnd(18, 30) * s,
			ttl:  rnd(1.1, 1.7),
		})
	}
}

// ---------------------------------------------------------------- update

func (b *Bird) update(w *World, dt float64) {
	s := w.Opt.Scale
	b.t += dt
	b.breath += dt
	b.chaseWait -= dt
	b.clicks = math.Max(0, b.clicks-dt*0.8)
	b.pet = math.Max(0, b.pet-dt*120*s)
	if b.sleeping {
		b.energy = math.Min(1, b.energy+dt/70)
	} else {
		b.energy = math.Max(0, b.energy-dt/700*b.lively())
	}
	b.sx, b.sy, b.tilt, b.lift = 1, 1, 0, 0

	if b.dragging {
		b.updateDrag(w, dt)
	} else {
		if !b.air {
			b.stick(w)
		}
		if len(b.plan) == 0 {
			b.think(w)
		}
		if len(b.plan) > 0 {
			current := len(b.plan)
			first := &b.plan[0]
			if (*first)(w, b, dt) && len(b.plan) == current && &b.plan[0] == first {
				b.plan = b.plan[1:]
				b.t = 0
				b.data = [6]float64{}
			}
		}
		b.maybeChase(w)
	}

	// breathing, blinking, landing squash
	if !b.air && !b.dragging {
		switch {
		case b.sleeping:
			b.sy *= 1 + 0.035*math.Sin(b.breath*1.9)
		case b.anim == "idle" || b.anim == "blink" || b.anim == "look":
			b.sy *= 1 + 0.014*math.Sin(b.breath*3.1)
		}
	}
	if b.anim == "idle" || b.anim == "blink" {
		b.blinkIn -= dt
		if b.blinkIn <= 0 {
			b.blinkT, b.blinkIn = 0.14, rnd(2, 6)
		}
		if b.blinkT > 0 {
			b.blinkT -= dt
			b.pose("blink", 0)
		} else if b.anim == "blink" {
			b.pose("idle", 0)
		}
	}
	if b.squash > 0 {
		b.squash = math.Max(0, b.squash-dt*4)
		k := math.Sin(b.squash*math.Pi) * 0.14
		b.sy *= 1 - k
		b.sx *= 1 + k*0.7
	}
	b.turn += clamp(float64(b.facing)-b.turn, -dt*13, dt*13)
	if b.fade < 1 {
		b.fade = math.Min(1, b.fade+dt/math.Max(b.fadeLen, 0.001))
	}

	if b.sleeping && !b.dragging {
		b.zIn -= dt
		if b.zIn <= 0 {
			b.zIn = rnd(1.6, 2.6)
			b.particles = append(b.particles, particle{kind: "z", x: float64(b.facing) * 24 * s, y: -44 * s, vx: float64(b.facing) * 9 * s, vy: -16 * s, ttl: 2.4})
		}
	}
	keep := b.particles[:0]
	for _, p := range b.particles {
		p.age += dt
		p.x += p.vx * dt
		p.y += p.vy * dt
		if p.age < p.ttl {
			keep = append(keep, p)
		}
	}
	b.particles = keep
}

// stick keeps a standing bird on its perch, riding windows and falling off closed ones.
func (b *Bird) stick(w *World) {
	p, ok := w.platform(b.plat, b.x)
	if p.ID == b.plat && p.ID != 0 {
		if d := p.Left - b.platLeft; d != 0 && !p.Floor() {
			b.x += d
			p, ok = w.platform(b.plat, b.x)
		}
		b.platLeft = p.Left
	}
	if ok && !(w.Opt.TaskbarOnly && !p.Floor()) && math.Abs(p.Y-b.y) < 260*w.Opt.Scale {
		b.y = p.Y
		return
	}
	if p.ID == b.plat && p.Floor() {
		b.x = clamp(b.x, p.X0+4, p.X1-4)
		b.y = p.Y
		return
	}
	// the perch is gone
	b.sleeping = false
	b.air = true
	b.vx, b.vy = 0, 0
	b.interrupt(chirp(SndSurprise, "bang"), fall())
}

func (b *Bird) land(p Platform, w *World) {
	b.air = false
	b.plat, b.platLeft, b.y = p.ID, p.Left, p.Y
	b.squash = 1
}

func (b *Bird) other(w *World) *Bird {
	for _, o := range w.Birds {
		if o != b {
			return o
		}
	}
	return nil
}

// ---------------------------------------------------------------- decisions

func (b *Bird) think(w *World) {
	if b.air {
		b.interrupt(fall())
		return
	}
	s := w.Opt.Scale
	here, _ := w.platform(b.plat, b.x)
	o := b.other(w)

	sleepy := math.Max(0, 0.75-b.energy) * 60
	if w.Env.IdleSec > 120 {
		sleepy += 35
	}
	if w.night() {
		sleepy += 12
	}
	calm := 1.0
	if w.userBusy() {
		calm = 0.3
	}

	type choice struct {
		weight float64
		do     func()
	}
	margin := 36 * s
	spot := func(p Platform, reach float64) float64 {
		x := clamp(b.x+rnd(-reach, reach)*s, p.X0+margin, p.X1-margin)
		if o != nil && o.plat == p.ID && math.Abs(x-o.x) < 55*s {
			x = clamp(o.x+math.Copysign(70*s, b.x-o.x), p.X0+margin, p.X1-margin)
		}
		return x
	}
	choices := []choice{
		{26, func() { b.interrupt(act("idle", rnd(1.5, 5))) }},
		{8, func() { b.interrupt(act("look", rnd(0.8, 1.6)), act("idle", rnd(0.5, 2))) }},
		{22 * b.lively() * calm, func() { b.interrupt(walk(spot(here, 260)-here.Left, false), act("idle", rnd(0.3, 2))) }},
		{8 * b.lively() * calm, func() { b.interrupt(walk(spot(here, 650)-here.Left, true), act("idle", rnd(0.5, 1.5))) }},
		{6, func() { b.interrupt(stretch()...) }},
		{7, func() { b.interrupt(act("preen", rnd(2, 4)), act("idle", 1)) }},
		{5, func() { b.interrupt(act("peck", rnd(1.5, 3)), act("idle", 0.8)) }},
		{4 * b.lively() * calm, func() {
			d := clamp(b.x+float64(b.facing)*rnd(30, 70)*s, here.X0+margin, here.X1-margin) - b.x
			b.interrupt(jump(d, rnd(30, 55)), act("idle", 0.6))
		}},
		{5 * b.lively() * calm, func() { b.interrupt(playAlone()...) }},
		{3.5 * b.lively() * calm, func() {
			b.interrupt(chirp(SndChirp, "note"), act("look", 0.9), chirp(SndChirp, "note"), act("idle", 1))
		}},
		{sleepy, func() { b.interrupt(goToSleep(w, b)...) }},
		{7 * b.lively() * calm, func() {
			// fly somewhere new: a window top if there is one, otherwise along the taskbar
			var perches []Platform
			for _, p := range w.Env.Platforms {
				if p.X1-p.X0 > margin*2 && p.ID != b.plat && !(w.Opt.TaskbarOnly && !p.Floor()) {
					perches = append(perches, p)
				}
			}
			p := here
			if len(perches) > 0 && chance(0.85) {
				p = perches[rand.IntN(len(perches))]
			}
			x := rnd(p.X0+margin, p.X1-margin)
			b.interrupt(crouch(0.18), flyToPlatform(p.ID, x-p.Left), act("look", 0.8))
		}},
	}
	if o != nil && !o.dragging && !o.air {
		if o.sleeping {
			choices = append(choices, choice{sleepy * 0.8, func() { b.interrupt(goToSleep(w, b)...) }})
		} else {
			choices = append(choices,
				choice{7 * calm, func() { b.interrupt(visit(o)...) }},
				choice{4 * b.lively() * calm, func() { startTag(w, b, o) }})
		}
	}
	if calm == 1 && len(w.Items) == 0 && w.Env.IdleSec < 60 {
		choices = append(choices, choice{2 * b.lively(), func() {
			it := w.AddItem(Ball, clamp(b.x+float64(b.facing)*80*s, here.X0+margin, here.X1-margin), here.Y-70*s)
			b.interrupt(chirp(SndHappy, "bang"), playBall(it, 4))
		}})
	}

	total := 0.0
	for _, c := range choices {
		total += c.weight
	}
	r := rand.Float64() * total
	for _, c := range choices {
		if r -= c.weight; r <= 0 {
			c.do()
			return
		}
	}
	b.interrupt(act("idle", 2))
}

// maybeChase starts a spontaneous game of catch-the-pointer when the mouse is lively.
func (b *Bird) maybeChase(w *World) {
	if !w.Opt.Chase || b.chaseWait > 0 || b.sleeping || b.air || w.userBusy() {
		return
	}
	if w.cursorSpeed < 350 || math.Hypot(w.Env.CX-b.x, w.Env.CY-b.y) > 700*w.Opt.Scale {
		return
	}
	b.chaseWait = rnd(35, 80) / b.lively()
	if chance(0.7) {
		b.interrupt(chirp(SndSurprise, "bang"), chaseCursor(rnd(4, 8)), act("idle", 1))
	}
}

// ---------------------------------------------------------------- steps

func act(anim string, dur float64) step {
	return func(w *World, b *Bird, dt float64) bool {
		switch anim {
		case "preen":
			b.pose(anim, int(b.t*2.2))
			b.tilt = 0.07 * math.Sin(b.t*9) * float64(b.facing)
		case "peck":
			b.pose(anim, int(b.t*4))
			b.tilt = 0.16 * math.Max(0, math.Sin(b.t*12)) * float64(b.facing)
		case "happy":
			b.pose(anim, int(b.t*6))
			b.lift = 5 * w.Opt.Scale * math.Abs(math.Sin(b.t*9))
		case "play":
			b.pose(anim, int(b.t*7))
			b.lift = 10 * w.Opt.Scale * math.Abs(math.Sin(b.t*8))
		case "look":
			b.pose(anim, int(b.t*1.3))
			b.tilt = -0.09 * math.Sin(math.Min(1, b.t*3)*math.Pi/2) * float64(b.facing)
		case "idle":
			if b.anim != "blink" {
				b.pose("idle", 0)
			}
		default:
			b.pose(anim, 0)
		}
		return b.t >= dur
	}
}

func crouch(dur float64) step { return act("crouch", dur) }

func chirp(snd Sound, icon string) step {
	return func(w *World, b *Bird, dt float64) bool {
		w.say(snd)
		if icon != "" {
			n := 1
			if icon == "heart" {
				n = 3
			}
			b.emit(icon, n, w.Opt.Scale)
		}
		return true
	}
}

func face(x func(w *World) float64) step {
	return func(w *World, b *Bird, dt float64) bool {
		b.look(x(w))
		return true
	}
}

// walkStep moves along the current perch toward x. It reports arrival.
func (b *Bird) walkStep(w *World, x float64, run bool, dt float64) bool {
	s := w.Opt.Scale
	p, _ := w.platform(b.plat, b.x)
	x = clamp(x, p.X0+20*s, p.X1-20*s)
	d := x - b.x
	if math.Abs(d) < 3*s {
		return true
	}
	b.look(x)
	speed, fps, anim := 52*s*math.Sqrt(b.lively()), 7.0, "walk"
	if run {
		speed, fps, anim = 190*s*math.Sqrt(b.lively()), 15.0, "run"
		b.energy -= dt / 300
	}
	b.pose(anim, int(b.t*fps))
	b.lift = 1.8 * s * math.Abs(math.Sin(b.t*fps*math.Pi/2))
	b.x += math.Copysign(math.Min(math.Abs(d), speed*dt), d)
	return false
}

// walk goes to a position given relative to the perch's left edge.
func walk(rel float64, run bool) step {
	return func(w *World, b *Bird, dt float64) bool {
		p, _ := w.platform(b.plat, b.x)
		return b.walkStep(w, p.Left+rel, run, dt) || b.t > 14
	}
}

// jump hops dx pixels sideways with the given height (in sprite pixels).
func jump(dx, height float64) step {
	return func(w *World, b *Bird, dt float64) bool {
		s := w.Opt.Scale
		const wind, dur = 0.12, 0.5
		if b.t < wind {
			b.pose("crouch", 0)
			if dx != 0 {
				b.look(b.x + dx)
			}
			return false
		}
		if b.data[0] == 0 {
			b.data[0], b.data[1] = 1, b.x
			b.air = true
		}
		k := math.Min(1, (b.t-wind)/dur)
		p, _ := w.platform(b.plat, b.data[1])
		b.x = b.data[1] + dx*k
		b.y = p.Y - 4*height*s*k*(1-k)
		b.pose("fly", int(b.t*13))
		b.tilt = (k - 0.5) * 0.35 * float64(b.facing)
		if k >= 1 {
			q, ok := w.platform(b.plat, b.x)
			if !ok {
				b.vx, b.vy = 0, 0
				b.interrupt(fall())
				return false
			}
			b.land(q, w)
			return true
		}
		return false
	}
}

// flyToPlatform arcs through the air to a spot on a perch.
func flyToPlatform(id int64, rel float64) step {
	return func(w *World, b *Bird, dt float64) bool {
		s := w.Opt.Scale
		p, _ := w.platform(id, 0)
		if p.ID != id {
			p = w.floorAt(b.x, b.y)
		}
		tx, ty := clamp(p.Left+rel, p.X0+20*s, p.X1-20*s), p.Y
		if q, ok := w.platform(id, tx); ok {
			p, ty = q, q.Y
		}
		if b.data[0] == 0 {
			b.data[0], b.data[1], b.data[2] = 1, b.x, b.y
			b.data[3] = clamp(math.Hypot(tx-b.x, ty-b.y)/(430*s), 0.55, 3)
			b.air = true
			b.look(tx)
			b.energy -= 0.02
		}
		k := math.Min(1, b.t/b.data[3])
		e := k * k * (3 - 2*k)
		arc := math.Min(150*s, 40*s+math.Abs(tx-b.data[1])*0.18)
		b.x = b.data[1] + (tx-b.data[1])*e
		b.y = b.data[2] + (ty-b.data[2])*e - arc*math.Sin(math.Pi*e)
		for _, m := range w.Env.Monitors {
			if b.x >= m.L && b.x < m.R {
				b.y = math.Max(b.y, math.Min(m.T+75*s, ty))
			}
		}
		b.pose("fly", int(b.t*13))
		b.tilt = clamp((e-0.5)*0.4, -0.2, 0.2) * float64(b.facing)
		if k >= 1 {
			b.x = tx
			b.land(p, w)
			return true
		}
		return false
	}
}

// fall flutters down until something is underfoot.
func fall() step {
	return func(w *World, b *Bird, dt float64) bool {
		s := w.Opt.Scale
		b.air = true
		prev := b.y
		b.vy = math.Min(b.vy+850*s*dt, 230*s)
		b.vx *= math.Pow(0.25, dt)
		b.x += b.vx * dt
		b.y += b.vy * dt
		floor := w.floorAt(b.x, b.y)
		b.x = clamp(b.x, floor.X0+20*s, floor.X1-20*s)
		b.pose("fly", int(b.t*14))
		b.tilt = 0.08 * math.Sin(b.t*7)
		if !w.Opt.TaskbarOnly && b.vy > 0 {
			for _, p := range w.Env.Platforms {
				if !p.Floor() && b.x >= p.X0 && b.x <= p.X1 && prev <= p.Y && b.y >= p.Y && p.Y < floor.Y {
					b.land(p, w)
					return true
				}
			}
		}
		if b.y >= floor.Y && b.vy >= 0 {
			b.land(floor, w)
			return true
		}
		return false
	}
}

// goTo walks there if it is close on the same perch, otherwise flies.
func goTo(id int64, rel float64, run bool) step {
	var chosen step
	var started *Bird
	return func(w *World, b *Bird, dt float64) bool {
		if started != b || b.t <= dt {
			started = b
			p, _ := w.platform(id, 0)
			switch {
			case b.air:
				chosen = flyToPlatform(id, rel)
			case p.ID == b.plat && math.Abs(p.Left+rel-b.x) < 520*w.Opt.Scale:
				chosen = walk(rel, run)
			default:
				chosen = flyToPlatform(id, rel)
			}
		}
		return chosen(w, b, dt)
	}
}

func goToSleep(w *World, b *Bird) []step {
	s := w.Opt.Scale
	f := w.floorAt(b.x, b.y)
	x := clamp(b.x+rnd(-140, 140)*s, f.X0+45*s, f.X1-45*s)
	if o := b.other(w); o != nil && o.plat == f.ID && (o.sleeping || math.Abs(o.x-x) < 60*s) {
		x = clamp(o.x+math.Copysign(58*s, b.x-o.x), f.X0+45*s, f.X1-45*s)
	}
	return []step{
		goTo(f.ID, x-f.Left, false),
		act("idle", 1),
		chirp(SndSleepy, ""),
		func(w *World, b *Bird, dt float64) bool {
			b.pose("settle", min(int(b.t*2.4), 3))
			return b.t > 1.7
		},
		sleep(rnd(45, 150)),
		stretchStep(),
		act("idle", 1),
	}
}

func sleep(dur float64) step {
	return func(w *World, b *Bird, dt float64) bool {
		b.sleeping = true
		b.pose("sleep", 0)
		// stay asleep while nobody is at the computer
		if b.t > dur && b.energy > 0.7 && w.Env.IdleSec < 120 {
			b.sleeping = false
			return true
		}
		return false
	}
}

func wakeUp() []step {
	return []step{
		func(w *World, b *Bird, dt float64) bool {
			b.sleeping = false
			b.energy = math.Max(b.energy, 0.6)
			b.pose("settle", max(2-int(b.t*5), 0))
			return b.t > 0.6
		},
		chirp(SndSurprise, "bang"),
		act("idle", 0.4),
		stretchStep(),
		act("idle", 1),
	}
}

func stretchStep() step {
	frames := []int{0, 1, 2, 3, 2, 3, 1, 0}
	holds := []float64{0.55, 0.3, 0.5, 0.35, 0.35, 0.45, 0.25, 0.4}
	return func(w *World, b *Bird, dt float64) bool {
		b.sleeping = false
		t := b.t
		for i, h := range holds {
			if t < h {
				b.pose("stretch", frames[i])
				b.sy = 1 + 0.04*math.Sin(t/h*math.Pi)
				return false
			}
			t -= h
		}
		return true
	}
}

func stretch() []step { return []step{stretchStep(), act("idle", rnd(0.5, 1.5))} }

func playAlone() []step {
	spin := func(w *World, b *Bird, dt float64) bool {
		n := int(b.t / 0.28)
		if n > int(b.data[0]) {
			b.data[0] = float64(n)
			b.facing = -b.facing
		}
		b.pose("play", n)
		b.lift = 12 * w.Opt.Scale * math.Abs(math.Sin(b.t/0.28*math.Pi))
		return b.t > 1.4
	}
	return []step{chirp(SndHappy, "note"), spin, jump(0, 34), act("play", 0.9), chirp(SndChirp, "note"), act("idle", 1)}
}

func visit(o *Bird) []step {
	approach := func(w *World, b *Bird, dt float64) bool {
		s := w.Opt.Scale
		if o.air || o.dragging || b.t > 10 {
			return true
		}
		side := math.Copysign(58*s, b.x-o.x)
		if o.plat != b.plat {
			p, _ := w.platform(o.plat, o.x)
			b.interrupt(flyToPlatform(p.ID, o.x+side-p.Left), face(func(*World) float64 { return o.x }),
				chirp(SndHappy, "heart"), act("preen", 2), act("idle", 1.5))
			return false
		}
		return b.walkStep(w, o.x+side, false, dt)
	}
	return []step{approach, face(func(*World) float64 { return o.x }), chirp(SndChirp, "heart"), act("look", 1.2), act("preen", 2), act("idle", 1.5)}
}

// startTag makes one bird scamper off and the other run after it.
func startTag(w *World, a, o *Bird) {
	if a.plat != o.plat || o.sleeping {
		a.interrupt(visit(o)...)
		return
	}
	s := w.Opt.Scale
	p, _ := w.platform(a.plat, a.x)
	dest := p.X0 + 50*s
	if o.x-p.X0 < p.X1-o.x {
		dest = p.X1 - 50*s
	}
	dest = clamp(dest, o.x-520*s, o.x+520*s)
	o.interrupt(chirp(SndSurprise, "bang"), walk(dest-p.Left, true), face(func(*World) float64 { return a.x }), act("play", 0.8), act("idle", 1))
	a.interrupt(chirp(SndHappy, "note"), act("crouch", 0.35),
		func(w *World, b *Bird, dt float64) bool {
			if o.plat != b.plat || o.air || b.t > 7 {
				return true
			}
			return b.walkStep(w, o.x-math.Copysign(55*s, o.x-b.x), true, dt) && b.t > 1.2
		},
		jump(0, 28), chirp(SndHappy, "heart"), act("idle", 1))
}

// chaseCursor runs or flies after the mouse, always stopping beside it so clicks are never blocked.
func chaseCursor(dur float64) step {
	return func(w *World, b *Bird, dt float64) bool {
		s := w.Opt.Scale
		cx, cy := w.Env.CX, w.Env.CY
		side := 1.0
		if b.x < cx {
			side = -1
		}
		b.energy -= dt / 260
		over := b.t > dur
		reach := 62 + 64*float64(b.Index) // the second bird hangs back a little
		if !b.air {
			p, _ := w.platform(b.plat, b.x)
			high := p.Y-cy > 150*s || (!p.Floor() && cy-p.Y > 80*s)
			if over {
				return true
			}
			if high && !w.Opt.TaskbarOnly {
				b.air = true
				b.vx, b.vy = 0, -160*s
				return false
			}
			if b.walkStep(w, cx+side*reach*s, true, dt) {
				b.look(cx)
				if math.Abs(cx-b.x) < (reach+28)*s && math.Abs(cy-b.y) < 120*s {
					b.pose("happy", int(b.t*5))
					b.lift = 9 * s * math.Abs(math.Sin(b.t*8))
				} else {
					b.pose("look", int(b.t*2))
				}
			}
			return false
		}
		if over {
			b.vx, b.vy = b.vx*0.5, 0
			f := w.floorAt(b.x, b.y)
			b.interrupt(flyToPlatform(f.ID, clamp(b.x+rnd(-80, 80)*s, f.X0+40*s, f.X1-40*s)-f.Left), act("idle", 1.2))
			return false
		}
		tx, ty := cx+side*(reach+16)*s, cy+(34+26*float64(b.Index))*s+8*s*math.Sin(b.t*5+float64(b.Index)*2)
		floor := w.floorAt(b.x, b.y)
		ty = math.Min(ty, floor.Y)
		b.vx += ((tx-b.x)*14 - b.vx*5) * dt
		b.vy += ((ty-b.y)*14 - b.vy*5) * dt
		if sp, top := math.Hypot(b.vx, b.vy), 620*s; sp > top {
			b.vx, b.vy = b.vx*top/sp, b.vy*top/sp
		}
		b.x = clamp(b.x+b.vx*dt, floor.X0+10, floor.X1-10)
		b.y += b.vy * dt
		b.look(cx)
		b.pose("fly", int(b.t*13))
		b.tilt = clamp(b.vx/(2200*s), -0.22, 0.22)
		if b.y >= floor.Y-1 && floor.Y-cy < 140*s {
			b.land(floor, w)
		}
		return false
	}
}

// playBall chases the ball and kicks it around.
func playBall(it *Item, kicks int) step {
	return func(w *World, b *Bird, dt float64) bool {
		s := w.Opt.Scale
		if it.Gone || b.t > 18 || int(b.data[0]) >= kicks {
			return true
		}
		b.data[1] -= dt
		if it.Dragging {
			b.look(it.X)
			if !b.air {
				b.pose("look", int(b.t*2))
			}
			return false
		}
		if b.air {
			b.interrupt(fall(), playBall(it, kicks-int(b.data[0])))
			return false
		}
		p, _ := w.platform(b.plat, b.x)
		below := it.Y - p.Y
		if it.Resting && (math.Abs(below) > 30*s || it.X < p.X0 || it.X > p.X1) {
			q := w.floorAt(it.X, it.Y)
			for _, c := range w.Env.Platforms {
				if it.X >= c.X0 && it.X <= c.X1 && math.Abs(c.Y-it.Y) < 4 {
					q = c
				}
			}
			side := math.Copysign(40*s, b.x-it.X)
			b.interrupt(flyToPlatform(q.ID, it.X+side-q.Left), playBall(it, kicks-int(b.data[0])))
			return false
		}
		if math.Abs(it.X-b.x) < 36*s && it.Y > b.y-50*s && b.data[1] <= 0 {
			dir := float64(b.facing)
			if it.X < p.X0+80*s {
				dir = 1
			} else if it.X > p.X1-80*s {
				dir = -1
			}
			it.VX = dir * rnd(150, 340) * s
			it.VY = -rnd(180, 380) * s
			it.Y -= 3
			it.quiet = 0
			b.data[0]++
			b.data[1] = 0.8
			b.squash = 1
			w.say(SndChirp)
			if chance(0.4) {
				b.emit("note", 1, s)
			}
			return false
		}
		if b.walkStep(w, it.X-math.Copysign(18*s, it.X-b.x), true, dt) {
			b.look(it.X)
			b.pose("play", int(b.t*5))
		}
		return false
	}
}

func eatSeed(it *Item) step {
	return func(w *World, b *Bird, dt float64) bool {
		s := w.Opt.Scale
		if it.Gone {
			return true
		}
		if b.t > 20 {
			it.Gone = true
			return true
		}
		if !it.Resting {
			b.look(it.X)
			if !b.air {
				b.pose("look", 0)
			}
			return false
		}
		if b.air {
			b.interrupt(fall(), eatSeed(it))
			return false
		}
		p, _ := w.platform(b.plat, b.x)
		if math.Abs(it.Y-p.Y) > 4 || it.X < p.X0 || it.X > p.X1 {
			q := w.floorAt(it.X, it.Y)
			for _, c := range w.Env.Platforms {
				if it.X >= c.X0 && it.X <= c.X1 && math.Abs(c.Y-it.Y) < 4 {
					q = c
				}
			}
			b.interrupt(flyToPlatform(q.ID, it.X-26*s*float64(b.facing)-q.Left), eatSeed(it))
			return false
		}
		side := math.Copysign(24*s, b.x-it.X)
		if b.data[0] == 0 && !b.walkStep(w, it.X+side, true, dt) && math.Abs(b.x-it.X) > 34*s {
			return false
		}
		b.look(it.X)
		b.data[0] += dt
		b.pose("peck", int(b.data[0]*4))
		b.tilt = 0.2 * math.Max(0, math.Sin(b.data[0]*12)) * float64(b.facing)
		if b.data[0] > 1.6 {
			it.Gone = true
			b.energy = math.Min(1, b.energy+0.25)
			b.interrupt(chirp(SndHappy, "heart"), act("happy", 1), act("idle", 1))
		}
		return false
	}
}

// ---------------------------------------------------------------- your hands

// Click reacts to a poke.
func (b *Bird) Click(w *World) {
	s := w.Opt.Scale
	toYou := face(func(w *World) float64 { return w.Env.CX })
	b.clicks++
	if b.air {
		w.say(SndSurprise)
		b.emit("heart", 1, s)
		return
	}
	if b.sleeping {
		b.sleeping = false
		b.interrupt(wakeUp()...)
		return
	}
	if b.clicks > 3.5 {
		// too much poking: fly off
		b.clicks = 0
		f := w.floorAt(b.x, b.y)
		x := b.x + math.Copysign(rnd(260, 520)*s, b.x-w.Env.CX)
		if x < f.X0+40*s || x > f.X1-40*s {
			x = b.x - (x - b.x)
		}
		b.interrupt(chirp(SndSurprise, "bang"), flyToPlatform(f.ID, clamp(x, f.X0+40*s, f.X1-40*s)-f.Left), toYou, act("look", 1.5))
		return
	}
	switch rand.IntN(4) {
	case 0:
		b.interrupt(toYou, chirp(SndHappy, "heart"), jump(0, 30), act("happy", 1.1), act("idle", 1))
	case 1:
		b.interrupt(toYou, chirp(SndChirp, "note"), act("look", 0.7), chirp(SndChirp, "note"), act("happy", 0.8), act("idle", 1))
	case 2:
		b.interrupt(toYou, chirp(SndHappy, "heart"), act("preen", 2), act("idle", 1))
	default:
		b.interrupt(chirp(SndSurprise, "bang"), jump(0, 48), toYou, act("play", 1), act("idle", 1))
	}
}

// Stroke is called as the mouse rubs over a bird without any button held.
func (b *Bird) Stroke(w *World, dist float64) {
	if b.air || b.dragging {
		return
	}
	b.pet += dist
	if b.pet > 260*w.Opt.Scale {
		b.pet = 0
		w.say(SndHappy)
		b.emit("heart", 2, w.Opt.Scale)
		if !b.sleeping {
			b.interrupt(act("preen", 2.2), act("idle", 1))
		}
	}
}

func (b *Bird) Grab(w *World) {
	b.dragging, b.air, b.sleeping = true, true, false
	b.dragDX, b.dragDY = b.x-w.Env.CX, b.y-w.Env.CY
	b.vx, b.vy = 0, 0
	b.interrupt()
	w.say(SndSurprise)
}

func (b *Bird) updateDrag(w *World, dt float64) {
	// hang just under the pointer
	b.dragDX += (0 - b.dragDX) * math.Min(1, dt*10)
	b.dragDY += (46*w.Opt.Scale - b.dragDY) * math.Min(1, dt*10)
	nx, ny := w.Env.CX+b.dragDX, w.Env.CY+b.dragDY
	b.vx += ((nx-b.x)/dt - b.vx) * math.Min(1, dt*12)
	b.vy += ((ny-b.y)/dt - b.vy) * math.Min(1, dt*12)
	b.x, b.y = nx, ny
	b.pose("fly", int(b.t*15))
	b.tilt = clamp(-b.vx/(1600*w.Opt.Scale), -0.45, 0.45)
}

func (b *Bird) Release(w *World) {
	s := w.Opt.Scale
	b.dragging = false
	b.vx = clamp(b.vx, -900*s, 900*s)
	b.vy = clamp(b.vy, -500*s, 200*s)
	if math.Abs(b.vx) > 40*s {
		b.look(b.x + b.vx)
	}
	f := w.floorAt(b.x, b.y)
	if b.y > f.Y {
		b.y = f.Y
		b.vy = 0
	}
	b.interrupt(fall(), act("idle", 0.6), chirp(SndChirp, "note"), act("preen", 1.5))
}

// ---------------------------------------------------------------- picture

// Canvas geometry in sprite pixels; the anchor is where the feet are.
const (
	canvasW, canvasH = 200.0, 200.0
	anchorX, anchorY = 100.0, 156.0
	sink             = 2.0 // feet overlap the perch edge slightly
)

func (b *Bird) Render(c *Canvas, s float64) {
	c.Clear()
	ax, ay := anchorX*s, (anchorY+sink)*s-b.lift
	sx := b.turn
	if math.Abs(sx) < 0.18 {
		sx = math.Copysign(0.18, sx)
	}
	sx *= b.sx * s
	t := b.fade
	if t < 1 {
		c.Add(sprites[b.prevSprite], ax, ay, sx, b.sy*s, b.tilt, 28*s, 1-t)
	}
	c.Add(sprites[b.sprite], ax, ay, sx, b.sy*s, b.tilt, 28*s, t)
	for _, p := range b.particles {
		alpha := math.Min(1, math.Min(p.age*6, (p.ttl-p.age)*2.5))
		unit := 2.6 * s
		if p.kind == "z" {
			unit = (1.2 + p.age*0.6) * s
		}
		c.Glyph(p.kind, anchorX*s+p.x, anchorY*s+p.y, unit, alpha)
	}
}
