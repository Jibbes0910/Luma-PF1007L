package main

import (
	"encoding/binary"
	"image"
	"math"
	"math/rand/v2"
	"slices"
	"time"
)

// drawEffect paints one moment of a transition, t is 0..1. All images are
// full canvases.
func drawEffect(dst, old, nxt *image.RGBA, kind string, t float64) {
	e := t * t * (3 - 2*t)
	switch kind {
	case "fade":
		crossfade(dst, old, nxt, uint32(e*256))
	case "black":
		if t < .5 {
			darken(dst, old, 1-2*t)
		} else {
			darken(dst, nxt, 2*t-1)
		}
	case "wipe", "unwipe":
		wipe(dst, old, nxt, e, kind == "wipe")
	default:
		push(dst, old, nxt, int((1-math.Pow(1-t, 3))*1280), kind == "slide")
	}
}

// darken writes src at a brightness of 0..1.
func darken(dst, src *image.RGBA, light float64) {
	w := uint32(light * light * (3 - 2*light) * 256)
	par(800, func(y0, y1 int) {
		d, p := dst.Pix[y0*5120:y1*5120], src.Pix[y0*5120:y1*5120]
		for i := 0; i+4 <= len(d); i += 4 {
			binary.LittleEndian.PutUint32(d[i:], lerp32(0xff000000, binary.LittleEndian.Uint32(p[i:]), w))
		}
	})
}

// wipe uncovers b behind a wide soft edge, from the right when going forward.
func wipe(dst, a, b *image.RGBA, e float64, forward bool) {
	const soft = 320
	var w [1280]uint32
	for x := range w {
		d := x
		if forward {
			d = 1279 - x
		}
		v := clampf((e*(1280+soft)-float64(d))/soft, 0, 1)
		w[x] = uint32(v * v * (3 - 2*v) * 256)
	}
	par(800, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			d, p, q := dst.Pix[y*5120:(y+1)*5120], a.Pix[y*5120:(y+1)*5120], b.Pix[y*5120:(y+1)*5120]
			for x, v := range w {
				i := x * 4
				binary.LittleEndian.PutUint32(d[i:], lerp32(binary.LittleEndian.Uint32(p[i:]), binary.LittleEndian.Uint32(q[i:]), v))
			}
		}
	})
}

// transition names the next one, resolving shuffle without repeats.
func (a *App) transition() string {
	k := a.st.S.Transition
	if a.demo != nil {
		k = a.demo.kind
	}
	if k == "shuffle" {
		pool := slices.DeleteFunc([]string{"fade", "slide", "black", "wipe"}, func(s string) bool { return s == a.lastFx })
		k = pool[rand.IntN(len(pool))]
	}
	a.lastFx = k
	return k
}

// transitionDur never takes more than half of a slide's time.
func (a *App) transitionDur() time.Duration {
	return min(time.Duration(a.st.S.TransitionMS)*time.Millisecond, a.interval()/2)
}

// demo shows one transition on real photos, then returns to the settings.
type demo struct {
	kind   string
	back   screen
	modals []modal
	stage  int // 0 old photo, 1 changing, 2 new photo
	next   time.Time
}

// tryTransition plays kind once, full screen, at the current speed. It does
// not change the setting. A touch ends it early.
func (a *App) tryTransition(kind string) {
	if a.demo != nil || a.frame == nil || a.pl.PeekNext() == nil && a.pl.PeekPrev() == nil || len(a.pl.list) < 2 {
		a.say("Two photos are needed to try this", "", nil)
		return
	}
	a.demo = &demo{kind: kind, back: a.screen, modals: a.modals, next: a.now().Add(500 * time.Millisecond)}
	a.screen, a.modals, a.controls = scPlayer, nil, false
	a.msg, a.fx, a.run, a.dirty = toast{}, "", effect{}, true
}

func (a *App) demoTick(now time.Time) {
	d := a.demo
	if d == nil {
		return
	}
	late := !now.Before(d.next)
	switch {
	case d.stage == 0 && late:
		d.stage, d.next = 1, now.Add(15*time.Second)
		a.step(a.pl.PeekNext() != nil)
	case d.stage == 1 && a.settled() && a.run.kind == "" && a.fx == "":
		d.stage, d.next = 2, now.Add(700*time.Millisecond)
	case d.stage > 0 && late:
		a.endDemo()
	}
}

func (a *App) endDemo() {
	if d := a.demo; d != nil {
		a.demo, a.screen, a.modals = nil, d.back, d.modals
		a.g.last = a.now()
		a.fade(180)
	}
}
