package main

import (
	"fmt"
	"image"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// draw paints the whole interface and rebuilds the touch map.
func (a *App) draw() {
	if a.portraitPanel() {
		a.drawPortrait()
	} else {
		a.drawWide()
	}
}
func (a *App) drawWide() {
	a.hits, a.need, a.flick = a.hits[:0], nil, nil
	a.th = a.theme()
	switch a.screen {
	case scPlayer:
		a.drawPlayer()
	case scMenu:
		a.drawMenu()
	case scCalib:
		a.drawCalibration()
	default:
		a.drawPage()
	}
	for _, m := range a.modals {
		m.draw()
	}
	if a.screen != scCalib {
		a.drawToast()
	}
	a.ld.SetThumbs(a.need)
}

func (a *App) timeText(t time.Time) string {
	if a.st.S.Clock24 {
		return t.Format("15:04")
	}
	return t.Format("3:04")
}

func (a *App) minutesText(m int) string {
	t := time.Date(2000, 1, 1, m/60, m%60, 0, 0, time.UTC)
	if a.st.S.Clock24 {
		return t.Format("15:04")
	}
	return t.Format("3:04 PM")
}

func dateText(p *Photo) string {
	if p == nil || p.Taken.IsZero() {
		return ""
	}
	return p.Taken.Format("2 January 2006")
}

// paceText names a duration in full when it is one unit, otherwise in short.
func paceText(s int) string {
	var long, short []string
	for _, u := range []struct {
		n           int
		long, short string
	}{{86400, "day", "d"}, {3600, "hour", "h"}, {60, "minute", "min"}, {1, "second", "s"}} {
		if n := s / u.n; n > 0 {
			long, short = append(long, plural(n, u.long)), append(short, num(n)+" "+u.short)
			s %= u.n
		}
	}
	if len(long) == 1 {
		return long[0]
	}
	return strings.Join(short, " ")
}

func (a *App) drawPlayer() {
	if a.st.S.Mode == "night" && !a.controls && len(a.modals) == 0 {
		a.drawNight()
		return
	}
	if a.frame == nil {
		a.drawWaiting()
		return
	}
	switch s := a.settleScale(); {
	case a.frame.Im.Rect != rect:
		cover(a.im, rect, 0, a.frame.Im)
	case a.zoom.s > 1:
		src, k := a.frame.Im, 1.0
		if a.settled() {
			if hi := a.ld.Frame(a.req(a.target, 2).Key); hi != nil && hi.Im != nil && len(hi.Bad) == 0 {
				src, k = hi.Im, 2
			}
		}
		z := a.zoom
		blit(a.im, rect, src, (z.x-640/z.s)*k, (z.y-400/z.s)*k, k/z.s, k/z.s)
	case s > 1:
		blit(a.im, rect, a.frame.Im, 640-640/s, 400-400/s, 1/s, 1/s)
	default:
		copy(a.im.Pix, a.frame.Im.Pix)
	}
	if a.zoom.s > 1 {
		if a.controls {
			a.drawControls()
		}
		return
	}
	a.paintStrip()
	switch a.mode {
	case "calendar":
		a.drawCalendar()
	case "clock":
		if !a.controls {
			a.drawClock()
		}
	}
	if a.controls {
		a.drawControls()
		return
	}
	if len(a.modals) > 0 {
		return
	}
	if a.mode == "pure" {
		a.drawAges()
	}
	if !a.playing && a.mode != "calendar" {
		disc(a.im, 1228, 52, 24, C{0, 0, 0, 90})
		icon(a.im, "pause", 1228, 52, 22, withA(ivory, 220))
	}
}

// captionLines describes the photo beside the ambient clock.
func (a *App) captionLines() (one, two string) {
	var l []string
	if a.st.S.Captions {
		taken, place := captionOf(a.slide)
		if !taken.IsZero() {
			one = taken.Format("2 January 2006")
		}
		if place != "" {
			l = append(l, place)
		}
	}
	if p := a.current(); p != nil && a.st.S.Ages {
		l = append(l, a.lib.agesFor(p)...)
	}
	return one, strings.Join(l, "   ·   ")
}

// drawAges keeps to the top, as the foot of the photo belongs to the strip.
func (a *App) drawAges() {
	p := a.current()
	if p == nil || !a.st.S.Ages {
		return
	}
	if l := a.lib.agesFor(p); len(l) > 0 {
		shade(a.im, image.Rect(0, 0, 1280, 150), 130, 0)
		text(a.im, 56, 62, fitText(strings.Join(l, "   ·   "), 21, reg, a.im.Rect.Dx()-180), 21, reg, withA(ivory, 230))
	}
}

func (a *App) drawClock() {
	c := a.clock()
	shade(a.im, image.Rect(0, 400, 1280, 800), 0, 185)
	if c.IsZero() {
		icon(a.im, "clock", 72, 734, 26, withA(ivory, 200))
		text(a.im, 98, 741, "Waiting for the time to be set", 20, reg, withA(ivory, 215))
		return
	}
	x := digits(a.im, 64, 552, 128, a.timeText(c), ivory)
	if !a.st.S.Clock24 {
		text(a.im, x+2, 680, c.Format("PM"), 26, med, withA(ivory, 215))
	}
	text(a.im, 64, 738, c.Format("Monday, 2 January"), 28, reg, ivory)
	one, two := a.captionLines()
	y := 738
	if two != "" {
		textR(a.im, 1216, y, fitText(two, 19, reg, 640), 19, reg, withA(ivory, 215))
		y -= 30
	}
	if one != "" {
		textR(a.im, 1216, y, one, 21, med, ivory)
	}
}

func (a *App) drawNight() {
	fill(a.im, rect, C{0, 0, 0, 255})
	c := a.clock()
	warm := C{196, 112, 58, 255}
	if c.IsZero() {
		icon(a.im, "moon", 640, 360, 72, warm)
		textC(a.im, 640, 450, "The time is not set yet", 24, reg, withA(warm, 200))
		return
	}
	s := a.timeText(c)
	digits(a.im, 640-digitsW(s, 236)/2, 236, 236, s, warm)
	d := c.Format("Monday, 2 January")
	if !a.st.S.Clock24 {
		d = c.Format("PM   ·   Monday, 2 January")
	}
	textC(a.im, 640, 556, d, 26, reg, withA(warm, 190))
}

func (a *App) drawCalendar() {
	const x0, w = 796, 432
	fill(a.im, image.Rect(744, 0, 1280, 800), a.th.Bg)
	c := a.clock()
	if c.IsZero() {
		icon(a.im, "calendar", 1012, 330, 60, a.th.Acc)
		textC(a.im, 1012, 412, "The date is not set", 28, med, a.th.Ink)
		textC(a.im, 1012, 448, "The calendar appears once it is.", 19, reg, a.th.Sub)
		return
	}
	x := digits(a.im, x0, 60, 84, a.timeText(c), a.th.Ink)
	if !a.st.S.Clock24 {
		text(a.im, x, 144, c.Format("PM"), 20, med, a.th.Sub)
	}
	text(a.im, x0, 192, c.Format("Monday, 2 January"), 24, reg, a.th.Sub)
	a.line(x0, x0+w, 226)
	text(a.im, x0, 276, c.Format("January 2006"), 26, med, a.th.Ink)
	col := func(i int) int { return x0 + w*(2*i+1)/14 }
	for i, d := range []string{"M", "T", "W", "T", "F", "S", "S"} {
		textC(a.im, col(i), 320, d, 16, med, a.th.Sub)
	}
	marks := map[int]bool{}
	for _, p := range a.photosOf(Source{Kind: "all"}) {
		if !p.Taken.IsZero() && p.Taken.Month() == c.Month() && p.Taken.Year() < c.Year() {
			marks[p.Taken.Day()] = true
		}
	}
	first := time.Date(c.Year(), c.Month(), 1, 0, 0, 0, 0, time.UTC)
	off := (int(first.Weekday()) + 6) % 7
	for d := 1; d <= first.AddDate(0, 1, -1).Day(); d++ {
		cx, cy := col((d-1+off)%7), 356+(d-1+off)/7*56
		ink := a.th.Ink
		if d == c.Day() {
			disc(a.im, cx, cy, 24, a.th.Acc)
			ink = a.th.OnAcc
		}
		textC(a.im, cx, cy+7, fmt.Sprint(d), 20, reg, ink)
		if marks[d] && d != c.Day() {
			disc(a.im, cx, cy+17, 3, a.th.Acc)
		}
	}
	a.line(x0, x0+w, 700)
	s := "No photos from this day yet"
	if n := len(a.photosOf(Source{Kind: "today"})); n > 0 {
		s = plural(n, "photo") + " from this day in other years"
	}
	text(a.im, x0, 742, s, 19, reg, a.th.Sub)
}

// drawWaiting covers start-up and an empty library.
func (a *App) drawWaiting() {
	fill(a.im, rect, a.th.Bg)
	a.wordmarkC(640, 262, 74)
	if a.noMatches() {
		body := "Nothing in " + a.lib.Title(a.st.S.Source) + " has this shape."
		if n := a.orientCounts().Unknown; n > 0 {
			body += " Still reading " + plural(n, "photo") + "."
		}
		textC(a.im, 640, 432, "No "+a.st.S.Orient+" photos here", 34, med, a.th.Ink)
		textC(a.im, 640, 476, fitText(body, 21, reg, 1000), 21, reg, a.th.Sub)
		w := pillW("Show all shapes", "restart")
		a.pill(640-w/2, 604, "Show all shapes", "restart", kInk, func() { a.setOrient("all") })
		return
	}
	title, body := "Opening your photos", ""
	if len(a.lib.Photos) == 0 && a.scanned {
		title, body = "Ready for your photos", "Add JPEG or PNG pictures to the Photos folder on the microSD card. They appear here by themselves."
	} else if a.scanned && len(a.pl.list) == 0 && (a.st.S.Source.Kind == "album" || a.st.S.Source.Kind == "albums") {
		title, body = "No photos in this selection", "Choose a different album in Slideshow, or restore photos from Trash."
	} else if a.scanned && len(a.pl.list) == 0 {
		title, body = "No photos to show", "Every photo is hidden or could not be read. Open the menu to review them."
	}
	textC(a.im, 640, 432, title, 34, med, a.th.Ink)
	for i, l := range wrap(body, 21, reg, 640) {
		textC(a.im, 640, 476+i*32, l, 21, reg, a.th.Sub)
	}
	if body != "" {
		w := pillW("Open menu", "menu")
		a.pill(640-w/2, 604, "Open menu", "menu", kInk, func() { a.goTo(scMenu) })
		if s := a.netText(); s != "" {
			textC(a.im, 640, 724, fitText(s, 18, reg, 900), 18, reg, a.th.Sub)
		}
	}
}

func (a *App) netText() string {
	if a.still {
		return a.info.Status
	}
	return strings.Join(strings.Fields(rawStatus()), " ")
}

func (a *App) wordmarkC(cx, y, h int) {
	wordmark(a.im, cx-int(55.2*float64(h)/32), y, h, a.th.Ink, a.th.Acc)
}

func (a *App) drawControls() {
	w, h := a.im.Rect.Dx(), a.im.Rect.Dy()
	shade(a.im, image.Rect(0, 0, w, 200), 170, 0)
	shade(a.im, image.Rect(0, h-240, w, h), 0, 170)
	p := a.current()
	if p != nil {
		title := dateText(p)
		sub := a.lib.Title(Source{Kind: "album", Name: p.Album})
		if title == "" {
			title, sub = sub, ""
		}
		if p.Place != "" {
			sub = strings.TrimPrefix(sub+"   ·   "+p.Place, "   ·   ")
		}
		text(a.im, 56, 74, fitText(title, 32, med, w-240), 32, med, ivory)
		text(a.im, 56, 108, fitText(sub, 20, reg, w-240), 20, reg, withA(ivory, 215))
	}
	if a.zoom.s > 1 {
		a.roundBtn(w-70, 72, 32, "close", C{0, 0, 0, 120}, ivory, a.unzoom)
	} else {
		markW := wordmarkW(26)
		wordmark(a.im, w-56-markW, 52, 26, ivory, darkTheme.Acc)
	}
	bar := image.Rect(w/2-378, h-136, w/2+378, h-36)
	shadow(a.im, bar, 50, 30, 70)
	frost(a.im, bar, 50, a.frameSmall(), a.th.Glass)
	ring(a.im, bar, 50, 1, withA(a.th.Ink, 30))
	a.hits = append(a.hits, hit{r: bar.Inset(-14), mute: true}) // near misses keep the bar open
	fav, favC := "heart", a.th.Ink
	if p != nil && a.st.U.Favorites[p.Rel] {
		fav, favC = "heartfill", a.th.Acc
	}
	play := "play"
	if a.playing {
		play = "pause"
	}
	none := C{}
	btn := func(i int, ic string, c C, f func()) { a.roundBtn(w/2-328+i*82, h-86, 36, ic, none, c, f) }
	btn(0, "menu", a.th.Ink, func() { a.goTo(scMenu) })
	btn(1, fav, favC, func() { a.toggleFavorite(p) })
	btn(2, "hide", a.th.Ink, func() { a.hide(p) })
	btn(3, "prev", a.th.Ink, func() { a.step(false) })
	a.roundBtn(w/2, h-86, 40, play, a.th.Ink, a.th.Bg, func() { a.setPlaying(!a.playing) })
	btn(5, "next", a.th.Ink, func() { a.step(true) })
	btn(6, "sun", a.th.Ink, a.openQuick)
	btn(7, "info", a.th.Ink, a.openInfo)
	btn(8, "moon", a.th.Ink, a.sleep)
}

func wordmarkW(h int) int { return int(55.2 * float64(h) / 16) }

func (a *App) frameSmall() *image.RGBA {
	if a.frame == nil {
		return nil
	}
	return a.frame.Small
}

func (a *App) setBrightness(v int, end bool) {
	a.st.S.AutoBrightness = false
	a.st.S.Brightness = v
	if end {
		a.save()
	}
}

// openQuick is the sheet behind a downward swipe.
func (a *App) openQuick() {
	a.push(modal{swipe: "up", draw: func() {
		r := image.Rect(150, 28, 1130, 632)
		a.sheet(r, true)
		x0, x1 := r.Min.X+44, r.Max.X-44
		text(a.im, x0, 90, "Quick settings", 28, med, a.th.Ink)
		if a.st.S.AutoBrightness {
			textR(a.im, x1-84, 90, "Auto  ·  Slide to switch to manual", 18, reg, a.th.Sub)
		}
		a.softBtn(x1-28, 82, "close", a.pop)
		a.levelBar(image.Rect(x0, 134, x1, 206), "sun", a.lightSlider(), a.setBrightness)
		cw := (x1 - x0) / len(modes)
		for i, m := range modes {
			cx := x0 + cw*i + cw/2
			bg, fg, tc := withA(a.th.Ink, 22), a.th.Ink, a.th.Sub
			if m == a.st.S.Mode {
				bg, fg, tc = a.th.Ink, a.th.Bg, a.th.Ink
			}
			disc(a.im, cx, 270, 34, bg)
			icon(a.im, modeIcons[i], cx, 270, 32, fg)
			textC(a.im, cx, 332, modeNames[i], 17, reg, tc)
			a.tap(image.Rect(cx-cw/2, 230, cx+cw/2, 346), 24, func() { a.st.S.Mode = m; a.restyle() })
		}
		a.line(x0, x1, 366)
		text(a.im, x0, 420, "Change every", 20, reg, a.th.Sub)
		a.stepper(x0+400, 413, 260, paceText(a.st.S.Interval), a.stepInterval)
		a.choice(x1, 413, []string{"Auto", "Dark", "Light"}, themes, &a.st.S.Theme, a.save)
		text(a.im, x0, 500, "Show", 20, reg, a.th.Sub)
		a.orientSegs(x1, 493, false)
		a.pill(x0, 576, "Main menu", "menu", kSoft, func() { a.goTo(scMenu) })
		a.pillR(x1, 576, "Screen off", "moon", kSoft, a.sleep)
	}})
}

var paces = []int{3, 5, 10, 15, 20, 30, 45, 60, 120, 300, 600, 900, 1800, 3600, 7200, 21600, 43200, 86400, 2 * 86400, maxInterval}

func (a *App) stepInterval(d int) {
	v := a.st.S.Interval
	if d > 0 {
		for _, p := range paces {
			if p > v {
				v = p
				break
			}
		}
	} else {
		for i := len(paces) - 1; i >= 0; i-- {
			if paces[i] < v {
				v = paces[i]
				break
			}
		}
	}
	a.setInterval(v)
}

func (a *App) openInfo() {
	if a.current() == nil {
		return
	}
	a.push(modal{swipe: "down", draw: func() {
		p := a.current()
		r := image.Rect(816, 28, 1252, 772)
		a.sheet(r, true)
		if p == nil {
			return
		}
		x0, x1 := r.Min.X+36, r.Max.X-36
		text(a.im, x0, 90, "About this photo", 26, med, a.th.Ink)
		a.softBtn(x1-26, 82, "close", a.pop)
		y := 162
		item := func(k, v string) {
			if v == "" {
				return
			}
			text(a.im, x0, y, k, 16, med, a.th.Sub)
			text(a.im, x0, y+28, fitText(v, 21, reg, x1-x0), 21, reg, a.th.Ink)
			y += 66
		}
		item("Taken", dateText(p))
		item("Place", p.Place)
		if g := a.lib.agesFor(p); len(g) > 0 {
			item("Family", strings.Join(g, "  ·  "))
		}
		item("Album", a.lib.Title(Source{Kind: "album", Name: p.Album}))
		item("File", filepath.Base(p.Rel))
		if p.W > 0 {
			item("Size", fmt.Sprintf("%s × %s, %s", num(p.W), num(p.H), bytesText(uint64(p.Size))))
		}
		w := (x1 - x0 - 16) / 2
		fav := "Favorite"
		ic := "heart"
		if a.st.U.Favorites[p.Rel] {
			fav, ic = "Favorited", "heartfill"
		}
		a.pillIn(image.Rect(x0, 604, x0+w, 666), fav, ic, kSoft, func() { a.toggleFavorite(p) })
		a.pillIn(image.Rect(x1-w, 604, x1, 666), "Hide", "hide", kSoft, func() { a.pop(); a.hide(p) })
		a.pillIn(image.Rect(x0, 682, x1, 744), "Add to a collection", "plus", kSoft, func() { a.collect(p) })
	}})
}

// collect puts a photo in an existing or new collection.
func (a *App) collect(p *Photo) {
	names := []string{"New collection…"}
	for _, c := range a.st.U.Collections {
		names = append(names, c.Name)
	}
	add := func(i int) {
		c := &a.st.U.Collections[i]
		if !slices.Contains(c.Photos, p.Rel) {
			c.Photos = append(c.Photos, p.Rel)
		}
		clear(a.cache)
		a.save()
		a.say("Added to "+c.Name, "", nil)
	}
	a.pick("Add to a collection", names, -1, func(i int) {
		if i > 0 {
			add(i - 1)
			return
		}
		a.keyboard("Name this collection", "", func(s string) {
			n := slices.IndexFunc(a.st.U.Collections, func(c Collection) bool { return strings.EqualFold(c.Name, s) })
			if n < 0 {
				a.st.U.Collections = append(a.st.U.Collections, Collection{Name: s})
				n = len(a.st.U.Collections) - 1
			}
			add(n)
		})
	})
}

var (
	destNames = []string{"Gallery", "Slideshow", "Memories", "Display", "Connections", "System"}
	destIcons = []string{"gallery", "slideshow", "memories", "display", "connections", "system"}
)

func (a *App) drawMenu() {
	left, cols, step, top, cy, edgeX := 88, 3, 224, 184, 702, 1192
	right := a.im.Rect.Dx()
	if right == 800 {
		left, cols, step, top, cy, edgeX = 35, 2, 236, 206, 984, 765
		fill(a.im, a.im.Rect, a.th.Bg)
		if sm := a.frameSmall(); sm != nil {
			cover(a.im, a.im.Rect, 0, sm)
			fill(a.im, a.im.Rect, withA(a.th.Bg, 210))
		}
	} else {
		if s := a.frameSmall(); s != nil {
			t := withA(a.th.Bg, 196)
			if !a.th.Dark() {
				t.A = 214
			}
			frost(a.im, rect, 0, s, t)
		} else {
			fill(a.im, rect, a.th.Bg)
		}
	}
	wordmark(a.im, left, 66, 50, a.th.Ink, a.th.Acc)
	if c := a.clock(); !c.IsZero() {
		textR(a.im, right-192, 88, a.timeText(c), 26, med, a.th.Ink)
		textR(a.im, right-192, 116, c.Format("Monday, 2 January"), 18, reg, a.th.Sub)
	}
	a.roundBtn(right-120, 92, 34, "close", withA(a.th.Ink, 26), a.th.Ink, a.home)
	light := "Brightness " + fmt.Sprint(a.lightSlider())
	if a.st.S.AutoBrightness {
		light = "Automatic brightness"
	}
	if a.st.S.Sleep {
		light = "Sleeps at " + a.minutesText(a.st.S.SleepAt)
		if a.st.S.SleepAction == "dim" {
			light = "Dims at " + a.minutesText(a.st.S.SleepAt)
		}
	}
	net := "Not connected"
	if s := a.netText(); s != "" {
		net = s
	}
	dated := 0
	for _, p := range a.lib.Photos {
		if !p.Taken.IsZero() {
			dated++
		}
	}
	mem := plural(dated, "dated photo")
	subs := []string{
		plural(len(a.photosOf(Source{Kind: "all"})), "photo"),
		a.lib.Title(a.st.S.Source) + ", " + paceText(a.st.S.Interval),
		mem,
		modeNames[slices.Index(modes, a.st.S.Mode)] + ", " + strings.ToLower(light[:1]) + light[1:],
		net, "Status, logs and power",
	}
	for i, n := range destNames {
		x, y := left+i%cols*374, top+i/cols*step
		r := image.Rect(x, y, x+356, y+206)
		round(a.im, r, 28, withA(a.th.Ink, 18))
		ring(a.im, r, 28, 1, withA(a.th.Ink, 18))
		icon(a.im, destIcons[i], x+52, y+58, 44, a.th.Acc)
		text(a.im, x+30, y+142, n, 28, med, a.th.Ink)
		text(a.im, x+30, y+174, fitText(subs[i], 18, reg, 300), 18, reg, a.th.Sub)
		a.tap(r, 28, func() { a.goTo(scGallery + screen(i)) })
	}
	x := a.pill(left, cy, "Resume slideshow", "play", kInk, func() { a.setPlaying(true); a.home() })
	x = a.pill(x+16, cy, "Quick settings", "sun", kSoft, func() { a.home(); a.openQuick() })
	_ = x
	if right == 800 {
		cy += 110
	}
	edge := a.pillR(edgeX, cy, "Power off", "power", kSoft, func() {
		a.confirm("Power off the frame?", "Wait for uploads to finish first. The slideshow and all connections will stop.", "Power off", func() { a.shutdown(false) })
	})
	a.pillR(edge-16, cy, "Screen off", "moon", kSoft, a.sleep)
}

func (t Theme) Dark() bool { return t.Bg.R < 128 }

func (a *App) drawCalibration() {
	c := a.cal
	fill(a.im, rect, darkTheme.Bg)
	if c == nil {
		return
	}
	title := "Touch the ring in each corner"
	body := "Use a fingertip and lift it at the centre."
	if c.fail {
		title, body = "Let's try that once more", "Those touches did not line up. Start again at the top left."
	}
	textC(a.im, 640, 372, title, 34, med, ivory)
	textC(a.im, 640, 412, body, 21, reg, darkTheme.Sub)
	textC(a.im, 640, 470, fmt.Sprintf("%d of 4", c.n+1), 20, med, darkTheme.Acc)
	textC(a.im, 640, 724, "Leaves by itself after 40 seconds without a touch.", 18, reg, darkTheme.Sub)
	for i, t := range calTargets {
		x, y := int(t[0]), int(t[1])
		switch {
		case i < c.n:
			disc(a.im, x, y, 24, withA(darkTheme.Acc, 60))
			icon(a.im, "check", x, y, 28, darkTheme.Acc)
		case i == c.n:
			ring(a.im, image.Rect(x-38, y-38, x+38, y+38), 38, 3, darkTheme.Acc)
			disc(a.im, x, y, 6, darkTheme.Acc)
		default:
			disc(a.im, x, y, 6, withA(ivory, 60))
		}
	}
}
