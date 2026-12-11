//go:build !windows

// Headless simulator used to test behaviour without a Windows desktop.
package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"math/rand/v2"
	"os"
)

const W, H = 960, 540

func env() Env {
	return Env{
		Monitors: []Rect{{0, 0, W, H}},
		Platforms: []Platform{
			{ID: -1, X0: 0, X1: W, Y: H - 40, Left: 0},
			{ID: 77, X0: 140, X1: 520, Y: 250, Left: 110},
		},
		CX: 800, CY: 100, Hour: 14,
	}
}

func frame(w *World) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, W, H))
	fill := func(r image.Rectangle, c color.RGBA) { draw.Draw(img, r, &image.Uniform{c}, image.Point{}, draw.Src) }
	fill(img.Bounds(), color.RGBA{52, 92, 140, 255})
	for _, p := range w.Env.Platforms {
		if !p.Floor() {
			fill(image.Rect(int(p.Left), int(p.Y), int(p.Left)+470, int(p.Y)+150), color.RGBA{225, 228, 234, 255})
			fill(image.Rect(int(p.Left), int(p.Y), int(p.Left)+470, int(p.Y)+28), color.RGBA{245, 246, 250, 255})
		}
	}
	fill(image.Rect(0, H-40, W, H), color.RGBA{28, 30, 38, 255})
	over := func(c *Canvas, x, y int) {
		for j := 0; j < c.H; j++ {
			for i := 0; i < c.W; i++ {
				s := c.Pix[(j*c.W+i)*4:]
				if s[3] == 0 || !image.Pt(x+i, y+j).In(img.Bounds()) {
					continue
				}
				d := img.Pix[img.PixOffset(x+i, y+j):]
				ia := 255 - int(s[3])
				d[0] = byte(int(s[2]) + int(d[0])*ia/255)
				d[1] = byte(int(s[1]) + int(d[1])*ia/255)
				d[2] = byte(int(s[0]) + int(d[2])*ia/255)
			}
		}
	}
	s := w.Opt.Scale
	for _, it := range w.Items {
		c := NewCanvas(int(40*s), int(40*s))
		if it.Kind == Ball {
			c.Ball(20*s, 20*s, it.radius(s), it.Angle)
		} else {
			c.Glyph("seed", 20*s, 20*s, 2*s, 1)
		}
		over(c, int(it.X-20*s), int(it.Y-it.radius(s)-20*s))
	}
	for _, b := range w.Birds {
		c := NewCanvas(int(canvasW*s), int(canvasH*s))
		b.Render(c, s)
		over(c, int(math.Round(b.x-anchorX*s)), int(math.Round(b.y-anchorY*s)))
	}
	// cursor
	for j := 0; j < 16; j++ {
		for i := 0; i <= j*2/3; i++ {
			img.Set(int(w.Env.CX)+i, int(w.Env.CY)+j, color.White)
		}
	}
	return img
}

func save(img image.Image, name string) {
	f, err := os.Create(name)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	png.Encode(f, img)
}

func main() {
	if err := loadSprites(); err != nil {
		panic(err)
	}
	out := "."
	if len(os.Args) > 1 {
		out = os.Args[1]
	}
	const dt = 1.0 / 60

	// 1. long random soak: nothing may panic, leave the screen or get stuck
	states := map[string]int{}
	for run := 0; run < 12; run++ {
		w := NewWorld(Options{Scale: []float64{0.9, 1.2, 1.7}[run%3], Chase: true, TaskbarOnly: run%4 == 3}, env())
		held := [2]int{}
		var stuckAir [2]float64
		for i := 0; i < 60*60*20; i++ {
			if i%90 == 0 && rand.IntN(3) == 0 {
				w.Env.CX, w.Env.CY = rnd(0, W), rnd(0, H)
			} else if rand.IntN(4) == 0 && (i/600)%3 == 0 {
				w.Env.CX = clamp(w.Env.CX+rnd(-60, 60), 0, W-1)
				w.Env.CY = clamp(w.Env.CY+rnd(-60, 60), 0, H-1)
			}
			w.Env.IdleSec = 0
			if (i/3600)%7 == 5 {
				w.Env.IdleSec = 400
			}
			if i%700 == 0 { // move, shrink or close the window
				switch rand.IntN(5) {
				case 0:
					w.Env.Platforms = w.Env.Platforms[:1]
				case 1:
					w.Env.Platforms = env().Platforms
				case 2:
					if len(w.Env.Platforms) > 1 {
						dx, dy := rnd(-80, 80), rnd(-60, 60)
						p := &w.Env.Platforms[1]
						p.X0, p.X1, p.Left, p.Y = p.X0+dx, p.X1+dx, p.Left+dx, clamp(p.Y+dy, 150, 380)
					}
				}
			}
			b := w.Birds[rand.IntN(2)]
			switch rand.IntN(2500) {
			case 0:
				b.Click(w)
			case 1:
				if !b.dragging {
					b.Grab(w)
					held[b.Index] = 40
				}
			case 2:
				b.Stroke(w, 500)
			case 3:
				[]func(){w.CallHere, w.SleepAll, w.WakeAll, w.ChaseNow, w.ThrowBall, w.GiveTreat}[rand.IntN(6)]()
				for _, o := range w.Birds { // menu actions never apply to a held bird
					if o.dragging {
						o.Release(w)
					}
				}
			}
			for k, o := range w.Birds {
				if o.dragging {
					if held[k]--; held[k] <= 0 {
						o.Release(w)
					}
				}
			}
			w.Update(dt)
			w.Sounds = w.Sounds[:0]
			for k, o := range w.Birds {
				states[o.anim]++
				if math.IsNaN(o.x) || math.IsNaN(o.y) || (!o.dragging && (o.x < -5 || o.x > W+5 || o.y > H-39 || o.y < -400)) {
					panic(fmt.Sprintf("run %d step %d: bird %d off screen %v %v %s", run, i, k, o.x, o.y, o.anim))
				}
				if o.air && !o.dragging {
					stuckAir[k] += dt
				} else {
					stuckAir[k] = 0
				}
				if stuckAir[k] > 25 {
					panic(fmt.Sprintf("run %d: bird %d airborne too long at %v %v", run, k, o.x, o.y))
				}
				if len(o.particles) > 60 {
					panic("particle leak")
				}
			}
			if i%997 == 0 {
				c := NewCanvas(int(canvasW*w.Opt.Scale), int(canvasH*w.Opt.Scale))
				w.Birds[0].Render(c, w.Opt.Scale)
			}
		}
	}
	fmt.Println("soak ok, frames per animation:", states)

	// 2. scripted tour, rendered to PNGs
	w := NewWorld(Options{Scale: 1.2, Chase: false}, env())
	n := 0
	run := func(sec float64, every float64, move func(t float64)) {
		next := 0.0
		for t := 0.0; t < sec; t += dt {
			if move != nil {
				move(t)
			}
			w.Update(dt)
			if t >= next {
				save(frame(w), fmt.Sprintf("%s/f%04d.png", out, n))
				n++
				next += every
			}
		}
	}
	mark := func(s string) { fmt.Println(s, "starts at", n) }
	const every = 1.0 / 12
	quiet := func() {
		for _, b := range w.Birds {
			b.interrupt(act("idle", 30))
		}
	}
	mark("arrive")
	run(2.6, every, nil)
	mark("walk")
	w.Birds[0].interrupt(walk(300, false), act("idle", 9))
	w.Birds[1].interrupt(walk(860, true), act("idle", 9))
	run(3, every, nil)
	mark("stretch")
	quiet()
	w.Birds[0].interrupt(stretchStep(), act("idle", 9))
	w.Birds[1].interrupt(stretchStep(), act("idle", 9))
	run(3, every, nil)
	mark("chase")
	w.ChaseNow()
	run(4.5, every, func(t float64) { w.Env.CX, w.Env.CY = 480+300*math.Cos(t*1.4), 300+170*math.Sin(t*1.4) })
	mark("fly")
	w.Birds[0].interrupt(flyToPlatform(77, 150), act("idle", 9))
	w.Birds[1].interrupt(flyToPlatform(77, 300), act("idle", 9))
	run(2.5, every, nil)
	mark("sleep")
	w.SleepAll()
	run(8, every, nil)
	mark("click")
	w.WakeAll()
	run(3, every, nil)
	w.Env.CX, w.Env.CY = w.Birds[0].x, w.Birds[0].y-30
	w.Birds[0].Click(w)
	run(1.5, every, nil)
	mark("ball")
	w.Env.CX, w.Env.CY = 600, 300
	w.ThrowBall()
	run(5, every, nil)
	fmt.Println("total", n)
}
