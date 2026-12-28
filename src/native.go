package main

import (
	"encoding/binary"
	"image"
	"math"
	"time"
)

const pitch = 800 * 4
const panelBytes = 1280 * pitch

// Endpoints are rotated once. The scanout buffer is write-only. Each
// physical scanline corresponds to a column of the logical picture.
type nativeEffect struct {
	valid           bool
	frames          int
	from, to, black []byte
	flip            bool
	next            time.Time
}

func (d *fbDev) nativeOK() bool {
	return d != nil && d.width == 800 && d.bpp == 4 && d.stride == pitch && len(d.mem) >= panelBytes
}
func (n *nativeEffect) allocate() {
	if n.from == nil {
		n.from = make([]byte, panelBytes)
		n.to = make([]byte, panelBytes)
		n.black = make([]byte, panelBytes)
		for i := 3; i < len(n.black); i += 4 {
			n.black[i] = 255
		}
	}
}
func (n *nativeEffect) prepare(a, b *image.RGBA, flip bool) {
	n.allocate()
	n.flip = flip
	n.next = time.Time{}
	rotatePanel(n.from, a, flip)
	rotatePanel(n.to, b, flip)
}
func rotatePanel(dst []byte, src *image.RGBA, flip bool) {
	par(1280, func(lo, hi int) {
		for col := lo; col < hi; col += 16 {
			end := min(hi, col+16)
			for j := 0; j < 800; j++ {
				y := 799 - j
				if flip {
					y = j
				}
				row := src.Pix[y*src.Stride:][:5120]
				for x := col; x < end; x++ {
					v := binary.LittleEndian.Uint32(row[x*4:])
					k := x
					if flip {
						k = 1279 - x
					}
					binary.LittleEndian.PutUint32(dst[k*pitch+j*4:], v&0xff00|(v&255)<<16|(v>>16)&255|0xff000000)
				}
			}
		}
	})
}
func mixGeneric(d, a, b []byte, w uint32) {
	for i := 0; i+4 <= len(d); i += 4 {
		binary.LittleEndian.PutUint32(d[i:], lerp32(binary.LittleEndian.Uint32(a[i:]), binary.LittleEndian.Uint32(b[i:]), w))
	}
}
func nativeBlend(d, a, b []byte, w uint32) {
	if w == 0 {
		copy(d, a)
	} else if w >= 256 {
		copy(d, b)
	} else {
		mixBlock(d, a, b, w)
	}
}
func (n *nativeEffect) render(buf []byte, kind string, t float64) {
	d := buf[:panelBytes]
	if t >= 1 {
		copy(d, n.to)
		return
	}
	a, b := n.from, n.to
	e := t * t * (3 - 2*t)
	switch kind {
	case "fade", "black":
		if kind == "black" {
			light := math.Abs(2*t - 1)
			e = light * light * (3 - 2*light)
			if t < .5 {
				b = a
			}
			a = n.black
		}
		w := uint32(e * 256)
		par(1280, func(lo, hi int) { i, j := lo*pitch, hi*pitch; nativeBlend(d[i:j], a[i:j], b[i:j], w) })
	case "wipe", "unwipe":
		right := (kind == "wipe") != n.flip
		par(1280, func(lo, hi int) {
			for x := lo; x < hi; x++ {
				pos := x
				if right {
					pos = 1279 - x
				}
				v := clampf((e*1600-float64(pos))/320, 0, 1)
				i, j := x*pitch, (x+1)*pitch
				nativeBlend(d[i:j], a[i:j], b[i:j], uint32(v*v*(3-2*v)*256))
			}
		})
	default:
		off := int((1-math.Pow(1-t, 3))*1280) * pitch
		if (kind == "slide") != n.flip {
			copy(d, a[off:])
			copy(d[panelBytes-off:], b[:off])
		} else {
			copy(d[off:], a)
			copy(d[:off], b[panelBytes-off:])
		}
	}
}

// Keep the last complete screen packed in scanout order. Only rebuild the
// incoming surface when the UI actually changes. Pace against absolute times
// so rendering time isn't added to each frame interval.
func (a *App) paintNative() {
	n := &a.native
	n.allocate()
	flip := a.panelFlip() != a.fb.turned
	if a.dirty {
		a.dirty = false
		start := a.fx != "" && a.painted && a.fxDur > 0
		if start {
			if a.run.kind != "" {
				t := clampf(float64(a.now().Sub(a.run.at))/float64(a.run.dur), 0, 1)
				if a.old == nil {
					a.old = canvas()
				}
				n.render(a.old.Pix, a.run.kind, t)
				n.from, a.old.Pix = a.old.Pix, n.from
			} else if n.valid {
				n.from, n.to = n.to, n.from
			} else {
				rotatePanel(n.from, a.im, n.flip)
			}
		}
		a.draw()
		a.painted = true
		n.flip = flip
		rotatePanel(n.to, a.im, flip)
		n.valid = true
		if start {
			a.run = effect{a.fx, a.fxDur, a.now()}
			n.frames = 0
			n.next = a.run.at
		}
		a.fx = ""
	}
	if a.run.kind != "" {
		now := a.now()
		if now.Before(n.next) {
			return
		}
		elapsed := now.Sub(a.run.at)
		if elapsed < a.run.dur {
			const period = time.Second / 30
			n.render(a.fb.mem, a.run.kind, float64(elapsed)/float64(a.run.dur))
			n.frames++
			n.next = a.run.at.Add(min(a.run.dur, (elapsed/period+1)*period))
			return
		}
		if a.run.dur >= 500*time.Millisecond && n.frames > 0 {
			a.lastFPS = float64(n.frames) / elapsed.Seconds()
		}
		a.run = effect{}
	}
	copy(a.fb.mem, n.to)
	if !a.ready && a.inputs {
		a.ready = true
		markReady()
	}
}
