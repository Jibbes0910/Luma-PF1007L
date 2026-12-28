package main

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"strings"
	"sync"

	"golang.org/x/image/draw"
)

// FrameReq describes one finished picture. Everything here runs on workers and
// must not touch UI state such as the glyph cache.
type FrameReq struct {
	Tall    bool
	Split   int
	Rounded bool
	Key     string
	Rels    []string
	Paths   []string
	Mode    string
	Backing string
	K       int // 2 renders at double size for zooming
	Crop    crop
}

// crop places a filling photo: X and Y are the percentage of the surplus cut
// from the left and top, Zoom is percent of the least enlargement that fills.
type crop struct{ X, Y, Zoom int }

func (q FrameReq) key() string {
	return fmt.Sprintf("%t|%s|%s|%d|%d|%t|%v|%s", q.Tall, q.Mode, q.Backing, q.K, q.Split, q.Rounded, q.Crop, strings.Join(q.Rels, "|"))
}

type Frame struct {
	Key    string
	Im     *image.RGBA
	Small  *image.RGBA // blurred 160 x 100 copy for frosted panels
	Hue    float64
	HasHue bool
	Bad    []string
}

func makeReq(s Slide, mode, backing string, k int) FrameReq {
	switch mode {
	case "clock", "night":
		mode = "pure"
	}
	q := FrameReq{Split: pairSplit(s), Mode: mode, Backing: backing, K: k}
	for _, p := range s {
		q.Rels = append(q.Rels, p.Rel)
		q.Paths = append(q.Paths, p.Path)
	}
	q.Key = q.key()
	return q
}

// pixelBudget keeps simultaneous decodes from adding up.
type pixelBudget struct {
	mu   sync.Mutex
	c    *sync.Cond
	free int64
}

const budgetMax = 32 << 20

var budget = func() *pixelBudget {
	b := &pixelBudget{free: budgetMax}
	b.c = sync.NewCond(&b.mu)
	return b
}()

func (b *pixelBudget) take(n int64) int64 {
	n = min(n, budgetMax)
	b.mu.Lock()
	for b.free < n {
		b.c.Wait()
	}
	b.free -= n
	b.mu.Unlock()
	return n
}

func (b *pixelBudget) give(n int64) {
	b.mu.Lock()
	b.free += n
	b.mu.Unlock()
	b.c.Broadcast()
}

var errPhoto = errors.New("unsupported photo")

// decodeTo loads a photo upright, scaled to fit inside w x h or, with fillIt,
// cropped to exactly w x h.
func decodeTo(p string, w, h int, fillIt bool) (*image.RGBA, error) {
	return decodeCrop(p, w, h, fillIt, crop{50, 38, 100})
}

func decodeCrop(p string, w, h int, fillIt bool, c crop) (*image.RGBA, error) {
	f, e := os.Open(p)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	cfg, _, e := image.DecodeConfig(f)
	if e != nil {
		return nil, e
	}
	if cfg.Width < 1 || cfg.Height < 1 || int64(cfg.Width)*int64(cfg.Height) > 48000000 {
		return nil, errPhoto
	}
	v := orientation(f)
	if _, e = f.Seek(0, 0); e != nil {
		return nil, e
	}
	held := budget.take(int64(cfg.Width) * int64(cfg.Height))
	defer budget.give(held)
	src, _, e := image.Decode(f)
	if e != nil {
		return nil, e
	}
	tw, th := w, h
	if v >= 5 {
		tw, th = h, w
	}
	b := src.Bounds()
	sw, sh := float64(b.Dx()), float64(b.Dy())
	s := math.Min(float64(tw)/sw, float64(th)/sh)
	if fillIt {
		s = math.Max(float64(tw)/sw, float64(th)/sh) * float64(c.Zoom) / 100
		// Trim what will not be seen before scaling: extreme panoramas, and
		// nearly everything outside a zoomed crop. The anchor is upright, the
		// source may not be; this undoes orient.
		ax, ay := float64(c.X)/100, float64(c.Y)/100
		if v >= 5 {
			ax, ay = ay, ax
		}
		if v == 2 || v == 3 || v == 7 || v == 8 {
			ax = 1 - ax
		}
		if v == 3 || v == 4 || v == 6 || v == 7 {
			ay = 1 - ay
		}
		slack := 2.2
		if c.Zoom > 100 {
			slack = 1.02
		}
		if lim := slack * float64(tw) / s; sw > lim {
			b.Min.X += int((sw - lim) * ax)
			b.Max.X = min(b.Max.X, b.Min.X+int(math.Ceil(lim)))
		}
		if lim := slack * float64(th) / s; sh > lim {
			b.Min.Y += int((sh - lim) * ay)
			b.Max.Y = min(b.Max.Y, b.Min.Y+int(math.Ceil(lim)))
		}
	}
	dw, dh := max(1, int(float64(b.Dx())*s+.5)), max(1, int(float64(b.Dy())*s+.5))
	if fillIt {
		dw, dh = max(dw, tw), max(dh, th)
	}
	var im *image.RGBA
	if y, ok := src.(*image.YCbCr); ok && s <= .5 {
		small := shrinkYCbCr(y, b, int(1/s))
		im = image.NewRGBA(image.Rect(0, 0, dw, dh))
		blit(im, im.Rect, small, 0, 0, float64(small.Rect.Dx())/float64(dw), float64(small.Rect.Dy())/float64(dh))
	} else {
		im = image.NewRGBA(image.Rect(0, 0, dw, dh))
		draw.ApproxBiLinear.Scale(im, im.Rect, src, b, draw.Src, nil)
		for i := 3; i < len(im.Pix); i += 4 {
			im.Pix[i] = 255
		}
	}
	if v != 1 {
		r := im.Rect
		if v >= 5 {
			r = image.Rect(0, 0, dh, dw)
		}
		o := image.NewRGBA(r)
		orient(o, im, v)
		im = o
	}
	if fillIt && im.Rect.Size() != image.Pt(w, h) {
		o := image.NewRGBA(image.Rect(0, 0, w, h))
		at := image.Pt((im.Rect.Dx()-w)*c.X/100, (im.Rect.Dy()-h)*c.Y/100)
		draw.Draw(o, o.Rect, im, at, draw.Src)
		im = o
	}
	return im, nil
}

// shrinkYCbCr averages n x n blocks, which avoids the shimmer of point sampling.
func shrinkYCbCr(s *image.YCbCr, b image.Rectangle, n int) *image.RGBA {
	w, h := max(1, b.Dx()/n), max(1, b.Dy()/n)
	n = min(n, b.Dx(), b.Dy())
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	cs := max(1, n/2)
	par(h, func(a, z int) {
		for y := a; y < z; y++ {
			o := y * out.Stride
			for x := 0; x < w; x++ {
				x0, y0 := b.Min.X+x*n, b.Min.Y+y*n
				sum := 0
				for j := 0; j < n; j++ {
					i := s.YOffset(x0, y0+j)
					for _, v := range s.Y[i : i+n] {
						sum += int(v)
					}
				}
				cb, cr, k := 0, 0, 0
				for j := 0; j < n; j += cs {
					for i := 0; i < n; i += cs {
						c := s.COffset(x0+i, y0+j)
						cb += int(s.Cb[c])
						cr += int(s.Cr[c])
						k++
					}
				}
				r, g, bl := color.YCbCrToRGB(uint8(sum/(n*n)), uint8(cb/k), uint8(cr/k))
				out.Pix[o], out.Pix[o+1], out.Pix[o+2], out.Pix[o+3] = r, g, bl, 255
				o += 4
			}
		}
	})
	return out
}

// place contains or fills one photo in r, over a blurred or black backing.
func place(out *image.RGBA, r image.Rectangle, p, backing string) error {
	im, e := decodeTo(p, r.Dx(), r.Dy(), backing == "fill")
	if e != nil {
		return e
	}
	w, h := im.Rect.Dx(), im.Rect.Dy()
	if w >= r.Dx()-2 && h >= r.Dy()-2 {
		cover(out, r, 0, im)
		return nil
	}
	if backing == "blur" {
		t := image.NewRGBA(image.Rect(0, 0, 160, 160*r.Dy()/r.Dx()))
		cover(t, t.Rect, 0, shrinkBlur(im, max(1, w/8), max(1, h/8), 1))
		for i := 0; i < 3; i++ {
			boxBlur(t, 5)
		}
		fill(t, t.Rect, C{12, 11, 10, 120})
		cover(out, r, 0, t)
	}
	at := image.Rect(0, 0, w, h).Add(r.Min).Add(image.Pt((r.Dx()-w)/2, (r.Dy()-h)/2))
	draw.Draw(out, at, im, image.Point{}, draw.Src)
	return nil
}

var wallSlots = []image.Rectangle{
	image.Rect(88, 140, 648, 580), image.Rect(696, 92, 1040, 332), image.Rect(696, 380, 936, 708), image.Rect(984, 380, 1192, 640),
}

func compose(q FrameReq) *Frame {
	k := max(1, q.K)
	w, h := 1280*k, 800*k
	if q.Tall {
		w, h = h, w
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	fill(out, out.Rect, C{0, 0, 0, 255})
	f := &Frame{Key: q.Key, Im: out}
	s := func(x0, y0, x1, y1 int) image.Rectangle {
		if q.Tall {
			return image.Rect(y0*k, x0*k, y1*k, x1*k)
		}
		return image.Rect(x0*k, y0*k, x1*k, y1*k)
	}
	put := func(i int, r image.Rectangle, backing string) {
		if e := place(out, r, q.Paths[i], backing); e != nil {
			logf("%s: %v", q.Rels[i], e)
			f.Bad = append(f.Bad, q.Rels[i])
		}
	}
	n := len(q.Paths)
	switch {
	case n == 0:
	case q.Mode == "wall":
		for y := 0; y < h; y++ { // plaster, lit from above
			fill(out, image.Rect(0, y, w, y+1), mix(C{217, 210, 198, 255}, C{183, 175, 162, 255}, float64(y)/float64(h)))
		}
		for i := 0; i < min(n, len(wallSlots)); i++ {
			r := wallSlots[i]
			if n == 1 {
				r = image.Rect(300, 130, 980, 640)
			}
			r = s(r.Min.X, r.Min.Y, r.Max.X, r.Max.Y)
			shadow(out, r.Add(image.Pt(0, 12*k)), 4*k, 34*k, 105)
			fill(out, r, C{38, 32, 27, 255})
			fill(out, r.Inset(9*k), C{247, 244, 237, 255})
			ring(out, r.Inset(9*k), 0, float64(k), C{0, 0, 0, 46})
			put(i, r.Inset(35*k), "fill")
			ring(out, r.Inset(34*k), 0, float64(k), C{0, 0, 0, 50})
		}
	case q.Mode == "mat":
		fill(out, out.Rect, C{33, 28, 24, 255})
		fill(out, out.Rect.Inset(20*k), C{238, 233, 223, 255})
		ring(out, out.Rect.Inset(20*k), 0, float64(3*k), C{0, 0, 0, 60})
		bounds := s(0, 0, 960, 584)
		im, e := decodeTo(q.Paths[0], bounds.Dx(), bounds.Dy(), false)
		if e != nil {
			f.Bad = append(f.Bad, q.Rels[0])
			break
		}
		r := image.Rect(0, 0, im.Rect.Dx(), im.Rect.Dy()).Add(image.Pt(w/2-im.Rect.Dx()/2, h/2-8*k-im.Rect.Dy()/2))
		ring(out, r.Inset(-6*k), 0, float64(6*k), C{252, 250, 245, 255})
		ring(out, r.Inset(-7*k), 0, float64(k), C{120, 110, 96, 120})
		draw.Draw(out, r, im, image.Point{}, draw.Src)
		ring(out, r, 0, float64(k), C{0, 0, 0, 90})
	case q.Mode == "calendar":
		put(0, s(0, 0, 744, 800), "fill")
	case n == 2:
		split := q.Split
		if split == 0 {
			split = 636
		}
		left, right := s(0, 0, split, 800), s(split+8, 0, 1280, 800)
		fill(out, out.Rect, C{255, 255, 255, 255})
		put(0, left, "fill")
		put(1, right, "fill")
		if q.Rounded {
			pairCorners(out, left, 20*k)
			pairCorners(out, right, 20*k)
		}
	case n >= 3 && q.portraits():
		put(0, s(0, 0, 421, 800), "fill")
		put(1, s(429, 0, 851, 800), "fill")
		put(2, s(859, 0, 1280, 800), "fill")
	case n >= 3:
		put(0, s(0, 0, 804, 800), "fill")
		put(1, s(812, 0, 1280, 396), "fill")
		put(2, s(812, 404, 1280, 800), "fill")
	case q.Backing == "fill":
		c := q.Crop
		if c.Zoom == 0 {
			c = crop{50, 50, 100}
		}
		im, e := decodeCrop(q.Paths[0], w, h, true, c)
		if e != nil {
			logf("%s: %v", q.Rels[0], e)
			f.Bad = append(f.Bad, q.Rels[0])
			break
		}
		draw.Draw(out, out.Rect, im, image.Point{}, draw.Src)
	default:
		put(0, s(0, 0, 1280, 800), q.Backing)
	}
	if k == 1 {
		f.Small = shrinkBlur(out, 160, 100, 5)
		f.Hue, f.HasHue = dominantHue(f.Small)
	}
	return f
}

// portraits peeks at the first photo's shape to choose columns or a stack.
func (q FrameReq) portraits() bool {
	var m Meta
	readMeta(q.Paths[0], &m)
	if q.Tall {
		return m.W > m.H
	}
	return m.H > m.W
}

func dominantHue(im *image.RGBA) (float64, bool) {
	var bins [24]float64
	total := 0.0
	for i := 0; i+4 <= len(im.Pix); i += 16 {
		h, s, v := hsv(im.Pix[i], im.Pix[i+1], im.Pix[i+2])
		w := s * s * v
		bins[int(h/15)%24] += w
		total += w
	}
	best, at := 0.0, 0
	for i := range bins {
		if v := bins[i] + .6*(bins[(i+1)%24]+bins[(i+23)%24]); v > best {
			best, at = v, i
		}
	}
	return float64(at)*15 + 7.5, total/float64(len(im.Pix)/16) > .02
}

func hsv(r, g, b uint8) (h, s, v float64) {
	x, y, z := float64(r)/255, float64(g)/255, float64(b)/255
	hi, lo := math.Max(x, math.Max(y, z)), math.Min(x, math.Min(y, z))
	d := hi - lo
	if hi == 0 || d == 0 {
		return 0, 0, hi
	}
	switch hi {
	case x:
		h = math.Mod((y-z)/d+6, 6)
	case y:
		h = (z-x)/d + 2
	default:
		h = (x-y)/d + 4
	}
	return h * 60, d / hi, hi
}

func hsl(h, s, l float64) C {
	f := func(n float64) uint8 {
		k := math.Mod(n+h/30, 12)
		return uint8(255*(l-s*math.Min(l, 1-l)*math.Max(-1, math.Min(k-3, math.Min(9-k, 1)))) + .5)
	}
	return C{f(0), f(8), f(4), 255}
}

// dhash is a 64 bit difference hash.
func dhash(im *image.RGBA) uint64 {
	s := shrinkBlur(im, 9, 8, 0)
	lum := func(x, y int) int {
		p := s.Pix[y*s.Stride+x*4:]
		return int(p[0])*3 + int(p[1])*6 + int(p[2])
	}
	var h uint64
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			h <<= 1
			if lum(x, y) > lum(x+1, y) {
				h |= 1
			}
		}
	}
	if h == 0 {
		h = 1 // zero means unknown
	}
	return h
}
