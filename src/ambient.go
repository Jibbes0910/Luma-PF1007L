package main

import (
	"slices"
	"time"
)

type ambientState struct {
	read                           func() (int, bool)
	next, since                    time.Time
	samples                        [7]int
	count, pos, raw, target, level int
}

func (a *App) fixedLight(now time.Time) int {
	s := &a.st.S
	if a.off {
		return 0
	}
	if !now.Before(a.awakeUntil) {
		if s.Mode == "night" && a.screen == scPlayer && !a.controls && len(a.modals) == 0 {
			return s.Night
		}
		if a.wasSleep && s.SleepAction == "dim" {
			return min(s.SleepLevel, s.Brightness)
		}
	}
	return -1
}

func (a *App) sampleLight(now time.Time) {
	l := &a.light
	if l.read == nil {
		return
	}
	if !a.st.S.AutoBrightness || a.fixedLight(now) >= 0 {
		*l = ambientState{read: l.read}
		return
	}
	if now.Before(l.next) {
		return
	}
	raw, ok := l.read()
	if !ok || raw < 0 || raw > 63 {
		*l = ambientState{read: l.read, next: now.Add(5 * time.Second)}
		return
	}
	l.next = now.Add(250 * time.Millisecond)
	l.raw = raw
	l.samples[l.pos] = raw
	l.pos = (l.pos + 1) % len(l.samples)
	l.count = min(len(l.samples), l.count+1)
	samples := l.samples
	slices.Sort(samples[:l.count])
	// Vendor bands start at 10 and repeat every seven counts. Keep
	// automatic mode below the panel's unstable highest drive levels.
	target := clampi(1+max(0, samples[l.count/2]-3)/7, 1, 8)
	if target != l.target {
		l.target = target
		l.since = now
	}
	if l.level == 0 {
		l.level = target
	} else if now.Sub(l.since) >= 2*time.Second {
		l.level += clampi(target-l.level, -1, 1)
	}
}

func (a *App) lightSlider() int {
	if a.st.S.AutoBrightness && a.light.level > 0 {
		return a.light.level
	}
	return a.st.S.Brightness
}
