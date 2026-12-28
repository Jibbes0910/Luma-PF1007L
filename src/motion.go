package main

import "time"

type motionState struct {
	read        func() (int, int, error)
	stop        func()
	next, since time.Time
	candidate   int
	failed      bool
}

func gravityTurn(x, y int) int {
	switch {
	case y > -450 && y < 450:
		if x < -600 {
			return 0
		}
		if x > 600 {
			return 2
		}
	case x > -450 && x < 450:
		if y > 600 {
			return 1
		}
		if y < -600 {
			return 3
		}
	}
	return -1
}

func (a *App) rotateTo(turn int) {
	s := &a.st.S
	if s.Turn == turn {
		return
	}
	changed := (turn^s.Turn)&1 != 0
	s.Turn = turn
	a.g = gesture{last: a.now()}
	a.fx, a.run = "", effect{}
	a.native.valid = false
	a.dirty = true
	if changed {
		a.restyle()
	} else {
		a.save()
	}
}

func (a *App) pollMotion(now time.Time) {
	m := &a.motion
	if a.st.S.RotationLock || a.off {
		if m.stop != nil {
			m.stop()
		}
		*m = motionState{}
		return
	}
	if a.g.on || a.cal != nil || a.trial != nil || a.demo != nil {
		m.since = time.Time{}
		m.next = now.Add(300 * time.Millisecond)
		return
	}
	if now.Before(m.next) {
		return
	}
	fail := func(err error) {
		if m.stop != nil {
			m.stop()
		}
		if !m.failed {
			logf("rotation: %v", err)
			a.dirty = true
		}
		*m = motionState{failed: true, next: now.Add(15 * time.Second)}
	}
	m.next = now.Add(300 * time.Millisecond)
	if m.read == nil {
		read, stop, err := openMotion()
		if err != nil {
			fail(err)
			return
		}
		m.read, m.stop = read, stop
		return
	}
	x, y, err := m.read()
	if err != nil {
		fail(err)
		return
	}
	if m.failed {
		m.failed = false
		a.dirty = true
	}
	turn := gravityTurn(x, y)
	if turn < 0 || turn == a.st.S.Turn {
		m.since = time.Time{}
		return
	}
	if m.candidate != turn || m.since.IsZero() {
		m.candidate, m.since = turn, now
		return
	}
	if now.Sub(m.since) >= 1500*time.Millisecond {
		a.rotateTo(turn)
		m.since = time.Time{}
	}
}

func (a *App) portraitPanel() bool { return a.st.S.Turn&1 != 0 && a.screen != scCalib }
func (a *App) panelFlip() bool {
	if a.portraitPanel() {
		return a.st.S.PortraitFlip != (a.st.S.Turn == 3)
	}
	return a.st.S.Flip != (a.st.S.Turn >= 2 && a.screen != scCalib)
}
func (a *App) panelPoint(x, y float64) (float64, float64) {
	if !a.portraitPanel() {
		return x, y
	}
	u, v := 799-y, x
	if a.fullPortrait() {
		return u, v
	}
	return u * 1.6, (v - 390) * 1.6
}
func (a *App) touchPoint(p rawPt) (float64, float64) {
	return a.panelPoint(a.st.S.Cal.point(p, a.panelFlip()))
}
