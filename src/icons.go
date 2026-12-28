package main

import (
	"image"
	"math"
)

// Icons, the wordmark and the clock numerals are drawn from these paths with a
// round pen. Icons live on a 24 unit grid.
type path struct {
	p    [][2]float64
	fill bool
}
type shape []path

func ln(v ...float64) path {
	var p path
	for i := 0; i+1 < len(v); i += 2 {
		p.p = append(p.p, [2]float64{v[i], v[i+1]})
	}
	return p
}

func arc(cx, cy, r, from, to float64) path { return oval(cx, cy, r, r, from, to) }

func oval(cx, cy, rx, ry, from, to float64) path {
	n := max(4, int(math.Abs(to-from)/7))
	var p path
	for i := 0; i <= n; i++ {
		t := (from + (to-from)*float64(i)/float64(n)) * math.Pi / 180
		p.p = append(p.p, [2]float64{cx + rx*math.Cos(t), cy + ry*math.Sin(t)})
	}
	return p
}

func circ(cx, cy, r float64) path { return arc(cx, cy, r, 0, 360) }

func bez(x0, y0, x1, y1, x2, y2, x3, y3 float64) path {
	var p path
	for i := 0; i <= 14; i++ {
		t := float64(i) / 14
		u := 1 - t
		a, b, c, d := u*u*u, 3*u*u*t, 3*u*t*t, t*t*t
		p.p = append(p.p, [2]float64{a*x0 + b*x1 + c*x2 + d*x3, a*y0 + b*y1 + c*y2 + d*y3})
	}
	return p
}

func join(ps ...path) path {
	var o path
	for _, p := range ps {
		o.p = append(o.p, p.p...)
	}
	return o
}

func solidPath(p path) path { p.fill = true; return p }

func box(x, y, w, h, r float64) path {
	p := join(arc(x+w-r, y+r, r, -90, 0), arc(x+w-r, y+h-r, r, 0, 90), arc(x+r, y+h-r, r, 90, 180), arc(x+r, y+r, r, 180, 270))
	p.p = append(p.p, p.p[0])
	return p
}

func heart() path {
	return join(
		bez(12, 20.4, 5.4, 15.6, 2.8, 12.2, 2.8, 8.7), bez(2.8, 8.7, 2.8, 5.7, 5, 3.8, 7.5, 3.8), bez(7.5, 3.8, 9.4, 3.8, 11, 4.9, 12, 6.7),
		bez(12, 6.7, 13, 4.9, 14.6, 3.8, 16.5, 3.8), bez(16.5, 3.8, 19, 3.8, 21.2, 5.7, 21.2, 8.7), bez(21.2, 8.7, 21.2, 12.2, 18.6, 15.6, 12, 20.4))
}

func eye() shape {
	return shape{join(bez(2, 12, 5, 7.4, 8.4, 5.4, 12, 5.4), bez(12, 5.4, 15.6, 5.4, 19, 7.4, 22, 12), bez(22, 12, 19, 16.6, 15.6, 18.6, 12, 18.6), bez(12, 18.6, 8.4, 18.6, 5, 16.6, 2, 12)), circ(12, 12, 3)}
}

func sun() shape {
	s := shape{circ(12, 12, 4)}
	for i := 0; i < 8; i++ {
		t := float64(i) * math.Pi / 4
		s = append(s, ln(12+7*math.Cos(t), 12+7*math.Sin(t), 12+9.4*math.Cos(t), 12+9.4*math.Sin(t)))
	}
	return s
}

var icons = map[string]shape{
	"play":        {solidPath(ln(7.5, 4.5, 19.5, 12, 7.5, 19.5, 7.5, 4.5)), ln(7.5, 4.5, 19.5, 12, 7.5, 19.5, 7.5, 4.5)},
	"pause":       {solidPath(box(6, 4.5, 4, 15, 1)), solidPath(box(14, 4.5, 4, 15, 1))},
	"prev":        {ln(18, 5, 8.5, 12, 18, 19, 18, 5), ln(5.5, 5, 5.5, 19)},
	"next":        {ln(6, 5, 15.5, 12, 6, 19, 6, 5), ln(18.5, 5, 18.5, 19)},
	"heart":       {heart()},
	"heartfill":   {solidPath(heart()), heart()},
	"eye":         eye(),
	"hide":        append(eye(), ln(4.5, 3.5, 19.5, 20.5)),
	"info":        {circ(12, 12, 9), ln(12, 11, 12, 16.2), circ(12, 7.7, .35)},
	"sun":         sun(),
	"moon":        {join(arc(12, 12, 9, 5, 265), arc(16.8, 7.2, 7, 217, 53))},
	"menu":        {box(4, 4, 6.2, 6.2, 1.4), box(13.8, 4, 6.2, 6.2, 1.4), box(4, 13.8, 6.2, 6.2, 1.4), box(13.8, 13.8, 6.2, 6.2, 1.4)},
	"close":       {ln(6, 6, 18, 18), ln(18, 6, 6, 18)},
	"back":        {ln(14.5, 5, 7.5, 12, 14.5, 19)},
	"forward":     {ln(9.5, 5, 16.5, 12, 9.5, 19)},
	"gallery":     {box(3, 4, 18, 16, 2.5), circ(8.4, 9.2, 1.6), ln(3.4, 17.4, 8.8, 13.2, 12.2, 16, 16.2, 11.4, 20.6, 15.8)},
	"slideshow":   {box(3, 7.5, 14, 13, 2.2), join(ln(7.5, 3.5, 18.5, 3.5), arc(18.5, 6, 2.5, -90, 0), ln(21, 6, 21, 16)), ln(8.4, 11, 12.9, 14, 8.4, 17, 8.4, 11)},
	"memories":    {arc(12, 12, 9, -150, 150), ln(12, 7.2, 12, 12, 15.4, 14), ln(3.7, 3.2, 4.2, 7.5, 8.5, 7.1)},
	"display":     {box(3, 4, 18, 13, 2.2), ln(12, 17, 12, 20.6), ln(8, 20.6, 16, 20.6)},
	"connections": {arc(12, 19, 4.6, -135, -45), arc(12, 19, 9, -135, -45), arc(12, 19, 13.4, -135, -45), circ(12, 19, .5)},
	"system":      {ln(4, 6, 13, 6), circ(15.5, 6, 2.2), ln(18, 6, 20, 6), ln(4, 12, 6, 12), circ(8.4, 12, 2.2), ln(11, 12, 20, 12), ln(4, 18, 13, 18), circ(15.5, 18, 2.2), ln(18, 18, 20, 18)},
	"power":       {arc(12, 13, 8, -55, 235), ln(12, 3, 12, 12)},
	"restart":     {arc(12, 12, 8.6, -30, 270), ln(19.9, 2.9, 19.5, 7.7, 14.7, 7.3)},
	"undo":        {ln(9, 4.6, 4, 9.6, 9, 14.6), join(ln(4, 9.6, 14.4, 9.6), arc(14.4, 14.4, 4.8, -90, 90), ln(14.4, 19.2, 9, 19.2))},
	"check":       {ln(4.5, 12.6, 9.6, 17.6, 19.5, 6.8)},
	"plus":        {ln(12, 5, 12, 19), ln(5, 12, 19, 12)},
	"minus":       {ln(5, 12, 19, 12)},
	"person":      {circ(12, 8, 4), arc(12, 20.6, 8, -172, -8)},
	"album":       {box(4, 8, 16, 12.4, 2.2), ln(6.4, 5, 17.6, 5), ln(8.6, 2.4, 15.4, 2.4)},
	"clock":       {circ(12, 12, 9), ln(12, 7, 12, 12, 15.6, 14)},
	"calendar":    {box(3.5, 5, 17, 15.5, 2.4), ln(3.5, 10, 20.5, 10), ln(8, 2.8, 8, 7), ln(16, 2.8, 16, 7)},
	"wall":        {box(3, 5, 10, 13, 1), box(16, 5, 5, 5.4, .8), box(16, 13.4, 5, 4.6, .8)},
	"mat":         {box(3, 3.6, 18, 16.8, 1), box(7.4, 7.8, 9.2, 8.4, .4)},
	"touch":       {circ(12, 12, 2.4), arc(12, 12, 6.2, 0, 360), ln(12, 1.8, 12, 4), ln(12, 20, 12, 22.2), ln(1.8, 12, 4, 12), ln(20, 12, 22.2, 12)},
	"delete":      {ln(8, 5, 21, 5, 21, 19, 8, 19, 2.4, 12, 8, 5), ln(11.4, 9.2, 17, 14.8), ln(17, 9.2, 11.4, 14.8)},
	"shift":       {ln(12, 4, 20, 12.4, 15.6, 12.4, 15.6, 19.6, 8.4, 19.6, 8.4, 12.4, 4, 12.4, 12, 4)},
	"spark":       {join(bez(12, 2.6, 12.8, 9, 15, 11.2, 21.4, 12), bez(21.4, 12, 15, 12.8, 12.8, 15, 12, 21.4), bez(12, 21.4, 11.2, 15, 9, 12.8, 2.6, 12), bez(2.6, 12, 9, 11.2, 11.2, 9, 12, 2.6))},
}

// Thin monoline numerals on a 10 x 16 grid.
var numerals = map[rune]shape{
	'0': {oval(5, 8, 4.5, 7.6, 0, 360)},
	'1': {ln(2.4, 3.6, 5.8, .5, 5.8, 15.6)},
	'2': {join(arc(5, 4.8, 4.3, -170, 35), ln(.8, 15.5, 9.4, 15.5))},
	'3': {join(arc(4.8, 4.2, 3.8, -160, 90), arc(4.8, 11.8, 3.8, -90, 160))},
	'4': {ln(7.2, 15.6, 7.2, .5, .5, 11.2, 9.6, 11.2)},
	'5': {join(ln(8.6, .5, 2.4, .5, 1.68, 7.07), arc(4.7, 10.8, 4.8, -129, 155))},
	'6': {circ(5, 11, 4.6), bez(.4, 11, .5, 6, 3.4, 2.6, 7, .5)},
	'7': {ln(.8, .5, 9.2, .5, 3.6, 15.6)},
	'8': {circ(5, 4.2, 3.7), circ(5, 11.75, 3.85)},
	'9': {circ(5, 5.1, 4.6), bez(9.6, 5.1, 9.5, 10, 6.6, 13.5, 3, 15.6)},
	':': {circ(1.5, 5, .4), circ(1.5, 11.6, .4)},
}

var markShape = shape{
	ln(1, .8, 1, 15.2, 8, 15.2),
	join(ln(11.2, 5.8, 11.2, 11.2), arc(15.2, 11.2, 4, 180, 0)), ln(19.2, 5.8, 19.2, 15.2),
	ln(23.4, 15.2, 23.4, 5.8), join(arc(26.8, 9.2, 3.4, 180, 360), ln(30.2, 15.2)), join(arc(33.6, 9.2, 3.4, 180, 360), ln(37, 15.2)),
	circ(45.2, 10.5, 4.7), ln(49.9, 5.8, 49.9, 15.2),
}

type maskKey struct {
	name string
	h    int
}

var masks = map[maskKey]*image.Alpha{} // UI goroutine only

const maskPad = 3

// rasterise renders a shape; lw is the pen width in pixels.
func rasterise(s shape, uw, uh, scale, lw float64) *image.Alpha {
	w, h := int(math.Ceil(uw*scale))+2*maskPad, int(math.Ceil(uh*scale))+2*maskPad
	m := image.NewAlpha(image.Rect(0, 0, w, h))
	set := func(x, y int, v float64) {
		if c := uint8(clampf(v, 0, 1) * 255); c > m.Pix[y*m.Stride+x] {
			m.Pix[y*m.Stride+x] = c
		}
	}
	for _, p := range s {
		q := make([][2]float64, len(p.p))
		for i, v := range p.p {
			q[i] = [2]float64{v[0]*scale + maskPad, v[1]*scale + maskPad}
		}
		if p.fill {
			for y := 0; y < h; y++ {
				for x := 0; x < w; x++ {
					n := 0
					for k := 0; k < 16; k++ {
						if inside(q, float64(x)+float64(k%4)/4+.125, float64(y)+float64(k/4)/4+.125) {
							n++
						}
					}
					set(x, y, float64(n)/16)
				}
			}
			continue
		}
		hw := lw / 2
		for i := 0; i+1 < len(q); i++ {
			a, b := q[i], q[i+1]
			dx, dy := b[0]-a[0], b[1]-a[1]
			l2 := dx*dx + dy*dy
			x0, x1 := clampi(int(math.Min(a[0], b[0])-hw-1), 0, w-1), clampi(int(math.Max(a[0], b[0])+hw+1), 0, w-1)
			y0, y1 := clampi(int(math.Min(a[1], b[1])-hw-1), 0, h-1), clampi(int(math.Max(a[1], b[1])+hw+1), 0, h-1)
			for y := y0; y <= y1; y++ {
				for x := x0; x <= x1; x++ {
					px, py := float64(x)+.5-a[0], float64(y)+.5-a[1]
					t := 0.0
					if l2 > 0 {
						t = clampf((px*dx+py*dy)/l2, 0, 1)
					}
					set(x, y, hw+.5-math.Hypot(px-t*dx, py-t*dy))
				}
			}
		}
	}
	return m
}

func inside(q [][2]float64, x, y float64) bool {
	in := false
	for i, j := 0, len(q)-1; i < len(q); j, i = i, i+1 {
		if (q[i][1] > y) != (q[j][1] > y) && x < (q[j][0]-q[i][0])*(y-q[i][1])/(q[j][1]-q[i][1])+q[i][0] {
			in = !in
		}
	}
	return in
}

func getMask(name string, h int, s shape, uw, uh, lw float64) *image.Alpha {
	k := maskKey{name, h}
	m := masks[k]
	if m == nil {
		if len(masks) > 240 {
			clear(masks)
		}
		m = rasterise(s, uw, uh, float64(h)/uh, lw)
		masks[k] = m
	}
	return m
}

func icon(im *image.RGBA, name string, cx, cy, size int, c C) {
	s := icons[name]
	if s == nil {
		return
	}
	m := getMask(name, size, s, 24, 24, math.Max(1.6, float64(size)*.066))
	drawMask(im, m, cx-size/2-maskPad, cy-size/2-maskPad, c)
}

func numeralW(r rune, h int) int {
	u := 12.6
	if r == ':' {
		u = 5.6
	}
	return int(u*float64(h)/16 + .5)
}

func digitsW(s string, h int) int {
	n := 0
	for _, r := range s {
		n += numeralW(r, h)
	}
	return n - int(2.6*float64(h)/16)
}

// digits draws numerals with their top at y and height h.
func digits(im *image.RGBA, x, y, h int, s string, c C) int {
	for _, r := range s {
		if d := numerals[r]; d != nil {
			m := getMask("n"+string(r), h, d, 10, 16, math.Max(1.5, float64(h)*.042))
			drawMask(im, m, x-maskPad, y-maskPad, c)
		}
		x += numeralW(r, h)
	}
	return x
}

func wordmark(im *image.RGBA, x, y, h int, c, dot C) int {
	m := getMask("wordmark", h, markShape, 51, 16, math.Max(1.7, float64(h)*.095))
	drawMask(im, m, x-maskPad, y-maskPad, c)
	s := float64(h) / 16
	disc(im, x+int(54*s), y+int(14.4*s), max(2, int(1.25*s+.5)), dot)
	return int(55.2 * s)
}
