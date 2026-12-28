package main

import (
	"image"
	"math"
	"time"
)

const (
	slop      = 24.0
	longPress = 620 * time.Millisecond
	rescue    = 6 * time.Second // holding this long always opens calibration
	doubleTap = 280 * time.Millisecond
)

type gesture struct {
	on, eat, moved, long, multi, drag bool
	sharp                             bool
	x0, y0, x, y                      float64
	at, last                          time.Time
	h                                 hit
	has                               bool
	tapAt                             time.Time // a first tap waiting for its double
	tx, ty                            float64
	d0, s0, zx, zy                    float64
}

type calibration struct {
	n     int
	raw   [4]rawPt
	cur   rawPt
	down  bool
	fail  bool
	until time.Time
}

type trial struct {
	old   Calib
	until time.Time
}

func (a *App) hitAt(x, y float64) (hit, bool) {
	p := image.Pt(int(x), int(y))
	for i := len(a.hits) - 1; i >= 0; i-- {
		if p.In(a.hits[i].r) {
			return a.hits[i], true
		}
	}
	return hit{}, false
}

func (a *App) onTouch(f rawFrame) {
	now := a.now()
	g := &a.g
	if a.cal != nil {
		a.calTouch(f, now)
		return
	}
	if len(f.pts) == 0 {
		if g.on {
			g.last = now
			a.release(now)
		}
		return
	}
	g.last = now
	a.awakeUntil = now.Add(time.Duration(a.st.S.WakeFor) * time.Minute)
	a.ctlUntil = now.Add(6 * time.Second)
	x, y := a.touchPoint(f.pts[0])
	if !g.on {
		keep := *g
		*g = gesture{on: true, x0: x, y0: y, x: x, y: y, at: now, last: now, tapAt: keep.tapAt, tx: keep.tx, ty: keep.ty, sharp: keep.sharp, zx: a.zoom.x, zy: a.zoom.y}
		if a.off { // the waking touch does nothing else
			a.wake()
			g.eat = true
			return
		}
		if a.demo != nil {
			a.endDemo()
			g.eat = true
			return
		}
		g.h, g.has = a.hitAt(x, y)
		if g.has && g.h.drag != nil {
			g.drag = true
			g.h.drag(x, y, false)
			a.dirty = true
		} else if g.has && !g.h.mute && !a.portraitPanel() && a.run.kind == "" {
			round(a.im, g.h.r, g.h.rad, C{255, 255, 255, 30})
			round(a.im, g.h.r, g.h.rad, C{128, 110, 90, 40})
			a.present(g.h.r)
		}
		return
	}
	if g.eat {
		return
	}
	if g.drag {
		g.x, g.y = x, y
		g.h.drag(x, y, false)
		a.dirty = true
		return
	}
	if len(f.pts) >= 2 {
		x2, y2 := a.touchPoint(f.pts[1])
		a.pinch((x+x2)/2, (y+y2)/2, math.Hypot(x-x2, y-y2))
		return
	}
	if g.multi { // one finger lifted after a pinch
		return
	}
	g.x, g.y = x, y
	if !g.moved && math.Hypot(x-g.x0, y-g.y0) > slop {
		g.moved = true
		if g.has && !g.h.mute {
			a.dirty = true
		}
	}
	if g.moved && !g.long && a.zoom.s > 1 && a.screen == scPlayer && len(a.modals) == 0 {
		a.moveZoom(a.zoom.s, g.zx-(x-g.x0)/a.zoom.s, g.zy-(y-g.y0)/a.zoom.s)
	}
}

func (a *App) moveZoom(s, x, y float64) {
	cx, cy := a.zoomCenter()
	a.zoom.s = s
	a.zoom.x = clampf(x, cx/s, 2*cx-cx/s)
	a.zoom.y = clampf(y, cy/s, 2*cy-cy/s)
	a.dirty = true
}

func (a *App) zoomCenter() (float64, float64) {
	if a.fullPortrait() {
		return 400, 640
	}
	return 640, 400
}
func (a *App) pinch(mx, my, d float64) {
	cx, cy := a.zoomCenter()
	g := &a.g
	if a.screen != scPlayer || len(a.modals) > 0 || a.frame == nil || a.mode == "night" || a.mode == "calendar" {
		g.multi = true
		return
	}
	if !g.multi {
		g.multi, g.d0, g.s0 = true, math.Max(d, 40), a.zoom.s
		if a.zoom.s == 1 {
			a.zoom.x, a.zoom.y = cx, cy
		}
		// The picture point under the fingers stays under them.
		g.zx, g.zy = a.zoom.x+(mx-cx)/a.zoom.s, a.zoom.y+(my-cy)/a.zoom.s
		a.controls = false
		return
	}
	if g.d0 == 0 {
		return
	}
	s := clampf(g.s0*d/g.d0, 1, 5)
	a.moveZoom(s, g.zx-(mx-cx)/s, g.zy-(my-cy)/s)
}

func (a *App) release(now time.Time) {
	g := &a.g
	g.on = false
	switch {
	case g.eat, g.long:
	case g.drag:
		g.h.drag(g.x, g.y, true)
		a.dirty = true
	case g.multi:
		if a.zoom.s < 1.08 {
			a.unzoom()
		}
	case g.moved:
		dx, dy := g.x-g.x0, g.y-g.y0
		if a.zoom.s > 1 && a.screen == scPlayer && len(a.modals) == 0 {
			break
		}
		switch {
		case math.Abs(dx) > 70 && math.Abs(dx) > 1.3*math.Abs(dy):
			a.swipe(map[bool]string{true: "right", false: "left"}[dx > 0])
		case math.Abs(dy) > 70 && math.Abs(dy) > 1.3*math.Abs(dx):
			a.swipe(map[bool]string{true: "down", false: "up"}[dy > 0])
		}
	default:
		a.tapped(now)
	}
}

func (a *App) tapped(now time.Time) {
	g := &a.g
	if g.has {
		a.dirty = true
		g.tapAt = time.Time{}
		if g.h.tap != nil {
			g.h.tap()
		}
		return
	}
	if a.screen != scPlayer || len(a.modals) > 0 {
		return
	}
	if !g.tapAt.IsZero() && math.Hypot(g.x-g.tx, g.y-g.ty) < 120 {
		g.tapAt = time.Time{}
		if a.zoom.s > 1 {
			a.unzoom()
		} else {
			a.toggleFavorite(a.current())
		}
		return
	}
	g.tapAt, g.tx, g.ty = now.Add(doubleTap), g.x, g.y
}

// remoteTap acts like a short touch at logical coordinates. A real finger wins.
func (a *App) remoteTap(x, y float64) {
	g, now := &a.g, a.now()
	bounds := rect
	if a.fullPortrait() {
		bounds = image.Rect(0, 0, 800, 1280)
	}
	if a.cal != nil || g.on || !image.Pt(int(x), int(y)).In(bounds) {
		return
	}
	g.last = now
	a.awakeUntil = now.Add(time.Duration(a.st.S.WakeFor) * time.Minute)
	a.ctlUntil = now.Add(6 * time.Second)
	if a.off {
		a.wake()
		return
	}
	if a.demo != nil {
		a.endDemo()
		return
	}
	g.x, g.y = x, y
	g.h, g.has = a.hitAt(x, y)
	if g.has && g.h.drag != nil {
		g.h.drag(x, y, true)
		a.dirty = true
		return
	}
	a.tapped(now)
}

func (a *App) gestureTick(now time.Time) {
	g := &a.g
	if a.cal != nil {
		return
	}
	if !g.on && !g.tapAt.IsZero() && !now.Before(g.tapAt) {
		g.tapAt = time.Time{}
		if a.controls {
			a.controls = false
			a.fade(140)
		} else if a.screen == scPlayer && len(a.modals) == 0 {
			a.showControls()
		}
	}
	if !g.on || g.eat || g.moved || g.multi || g.drag {
		return
	}
	held := now.Sub(g.at)
	if !g.long && held >= longPress {
		g.long = true
		g.tapAt = time.Time{}
		if g.has && g.h.long != nil {
			g.h.long()
		} else if a.trial == nil && (len(a.modals) == 0 || a.screen == scPlayer) {
			a.goTo(scMenu)
		}
		a.dirty = true
	}
	if g.long && held >= rescue {
		g.eat = true
		a.startCalibration()
	}
}

func (a *App) swipe(dir string) {
	if n := len(a.modals); n > 0 {
		if a.modals[n-1].swipe == dir {
			a.pop()
		}
		return
	}
	if a.screen != scPlayer {
		if a.flick != nil && dir == "left" {
			a.flick(1)
		} else if a.flick != nil && dir == "right" {
			a.flick(-1)
		}
		return
	}
	switch dir {
	case "left":
		a.step(true)
	case "right":
		a.step(false)
	case "up":
		a.openInfo()
	case "down":
		a.openQuick()
	}
}

// ---- calibration ----

func (a *App) startCalibration() {
	if a.trial != nil { // never keep an unconfirmed mapping
		a.st.S.Cal = a.trial.old
	}
	a.cal = &calibration{until: a.now().Add(40 * time.Second)}
	a.cal.down = a.g.on // the finger that opened it must lift first
	a.cal.n = 0
	a.modals, a.controls, a.trial = nil, false, nil
	a.screen = scCalib
	a.dirty = true
}

func (a *App) endCalibration() {
	a.cal = nil
	a.g = gesture{last: a.now()}
	a.goTo(scDisplay)
	a.tab[scDisplay] = 3
}

func (a *App) calTouch(f rawFrame, now time.Time) {
	c := a.cal
	if len(f.pts) > 0 {
		c.cur = f.pts[0]
		if !c.down {
			c.down = true
			c.until = now.Add(40 * time.Second)
		} else if a.g.on {
			return
		}
		return
	}
	if a.g.on || !c.down { // release of the opening gesture
		a.g = gesture{last: now}
		c.down = false
		return
	}
	c.down = false
	c.raw[c.n] = c.cur
	c.n++
	c.fail = false
	a.dirty = true
	if c.n < 4 {
		return
	}
	n, ok := fitCalib(c.raw, a.st.S.Flip)
	if !ok {
		c.n, c.fail = 0, true
		return
	}
	a.endCalibration()
	a.tryCalib(n)
}

// tryCalib applies a mapping which reverts by itself unless confirmed.
func (a *App) tryCalib(c Calib) {
	if a.trial == nil {
		a.trial = &trial{old: a.st.S.Cal}
	}
	a.trial.until = a.now().Add(15 * time.Second)
	a.st.S.Cal = c
	a.modals = nil
	a.push(modal{draw: a.drawTrial})
}

func (a *App) endTrial(keep bool) {
	if a.trial == nil {
		return
	}
	if !keep {
		a.st.S.Cal = a.trial.old
		a.say("Previous touch setting restored", "", nil)
	} else {
		a.say("Touch setting saved", "", nil)
	}
	a.trial = nil
	a.modals = nil
	a.save()
}
