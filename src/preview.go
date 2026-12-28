package main

import (
	"bufio"
	"fmt"
	"image"
	"image/jpeg"
	"math"
	"os"
	"path/filepath"
	"time"
)

// Everything in this file serves --preview and the tests. The frame itself
// never reaches it, so none of these sample values can appear there.

type sample struct {
	rel, date, place string
	w, h, kind, pal  int
}

var samples = []sample{
	{"Coast/01.jpg", "2025-08-21", "North shore", 1600, 1000, 1, 0}, {"Coast/02.jpg", "2025-08-20", "", 1500, 1000, 1, 2},
	{"Coast/03.jpg", "2023-06-14", "North shore", 1600, 1067, 1, 1}, {"Coast/04.jpg", "2025-08-19", "", 1000, 1500, 1, 3},
	{"Coast/05.jpg", "2023-06-14", "", 1500, 1000, 0, 1}, {"Coast/06.jpg", "2022-07-02", "", 1600, 1067, 1, 4},
	{"High country/01.jpg", "2024-10-12", "Upper valley", 1600, 1067, 0, 5}, {"High country/02.jpg", "2024-10-12", "", 1000, 1500, 0, 0},
	{"High country/03.jpg", "2021-06-14", "Upper valley", 1600, 1000, 0, 3}, {"High country/04.jpg", "2024-10-11", "", 1600, 1067, 0, 4},
	{"High country/05.jpg", "2024-10-12", "", 1000, 1400, 0, 5}, {"High country/06.jpg", "2024-10-10", "", 1500, 1000, 0, 2},
	{"Evening light/01.jpg", "2019-06-14", "", 1600, 1067, 2, 1}, {"Evening light/02.jpg", "2019-09-30", "The long dunes", 1600, 1000, 2, 0},
	{"Evening light/03.jpg", "2019-09-30", "", 1000, 1500, 2, 1}, {"Evening light/04.jpg", "2019-09-29", "", 1500, 1000, 2, 3},
	{"Evening light/05.jpg", "2018-12-24", "", 1600, 1067, 2, 5}, {"Evening light/06.jpg", "", "", 1600, 1000, 1, 5},
}

type palette struct{ top, low, sun, far, near C }

var palettes = []palette{
	{C{52, 84, 124, 255}, C{240, 190, 150, 255}, C{255, 226, 180, 255}, C{150, 146, 160, 255}, C{26, 38, 48, 255}},
	{C{84, 62, 98, 255}, C{246, 164, 108, 255}, C{255, 214, 150, 255}, C{176, 110, 100, 255}, C{42, 26, 34, 255}},
	{C{96, 146, 176, 255}, C{226, 232, 226, 255}, C{255, 250, 232, 255}, C{142, 172, 178, 255}, C{28, 62, 66, 255}},
	{C{30, 44, 78, 255}, C{196, 150, 166, 255}, C{250, 214, 200, 255}, C{98, 98, 134, 255}, C{16, 22, 38, 255}},
	{C{112, 140, 146, 255}, C{236, 222, 196, 255}, C{255, 244, 214, 255}, C{152, 164, 150, 255}, C{38, 54, 42, 255}},
	{C{70, 96, 122, 255}, C{232, 206, 176, 255}, C{255, 236, 200, 255}, C{170, 148, 128, 255}, C{62, 40, 26, 255}},
}

func rnd(n int) float64 {
	u := uint32(n)*2654435761 ^ 0x5bd1e995
	u ^= u >> 15
	u *= 2246822519
	u ^= u >> 13
	return float64(u%65536) / 65536
}

func noise(x float64, seed int) float64 {
	i := int(math.Floor(x))
	t := x - math.Floor(x)
	t = t * t * (3 - 2*t)
	return rnd(i+seed*7919)*(1-t) + rnd(i+1+seed*7919)*t
}

// paintSample invents a landscape: ridges, sea or dunes.
func paintSample(s sample, seed, div int) *image.RGBA {
	w, h := s.w/div, s.h/div
	im := image.NewRGBA(image.Rect(0, 0, w, h))
	p := palettes[s.pal]
	asp := float64(w) / float64(h)
	sx, sy := asp*(.25+.5*rnd(seed*31)), .30+.12*rnd(seed*17)
	hor := .58
	const n = 6
	line := make([][n]float64, w)
	for x := range line {
		u := float64(x) / float64(h)
		for l := 0; l < n; l++ {
			f, amp := 1.5+float64(l)*.45, .20
			v := noise(u*f, seed*13+l)*.6 + noise(u*f*2.7, seed*29+l)*.26
			if s.kind == 0 {
				v += noise(u*f*7, seed*37+l)*.09 + noise(u*f*19, seed*41+l)*.035
			} else {
				amp = .13
			}
			line[x][l] = .44 + float64(l)*.095 - v*amp
		}
	}
	for y := 0; y < h; y++ {
		v := float64(y) / float64(h)
		for x := 0; x < w; x++ {
			u := float64(x) / float64(h)
			sky := func(v float64) C {
				c := mix(p.top, p.low, clampf(math.Pow(v/hor, 1.3), 0, 1))
				d := math.Hypot(u-sx, v-sy)
				c = mix(c, p.sun, .75*math.Exp(-d*d*16))
				band := noise(u*1.3+v*3, seed+5) * noise(v*17+u*1.1, seed+9)
				c = mix(c, p.sun, clampf((band-.32)*.7, 0, .3))
				return mix(c, p.sun, clampf((.047-d)*float64(h)*.5, 0, 1))
			}
			c := C{}
			if s.kind == 1 && v > hor {
				k := (v - hor) / (1 - hor)
				rip := (noise(v*v*190+u*2, seed+3) - .5) * .06 * (1 + k)
				c = mix(sky(hor-(v-hor)*.9+rip), p.near, .30+.42*k)
				gl := math.Exp(-math.Pow((u-sx)/(.05+.22*k), 2)) * noise(v*230+u*9, seed+4)
				c = mix(c, p.sun, clampf(gl*.7, 0, 1))
			} else {
				c = sky(v)
				for l := 0; l < n; l++ {
					top := line[x][l]
					if s.kind == 1 && l > 1 {
						break
					}
					if v < top {
						continue
					}
					t := (float64(l) + .35) / n
					r := mix(p.far, p.near, t)
					if s.kind == 2 {
						r = mix(mix(p.far, p.sun, .32), p.near, t*.8)
						slope := line[min(x+3, w-1)][l] - line[max(x-3, 0)][l]
						r = mix(r, p.sun, clampf(-slope*22, 0, .42))
					}
					r = mix(r, p.low, clampf((v-top)*2.4, 0, .34)*(1-t))
					c = mix(c, r, clampf((v-top)*float64(h), 0, 1))
				}
			}
			g := (rnd(x*7+y*7331) - .5) * 7
			i := y*im.Stride + x*4
			im.Pix[i] = uint8(clampf(float64(c.R)+g, 0, 255))
			im.Pix[i+1] = uint8(clampf(float64(c.G)+g, 0, 255))
			im.Pix[i+2] = uint8(clampf(float64(c.B)+g, 0, 255))
			im.Pix[i+3] = 255
		}
	}
	return im
}

func writeSamples(dir string, div int) error {
	errs := make([]error, len(samples))
	par(len(samples)*48, func(from, to int) { // scaled so that par fans out
		for i := (from + 47) / 48; i*48 < to; i++ {
			errs[i] = writeSample(filepath.Join(dir, samples[i].rel), paintSample(samples[i], i+3, div))
		}
	})
	for _, e := range errs {
		if e != nil {
			return e
		}
	}
	return nil
}

func writeSample(p string, im *image.RGBA) error {
	if e := os.MkdirAll(filepath.Dir(p), 0755); e != nil {
		return e
	}
	f, e := os.Create(p)
	if e != nil {
		return e
	}
	defer f.Close()
	w := bufio.NewWriter(f)
	if e := jpeg.Encode(w, im, &jpeg.Options{Quality: 90}); e != nil {
		return e
	}
	return w.Flush()
}

var previewNow = time.Date(2026, 6, 14, 20, 12, 0, 0, time.UTC)

var previewLog = []string{"20:11:52  library: 18 new or changed", "20:11:54  touch: /dev/input/event2", "20:12:00  sample log for this preview"}

// previewApp builds an app without device, disk writes, motion or workers.
func previewApp(root string, synthetic bool) *App {
	a := newApp(root, "", 30)
	a.still, a.st.loaded = true, true
	a.nowFn = func() time.Time { return previewNow }
	a.pl = newPlayer(11)
	a.rescan()
	a.drain()
	if synthetic {
		for _, s := range samples {
			if p := a.lib.byRel[filepath.FromSlash(s.rel)]; p != nil {
				p.Taken, _ = time.Parse("2006-01-02", s.date)
				p.Place = s.place
			}
		}
		a.st.U.People = []Person{{ID: 1, Name: "Demo", Birth: "2018-01-01"}}
	}
	a.info = SysInfo{Status: "Wi-Fi   /   192.0.2.24", Addrs: []string{"192.0.2.24"}, Signal: "-52 dBm", SSH: true, SSHKnown: true, Mounted: true,
		PhotosFree: 9 << 30, PhotosSize: 14 << 30, MemTotal: 1010000, MemFree: 702000, Self: 98000, Load: "0.31 on 4 cores", Temp: "46 °C",
		Uptime: 76 * time.Hour, Kernel: "Linux (sample)", Backlight: true, Touch: "/dev/input/event2"}
	a.infoAt = previewNow
	a.level = 8
	a.relist()
	return a
}

func (a *App) drain() {
	for {
		select {
		case f := <-a.tasks:
			f()
		default:
			return
		}
	}
}

// settle runs the workers' jobs in place until the picture is complete.
func (a *App) settle() {
	for i := 0; i < 20; i++ {
		busy := false
		a.ensure()
		for a.ld.stepFrame() {
			busy = true
			a.drain()
		}
		a.pump()
		a.draw()
		for a.ld.stepThumb() {
			busy = true
			a.drain()
		}
		a.drain()
		if !busy {
			return
		}
	}
}

type shot struct {
	name string
	set  func()
}

func (a *App) reset() {
	a.screen, a.modals, a.detail, a.controls, a.msg, a.cal, a.trial = scPlayer, nil, nil, false, toast{}, nil, nil
	a.tab = [9]int{}
	clear(a.pages)
	a.playing = true
	a.unzoom()
	s := defaults(30)
	s.Theme = "dark"
	a.st.S = s
	a.nowFn = func() time.Time { return previewNow }
	clear(a.cache)
}

func (a *App) shots() []shot {
	find := func(tall bool, skip int) *Photo {
		for _, p := range a.lib.Photos {
			if p.portrait() == tall {
				if skip == 0 {
					return p
				}
				skip--
			}
		}
		if len(a.lib.Photos) > 0 {
			return a.lib.Photos[0]
		}
		return nil
	}
	show := func(tall bool, skip int, set func(*Settings)) {
		set(&a.st.S)
		p := find(tall, skip)
		a.st.S.Source = Source{Kind: "all"}
		a.configure()
		a.pl.Start(a.list(), p)
		a.target = a.pl.Next()
	}
	plain := func(*Settings) {}
	mode := func(m string) func(*Settings) { return func(s *Settings) { s.Mode = m } }
	light := func(s *Settings) { s.Theme = "light" }
	page := func(s screen, tab int) func() {
		return func() { show(false, 0, plain); a.screen, a.tab[s] = s, tab }
	}
	pageLight := func(s screen, tab int) func() {
		return func() { page(s, tab)(); a.st.S.Theme = "light" }
	}
	noTime := func() {
		a.nowFn = func() time.Time { return time.Date(1970, 1, 1, 0, 3, 0, 0, time.UTC) }
		clear(a.cache)
	}
	return []shot{
		{"player", func() { show(false, 0, plain) }},
		{"player-captions", func() { show(false, 0, func(s *Settings) { s.Captions = true }) }},
		{"player-controls", func() { show(false, 0, plain); a.controls = true }},
		{"player-controls-light-paused", func() { show(false, 5, light); a.controls, a.playing = true, false }},
		{"player-accent-from-photo", func() {
			show(false, 7, func(s *Settings) { s.Accent = "photo" })
			a.controls = true
			if p := find(false, 7); p != nil {
				a.st.U.Favorites[p.Rel] = true
			}
		}},
		{"player-portrait-blur", func() { show(true, 0, plain) }},
		{"player-pair", func() {
			show(true, 0, func(s *Settings) { s.Layout = "pair"; s.Ages = false })
			// Two invented scenes from the same album and day exercise smart matching.
			x, y := a.lib.byRel["High country/02.jpg"], a.lib.byRel["High country/05.jpg"]
			if x != nil && y != nil && x.portrait() && y.portrait() {
				a.pl.Start([]*Photo{x, y}, x)
				a.target = a.pl.Next()
			}
		}},
		{"player-mosaic", func() { show(false, 3, func(s *Settings) { s.Layout = "mosaic" }) }},
		{"player-zoomed", func() { show(false, 0, plain); a.zoom.s, a.zoom.x, a.zoom.y = 2.4, 560, 380; a.controls = true }},
		{"player-hidden-undo", func() { show(false, 1, plain); a.say("Photo hidden", "Undo", func() {}); a.controls = true }},
		{"quick-settings", func() { show(false, 0, plain); a.openQuick() }},
		{"quick-settings-light", func() { show(false, 6, light); a.openQuick() }},
		{"photo-info", func() { show(false, 0, plain); a.settle(); a.openInfo() }},
		{"mode-clock", func() { show(false, 2, mode("clock")) }},
		{"mode-wall", func() { show(false, 0, mode("wall")) }},
		{"mode-mat", func() { show(false, 4, mode("mat")) }},
		{"mode-night", func() { show(false, 0, mode("night")) }},
		{"mode-calendar", func() { show(false, 2, mode("calendar")) }},
		{"mode-calendar-light", func() { show(false, 8, mode("calendar")); a.st.S.Theme = "light" }},
		{"menu", page(scMenu, 0)}, {"menu-light", pageLight(scMenu, 0)},
		{"gallery-photos", page(scGallery, 0)}, {"gallery-photos-light", pageLight(scGallery, 0)}, {"gallery-albums", page(scGallery, 1)},
		{"gallery-album", func() {
			page(scGallery, 1)()
			if g := a.lib.albums(); len(g) > 0 {
				a.open(Source{Kind: "album", Name: g[0].Key})
			}
		}},
		{"gallery-favorites-empty", func() { page(scGallery, 2)(); clear(a.st.U.Favorites) }},
		{"gallery-favorites", func() {
			page(scGallery, 2)()
			for i := 0; i < 5; i++ {
				if p := find(false, i*2); p != nil {
					a.st.U.Favorites[p.Rel] = true
				}
			}
		}},
		{"gallery-hidden", func() {
			if p := find(true, 1); p != nil {
				a.st.U.Hidden[p.Rel] = true
			}
			page(scGallery, 3)()
		}},
		{"photo-sheet", func() {
			clear(a.st.U.Hidden)
			page(scGallery, 0)()
			if p := find(false, 1); p != nil {
				a.photoSheet(p, Source{Kind: "all"})
			}
		}},
		{"slideshow", page(scSlideshow, 0)}, {"slideshow-light", pageLight(scSlideshow, 0)},
		{"slideshow-source", func() { page(scSlideshow, 0)(); n, _ := a.sources(); a.pick("What should play?", n, 0, func(int) {}) }},
		{"memories-today", page(scMemories, 0)}, {"memories-timeline", page(scMemories, 1)}, {"memories-timeline-light", pageLight(scMemories, 1)},
		{"memories-highlights", page(scMemories, 2)}, {"memories-family", page(scMemories, 3)},
		{"memories-growing-up", func() { page(scMemories, 3)(); a.open(Source{Kind: "person", Name: "1"}) }},
		{"memories-edit-person", func() { page(scMemories, 3)(); a.editPerson(Person{ID: 1, Name: "Demo", Birth: "2018-01-01"}) }},
		{"memories-collections-empty", func() { page(scMemories, 4)(); a.st.U.Collections = nil }},
		{"memories-collections", func() {
			page(scMemories, 4)()
			var r []string
			for i := 0; i < 4; i++ {
				if p := find(false, i+3); p != nil {
					r = append(r, p.Rel)
				}
			}
			a.st.U.Collections = []Collection{{Name: "For the hallway", Photos: r}}
		}},
		{"keyboard", func() { page(scMemories, 4)(); a.keyboard("Name this collection", "Summer", func(string) {}) }},
		{"display-style", page(scDisplay, 0)}, {"display-style-light", pageLight(scDisplay, 0)}, {"display-light", page(scDisplay, 1)},
		{"display-schedule", func() { page(scDisplay, 2)(); a.st.S.Sleep = true }}, {"display-setup", page(scDisplay, 3)},
		{"touch-confirm", func() { page(scDisplay, 3)(); a.tryCalib(defaultCalib) }},
		{"touch-calibration", func() { page(scDisplay, 3)(); a.startCalibration(); a.cal.n = 1 }},
		{"connections", page(scConnect, 0)}, {"connections-light", pageLight(scConnect, 0)},
		{"system-status", page(scSystem, 0)}, {"system-diagnostics", page(scSystem, 1)}, {"system-logs", page(scSystem, 2)}, {"system-power", page(scSystem, 3)},
		{"power-confirm", func() {
			page(scSystem, 3)()
			a.confirm("Power off the frame?", "The slideshow stops. Your photos and settings are safe.", "Power off", func() {})
		}},
		{"albums-to-play", func() { page(scSlideshow, 0)(); a.chooseAlbums() }},
		{"layout", func() { page(scSlideshow, 1)(); a.st.S.Layout = "pair"; a.st.S.Rounded = true }},
		{"transitions", page(scSlideshow, 2)}, {"framing", page(scSlideshow, 3)}, {"advanced", page(scSlideshow, 4)},
		{"photo-overlay", page(scDisplay, 4)}, {"weather", page(scDisplay, 5)},
		{"time-per-photo", func() { page(scSlideshow, 0)(); a.editPace() }},
		{"no-time-clock", func() { noTime(); show(false, 2, mode("clock")) }},
		{"no-time-calendar", func() { noTime(); show(false, 2, mode("calendar")) }},
		{"no-time-memories", func() { page(scMemories, 0)(); noTime() }},
	}
}

func preview(out, lib string) error {
	if e := os.MkdirAll(out, 0755); e != nil {
		return e
	}
	synthetic := lib == "" || len(files(lib)) == 0
	if synthetic {
		t, e := os.MkdirTemp("", "luma-samples-")
		if e != nil {
			return e
		}
		defer os.RemoveAll(t)
		if e := writeSamples(t, 1); e != nil {
			return e
		}
		lib = t
	}
	a := previewApp(lib, synthetic)
	n := 0
	save := func(b *App, name string) error {
		n++
		p := filepath.Join(out, fmt.Sprintf("%02d-%s.png", n, name))
		fmt.Println(p)
		return writePNG(p, b.im)
	}
	for _, s := range a.shots() {
		a.reset()
		s.set()
		a.settle()
		if e := save(a, s.name); e != nil {
			return e
		}
	}
	none, e := os.MkdirTemp("", "luma-empty-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(none)
	b := previewApp(none, false)
	for _, s := range []shot{
		{"empty-library", func() {}},
		{"empty-gallery", func() { b.screen = scGallery }},
		{"empty-memories", func() { b.screen, b.tab[scMemories] = scMemories, 1 }},
		{"empty-family", func() { b.screen, b.tab[scMemories] = scMemories, 3 }},
	} {
		b.reset()
		s.set()
		b.settle()
		if e := save(b, s.name); e != nil {
			return e
		}
	}
	return nil
}
