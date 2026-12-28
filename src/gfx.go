package main

import (
	"encoding/binary"
	"image"
	"image/color"
	"math"
	"runtime"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gomedium"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// C is a straight-alpha colour. Canvases themselves are always opaque.
type C color.NRGBA

func (c C) RGBA() (uint32, uint32, uint32, uint32) { return color.NRGBA(c).RGBA() }

func withA(c C, a uint8) C { c.A = a; return c }

func mix(a, b C, t float64) C {
	f := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*t + .5) }
	return C{f(a.R, b.R), f(a.G, b.G), f(a.B, b.B), f(a.A, b.A)}
}

func clampi(v, lo, hi int) int { return max(lo, min(hi, v)) }

func clampf(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }

var cores = clampi(runtime.NumCPU(), 1, 4)

// par splits n rows over the available cores.
func par(n int, f func(a, b int)) {
	if cores == 1 || n < 48 {
		f(0, n)
		return
	}
	var wg sync.WaitGroup
	step := (n + cores - 1) / cores
	for s := 0; s < n; s += step {
		wg.Add(1)
		go func() {
			defer wg.Done()
			f(s, min(n, s+step))
		}()
	}
	wg.Wait()
}

// lerp32 mixes two packed pixels, w is 0..256.
func lerp32(a, b, w uint32) uint32 {
	rb := (((a & 0xff00ff) * (256 - w)) + ((b & 0xff00ff) * w)) >> 8
	ag := (((a >> 8) & 0xff00ff) * (256 - w)) + (((b >> 8) & 0xff00ff) * w)
	return (rb & 0xff00ff) | (ag & 0xff00ff00)
}

func pack(c C) uint32 {
	return uint32(c.R) | uint32(c.G)<<8 | uint32(c.B)<<16 | 0xff000000
}

func blend(p []uint8, c C, cov uint32) {
	a := cov * uint32(c.A) / 255
	if a == 0 {
		return
	}
	if a >= 255 {
		p[0], p[1], p[2], p[3] = c.R, c.G, c.B, 255
		return
	}
	n := 255 - a
	p[0] = uint8((uint32(p[0])*n + uint32(c.R)*a + 127) / 255)
	p[1] = uint8((uint32(p[1])*n + uint32(c.G)*a + 127) / 255)
	p[2] = uint8((uint32(p[2])*n + uint32(c.B)*a + 127) / 255)
	p[3] = 255
}

func fill(im *image.RGBA, r image.Rectangle, c C) {
	r = r.Intersect(im.Rect)
	if r.Empty() || c.A == 0 {
		return
	}
	v, w := pack(c), uint32(c.A)*256/255
	for y := r.Min.Y; y < r.Max.Y; y++ {
		i := im.PixOffset(r.Min.X, y)
		row := im.Pix[i : i+r.Dx()*4]
		if c.A == 255 {
			for x := 0; x < len(row); x += 4 {
				binary.LittleEndian.PutUint32(row[x:], v)
			}
		} else {
			for x := 0; x < len(row); x += 4 {
				binary.LittleEndian.PutUint32(row[x:], lerp32(binary.LittleEndian.Uint32(row[x:]), v, w))
			}
		}
	}
}

// covRound is the anti-aliased coverage of a rounded rectangle at one pixel.
func covRound(x, y int, r image.Rectangle, rad float64) float64 {
	hw, hh := float64(r.Dx())/2, float64(r.Dy())/2
	qx := math.Abs(float64(x)+.5-float64(r.Min.X)-hw) - hw + rad
	qy := math.Abs(float64(y)+.5-float64(r.Min.Y)-hh) - hh + rad
	d := math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - rad
	return clampf(.5-d, 0, 1)
}

func put(im *image.RGBA, x, y int, c C, cov float64) {
	if cov > 0 && image.Pt(x, y).In(im.Rect) {
		blend(im.Pix[im.PixOffset(x, y):], c, uint32(cov*255+.5))
	}
}

func round(im *image.RGBA, r image.Rectangle, rad int, c C) {
	rad = min(rad, r.Dx()/2, r.Dy()/2)
	if rad <= 0 {
		fill(im, r, c)
		return
	}
	fill(im, image.Rect(r.Min.X, r.Min.Y+rad, r.Max.X, r.Max.Y-rad), c)
	fill(im, image.Rect(r.Min.X+rad, r.Min.Y, r.Max.X-rad, r.Min.Y+rad), c)
	fill(im, image.Rect(r.Min.X+rad, r.Max.Y-rad, r.Max.X-rad, r.Max.Y), c)
	for j := 0; j < rad; j++ {
		for i := 0; i < rad; i++ {
			v := covRound(r.Min.X+i, r.Min.Y+j, r, float64(rad))
			put(im, r.Min.X+i, r.Min.Y+j, c, v)
			put(im, r.Max.X-1-i, r.Min.Y+j, c, v)
			put(im, r.Min.X+i, r.Max.Y-1-j, c, v)
			put(im, r.Max.X-1-i, r.Max.Y-1-j, c, v)
		}
	}
}

// ring strokes the inside edge of a rounded rectangle.
func ring(im *image.RGBA, r image.Rectangle, rad int, w float64, c C) {
	rad = min(rad, r.Dx()/2, r.Dy()/2)
	band := int(math.Ceil(w)) + 1
	in := r.Inset(int(math.Ceil(w)))
	inRad := math.Max(0, float64(rad)-math.Ceil(w))
	one := func(x, y int) {
		v := covRound(x, y, r, float64(rad)) - covRound(x, y, in, inRad)
		put(im, x, y, c, v*math.Min(1, w))
	}
	edge := max(rad, band)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		if y-r.Min.Y < band || r.Max.Y-1-y < band {
			for x := r.Min.X; x < r.Max.X; x++ {
				one(x, y)
			}
			continue
		}
		n := band
		if y-r.Min.Y < edge || r.Max.Y-1-y < edge {
			n = edge
		}
		n = min(n, r.Dx()/2)
		for i := 0; i < n; i++ {
			one(r.Min.X+i, y)
			one(r.Max.X-1-i, y)
		}
	}
}

func disc(im *image.RGBA, cx, cy, r int, c C) {
	round(im, image.Rect(cx-r, cy-r, cx+r, cy+r), r, c)
}

// shade lays a vertical black gradient so type stays legible on photographs.
func shade(im *image.RGBA, r image.Rectangle, top, bottom uint8) {
	h := max(1, r.Dy()-1)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		t := float64(y-r.Min.Y) / float64(h)
		t = t * t * (3 - 2*t)
		a := float64(top) + (float64(bottom)-float64(top))*t
		fill(im, image.Rect(r.Min.X, y, r.Max.X, y+1), C{8, 7, 6, uint8(a)})
	}
}

// shadow draws only outside r.
func shadow(im *image.RGBA, r image.Rectangle, rad, spread int, a uint8) {
	o := r.Inset(-spread).Intersect(im.Rect)
	hw, hh := float64(r.Dx())/2, float64(r.Dy())/2
	for y := o.Min.Y; y < o.Max.Y; y++ {
		inner := y >= r.Min.Y+rad && y < r.Max.Y-rad
		for x := o.Min.X; x < o.Max.X; x++ {
			if inner && x >= r.Min.X && x < r.Max.X {
				x = r.Max.X - 1
				continue
			}
			qx := math.Abs(float64(x)+.5-float64(r.Min.X)-hw) - hw + float64(rad)
			qy := math.Abs(float64(y)+.5-float64(r.Min.Y)-hh) - hh + float64(rad)
			d := math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - float64(rad)
			if d < 0 || d >= float64(spread) {
				continue
			}
			t := 1 - d/float64(spread)
			blend(im.Pix[im.PixOffset(x, y):], C{0, 0, 0, a}, uint32(t*t*255))
		}
	}
}

// blit draws src into r with bilinear sampling. sx, sy is the source origin and
// kx, ky the source step per output pixel. Images are zero based.
func blit(dst *image.RGBA, r image.Rectangle, src *image.RGBA, sx, sy, kx, ky float64) {
	c := r.Intersect(dst.Rect)
	sw, sh := src.Rect.Dx(), src.Rect.Dy()
	if c.Empty() || sw < 1 || sh < 1 {
		return
	}
	par(c.Dy(), func(a, b int) {
		for j := a; j < b; j++ {
			y := c.Min.Y + j
			fy := sy + (float64(y-r.Min.Y)+.5)*ky - .5
			y0 := int(math.Floor(fy))
			wy := uint32((fy - float64(y0)) * 256)
			y1 := clampi(y0+1, 0, sh-1)
			y0 = clampi(y0, 0, sh-1)
			r0 := src.Pix[y0*src.Stride : y0*src.Stride+sw*4]
			r1 := src.Pix[y1*src.Stride : y1*src.Stride+sw*4]
			o := dst.PixOffset(c.Min.X, y)
			d := dst.Pix[o : o+c.Dx()*4]
			fx := int((sx + (float64(c.Min.X-r.Min.X)+.5)*kx - .5) * 65536)
			step := int(kx * 65536)
			for i := 0; i < len(d); i += 4 {
				x0 := fx >> 16
				wx := uint32(fx>>8) & 255
				fx += step
				x1 := x0 + 1
				if x0 < 0 {
					x0, x1 = 0, 0
				} else if x1 >= sw {
					x1 = sw - 1
					x0 = min(x0, sw-1)
				}
				t := lerp32(binary.LittleEndian.Uint32(r0[x0*4:]), binary.LittleEndian.Uint32(r0[x1*4:]), wx)
				u := lerp32(binary.LittleEndian.Uint32(r1[x0*4:]), binary.LittleEndian.Uint32(r1[x1*4:]), wx)
				binary.LittleEndian.PutUint32(d[i:], lerp32(t, u, wy)|0xff000000)
			}
		}
	})
}

// roundCopy copies a same-size block of src to r with rounded corners.
func roundCopy(dst *image.RGBA, r image.Rectangle, rad int, src *image.RGBA, sp image.Point) {
	if !r.In(dst.Rect) {
		return
	}
	rad = min(rad, r.Dx()/2, r.Dy()/2)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		sy := y - r.Min.Y + sp.Y
		x0, x1 := r.Min.X, r.Max.X
		if y-r.Min.Y < rad || r.Max.Y-1-y < rad {
			for i := 0; i < rad; i++ {
				v := covRound(r.Min.X+i, y, r, float64(rad))
				for _, x := range [2]int{r.Min.X + i, r.Max.X - 1 - i} {
					p := src.Pix[src.PixOffset(x-r.Min.X+sp.X, sy):]
					put(dst, x, y, C{p[0], p[1], p[2], 255}, v)
				}
			}
			x0, x1 = x0+rad, x1-rad
		}
		if x1 > x0 {
			i, k := dst.PixOffset(x0, y), src.PixOffset(x0-r.Min.X+sp.X, sy)
			copy(dst.Pix[i:i+(x1-x0)*4], src.Pix[k:k+(x1-x0)*4])
		}
	}
}

// coverMap returns the blit parameters which crop src to fill w x h. Tall crops
// favour the upper part of a picture, where faces usually are.
func coverMap(sw, sh, w, h int) (sx, sy, k float64) {
	k = math.Min(float64(sw)/float64(w), float64(sh)/float64(h))
	return (float64(sw) - k*float64(w)) / 2, (float64(sh) - k*float64(h)) * .38, k
}

func cover(im *image.RGBA, r image.Rectangle, rad int, src *image.RGBA) {
	if r.Empty() {
		return
	}
	sx, sy, k := coverMap(src.Rect.Dx(), src.Rect.Dy(), r.Dx(), r.Dy())
	if rad == 0 {
		blit(im, r, src, sx, sy, k, k)
		return
	}
	t := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	blit(t, t.Rect, src, sx, sy, k, k)
	roundCopy(im, r, rad, t, image.Point{})
}

var scratch *image.RGBA // UI goroutine only

// frost draws a translucent panel from the small blurred copy of the photo.
func frost(im *image.RGBA, r image.Rectangle, rad int, small *image.RGBA, tint C) {
	if small == nil || im.Rect.Dy() > 800 {
		round(im, r, rad, withA(tint, 255))
		return
	}
	if scratch == nil {
		scratch = canvas()
	}
	kx, ky := float64(small.Rect.Dx())/1280, float64(small.Rect.Dy())/800
	blit(scratch, r, small, float64(r.Min.X)*kx, float64(r.Min.Y)*ky, kx, ky)
	fill(scratch, r, tint)
	roundCopy(im, r, rad, scratch, r.Min)
}

// shrinkBlur makes a w x h blurred miniature.
func shrinkBlur(src *image.RGBA, w, h, radius int) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	sw, sh := src.Rect.Dx(), src.Rect.Dy()
	for y := 0; y < h; y++ {
		y0, y1 := y*sh/h, max(y*sh/h+1, (y+1)*sh/h)
		for x := 0; x < w; x++ {
			x0, x1 := x*sw/w, max(x*sw/w+1, (x+1)*sw/w)
			var r, g, b, n uint32
			for yy := y0; yy < y1; yy += 2 {
				for xx := x0; xx < x1; xx += 2 {
					i := yy*src.Stride + xx*4
					r += uint32(src.Pix[i])
					g += uint32(src.Pix[i+1])
					b += uint32(src.Pix[i+2])
					n++
				}
			}
			i := y*out.Stride + x*4
			out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = uint8(r/n), uint8(g/n), uint8(b/n), 255
		}
	}
	for i := 0; i < 3; i++ {
		boxBlur(out, radius)
	}
	return out
}

func boxBlur(im *image.RGBA, rad int) {
	w, h := im.Rect.Dx(), im.Rect.Dy()
	line := make([]uint8, max(w, h)*3)
	pass := func(start, step, n int) {
		for i := 0; i < n; i++ {
			copy(line[i*3:i*3+3], im.Pix[start+i*step:start+i*step+3])
		}
		for c := 0; c < 3; c++ {
			sum := 0
			for i := -rad; i <= rad; i++ {
				sum += int(line[clampi(i, 0, n-1)*3+c])
			}
			for i := 0; i < n; i++ {
				im.Pix[start+i*step+c] = uint8(sum / (2*rad + 1))
				sum += int(line[min(i+rad+1, n-1)*3+c]) - int(line[max(i-rad, 0)*3+c])
			}
		}
	}
	for y := 0; y < h; y++ {
		pass(y*im.Stride, 4, w)
	}
	for x := 0; x < w; x++ {
		pass(x*4, im.Stride, h)
	}
}

// crossfade writes a mix of two canvases, w is 0..256.
func crossfade(dst, a, b *image.RGBA, w uint32) {
	par(800, func(y0, y1 int) {
		d, p, q := dst.Pix[y0*5120:y1*5120], a.Pix[y0*5120:y1*5120], b.Pix[y0*5120:y1*5120]
		for i := 0; i+4 <= len(d); i += 4 {
			binary.LittleEndian.PutUint32(d[i:], lerp32(binary.LittleEndian.Uint32(p[i:]), binary.LittleEndian.Uint32(q[i:]), w))
		}
	})
}

// push slides b over the place of a; off is how far (px) b has entered.
func push(dst, a, b *image.RGBA, off int, forward bool) {
	k := clampi(off, 0, 1280) * 4
	for y := 0; y < 800; y++ {
		d, p, q := dst.Pix[y*5120:(y+1)*5120], a.Pix[y*5120:(y+1)*5120], b.Pix[y*5120:(y+1)*5120]
		if forward {
			copy(d, p[k:])
			copy(d[5120-k:], q[:k])
		} else {
			copy(d[k:], p[:5120-k])
			copy(d, q[5120-k:])
		}
	}
}

// ---- type ----

type weight int

const (
	reg weight = iota
	med
	mono
)

type faceKey struct {
	w    weight
	size int
}
type glyphKey struct {
	f     faceKey
	r     rune
	phase uint8
}
type glyph struct {
	m   *image.Alpha
	at  image.Point
	adv fixed.Int26_6
}

// Text state is only used by the UI goroutine.
var (
	fonts  [3]*opentype.Font
	faces  = map[faceKey]font.Face{}
	glyphs = map[glyphKey]glyph{}
)

func face(k faceKey) font.Face {
	if f := faces[k]; f != nil {
		return f
	}
	if fonts[k.w] == nil {
		f, e := opentype.Parse([][]byte{goregular.TTF, gomedium.TTF, gomono.TTF}[k.w])
		if e != nil {
			panic(e)
		}
		fonts[k.w] = f
	}
	f, e := opentype.NewFace(fonts[k.w], &opentype.FaceOptions{Size: float64(k.size), DPI: 72, Hinting: font.HintingNone})
	if e != nil {
		panic(e)
	}
	faces[k] = f
	return f
}

func getGlyph(k glyphKey) glyph {
	if g, ok := glyphs[k]; ok {
		return g
	}
	if len(glyphs) > 2500 {
		clear(glyphs)
	}
	var g glyph
	dr, mask, mp, adv, ok := face(k.f).Glyph(fixed.Point26_6{X: fixed.Int26_6(k.phase) * 16}, k.r)
	if ok {
		g.adv, g.at = adv, dr.Min
		g.m = image.NewAlpha(image.Rect(0, 0, dr.Dx(), dr.Dy()))
		for y := 0; y < dr.Dy(); y++ {
			for x := 0; x < dr.Dx(); x++ {
				_, _, _, a := mask.At(mp.X+x, mp.Y+y).RGBA()
				g.m.Pix[y*g.m.Stride+x] = uint8(a >> 8)
			}
		}
	}
	glyphs[k] = g
	return g
}

func drawMask(im *image.RGBA, m *image.Alpha, x, y int, c C) {
	r := m.Rect.Add(image.Pt(x, y)).Intersect(im.Rect)
	for yy := r.Min.Y; yy < r.Max.Y; yy++ {
		row := m.Pix[(yy-y)*m.Stride:]
		o := im.PixOffset(r.Min.X, yy)
		for xx := r.Min.X; xx < r.Max.X; xx++ {
			if v := row[xx-x]; v != 0 {
				blend(im.Pix[o:o+4], c, uint32(v))
			}
			o += 4
		}
	}
}

// text draws with its baseline at y and returns the end x.
func text(im *image.RGBA, x, y int, s string, size int, w weight, c C) int {
	dot := fixed.I(x)
	for _, r := range s {
		g := getGlyph(glyphKey{faceKey{w, size}, r, uint8(dot&63) / 16})
		if g.m != nil {
			drawMask(im, g.m, dot.Floor()+g.at.X, y+g.at.Y, c)
		}
		dot += g.adv
	}
	return dot.Ceil()
}

func textW(s string, size int, w weight) int {
	var n fixed.Int26_6
	for _, r := range s {
		n += getGlyph(glyphKey{faceKey{w, size}, r, 0}).adv
	}
	return n.Ceil()
}

func textC(im *image.RGBA, cx, y int, s string, size int, w weight, c C) {
	text(im, cx-textW(s, size, w)/2, y, s, size, w, c)
}

func textR(im *image.RGBA, x, y int, s string, size int, w weight, c C) {
	text(im, x-textW(s, size, w), y, s, size, w, c)
}

func fitText(s string, size int, w weight, width int) string {
	if textW(s, size, w) <= width {
		return s
	}
	r := []rune(s)
	for len(r) > 0 && textW(string(r)+"…", size, w) > width {
		r = r[:len(r)-1]
	}
	return strings.TrimRight(string(r), " ") + "…"
}

func wrap(s string, size int, w weight, width int) []string {
	var out []string
	line := ""
	for _, word := range strings.Fields(s) {
		t := strings.TrimSpace(line + " " + word)
		if line != "" && textW(t, size, w) > width {
			out = append(out, line)
			t = word
		}
		line = t
	}
	if line != "" {
		out = append(out, line)
	}
	return out
}
