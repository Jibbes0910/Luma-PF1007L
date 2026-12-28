package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// The calls in this file are what screens and the socket use to steer playback.
// Like App itself they belong to the UI goroutine.

// ---- playback filter ----

type orientCount struct{ All, Landscape, Portrait, Square, Unknown int }

// orientCounts counts the current source by upright pixel shape. Unknown
// photos are still being read and join their shape when the scan is done.
func (a *App) orientCounts() orientCount {
	l := a.photosOf(a.st.S.Source)
	if len(l) == 0 && a.st.S.Source.Kind != "album" && a.st.S.Source.Kind != "albums" {
		l = a.photosOf(Source{Kind: "all"})
	}
	n := orientCount{All: len(l)}
	for _, p := range l {
		switch p.shape() {
		case "landscape":
			n.Landscape++
		case "portrait":
			n.Portrait++
		case "square":
			n.Square++
		default:
			n.Unknown++
		}
	}
	return n
}

// noMatches is true when only the filter keeps the screen empty.
func (a *App) noMatches() bool {
	return a.st.S.Orient != "all" && len(a.pl.list) == 0 && len(a.target) == 0 && a.orientCounts().All > 0
}

func (a *App) setOrient(v string) {
	if !slices.Contains(orients, v) {
		return
	}
	a.st.S.Orient = v
	p := a.current()
	if p != nil && v != "all" && p.shape() != v {
		p = nil
	}
	a.start(p)
	a.save()
}

// ---- playback ----

// start begins a new cycle. A photo picked by hand is shown even if the filter
// would leave it out.
func (a *App) start(p *Photo) {
	a.configure()
	l := a.list()
	a.pl.Start(l, p)
	if p != nil && !slices.Contains(l, p) {
		a.pl.Show(p)
		a.target = a.pl.Current()
	} else {
		a.target = a.pl.Next()
	}
	a.blankIfEmpty()
	a.unzoom()
}

func (a *App) blankIfEmpty() {
	if len(a.target) == 0 && len(a.pl.list) == 0 {
		a.target, a.frame, a.slide = nil, nil, nil
	}
}

func (a *App) restart() {
	a.start(nil)
	a.playing, a.forward, a.dirty = true, true, true
}

// setPlaying starts over when a slideshow without repeat had ended.
func (a *App) setPlaying(on bool) {
	if on && len(a.pl.list) > 1 && a.pl.PeekNext() == nil {
		a.restart()
	}
	a.playing, a.dirty = on, true
	a.due = a.now().Add(a.interval())
}

func (a *App) setInterval(seconds int) {
	a.st.S.Interval = clampi(seconds, 3, maxInterval)
	a.due = a.now().Add(a.interval())
	a.save()
}

// position is the one-based place of the current photo in the playlist.
func (a *App) position() (index, count int) {
	return slices.Index(a.pl.list, a.current()) + 1, len(a.pl.list)
}

// look is the album's own treatment or the general one.
func (a *App) look(album string) Look {
	if l, ok := a.st.U.Looks[album]; ok {
		return l
	}
	return a.st.S.Look
}

// setLook changes the general look, or with an album name only that album's.
func (a *App) setLook(album string, l Look) {
	l.sanitize()
	if album == "" {
		a.st.S.Look = l
	} else {
		a.st.U.Looks[album] = l
	}
	a.save()
}

func (a *App) clearLook(album string) {
	delete(a.st.U.Looks, album)
	a.save()
}

func (a *App) req(s Slide, k int) FrameReq {
	q := makeReq(s, a.st.S.Mode, a.st.S.Backing, k)
	if len(s) == 1 && q.Mode == "pure" {
		l := a.look(s[0].Album)
		q.Backing = l.Backing
		if s[0].portrait() && l.Portrait != "same" {
			q.Backing = l.Portrait
		}
		if q.Backing == "fill" {
			q.Crop = crop{l.CropX, l.CropY, l.CropZoom}
		}
	}
	q.Tall = a.st.S.Turn&1 != 0
	if q.Tall && len(s) == 2 && s[0].W > 0 && s[1].W > 0 {
		x, y := shapeRatio(s[0], true), shapeRatio(s[1], true)
		if x+y > 0 {
			q.Split = clampi(int(1272*x/(x+y)+0.5), 509, 763)
		}
	}
	q.Rounded = len(s) == 2 && a.st.S.Rounded
	q.Key = q.key()
	return q
}

// ---- brightness ----

// brightness is what the panel should have now. The daytime setting itself is
// never changed by the schedule.
func (a *App) brightness(now time.Time) int {
	if level := a.fixedLight(now); level >= 0 {
		return level
	}
	return a.lightSlider()
}

// ---- strip and weather ----

func (a *App) stripOpts() stripOptions {
	o := a.st.S.Strip
	o.H12 = !a.st.S.Clock24
	return o
}

// stripLive reports that the strip belongs on the screen as it is now.
func (a *App) stripLive() bool {
	return a.st.S.StripOn && a.screen == scPlayer && a.mode == "pure" && a.frame != nil && !a.controls && a.zoom.s == 1
}

// paintStrip draws the strip over the photo already in a.im.
func (a *App) paintStrip() {
	if a.stripLive() {
		taken, place := captionOf(a.slide)
		drawStrip(a.im, a.stripOpts(), a.clock(), taken, place, a.weather)
	}
}

// captionOf returns only what is true of every photo on the slide.
func captionOf(s Slide) (taken time.Time, place string) {
	for i, p := range s {
		if i == 0 {
			taken, place = p.Taken, p.Place
			continue
		}
		if p.Taken.Format("20060102") != taken.Format("20060102") {
			taken = time.Time{}
		}
		if p.Place != place {
			place = ""
		}
	}
	return
}

// loadWeather rereads the small file which the system refreshes every hour.
func (a *App) loadWeather() {
	if a.still || a.lib.Data == "" {
		return
	}
	dir := a.lib.Data
	go func() {
		w := readStripWeather(filepath.Join(dir, "weather.json"))
		_, e := os.Stat(filepath.Join(dir, "weather-off"))
		a.post(func() {
			if w.Updated != a.weather.Updated || (e == nil) != a.weatherOff {
				a.dirty = true
			}
			a.weather, a.weatherOff = w, e == nil
		})
	}()
}

type weatherInfo struct {
	City, Source string
	Updated      time.Time // zero when never refreshed
	Hour         stripHour
	Current      bool // Hour is valid now
	Off          bool // refresh switched off
}

func (a *App) weatherNow() weatherInfo {
	i := weatherInfo{City: a.weather.City, Source: a.weather.Source, Off: a.weatherOff}
	c := a.clock()
	if a.weather.Updated > 0 {
		i.Updated = time.Unix(a.weather.Updated, 0)
		if !c.IsZero() {
			i.Updated = i.Updated.In(c.Location())
		}
	}
	i.Hour, i.Current = stripCurrent(a.weather, c)
	return i
}

// setWeatherRefresh writes or removes the marker the refresh job looks for.
func (a *App) setWeatherRefresh(on bool) error {
	if a.lib.Data == "" {
		return errors.New("photo storage is not available")
	}
	p := filepath.Join(a.lib.Data, "weather-off")
	var e error
	if on {
		if e = os.Remove(p); errors.Is(e, fs.ErrNotExist) {
			e = nil
		}
	} else {
		e = os.WriteFile(p, nil, 0644)
	}
	if e == nil {
		a.weatherOff, a.dirty = !on, true
	}
	return e
}
