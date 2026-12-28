package main

import (
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func shaped(rel string, w, h int) *Photo {
	p := &Photo{Rel: rel, Album: albumOf(rel)}
	p.W, p.H = w, h
	return p
}

func engineTestApp(now time.Time, ps ...*Photo) *App {
	a := newApp("", "", 30)
	a.still = true
	a.nowFn = func() time.Time { return now }
	for _, p := range ps {
		a.lib.Photos = append(a.lib.Photos, p)
		a.lib.byRel[p.Rel] = p
	}
	a.relist()
	return a
}

func saveTestJPEG(t *testing.T, file string, w, h int, at func(x, y int) color.RGBA, orient byte) {
	t.Helper()
	im := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			im.SetRGBA(x, y, at(x, y))
		}
	}
	os.MkdirAll(filepath.Dir(file), 0755)
	f, e := os.Create(file)
	if e != nil {
		t.Fatal(e)
	}
	jpeg.Encode(f, im, nil)
	f.Close()
	if orient > 1 {
		b, _ := os.ReadFile(file)
		exif := []byte{255, 225, 0, 34, 'E', 'x', 'i', 'f', 0, 0, 'I', 'I', 42, 0, 8, 0, 0, 0, 1, 0, 18, 1, 3, 0, 1, 0, 0, 0, orient, 0, 0, 0, 0, 0, 0, 0}
		os.WriteFile(file, append(append([]byte{255, 216}, exif...), b[2:]...), 0600)
	}
}

func TestOrientationFilter(t *testing.T) {
	a := engineTestApp(time.Now(), shaped("x/l", 101, 100), shaped("x/p", 100, 101), shaped("x/s", 100, 100), shaped("y/l", 9, 5), shaped("y/new", 0, 0))
	if n := a.orientCounts(); n != (orientCount{5, 2, 1, 1, 1}) {
		t.Fatal(n)
	}
	for v, want := range map[string]int{"landscape": 2, "portrait": 1, "square": 1, "all": 5} {
		if a.setOrient(v); len(a.pl.list) != want || len(a.target) != 1 || a.noMatches() {
			t.Fatal(v, len(a.pl.list), a.target)
		}
	}
	a.st.S.Source = Source{Kind: "album", Name: "y"}
	a.setOrient("square")
	if !a.noMatches() || a.target != nil || a.frame != nil || a.st.S.Source.Name != "y" {
		t.Fatal("no matches must be plain and leave the source alone")
	}
	a.setOrient("all")
	if a.noMatches() || len(a.pl.list) != 2 {
		t.Fatal("reset")
	}
}

func TestSizesSidecar(t *testing.T) {
	root, data := filepath.Join(t.TempDir(), "Photos"), t.TempDir()
	white := func(int, int) color.RGBA { return color.RGBA{255, 255, 255, 255} }
	saveTestJPEG(t, filepath.Join(root, "A", "1.jpg"), 20, 10, white, 6)
	saveTestJPEG(t, filepath.Join(root, "A", "new.jpg"), 20, 10, white, 6)
	os.WriteFile(filepath.Join(data, "sizes.json"), []byte(`{"A/1.jpg":[10,20]}`), 0600)
	var got []scanResult
	scan(root, data, map[string]Meta{}, func(r scanResult) { got = append(got, r) })
	if len(got) != 2 {
		t.Fatal(len(got))
	}
	one, fresh := filepath.Join("A", "1.jpg"), filepath.Join("A", "new.jpg")
	if m := got[0].metas[one]; m.W != 10 || m.H != 20 || got[0].metas[fresh].W != 0 {
		t.Fatal("sidecar not used first", got[0].metas)
	}
	if m := got[1].metas[fresh]; m.W != 10 || m.H != 20 {
		t.Fatal("upright size of a new photo", m)
	}
}

func TestCropAnchor(t *testing.T) {
	red, blue := color.RGBA{255, 0, 0, 255}, color.RGBA{0, 0, 255, 255}
	dir := t.TempDir()
	flat, turned := filepath.Join(dir, "flat.jpg"), filepath.Join(dir, "turned.jpg")
	saveTestJPEG(t, flat, 800, 100, func(x, _ int) color.RGBA { return map[bool]color.RGBA{true: red, false: blue}[x < 400] }, 1)
	// Orientation 6 turns the lower half of the file to the left.
	saveTestJPEG(t, turned, 100, 800, func(_, y int) color.RGBA { return map[bool]color.RGBA{true: blue, false: red}[y < 400] }, 6)
	for _, file := range []string{flat, turned} {
		for _, zoom := range []int{100, 150, 200} {
			for x, isRed := range map[int]bool{0: true, 100: false} {
				im, e := decodeCrop(file, 128, 80, true, crop{x, 50, zoom})
				if e != nil || im.Rect.Size() != image.Pt(128, 80) {
					t.Fatal(e, im)
				}
				if c := im.RGBAAt(64, 40); (c.R > 200) != isRed || (c.B > 200) == isRed {
					t.Fatal(filepath.Base(file), zoom, x, c)
				}
			}
		}
	}
	f := compose(FrameReq{Rels: []string{"flat"}, Paths: []string{flat}, Mode: "pure", Backing: "fill", K: 1})
	for _, p := range []image.Point{{0, 0}, {1279, 0}, {0, 799}, {1279, 799}} {
		if c := f.Im.RGBAAt(p.X, p.Y); max(c.R, c.B) < 200 {
			t.Fatal("letterbox", p, c)
		}
	}
}

func TestLooksAndKeys(t *testing.T) {
	l, p := shaped("x/l", 30, 20), shaped("y/p", 20, 30)
	a := engineTestApp(time.Now(), l, p)
	if q := a.req(Slide{p}, 1); q.Backing != "fill" || q.Crop != (crop{50, 50, 100}) {
		t.Fatal(q)
	}
	look := defaultLook
	look.Portrait = "blur"
	a.setLook("y", look)
	if a.req(Slide{p}, 1).Backing != "blur" || a.req(Slide{l}, 1).Backing != "fill" {
		t.Fatal("album look")
	}
	pair, single := a.req(Slide{p, p}, 1).Key, a.req(Slide{p}, 1).Key
	a.st.S.Rounded = true
	if q := a.req(Slide{p, p}, 1); !q.Rounded || q.Key == pair || a.req(Slide{p}, 1).Key != single {
		t.Fatal("rounded pairs")
	}
}

func TestSettingsMigration(t *testing.T) {
	for in, want := range map[string]string{`{"backing":"blur"}`: "fill", `{"backing":"black"}`: "black", `{"backing":"blur","version":2}`: "blur"} {
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, "settings.json"), []byte(in), 0600)
		s := newStore(dir, 30)
		s.Load()
		if s.S.Backing != want || s.S.Version != settingsVersion || s.S.Layout != "single" || !s.S.Strip.Clock {
			t.Fatal(in, s.S)
		}
		b, _ := json.Marshal(s.S)
		var back Settings
		if json.Unmarshal(b, &back) != nil || back != s.S {
			t.Fatal("settings do not survive saving")
		}
	}
}

func TestRepeatAndResume(t *testing.T) {
	x, y := shaped("x/1", 3, 2), shaped("x/2", 3, 2)
	a := engineTestApp(time.Now(), x, y)
	a.st.S.Order, a.st.S.Repeat = "album", "off"
	a.restart()
	a.step(true)
	if a.target[0] != y || !a.playing {
		t.Fatal(a.target)
	}
	a.step(true)
	if a.target[0] != y || a.playing || a.msg.act == nil {
		t.Fatal("must stop after one round")
	}
	if a.setPlaying(true); a.target[0] != x || !a.playing {
		t.Fatal("play starts over")
	}
	a.st.S.Repeat, a.st.Last = "all", "x/2"
	a.pl, a.target = newPlayer(1), nil
	if a.relist(); a.target[0] != y {
		t.Fatal("resume")
	}
}

func TestNightSchedule(t *testing.T) {
	loc, e := time.LoadLocation("Europe/Berlin")
	if e != nil {
		t.Skip("no zone database on build host")
	}
	var now time.Time
	at := func(day, h, m, s int) { now = time.Date(2026, 3, day, h, m, s, 0, loc) }
	setup := func(action string) *App {
		a := engineTestApp(now)
		a.nowFn = func() time.Time { return now }
		a.st.S.Sleep, a.st.S.SleepAction, a.st.S.SleepLevel = true, action, 2
		return a
	}
	expect := func(a *App, want int) {
		t.Helper()
		if a.schedule(now); a.brightness(now) != want {
			t.Fatal(now, a.brightness(now), want)
		}
	}
	for action, low := range map[string]int{"off": 0, "dim": 2} {
		a := setup(action)
		for _, v := range []struct{ day, h, m, s, want int }{
			{10, 22, 59, 59, 8}, {10, 23, 0, 0, low}, {10, 23, 59, 59, low}, {11, 0, 0, 0, low}, {11, 6, 59, 59, low}, {11, 7, 0, 0, 8},
			{28, 23, 0, 0, low}, {29, 6, 59, 59, low}, {29, 7, 0, 0, 8}, // summer time begins
		} {
			at(v.day, v.h, v.m, v.s)
			expect(a, v.want)
		}
		at(30, 23, 30, 0)
		expect(a, low)
		a.remoteTap(5, 5)
		expect(a, 8)
		at(30, 23, 44, 59)
		expect(a, 8)
		at(30, 23, 45, 0)
		expect(a, low)
	}
	at(10, 23, 30, 0)
	a := setup("dim")
	a.st.S.Mode, a.st.S.Night = "night", 3
	expect(a, 3)
	if inSleep(60, 60, 60) {
		t.Fatal("equal times mean never")
	}
}

func TestTransitions(t *testing.T) {
	old, nxt, dst := canvas(), canvas(), canvas()
	fill(old, rect, C{200, 0, 0, 255})
	fill(nxt, rect, C{0, 0, 200, 255})
	for _, k := range []string{"fade", "black", "wipe", "unwipe", "slide", "back"} {
		for i, want := range []*image.RGBA{old, nxt} {
			drawEffect(dst, old, nxt, k, float64(i))
			for _, x := range []int{0, 640, 1279} {
				if dst.RGBAAt(x, 400) != want.RGBAAt(x, 400) {
					t.Fatal(k, i, x, dst.RGBAAt(x, 400))
				}
			}
		}
	}
	drawEffect(dst, old, nxt, "black", .5)
	if c := dst.RGBAAt(640, 400); c.R > 2 || c.B > 2 {
		t.Fatal("not black", c)
	}
	a := engineTestApp(time.Now())
	a.st.S.Transition = "shuffle"
	for last := ""; len(last) < 20; last += "." {
		before := a.lastFx
		if a.transition() == before {
			t.Fatal("repeated", before)
		}
	}
}

func TestStripOverlay(t *testing.T) {
	a := engineTestApp(time.Date(2026, 5, 4, 12, 34, 0, 0, time.UTC))
	a.frame, a.mode = &Frame{}, "pure"
	paint := func() (left, right int) {
		fill(a.im, rect, C{90, 90, 90, 255})
		a.paintStrip()
		if a.im.RGBAAt(640, 100).R != 90 {
			t.Fatal("photo changed above the strip")
		}
		for y := 560; y < 800; y++ {
			for x := range 1280 {
				if a.im.RGBAAt(x, y).R > 200 {
					if x < 640 {
						left++
					} else {
						right++
					}
				}
			}
		}
		return
	}
	if l, r := paint(); l == 0 || r != 0 {
		t.Fatal("bottom left", l, r)
	}
	a.st.S.Strip.Align = 2
	if l, r := paint(); l != 0 || r == 0 {
		t.Fatal("bottom right", l, r)
	}
	a.st.S.StripOn = false
	if l, r := paint(); l+r != 0 {
		t.Fatal("hidden")
	}
	x, y := shaped("x", 2, 3), shaped("y", 2, 3)
	x.Place, y.Place = "Harbour", "Harbour"
	x.Taken, y.Taken = time.Date(2020, 1, 1, 9, 0, 0, 0, time.UTC), time.Date(2020, 1, 2, 9, 0, 0, 0, time.UTC)
	if d, p := captionOf(Slide{x, y}); !d.IsZero() || p != "Harbour" {
		t.Fatal(d, p)
	}
}

func TestWeatherSwitch(t *testing.T) {
	now := time.Date(2026, 5, 4, 12, 34, 0, 0, time.UTC)
	a := engineTestApp(now)
	a.weather = stripWeather{City: "Test", Updated: now.Unix(), Hours: []stripHour{{Time: now.Unix() - 3600, C: 5}}}
	if a.weatherNow().Current {
		t.Fatal("stale after exactly one hour")
	}
	a.weather.Hours[0].Time++
	if i := a.weatherNow(); !i.Current || i.Hour.C != 5 {
		t.Fatal(i)
	}
	if a.setWeatherRefresh(false) == nil {
		t.Fatal("no storage must be an error")
	}
	a.lib.Data = t.TempDir()
	file := filepath.Join(a.lib.Data, "weather-off")
	for _, on := range []bool{false, true, true} {
		if e := a.setWeatherRefresh(on); e != nil {
			t.Fatal(e)
		}
		if _, e := os.Stat(file); (e == nil) == on || a.weatherOff == on {
			t.Fatal(on, e)
		}
	}
}
