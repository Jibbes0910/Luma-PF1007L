package main

import (
	"image"
	"os"
	"testing"
	"time"
)

func TestOrientationLock(t *testing.T) {
	now := time.Now()
	a := engineTestApp(now)
	if !a.st.S.RotationLock || a.st.S.Turn != 0 {
		t.Fatal("must default to landscape lock")
	}
	x, y := 0, 1000
	a.st.S.RotationLock = false
	a.motion.read = func() (int, int, error) { return x, y, nil }
	step := func(n int, turn int) {
		t.Helper()
		for range n {
			a.pollMotion(now)
			now = now.Add(300 * time.Millisecond)
		}
		if a.st.S.Turn != turn {
			t.Fatalf("got %d want %d", a.st.S.Turn, turn)
		}
	}
	step(4, 0)
	y = 0
	step(5, 0)
	y = 1000
	step(5, 0)
	step(1, 1)
	x, y = 1000, 0
	step(6, 2)
	x, y = 0, -1000
	step(6, 3)
	x, y = -1000, 0
	step(6, 0)
	x, y = 0, 1000
	step(6, 1)
	a.st.S.RotationLock = true
	x, y = 1000, 0
	step(7, 1)
	if a.motion.read != nil {
		t.Fatal("sensor still on")
	}
}

func TestPortraitPlayback(t *testing.T) {
	root := t.TempDir()
	if err := writeSamples(root, 4); err != nil {
		t.Fatal(err)
	}
	a := previewApp(root, true)
	a.settle()
	save := func(name string) {
		if dir := os.Getenv("LUMA_ROTATION_PREVIEW"); dir != "" {
			if err := writePNG(dir+"/"+name+".png", a.tall); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, mode := range modes {
		a.reset()
		a.st.S.Mode = mode
		a.st.S.Layout = "pair"
		a.st.S.Strip.Place = true
		a.st.S.Strip.Date = true
		a.rotateTo(1)
		a.settle()
		if a.frame == nil || a.frame.Im.Rect != image.Rect(0, 0, 800, 1280) {
			t.Fatal(mode)
		}
		save(mode)
		a.showControls()
		a.draw()
		save(mode + "-controls")
		x, y := a.panelPoint(1194, 727)
		if _, ok := a.hitAt(x, y); !ok {
			t.Fatal("menu touch", x, y)
		}
		a.goTo(scMenu)
		a.draw()
		save("menu")
		a.home()
		a.openQuick()
		a.draw()
		a.goTo(scDisplay)
		a.tab[scDisplay] = 3
		a.draw()
		save("setup")
		x, y = a.panelPoint(818, 47)
		if _, ok := a.hitAt(x, y); !ok {
			t.Fatal("lock touch", x, y)
		}
		a.remoteTap(x, y)
		if a.st.S.RotationLock {
			t.Fatal("lock did not release")
		}
		a.rotateTo(3)
		a.draw()
		a.rotateTo(0)
		a.home()
		a.settle()
		if a.frame.Im.Rect != rect {
			t.Fatal(mode, "landscape")
		}
	}
}
