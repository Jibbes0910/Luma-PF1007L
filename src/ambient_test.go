package main

import (
	"testing"
	"time"
	_ "time/tzdata"
)

func TestAmbientSchedule(t *testing.T) {
	for action, low := range map[string]int{"off": 0, "dim": 2} {
		now := time.Date(2026, 12, 27, 22, 59, 59, 0, time.UTC)
		a := engineTestApp(now)
		a.nowFn = func() time.Time { return now }
		s := &a.st.S
		s.Sleep, s.SleepAction, s.SleepLevel = true, action, 2
		reads, raw := 0, 60
		a.light.read = func() (int, bool) { reads++; return raw, true }
		check := func(want, n int) {
			t.Helper()
			a.schedule(now)
			a.sampleLight(now)
			if got := a.brightness(now); got != want || reads != n {
				t.Fatal(action, now, got, reads)
			}
		}
		check(8, 1)
		a.awakeUntil = now.Add(15 * time.Minute)
		now = now.Add(time.Second)
		check(low, 1)
		now = now.Add(time.Hour)
		check(low, 1)
		raw = 26
		a.remoteTap(5, 5)
		check(4, 2)
		now = now.Add(15 * time.Minute)
		check(low, 2)
		now = now.Add(6*time.Hour + 45*time.Minute)
		check(4, 3)
		s.Mode = "night"
		a.home()
		check(s.Night, 3)
		a.remoteTap(5, 5)
		check(4, 4)
		now = now.Add(15 * time.Minute)
		check(s.Night, 4)
	}
}

func TestAmbientFilter(t *testing.T) {
	now := time.Now()
	a := engineTestApp(now)
	raw := 0
	a.light.read = func() (int, bool) { return raw, raw >= 0 }
	step := func(want int) {
		t.Helper()
		now = now.Add(250 * time.Millisecond)
		a.sampleLight(now)
		if got := a.brightness(now); got != want {
			t.Fatalf("got %d want %d", got, want)
		}
	}
	for i := 0; i < 8; i++ {
		step(1)
	}
	raw = 63
	for i := 0; i < 11; i++ {
		step(1)
	}
	for i := 2; i <= 8; i++ {
		step(i)
	}
	step(8)
	a.st.S.Brightness = 5
	raw = -1
	step(5)
	a.setBrightness(3, false)
	if a.st.S.AutoBrightness {
		t.Fatal("manual override")
	}
	raw = 63
	step(3)
}
