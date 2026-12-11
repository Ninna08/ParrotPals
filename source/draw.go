package main

import (
	"bytes"
	_ "embed"
	"image"
	"image/draw"
	"image/png"
	"math"
)

//go:embed assets/atlas.png
var atlasPNG []byte

type frameRect struct{ X, Y, W, H, AX, AY int }

// Sprite holds premultiplied BGRA pixels plus the anchor (the point between the feet).
type Sprite struct {
	W, H   int
	AX, AY float64
	Pix    []byte
}

var sprites []*Sprite

func loadSprites() error {
	img, err := png.Decode(bytes.NewReader(atlasPNG))
	if err != nil {
		return err
	}
	n := image.NewNRGBA(img.Bounds())
	draw.Draw(n, n.Bounds(), img, image.Point{}, draw.Src)
	sprites = sprites[:0]
	for _, r := range frameRects {
		s := &Sprite{W: r.W, H: r.H, AX: float64(r.AX), AY: float64(r.AY), Pix: make([]byte, r.W*r.H*4)}
		for y := 0; y < r.H; y++ {
			for x := 0; x < r.W; x++ {
				c := n.NRGBAAt(r.X+x, r.Y+y)
				a := uint32(c.A)
				i := (y*r.W + x) * 4
				s.Pix[i] = byte(uint32(c.B) * a / 255)
				s.Pix[i+1] = byte(uint32(c.G) * a / 255)
				s.Pix[i+2] = byte(uint32(c.R) * a / 255)
				s.Pix[i+3] = byte(a)
			}
		}
		sprites = append(sprites, s)
	}
	return nil
}

// Canvas is a premultiplied BGRA surface, the format Windows layered windows use.
type Canvas struct {
	W, H int
	Pix  []byte
}

func NewCanvas(w, h int) *Canvas { return &Canvas{w, h, make([]byte, w*h*4)} }

func (c *Canvas) Clear() { clear(c.Pix) }

// Add draws a sprite with its anchor at (dx,dy). It adds weighted premultiplied
// values, so two calls with weights t and 1-t give a true cross-fade.
// sx < 0 mirrors the sprite. rot turns it around a point `pivot` pixels above the anchor.
func (c *Canvas) Add(s *Sprite, dx, dy, sx, sy, rot, pivot, weight float64) {
	if weight <= 0.004 || math.Abs(sx) < 0.02 || math.Abs(sy) < 0.02 {
		return
	}
	cos, sin := math.Cos(rot), math.Sin(rot)
	// source -> destination
	fwd := func(u, v float64) (float64, float64) {
		x, y := (u-s.AX)*sx, (v-s.AY)*sy+pivot
		return dx + x*cos - y*sin, dy - pivot + x*sin + y*cos
	}
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, p := range [4][2]float64{{0, 0}, {float64(s.W), 0}, {0, float64(s.H)}, {float64(s.W), float64(s.H)}} {
		x, y := fwd(p[0], p[1])
		minX, minY = math.Min(minX, x), math.Min(minY, y)
		maxX, maxY = math.Max(maxX, x), math.Max(maxY, y)
	}
	x0, y0 := max(int(minX)-1, 0), max(int(minY)-1, 0)
	x1, y1 := min(int(maxX)+2, c.W), min(int(maxY)+2, c.H)
	w := int(weight*256 + 0.5)
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			rx, ry := float64(x)+0.5-dx, float64(y)+0.5-(dy-pivot)
			lx, ly := rx*cos+ry*sin, -rx*sin+ry*cos-pivot
			u, v := lx/sx+s.AX-0.5, ly/sy+s.AY-0.5
			if u <= -1 || v <= -1 || u >= float64(s.W) || v >= float64(s.H) {
				continue
			}
			iu, iv := int(math.Floor(u)), int(math.Floor(v))
			fu, fv := int((u-float64(iu))*256), int((v-float64(iv))*256)
			var acc [4]int
			for k := 0; k < 4; k++ {
				px, py := iu+k&1, iv+k>>1
				if px < 0 || py < 0 || px >= s.W || py >= s.H {
					continue
				}
				wu, wv := 256-fu, 256-fv
				if k&1 == 1 {
					wu = fu
				}
				if k>>1 == 1 {
					wv = fv
				}
				q := wu * wv
				p := s.Pix[(py*s.W+px)*4:]
				acc[0] += int(p[0]) * q
				acc[1] += int(p[1]) * q
				acc[2] += int(p[2]) * q
				acc[3] += int(p[3]) * q
			}
			if acc[3] == 0 {
				continue
			}
			d := c.Pix[(y*c.W+x)*4:]
			for k := 0; k < 4; k++ {
				val := int(d[k]) + ((acc[k]>>16)*w)>>8
				d[k] = byte(min(val, 255))
			}
		}
	}
}

// blend paints a straight colour over the canvas.
func (c *Canvas) blend(x, y int, r, g, b byte, a float64) {
	if x < 0 || y < 0 || x >= c.W || y >= c.H || a <= 0 {
		return
	}
	d := c.Pix[(y*c.W+x)*4:]
	ia := 1 - a
	d[0] = byte(float64(b)*a + float64(d[0])*ia)
	d[1] = byte(float64(g)*a + float64(d[1])*ia)
	d[2] = byte(float64(r)*a + float64(d[2])*ia)
	d[3] = byte(255*a + float64(d[3])*ia)
}

// Little pixel icons that float above the birds.
var glyphs = map[string][]string{
	"heart": {".##.##.", "#oo#oo#", "#ooooo#", "#ooooo#", ".#ooo#.", "..#o#..", "...#..."},
	"z":     {"######.", "#oooo#.", "###o##.", "..#o#..", ".#o###.", "#oooo#.", "######."},
	"note":  {"...###.", "...#oo#", "...#.##", "...#...", ".###...", "#ooo#..", ".###..."},
	"bang":  {"..###..", "..#o#..", "..#o#..", "..#o#..", "..###..", "..#o#..", "..###.."},
	"seed":  {"..##..", ".#oo#.", "#oooo#", "#oooo#", ".#oo#.", "..##.."},
}

var glyphFill = map[string][3]byte{
	"heart": {255, 92, 128},
	"z":     {150, 190, 255},
	"note":  {255, 205, 70},
	"bang":  {255, 150, 40},
	"seed":  {214, 170, 96},
}

func (c *Canvas) Glyph(name string, cx, cy, unit, alpha float64) {
	g := glyphs[name]
	fill := glyphFill[name]
	u := max(int(unit+0.5), 1)
	ox, oy := int(cx)-len(g[0])*u/2, int(cy)-len(g)*u/2
	for j, row := range g {
		for i, ch := range row {
			if ch == '.' {
				continue
			}
			col := [3]byte{60, 30, 50}
			if ch == 'o' {
				col = fill
			}
			for y := 0; y < u; y++ {
				for x := 0; x < u; x++ {
					c.blend(ox+i*u+x, oy+j*u+y, col[0], col[1], col[2], alpha)
				}
			}
		}
	}
}

// Ball draws a striped toy ball that rolls by `angle`.
func (c *Canvas) Ball(cx, cy, r, angle float64) {
	for y := int(cy - r - 2); y <= int(cy+r+2); y++ {
		for x := int(cx - r - 2); x <= int(cx+r+2); x++ {
			dx, dy := float64(x)+0.5-cx, float64(y)+0.5-cy
			d := math.Hypot(dx, dy)
			a := math.Max(0, math.Min(1, r-d+0.5))
			if a == 0 {
				continue
			}
			var col [3]byte
			switch seg := int(math.Floor((math.Atan2(dy, dx)-angle)/(math.Pi/3))) & 1; {
			case d > r-math.Max(1.5, r*0.14):
				col = [3]byte{60, 35, 40}
			case d < r*0.28:
				col = [3]byte{250, 245, 235}
			case seg == 0:
				col = [3]byte{232, 76, 80}
			default:
				col = [3]byte{70, 165, 225}
			}
			if math.Hypot(dx+r*0.35, dy+r*0.4) < r*0.17 {
				col = [3]byte{255, 255, 255}
			}
			c.blend(x, y, col[0], col[1], col[2], a)
		}
	}
}
