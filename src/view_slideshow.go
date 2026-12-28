package main

import (
	"fmt"
	"image"
	"slices"
	"strconv"
	"strings"
)

// ---- essentials ----

func (a *App) drawEssentials() {
	s := &a.st.S
	y := func(i int) int { return 230 + i*100 }
	for i := range 4 {
		a.line(pageL, pageR, y(i)+50)
	}
	hint := plural(len(a.pl.list), "photo")
	if a.fellBack {
		hint = "Nothing there right now, so all photos play"
	}
	a.row(y(0), "Playing", hint)
	x := a.pillR(pageR, y(0), fitText(a.lib.Title(s.Source), 20, med, 300), "gallery", kSoft, func() {
		n, src := a.sources()
		a.pick("What should play?", n, slices.Index(src, s.Source), func(i int) { a.playFrom(src[i], nil) })
	})
	a.pillR(x-12, y(0), "Choose albums", "album", kSoft, a.chooseAlbums)

	hint = "Photos of one shape, from any album"
	if a.noMatches() {
		hint = "No matches. Choose All to reset."
	} else if n := a.orientCounts().Unknown; n > 0 {
		hint = "Still reading " + plural(n, "photo")
	}
	a.row(y(1), "Show", hint)
	a.orientSegs(pageR, y(1), true)

	a.row(y(2), "Time per photo", "Changes every "+paceText(s.Interval))
	pace := []int{10, 30, 60, 300, 3600}
	x = a.pillR(pageR, y(2), "Set exactly", "clock", kSoft, a.editPace)
	a.segsR(x-12, y(2), []string{"10 s", "30 s", "1 min", "5 min", "1 hour"}, slices.Index(pace, s.Interval), func(i int) { a.setInterval(pace[i]) })

	a.row(y(3), "Order", map[string]string{"shuffle": "Every photo once before any repeats", "date": "Undated photos come last",
		"newest": "Undated photos come last", "album": "Album by album, by file name"}[s.Order])
	a.choice(pageR, y(3), []string{"Shuffle", "Oldest first", "Newest first", "By album"}, []string{"shuffle", "date", "newest", "album"}, &s.Order, a.restyle)

	a.row(y(4), "Fit", map[string]string{"fill": "Trims edges that do not fit. Nothing is stretched.", "black": "The whole photo, on black",
		"blur": "The whole photo, on a blur of itself"}[s.Backing])
	a.fitSegs(pageR, y(4), "")
}

// orientSegs is the playback filter, with the number of matches if asked.
func (a *App) orientSegs(x1, cy int, counts bool) {
	labels := []string{"All", "Landscape", "Portrait", "Square"}
	if counts {
		c := a.orientCounts()
		for i, n := range []int{c.All, c.Landscape, c.Portrait, c.Square} {
			labels[i] += " " + num(n)
		}
	}
	a.segsR(x1, cy, labels, slices.Index(orients, a.st.S.Orient), func(i int) { a.setOrient(orients[i]) })
}

func (a *App) fitSegs(x1, cy int, album string) {
	l := a.look(album)
	v := []string{"fill", "black", "blur"}
	a.segsR(x1, cy, []string{"Fill screen", "Fit", "Blurred background"}, slices.Index(v, l.Backing), func(i int) {
		l.Backing = v[i]
		a.setLook(album, l)
	})
}

// ---- exact values ----

// dialCol is one unit of an exact value; by gets the step to take.
type dialCol struct {
	name  string
	tens  bool
	value func() string
	by    func(int)
}

// dial sets a value unit by unit. Changes apply at once.
func (a *App) dial(title, help string, cols []dialCol, presets func(x1, cy int)) {
	a.push(modal{draw: func() {
		r := image.Rect(210, 70, 1070, 650)
		if presets != nil {
			r.Max.Y = 734
		}
		a.sheet(r, true)
		x0, x1 := r.Min.X+44, r.Max.X-44
		text(a.im, x0, 136, title, 28, med, a.th.Ink)
		a.softBtn(x1-28, 124, "close", a.pop)
		w := (x1 - x0 - 16*(len(cols)-1)) / len(cols)
		for i, c := range cols {
			x := x0 + i*(w+16)
			btn := func(y int, label string, d int) {
				a.pillIn(image.Rect(x, y, x+w, y+60), label, "", kSoft, func() { c.by(d) })
			}
			if c.tens {
				btn(176, "+10", 10)
				btn(464, "\u221210", -10)
			}
			btn(244, "+1", 1)
			btn(396, "\u22121", -1)
			textC(a.im, x+w/2, 354, c.value(), 42, med, a.th.Ink)
			textC(a.im, x+w/2, 380, c.name, 16, reg, a.th.Sub)
		}
		if presets != nil {
			presets(x1, 590)
		}
		text(a.im, x0, r.Max.Y-52, help, 18, reg, a.th.Sub)
		a.pillR(x1, r.Max.Y-58, "Done", "check", kInk, a.pop)
	}})
}

func (a *App) editPace() {
	col := func(name string, unit, wrap int) dialCol {
		return dialCol{name, unit < 3600, func() string { return strconv.Itoa(a.st.S.Interval / unit % wrap) },
			func(d int) { a.setInterval(a.st.S.Interval + d*unit) }}
	}
	quick := []int{15, 45, 120, 900, 1800, 6 * 3600, 86400}
	a.dial("Time per photo", "From 3 seconds to 7 days",
		[]dialCol{col("days", 86400, 8), col("hours", 3600, 24), col("minutes", 60, 60), col("seconds", 1, 60)}, func(x1, cy int) {
			a.segsR(x1, cy, []string{"15 s", "45 s", "2 min", "15 min", "30 min", "6 hours", "1 day"}, slices.Index(quick, a.st.S.Interval), func(i int) { a.setInterval(quick[i]) })
		})
}

// ---- layout ----

func (a *App) drawLayouts() {
	s := &a.st.S
	names := []string{"Single", "Smart pairs", "Collage"}
	hints := []string{"One photo at a time", "Portraits that belong together", "Up to three photos together"}
	for i, l := range layouts {
		x := pageL + i*368
		r := image.Rect(x, 196, x+352, 416)
		a.layoutTile(r, l)
		c := a.th.Sub
		if l == s.Layout {
			ring(a.im, r.Inset(-7), 25, 4, a.th.Acc)
			c = a.th.Ink
		}
		text(a.im, x+4, 452, names[i], 22, med, c)
		text(a.im, x+4, 478, hints[i], 17, reg, a.th.Sub)
		a.tap(image.Rect(x, 196, x+352, 490), 18, func() { s.Layout = l; a.restyle() })
	}
	a.line(pageL, pageR, 526)
	a.row(576, "Rounded corners on pairs", "Softens each photo beside the white divider")
	a.toggle(pageR, 576, s.Rounded, func() { s.Rounded = !s.Rounded; a.save() })
	a.line(pageL, pageR, 626)
	for i, l := range wrap("Smart pairs matches portraits by album, date and shape. A portrait without a match, and every landscape, is shown alone. Pairs and collages trim photos to fit their space.", 18, reg, 900) {
		text(a.im, pageL, 672+i*28, l, 18, reg, a.th.Sub)
	}
}

// layoutSample finds photos which would really share the screen.
func (a *App) layoutSample(kind string) Slide {
	src := a.st.S.Source
	k := strings.Join([]string{"sample", kind, src.Kind, src.Name}, "|")
	if s, ok := a.cache[k]; ok {
		return s
	}
	l := a.photosOf(src)
	if len(l) == 0 {
		l = a.photosOf(Source{Kind: "all"})
	}
	var tall, wide, s Slide
	for _, p := range l {
		switch p.shape() {
		case "portrait":
			tall = append(tall, p)
		case "landscape":
			wide = append(wide, p)
		}
	}
	switch kind {
	case "pair":
		p := newPlayer(1)
		p.order, p.avoid, p.deck = "shuffle", a.st.S.AvoidSimilar, slices.Clone(tall)
		for _, first := range tall[:min(len(tall), 40)] {
			if mate := p.smartMate(first); mate != nil {
				s = Slide{first, mate}
				break
			}
		}
	case "mosaic":
		if s = wide; len(wide) < 3 {
			s = tall
		}
		s = s[:min(len(s), 3)]
	}
	a.cache[k] = s
	return s
}

// layoutTile is the screen in small, using the measures of compose.
func (a *App) layoutTile(r image.Rectangle, kind string) {
	if kind == "single" {
		p := a.current()
		if p == nil {
			a.tile(r, 18, nil)
			return
		}
		a.lookTile(r, p, a.look(p.Album))
		return
	}
	s := a.layoutSample(kind)
	split := pairSplit(s)
	slots, back := []image.Rectangle{image.Rect(0, 0, split, 800), image.Rect(split+8, 0, 1280, 800)}, C{255, 255, 255, 255}
	if kind == "mosaic" {
		slots, back = []image.Rectangle{image.Rect(0, 0, 804, 800), image.Rect(812, 0, 1280, 396), image.Rect(812, 404, 1280, 800)}, C{0, 0, 0, 255}
		if len(s) > 0 && s[0].portrait() {
			slots = []image.Rectangle{image.Rect(0, 0, 421, 800), image.Rect(429, 0, 851, 800), image.Rect(859, 0, 1280, 800)}
		}
	}
	if len(s) < len(slots) {
		a.tile(r, 18, nil)
		textC(a.im, (r.Min.X+r.Max.X)/2, r.Max.Y-36, "No matching photos here yet", 16, reg, a.th.Sub)
		return
	}
	w, h := r.Dx(), r.Dy()
	t := image.NewRGBA(image.Rect(0, 0, w, h))
	fill(t, t.Rect, back)
	for i, v := range slots {
		v = image.Rect(v.Min.X*w/1280, v.Min.Y*h/800, v.Max.X*w/1280, v.Max.Y*h/800)
		if im := a.thumb(s[i]); im != nil {
			cover(t, v, 0, im)
		} else {
			fill(t, v, a.th.Surf)
		}
		if kind == "pair" && a.st.S.Rounded {
			pairCorners(t, v, 20*w/1280)
		}
	}
	roundCopy(a.im, r, 18, t, image.Point{})
	ring(a.im, r, 18, 1, withA(a.th.Ink, 34))
}

// ---- transitions ----

func (a *App) drawTransitions() {
	s := &a.st.S
	for i, t := range []struct{ kind, name, hint string }{
		{"fade", "Soft dissolve", "One photo melts into the next"}, {"slide", "Slide", "The next photo moves in"}, {"wipe", "Soft wipe", "A wide, soft edge passes over"},
		{"black", "Fade through black", "A calm pause in between"}, {"cut", "Cut", "Changes at once"}, {"shuffle", "Shuffle", "A different one each time"},
	} {
		x, y := pageL+i%3*368, 190+i/3*176
		r := image.Rect(x, y, x+352, y+160)
		round(a.im, r, 24, a.th.Surf)
		if t.kind == s.Transition {
			ring(a.im, r, 24, 4, a.th.Acc)
			icon(a.im, "check", x+314, y+40, 26, a.th.Acc)
		}
		text(a.im, x+26, y+46, t.name, 23, med, a.th.Ink)
		text(a.im, x+26, y+73, t.hint, 17, reg, a.th.Sub)
		a.tap(r, 24, func() { s.Transition = t.kind; a.save() })
		a.pill(x+22, y+116, "Try it", "play", kSoft, func() { a.tryTransition(t.kind) })
	}
	a.row(590, "Speed", "At most half the time per photo")
	speed := []int{400, 900, 2000}
	set := func(ms int) { s.TransitionMS = clampi(ms, 200, 5000); a.save() }
	a.stepper(pageR, 590, 240, fmt.Sprintf("%.1f s", float64(s.TransitionMS)/1000), func(d int) { set(s.TransitionMS + d*100) })
	a.segsR(pageR-252, 590, []string{"Quick", "Gentle", "Slow"}, slices.Index(speed, s.TransitionMS), func(i int) { set(speed[i]) })
	a.line(pageL, pageR, 642)
	a.row(694, "Slow zoom", "Each photo settles gently after it appears")
	a.toggle(pageR, 694, s.Zoom, func() { s.Zoom = !s.Zoom; a.kbAt = a.now(); a.save() })
}

// ---- framing ----

// drawLook edits the general framing, or with a name that of one album. It
// keeps the page's columns, also inside the album sheet.
func (a *App) drawLook(album string) {
	l := a.look(album)
	photos := a.photosOf(Source{Kind: "all"})
	if album != "" {
		photos = a.photosOf(Source{Kind: "album", Name: album})
	}
	for i, shape := range []string{"landscape", "portrait"} {
		r := image.Rect(pageL+i*420, 190, pageL+i*420+400, 440)
		label := strings.ToUpper(shape[:1]) + shape[1:]
		at := slices.IndexFunc(photos, func(p *Photo) bool { return p.shape() == shape })
		if at < 0 {
			a.tile(r, 18, nil)
			text(a.im, r.Min.X+4, 466, "No "+shape+" photos here", 17, reg, a.th.Sub)
			continue
		}
		text(a.im, r.Min.X+4, 466, label, 17, reg, a.th.Sub)
		p := photos[at]
		if cur := a.current(); cur != nil && cur.shape() == shape && slices.Contains(photos, cur) {
			p = cur
		}
		a.lookTile(r, p, l)
		if lookBacking(p, l) != "fill" {
			continue
		}
		cx := clampi(r.Min.X+l.CropX*r.Dx()/100, r.Min.X+22, r.Max.X-22)
		cy := clampi(r.Min.Y+l.CropY*r.Dy()/100, r.Min.Y+22, r.Max.Y-22)
		disc(a.im, cx, cy, 14, C{0, 0, 0, 90})
		ring(a.im, image.Rect(cx-14, cy-14, cx+14, cy+14), 14, 3, ivory)
		a.hits = append(a.hits, hit{r: r, drag: func(x, y float64, end bool) {
			l.CropX = clampi(int((x-float64(r.Min.X))*100/float64(r.Dx())), 0, 100)
			l.CropY = clampi(int((y-float64(r.Min.Y))*100/float64(r.Dy())), 0, 100)
			if end {
				a.setLook(album, l)
			} else if album == "" {
				a.st.S.Look = l
			} else {
				a.st.U.Looks[album] = l
			}
		}})
	}
	for i, s := range wrap("Fill screen trims the edges that do not fit. Touch a picture to choose the part to keep.", 17, reg, pageR-1004) {
		text(a.im, 1004, 206+i*24, s, 17, reg, a.th.Sub)
	}
	a.pillIn(image.Rect(1004, 340, pageR, 400), "Center", "restart", kSoft, func() {
		l.CropX, l.CropY, l.CropZoom = defaultLook.CropX, defaultLook.CropY, defaultLook.CropZoom
		a.setLook(album, l)
	})

	a.row(526, "Fit", "")
	a.fitSegs(pageR, 526, album)
	a.line(pageL, pageR, 570)
	a.row(614, "Single portraits", "Upright photos can be treated differently")
	v := []string{"same", "fill", "black", "blur"}
	a.segsR(pageR, 614, []string{"Same", "Fill screen", "Fit", "Blurred background"}, slices.Index(v, l.Portrait), func(i int) {
		l.Portrait = v[i]
		a.setLook(album, l)
	})
	a.line(pageL, pageR, 658)
	a.row(702, "Closer crop", "Enlarges photos that fill the screen")
	a.stepper(pageR, 702, 240, strconv.Itoa(l.CropZoom)+" %", func(d int) {
		l.CropZoom += d * 5
		a.setLook(album, l)
	})
}

// lookBacking is what a single photo gets, as in req.
func lookBacking(p *Photo, l Look) string {
	if p.portrait() && l.Portrait != "same" {
		return l.Portrait
	}
	return l.Backing
}

// lookTile shows a photo as the screen would, from its miniature.
func (a *App) lookTile(r image.Rectangle, p *Photo, l Look) {
	im := a.thumb(p)
	if im == nil {
		a.tile(r, 18, nil)
		return
	}
	w, h := r.Dx(), r.Dy()
	t := image.NewRGBA(image.Rect(0, 0, w, h))
	fill(t, t.Rect, C{0, 0, 0, 255})
	sw, sh := float64(im.Rect.Dx()), float64(im.Rect.Dy())
	kx, ky := sw/float64(w), sh/float64(h)
	backing := lookBacking(p, l)
	if backing == "fill" {
		k := min(kx, ky) * 100 / float64(l.CropZoom)
		blit(t, t.Rect, im, (sw-k*float64(w))*float64(l.CropX)/100, (sh-k*float64(h))*float64(l.CropY)/100, k, k)
	} else {
		if backing == "blur" {
			soft := shrinkBlur(im, max(1, im.Rect.Dx()/8), max(1, im.Rect.Dy()/8), 3)
			fill(soft, soft.Rect, C{12, 11, 10, 120})
			cover(t, t.Rect, 0, soft)
		}
		k := max(kx, ky)
		at := image.Rect(0, 0, int(sw/k+.5), int(sh/k+.5))
		blit(t, at.Add(image.Pt((w-at.Dx())/2, (h-at.Dy())/2)), im, 0, 0, k, k)
	}
	roundCopy(a.im, r, 18, t, image.Point{})
	ring(a.im, r, 18, 1, withA(a.th.Ink, 34))
}

func (a *App) pickLook() {
	var names, keys []string
	for _, g := range a.lib.albums() {
		n := a.lib.Title(Source{Kind: "album", Name: g.Key})
		if _, own := a.st.U.Looks[g.Key]; own {
			n = fitText(n, 23, reg, 290) + "  ·  own framing"
		}
		names, keys = append(names, n), append(keys, g.Key)
	}
	if len(names) == 0 {
		a.say("Every folder inside Photos becomes an album", "", nil)
		return
	}
	a.pick("Framing for one album", names, -1, func(i int) { a.editLook(keys[i]) })
}

func (a *App) editLook(album string) {
	a.push(modal{draw: func() {
		a.sheet(image.Rect(120, 20, 1272, 780), true)
		text(a.im, pageL, 78, fitText(a.lib.Title(Source{Kind: "album", Name: album}), 28, med, 980), 28, med, a.th.Ink)
		a.softBtn(pageR-30, 70, "close", a.pop)
		_, own := a.st.U.Looks[album]
		hint := "Follows the general framing until you change something"
		if own {
			hint = "Only for this album"
		}
		a.row(138, "Own framing", hint)
		a.toggle(pageR, 138, own, func() {
			if own {
				a.clearLook(album)
			} else {
				a.setLook(album, a.look(album))
			}
		})
		a.drawLook(album)
	}})
}

// ---- advanced ----

func (a *App) drawAdvanced() {
	s := &a.st.S
	a.row(230, "Repeat", map[string]string{"all": "Starts a new round after the last photo", "one": "Holds the photo on screen", "off": "Stops after one round"}[s.Repeat])
	a.choice(pageR, 230, []string{"All photos", "This photo", "Off"}, repeats, &s.Repeat, a.restyle)
	for i, t := range []struct {
		name, hint string
		v          *bool
		done       func()
	}{
		{"Resume", "Continues near the last photo after a restart", &s.Resume, a.save},
		{"Skip look-alikes", "Keeps similar shots apart", &s.AvoidSimilar, a.restyle},
		{"Captions with Ambient clock", "Photo date and place, when known", &s.Captions, a.save},
	} {
		y := 330 + i*100
		a.line(pageL, pageR, y-50)
		a.row(y, t.name, t.hint)
		a.toggle(pageR, y, *t.v, func() { *t.v = !*t.v; t.done() })
	}
}
