package main

import (
	"fmt"
	"image"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

const pageL, pageR = 152, 1240

// drawPage paints the navigation rail and the current destination.
func (a *App) drawPage() {
	fill(a.im, rect, a.th.Bg)
	w := wordmarkW(19)
	wordmark(a.im, 60-w/2, 38, 19, a.th.Ink, a.th.Acc)
	a.tap(image.Rect(8, 14, 112, 82), 20, func() { a.goTo(scMenu) })
	for i, n := range destNames {
		s := scGallery + screen(i)
		r := image.Rect(8, 94+i*92, 112, 94+i*92+86)
		ic, tc := a.th.Sub, a.th.Sub
		if s == a.screen {
			round(a.im, r, 22, a.th.Surf)
			ic, tc = a.th.Acc, a.th.Ink
		}
		icon(a.im, destIcons[i], 60, r.Min.Y+34, 32, ic)
		textC(a.im, 60, r.Min.Y+70, n, 14, med, tc)
		a.tap(r, 22, func() { a.goTo(s) })
	}
	a.roundBtn(60, 722, 34, "close", a.th.Ink, a.th.Bg, a.home)
	fill(a.im, image.Rect(120, 0, 121, 800), a.th.Line)
	if len(a.detail) > 0 && (a.screen == scGallery || a.screen == scMemories) {
		a.drawDetail()
		return
	}
	switch a.screen {
	case scGallery:
		a.drawGallery()
	case scSlideshow:
		a.drawSlideshow()
	case scMemories:
		a.drawMemories()
	case scDisplay:
		a.drawDisplay()
	case scConnect:
		a.drawConnections()
	case scSystem:
		a.drawSystem()
	}
}

func (a *App) title(s, sub string) {
	x := text(a.im, pageL, 78, s, 40, med, a.th.Ink)
	if sub != "" {
		text(a.im, x+20, 78, fitText(sub, 19, reg, max(60, 900-x)), 19, reg, a.th.Sub)
	}
}

func (a *App) tabs(labels ...string) int {
	t := &a.tab[a.screen]
	*t = clampi(*t, 0, len(labels)-1)
	a.segs(pageL, 138, labels, *t, func(i int) {
		a.tab[a.screen] = i
		a.fade(150)
	})
	return *t
}

// ---- grids ----

func (a *App) grid(key string, l []*Photo, src Source) {
	const cols, rows, w, h, gap = 4, 3, 263, 168, 12
	p := a.pager(key, (len(l)+cols*rows-1)/(cols*rows))
	for i := 0; i < cols*rows && p*cols*rows+i < len(l); i++ {
		q := l[p*cols*rows+i]
		x, y := pageL+i%cols*(w+gap), 184+i/cols*(h+gap)
		r := image.Rect(x, y, x+w, y+h)
		a.tile(r, 16, q)
		if a.slide != nil && slices.Contains(a.slide, q) {
			ring(a.im, r, 16, 4, a.th.Acc)
		}
		if a.st.U.Favorites[q.Rel] {
			disc(a.im, r.Max.X-26, r.Max.Y-26, 17, C{0, 0, 0, 120})
			icon(a.im, "heartfill", r.Max.X-26, r.Max.Y-26, 20, ivory)
		}
		more := func() { a.photoSheet(q, src) }
		tap := func() { a.playFrom(src, q) }
		if src.Kind == "hidden" {
			tap = more
		}
		a.hits = append(a.hits, hit{r: r, rad: 16, tap: tap, long: more})
	}
}

type card struct {
	title, sub, icon string
	p                *Photo
	act              func()
}

func (a *App) cards(key string, l []card) {
	const cols, rows, w, h, gap = 4, 2, 263, 188, 12
	p := a.pager(key, (len(l)+cols*rows-1)/(cols*rows))
	for i := 0; i < cols*rows && p*cols*rows+i < len(l); i++ {
		c := l[p*cols*rows+i]
		x, y := pageL+i%cols*(w+gap), 184+i/cols*270
		r := image.Rect(x, y, x+w, y+h)
		if c.p == nil && c.icon != "" {
			round(a.im, r, 18, a.th.Surf)
			icon(a.im, c.icon, x+w/2, y+h/2, 52, a.th.Acc)
		} else {
			a.tile(r, 18, c.p)
		}
		text(a.im, x+4, y+h+30, fitText(c.title, 21, med, w-8), 21, med, a.th.Ink)
		text(a.im, x+4, y+h+55, fitText(c.sub, 16, reg, w-8), 16, reg, a.th.Sub)
		a.tap(image.Rect(x, y, x+w, y+h+66), 18, c.act)
	}
}

func groupCards(g []Group, title func(string) string, act func(string)) []card {
	var out []card
	for _, v := range g {
		out = append(out, card{title: title(v.Key), sub: plural(len(v.Photos), "photo"), p: v.Photos[0], act: func() { act(v.Key) }})
	}
	return out
}

// ---- gallery ----

func (a *App) drawGallery() {
	all := a.photosOf(Source{Kind: "all"})
	sub := plural(len(all), "photo")
	if a.scanning && !a.scanned {
		sub = "Looking for photos"
	}
	a.title("Gallery", sub)
	switch a.tabs("Photos", "Albums", "Favorites", "Hidden") {
	case 0:
		if len(all) == 0 {
			a.empty("gallery", "No photos yet", "Add pictures to the Photos folder on the microSD card. Luma finds them by itself.")
			return
		}
		a.grid("all", all, Source{Kind: "all"})
	case 1:
		g := a.lib.albums()
		if len(g) == 0 {
			a.empty("album", "No albums yet", "Every folder inside Photos becomes an album.")
			return
		}
		a.pillR(pageR, 66, "Choose albums to play", "play", kInk, a.chooseAlbums)
		a.cards("albums", groupCards(g, func(k string) string { return a.lib.Title(Source{Kind: "album", Name: k}) },
			func(k string) { a.open(Source{Kind: "album", Name: k}) }))
	case 2:
		s := Source{Kind: "favorites"}
		l := a.photosOf(s)
		if len(l) == 0 {
			a.empty("heart", "Nothing favorited yet", "Double tap a photo in the slideshow, or tap the heart.")
			return
		}
		a.pillR(pageR, 66, "Play", "play", kInk, func() { a.playFrom(s, nil) })
		a.grid("fav", l, s)
	case 3:
		s := Source{Kind: "hidden"}
		l := a.photosOf(s)
		if len(l) == 0 {
			a.empty("hide", "No hidden photos", "Hidden photos stay on the frame but leave the slideshow. You can bring them back from here.")
			return
		}
		a.grid("hidden", l, s)
	}
}

func (a *App) drawDetail() {
	s := a.detail[len(a.detail)-1]
	back := func() {
		if n := len(a.detail); n > 0 {
			a.detail = a.detail[:n-1]
		}
		a.fade(150)
	}
	a.roundBtn(182, 74, 32, "back", withA(a.th.Ink, 24), a.th.Ink, back)
	l := a.photosOf(s)
	x := pageR
	if len(l) > 0 {
		x = a.pillR(x, 74, "Play", "play", kInk, func() { a.playFrom(s, nil) }) - 12
	}
	var who Person
	if s.Kind == "person" {
		w, ok := a.lib.person(s.Name)
		if !ok {
			back()
			return
		}
		who = w
		x = a.pillR(x, 74, "Edit", "person", kSoft, func() { a.editPerson(who) }) - 12
	}
	if s.Kind == "album" {
		x = a.pillR(x, 74, "Framing", "mat", kSoft, func() { a.editLook(s.Name) }) - 12
	}
	if s.Kind == "collection" {
		x = a.pillR(x, 74, "Delete", "", kSoft, func() {
			a.confirm("Delete this collection?", "Only the collection goes away. Its photos stay on the frame.", "Delete", func() {
				a.st.U.Collections = slices.DeleteFunc(a.st.U.Collections, func(c Collection) bool { return c.Name == s.Name })
				back()
				a.relist()
				a.save()
			})
		}) - 12
	}
	text(a.im, 236, 76, fitText(a.lib.Title(s), 34, med, x-250), 34, med, a.th.Ink)
	sub := plural(len(l), "photo")
	if who.ID != 0 {
		sub = "Born " + who.born().Format("2 January 2006") + "   ·   " + sub
	}
	text(a.im, 236, 108, sub, 18, reg, a.th.Sub)
	key := s.Kind + ":" + s.Name
	if len(l) == 0 {
		body := "Hold a photo in the gallery to add it to a collection."
		if s.Kind == "person" || s.Kind == "age" {
			body = "Photos need a date taken, on or after the birthday, to appear by age."
		}
		a.empty("gallery", "No photos here", body)
		return
	}
	if s.Kind == "person" {
		g := groups(l, func(p *Photo) string { return strconv.Itoa(ageOn(who.born(), p.Taken)) })
		a.cards(key, groupCards(g, func(k string) string {
			if k == "0" {
				return "First year"
			}
			return "Age " + k
		}, func(k string) { a.open(Source{Kind: "age", Name: s.Name + ":" + k}) }))
		return
	}
	a.grid(key, l, s)
}

func (a *App) photoSheet(p *Photo, src Source) {
	a.push(modal{swipe: "down", draw: func() {
		r := image.Rect(250, 170, 1030, 630)
		a.sheet(r, true)
		a.tile(image.Rect(r.Min.X+32, r.Min.Y+32, r.Min.X+392, r.Min.Y+272), 20, p)
		ty, size, w, c := r.Min.Y+322, 24, med, a.th.Ink
		for _, t := range []string{dateText(p), p.Place, a.lib.Title(Source{Kind: "album", Name: p.Album}), filepath.Base(p.Rel)} {
			if t != "" { // what is not known leaves no gap
				text(a.im, r.Min.X+36, ty, fitText(t, size, w, 350), size, w, c)
				ty, size, w, c = ty+33, 19, reg, a.th.Sub
			}
		}
		a.softBtn(r.Max.X-58, r.Min.Y+58, "close", a.pop)
		x0, x1, y := r.Min.X+428, r.Max.X-32, r.Min.Y+112
		btn := func(label, ic string, kind int, f func()) {
			a.pillIn(image.Rect(x0, y, x1, y+64), label, ic, kind, f)
			y += 78
		}
		hidden := a.st.U.Hidden[p.Rel]
		if hidden {
			btn("Bring back", "eye", kInk, func() { a.pop(); a.unhide(p); a.say("Back in the slideshow", "", nil) })
			return
		}
		btn("Show full screen", "play", kInk, func() { a.playFrom(src, p) })
		if a.st.U.Favorites[p.Rel] {
			btn("Favorited", "heartfill", kSoft, func() { a.toggleFavorite(p) })
		} else {
			btn("Favorite", "heart", kSoft, func() { a.toggleFavorite(p) })
		}
		if src.Kind == "collection" {
			btn("Take out", "minus", kSoft, func() {
				a.pop()
				for i := range a.st.U.Collections {
					if c := &a.st.U.Collections[i]; c.Name == src.Name {
						c.Photos = slices.DeleteFunc(slices.Clone(c.Photos), func(r string) bool { return r == p.Rel })
					}
				}
				a.relist()
				a.save()
			})
		} else {
			btn("Add to collection", "plus", kSoft, func() { a.collect(p) })
		}
		btn("Hide", "hide", kSoft, func() { a.pop(); a.hide(p) })
	}})
}

// ---- slideshow ----

func (a *App) sources() ([]string, []Source) {
	n, s := []string{"All photos", "Favorites"}, []Source{{Kind: "all"}, {Kind: "favorites"}}
	if !a.clock().IsZero() {
		n, s = append(n, "On this day"), append(s, Source{Kind: "today"})
	}
	for _, c := range a.st.U.Collections {
		n, s = append(n, c.Name), append(s, Source{Kind: "collection", Name: c.Name})
	}
	for _, g := range a.lib.albums() {
		v := Source{Kind: "album", Name: g.Key}
		n, s = append(n, a.lib.Title(v)), append(s, v)
	}
	return n, s
}

func (a *App) drawSlideshow() {
	s, note := &a.st.S, ""
	if s.Mode != "pure" && s.Mode != "clock" {
		note = modeNames[slices.Index(modes, s.Mode)] + " arranges photos in its own way"
	}
	a.title("Slideshow", note)
	switch a.tabs("Essentials", "Layout", "Transitions", "Framing", "Advanced") {
	case 0:
		a.drawEssentials()
	case 1:
		a.drawLayouts()
	case 2:
		a.drawTransitions()
	case 3:
		a.drawLook("")
		a.pillIn(image.Rect(1004, 412, pageR, 472), "One album", "album", kSoft, a.pickLook)
	case 4:
		a.drawAdvanced()
	}
}

// ---- memories ----

func (a *App) drawMemories() {
	a.title("Memories", "")
	c := a.clock()
	years := a.lib.periods("2006")
	tab := a.tabs("On this day", "Timeline", "Highlights", "Family", "Collections")
	if tab < 3 && len(years) == 0 {
		a.empty("calendar", "No dated photos yet", "Memories use the date taken stored in each photo. None of the "+plural(len(a.lib.Photos), "photo")+" here has one.")
		return
	}
	switch tab {
	case 0:
		if c.IsZero() {
			a.empty("clock", "Today's date is not set", "Once the frame knows the date, photos from this day in other years appear here.")
			return
		}
		s := Source{Kind: "today"}
		l := a.photosOf(s)
		if len(l) == 0 {
			s.Kind = "week"
			l = a.photosOf(s)
		}
		if len(l) == 0 {
			a.empty("memories", "Nothing from "+c.Format("2 January"), "No photos were taken around this day in other years. Try the timeline.")
			return
		}
		head := c.Format("2 January")
		if s.Kind == "week" {
			head = "Around " + head
		}
		textR(a.im, 1080, 75, head, 22, reg, a.th.Sub)
		a.pillR(pageR, 66, "Play", "play", kInk, func() { a.playFrom(s, nil) })
		g := groups(l, func(p *Photo) string { return p.Taken.Format("2006") })
		if len(g) == 1 {
			a.grid("today", l, s)
			return
		}
		cs := groupCards(g, func(k string) string {
			y, _ := strconv.Atoi(k)
			return plural(c.Year()-y, "year") + " ago"
		}, func(string) {})
		for i := range cs {
			p := g[i].Photos[0]
			cs[i].sub = dateText(p) + ", " + cs[i].sub
			cs[i].act = func() { a.playFrom(s, p) }
		}
		a.cards("today", cs)
	case 1:
		a.cards("months", groupCards(a.lib.periods("2006-01"), func(k string) string { return a.lib.Title(Source{Kind: "month", Name: k}) },
			func(k string) { a.open(Source{Kind: "month", Name: k}) }))
	case 2:
		var cs []card
		add := func(g []Group, least int) {
			for _, v := range g {
				if len(v.Photos) < least {
					continue
				}
				s := Source{Kind: "best", Name: v.Key}
				p := v.Photos[len(v.Photos)/2]
				for _, q := range v.Photos {
					if a.st.U.Favorites[q.Rel] {
						p = q
						break
					}
				}
				cs = append(cs, card{title: strings.TrimPrefix(a.lib.Title(s), "Best of "), sub: "Chosen from " + plural(len(v.Photos), "photo"), p: p, act: func() { a.open(s) }})
			}
		}
		add(years, 4)
		add(a.lib.periods("2006-01"), 4)
		if len(cs) == 0 {
			a.empty("spark", "A few more photos first", "Highlights appear for any month or year with four or more dated photos.")
			return
		}
		a.cards("best", cs)
	case 3:
		if len(a.st.U.People) == 0 {
			a.empty("person", "Watch them grow up", "Add a name and birthday. Photos are then arranged by age, using the date each was taken.")
			w := pillW("Add a person", "plus")
			a.pill(696-w/2, 578, "Add a person", "plus", kInk, func() { a.editPerson(Person{}) })
			return
		}
		a.toggle(1010, 66, a.st.S.Ages, func() { a.st.S.Ages = !a.st.S.Ages; a.save() })
		textR(a.im, 926, 73, "Show ages on photos", 19, reg, a.th.Sub)
		a.pillR(pageR, 66, "Add", "plus", kInk, func() { a.editPerson(Person{}) })
		var cs []card
		for _, w := range a.st.U.People {
			s := Source{Kind: "person", Name: strconv.Itoa(w.ID)}
			l := a.photosOf(s)
			v := card{title: w.Name, sub: "Born " + w.born().Format("2 January 2006"), icon: "person", act: func() { a.open(s) }}
			if len(l) > 0 {
				v.p = l[len(l)-1]
			}
			cs = append(cs, v)
		}
		a.cards("people", cs)
	case 4:
		if len(a.st.U.Collections) == 0 {
			a.empty("album", "Make a collection", "Hold any photo in the gallery and choose Add to collection.")
			return
		}
		var cs []card
		for _, v := range a.st.U.Collections {
			s := Source{Kind: "collection", Name: v.Name}
			l := a.photosOf(s)
			k := card{title: v.Name, sub: plural(len(l), "photo"), icon: "album", act: func() { a.open(s) }}
			if len(l) > 0 {
				k.p = l[0]
			}
			cs = append(cs, k)
		}
		a.cards("collections", cs)
	}
}

func (a *App) editPerson(p Person) {
	b := p.born()
	if p.Birth == "" {
		b = time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	y, m, d := b.Year(), int(b.Month()), b.Day()
	last := 2100
	if c := a.clock(); !c.IsZero() {
		last = c.Year()
	}
	show := func() {
		a.push(modal{draw: func() {
			r := image.Rect(260, 90, 1020, 710)
			a.sheet(r, false)
			x0, x1 := r.Min.X+44, r.Max.X-44
			head := "Add a person"
			if p.ID != 0 {
				head = "Edit profile"
			}
			text(a.im, x0, r.Min.Y+70, head, 30, med, a.th.Ink)
			a.softBtn(x1-28, r.Min.Y+60, "close", a.pop)
			name := p.Name
			if name == "" {
				name = "Enter a name"
			}
			text(a.im, x0, 236, "Name", 20, reg, a.th.Sub)
			a.pillIn(image.Rect(x0+140, 198, x1, 262), name, "", kSoft, func() {
				a.keyboard("What is their name?", p.Name, func(s string) { p.Name = s })
			})
			text(a.im, x0, 326, "Birthday", 20, reg, a.th.Sub)
			fix := func() { d = clampi(d, 1, time.Date(y, time.Month(m)+1, 0, 0, 0, 0, 0, time.UTC).Day()) }
			a.stepper(x1, 319, 532, time.Month(m).String(), func(n int) { m = (m-1+n+12)%12 + 1; fix() })
			a.stepper(x0+140+258, 395, 258, strconv.Itoa(d), func(n int) {
				k := time.Date(y, time.Month(m)+1, 0, 0, 0, 0, 0, time.UTC).Day()
				d = (d-1+n+k)%k + 1
			})
			a.stepper(x1, 395, 258, strconv.Itoa(y), func(n int) { y = clampi(y+n, 1900, last); fix() })
			text(a.im, x0, 486, "Photos from", 20, reg, a.th.Sub)
			src := "All albums"
			if p.Album != "" {
				src = a.lib.Title(Source{Kind: "album", Name: p.Album})
			}
			a.pillIn(image.Rect(x0+140, 448, x1, 512), src, "album", kSoft, func() {
				n, v := []string{"All albums"}, []string{""}
				for _, g := range a.lib.albums() {
					n, v = append(n, a.lib.Title(Source{Kind: "album", Name: g.Key})), append(v, g.Key)
				}
				a.pick("Whose album?", n, slices.Index(v, p.Album), func(i int) { p.Album = v[i] })
			})
			text(a.im, x0+140, 544, "Choose an album to keep ages to their own photos.", 17, reg, a.th.Sub)
			if p.ID != 0 {
				a.pill(x0, 640, "Remove", "", kSoft, func() {
					a.confirm("Remove this profile?", "No photos are removed.", "Remove", func() {
						a.st.U.People = slices.DeleteFunc(a.st.U.People, func(q Person) bool { return q.ID == p.ID })
						a.modals, a.detail = nil, nil
						a.relist()
						a.save()
					})
				})
			}
			a.pillR(x1, 640, "Save", "check", kInk, func() {
				if p.Name == "" {
					a.say("Enter a name first", "", nil)
					return
				}
				p.Birth = fmt.Sprintf("%04d-%02d-%02d", y, m, d)
				if p.ID == 0 {
					for _, q := range a.st.U.People {
						p.ID = max(p.ID, q.ID)
					}
					p.ID++
					a.st.U.People = append(a.st.U.People, p)
				} else {
					for i := range a.st.U.People {
						if a.st.U.People[i].ID == p.ID {
							a.st.U.People[i] = p
						}
					}
				}
				a.pop()
				a.relist()
				a.save()
			})
		}})
	}
	show()
}

// ---- display ----

func (a *App) drawDisplay() {
	a.title("Display", "")
	s := &a.st.S
	noClock := a.clock().IsZero()
	switch a.tabs("Style", "Light", "Schedule", "Setup", "Photo overlay", "Weather") {
	case 0:
		p := a.current()
		for i, m := range modes {
			x, y := pageL+i%3*368, 184+i/3*296
			r := image.Rect(x, y, x+352, y+220)
			a.vignette(r, m, p)
			if m == s.Mode {
				ring(a.im, r.Inset(-7), 25, 4, a.th.Acc)
			}
			c := a.th.Sub
			if m == s.Mode {
				c = a.th.Ink
			}
			text(a.im, x+4, y+254, modeNames[i], 21, med, c)
			if noClock && (m == "clock" || m == "night" || m == "calendar") {
				textR(a.im, x+348, y+254, "Needs the time", 16, reg, a.th.Sub)
			}
			a.tap(image.Rect(x, y, x+352, y+272), 18, func() { s.Mode = m; a.restyle() })
		}
	case 1:
		hint := "Follows room light while awake"
		if s.AutoBrightness && !a.still && a.light.level == 0 && a.fixedLight(a.now()) < 0 {
			hint = "Sensor unavailable · Using manual brightness"
		}
		a.row(211, "Automatic brightness", hint)
		a.toggle(pageR, 211, s.AutoBrightness, func() { s.AutoBrightness = !s.AutoBrightness; a.save() })
		text(a.im, pageL, 282, "Brightness", 23, reg, a.th.Ink)
		if s.AutoBrightness {
			textR(a.im, pageR, 282, "Slide to switch to manual", 18, reg, a.th.Sub)
		}
		a.levelBar(image.Rect(pageL, 298, pageR, 362), "sun", a.lightSlider(), a.setBrightness)
		text(a.im, pageL, 409, "Nightstand brightness", 23, reg, a.th.Ink)
		a.levelBar(image.Rect(pageL, 425, pageR, 489), "moon", s.Night, func(v int, end bool) {
			s.Night = v
			if end {
				a.save()
			}
		})
		a.row(546, "Appearance", "Automatic is light from 7 to 19, dark otherwise")
		a.choice(pageR, 546, []string{"Automatic", "Dark", "Light"}, themes, &s.Theme, a.save)
		a.line(pageL, pageR, 588)
		a.row(632, "Accent color", "")
		a.choice(pageR, 632, []string{"Warm", "From the photo"}, accents, &s.Accent, a.save)
		a.line(pageL, pageR, 674)
		a.row(718, "Screen off", "Touch anywhere to wake")
		a.pillR(pageR, 718, "Turn off now", "moon", kSoft, a.sleep)
	case 2:
		a.drawSchedule()
	case 4:
		a.drawOverlay()
	case 5:
		a.drawWeather()
	case 3:
		flip := &s.Flip
		axis := "landscape"
		if s.Turn&1 != 0 {
			flip = &s.PortraitFlip
			axis = "portrait"
		}
		a.row(216, "Turn the picture around", "Rotate "+axis+" by 180°")
		a.toggle(pageR, 216, *flip, func() { *flip = !*flip; a.save() })
		a.line(pageL, pageR, 262)
		a.row(308, "Touch alignment", "Or hold a finger anywhere for six seconds")
		a.pillR(pageR, 308, "Calibrate", "touch", kInk, a.startCalibration)
		a.line(pageL, pageR, 354)
		a.row(400, "Touch direction", "Only if touches land in the wrong place")
		x := a.pillR(pageR, 400, "Swap axes", "", kSoft, func() { a.tryCalib(s.Cal.swapped()) })
		x = a.pillR(x-12, 400, "Mirror up-down", "", kSoft, func() { a.tryCalib(s.Cal.invertY()) })
		a.pillR(x-12, 400, "Mirror sideways", "", kSoft, func() { a.tryCalib(s.Cal.invertX()) })
		a.line(pageL, pageR, 446)
		a.row(492, "24-hour clock", "")
		a.toggle(pageR, 492, s.Clock24, func() { s.Clock24 = !s.Clock24; a.save() })
		a.line(pageL, pageR, 538)
		zone := "Automatic"
		if z := s.Zone; z != 0 {
			sign := "+"
			if z < 0 {
				sign, z = "-", -z
			}
			zone = fmt.Sprintf("UTC %s%d:%02d", sign, z/60, z%60)
		}
		now := "The time is not set yet"
		if c := a.clock(); !c.IsZero() {
			now = "It is now " + a.minutesText(c.Hour()*60+c.Minute())
		}
		a.row(584, "Time zone", now)
		a.stepper(pageR, 584, 300, zone, func(d int) { s.Zone = clampi(s.Zone+d*30, -720, 840); clear(a.cache); a.save() })
		a.line(pageL, pageR, 630)
		note := "Follows the frame after it stays upright for a moment"
		if a.motion.failed {
			note = "Sensor unavailable · Keeping the current orientation"
		}
		if s.RotationLock {
			note = "Unlock to rotate automatically"
		}
		a.row(684, "Rotation lock", note)
		if s.RotationLock {
			a.segsR(pageR-114, 684, []string{"Landscape", "Portrait"}, s.Turn&1, func(i int) { a.rotateTo(s.Turn&2 | i) })
		}
		a.toggle(pageR, 684, s.RotationLock, func() { s.RotationLock = !s.RotationLock; a.save() })
	}
}

// vignette previews a display style with the current photo.
func (a *App) vignette(r image.Rectangle, mode string, p *Photo) {
	x, y, w, h := r.Min.X, r.Min.Y, r.Dx(), r.Dy()
	sub := func(x0, y0, x1, y1 int) image.Rectangle { return image.Rect(x+x0, y+y0, x+x1, y+y1) }
	c := a.clock()
	clock := func(cx, cy, size int, col C) {
		if c.IsZero() {
			icon(a.im, "clock", cx, cy, size, col)
			return
		}
		t := a.timeText(c)
		digits(a.im, cx-digitsW(t, size)/2, cy-size/2, size, t, col)
	}
	switch mode {
	case "pure":
		a.tile(r, 18, p)
	case "clock":
		a.tile(r, 18, p)
		shade(a.im, sub(18, h-100, w-18, h-18), 0, 110)
		clock(x+92, y+h-52, 44, ivory)
	case "wall":
		round(a.im, r, 18, C{204, 196, 183, 255})
		for _, f := range []image.Rectangle{sub(26, 40, 184, 166), sub(204, 26, 306, 98), sub(204, 114, 270, 196)} {
			shadow(a.im, f.Add(image.Pt(0, 4)), 2, 10, 80)
			fill(a.im, f, C{38, 32, 27, 255})
			fill(a.im, f.Inset(3), C{247, 244, 237, 255})
			a.tile(f.Inset(10), 0, p)
		}
	case "mat":
		round(a.im, r, 18, C{33, 28, 24, 255})
		round(a.im, r.Inset(8), 11, C{238, 233, 223, 255})
		a.tile(sub(72, 46, w-72, h-50), 0, p)
	case "night":
		round(a.im, r, 18, C{4, 3, 3, 255})
		clock(x+w/2, y+h/2, 68, C{196, 112, 58, 255})
	case "calendar":
		round(a.im, r, 18, a.th.Surf)
		a.tile(sub(0, 0, 206, h), 18, p)
		clock(x+w-73, y+44, 30, a.th.Ink)
		today := -1
		if !c.IsZero() {
			today = c.Day() - 1 + (int(c.AddDate(0, 0, 1-c.Day()).Weekday())+6)%7
		}
		for i := 0; i < 42; i++ {
			col := withA(a.th.Ink, 80)
			if i == today {
				col = a.th.Acc
			}
			disc(a.im, x+230+i%7*16, y+88+i/7*22, 4, col)
		}
	}
	ring(a.im, r, 18, 1, withA(a.th.Ink, 34))
}

// ---- connections and system ----

type fact struct{ k, v string }

func (a *App) facts(y, gap int, l []fact) {
	for i, f := range l {
		cy := y + i*gap
		text(a.im, pageL, cy+7, f.k, 21, reg, a.th.Sub)
		v := f.v
		if v == "" {
			v = "Not available"
		}
		textR(a.im, pageR, cy+7, fitText(v, 21, med, 780), 21, med, a.th.Ink)
		if i < len(l)-1 {
			a.line(pageL, pageR, cy+gap/2)
		}
	}
}

func (a *App) storageText() string {
	if a.info.PhotosSize == 0 {
		return ""
	}
	return bytesText(a.info.PhotosFree) + " free of " + bytesText(a.info.PhotosSize)
}

func (a *App) drawConnections() {
	a.title("Connections", "")
	label := "Phone upload"
	if a.phone != nil && a.phone.manager == nil {
		label = "Upload active"
	}
	x := a.pillR(pageR, 208, label, "gallery", kInk, a.openPhone)
	owner := "Manage albums"
	if a.phone != nil && a.phone.manager != nil {
		owner = "Manage active"
	}
	a.pillR(x-12, 208, owner, "album", kSoft, a.openManager)
	a.pillR(pageR, 66, "Look for new photos", "restart", kSoft, func() { a.rescan(); a.say("Looking for new photos", "", nil) })
	i := a.info
	online := len(i.Addrs) > 0
	disc(a.im, pageL+56, 206, 56, a.th.Surf)
	c := a.th.Sub
	head, sub := "No network address", "The frame keeps playing the photos it already has."
	if online {
		c, head, sub = a.th.Acc, i.Addrs[0], "Address on your local network"
	}
	if a.infoAt.IsZero() {
		head, sub = "Checking", ""
	}
	icon(a.im, "connections", pageL+56, 204, 56, c)
	text(a.im, pageL+144, 208, head, 44, med, a.th.Ink)
	text(a.im, pageL+144, 246, sub, 20, reg, a.th.Sub)
	ssh := ""
	if i.SSHKnown {
		ssh = "Not listening"
		if i.SSH {
			ssh = "Ready on port 22"
			if online {
				ssh = "Ready at " + i.Addrs[0] + ", port 22"
			}
		}
	}
	vol := "Not mounted"
	if i.Mounted {
		vol = "Mounted"
	}
	l := []fact{{"Network status", strings.Join(strings.Fields(i.Status), " ")}}
	if i.Signal != "" {
		l = append(l, fact{"Wi-Fi signal", i.Signal})
	}
	if len(i.Addrs) > 1 {
		l = append(l, fact{"Other addresses", strings.Join(i.Addrs[1:], ", ")})
	}
	l = append(l, fact{"Remote access (SSH)", ssh}, fact{"Photo storage", vol}, fact{"Space for photos", a.storageText()})
	a.facts(344, 72, l)
	text(a.im, pageL, 752, "Scan a code for uploads or album management. Use a trusted home network.", 18, reg, a.th.Sub)
}

func (a *App) drawSystem() {
	a.title("System", "")
	i := a.info
	switch a.tabs("Status", "Diagnostics", "Logs", "Power") {
	case 0:
		mem := ""
		if i.MemTotal > 0 {
			mem = fmt.Sprintf("%s free of %s", bytesText(uint64(i.MemFree)<<10), bytesText(uint64(i.MemTotal)<<10))
		}
		up := ""
		if i.Uptime > 0 {
			up = durText(i.Uptime)
		}
		l := []fact{{"Photos", plural(len(a.lib.Photos), "photo") + " in " + plural(len(a.lib.albums()), "album")},
			{"Photo storage", a.storageText()}, {"Memory", mem}, {"Processor load", i.Load}}
		if i.Temp != "" {
			l = append(l, fact{"Temperature", i.Temp})
		}
		l = append(l, fact{"Running for", up}, fact{"System", i.Kernel})
		a.facts(222, 72, l)
	case 1:
		app := ""
		if i.Self > 0 {
			app = bytesText(uint64(i.Self) << 10)
		}
		saved := "Saved on the photo volume"
		if e := a.st.Err(); e != nil {
			saved = "Not saved: " + e.Error()
		} else if !a.st.loaded {
			saved = "Waiting for the photo volume"
		}
		look := "Complete"
		if a.scanning {
			look = "Reading the library"
		} else if a.indexing > 0 {
			look = plural(a.indexing, "photo") + " left"
		}
		bad, dated := 0, 0
		for _, p := range a.lib.Photos {
			if p.Bad {
				bad++
			}
			if !p.Taken.IsZero() {
				dated++
			}
		}
		light := "Not found"
		if i.Backlight {
			light = "Level " + strconv.Itoa(max(0, a.level)) + " of 10"
		}
		touch := i.Touch
		if touch == "" {
			touch = "Not found"
		}
		a.facts(222, 66, []fact{{"Luma memory", app}, {"Settings", saved}, {"Look-alike index", look}, {"Photos with a date", num(dated)},
			{"Unreadable photos", num(bad)}, {"Backlight", light}, {"Touch panel", touch}, {"Built with", runtime.Version() + ", " + runtime.GOARCH}})
	case 2:
		src := []string{"Luma", "Kernel"}
		k := clampi(a.pages["log"], 0, 1)
		a.segsR(pageR, 138, src, k, func(n int) { a.pages["log"] = n })
		lines := logLines()
		if a.still {
			lines = previewLog
		}
		if k == 1 {
			lines = a.klog
		}
		if len(lines) == 0 {
			a.empty("info", "Nothing logged", "Messages appear here as they happen.")
			return
		}
		const n = 21
		pages := (len(lines) + n - 1) / n
		key := "log" + src[k]
		if _, ok := a.pages[key]; !ok {
			a.pages[key] = pages - 1 // newest first shown
		}
		p := a.pager(key, pages)
		for j := 0; j < n && p*n+j < len(lines); j++ {
			text(a.im, pageL, 204+j*25, fitText(strings.ReplaceAll(lines[p*n+j], "\t", " "), 15, mono, pageR-pageL), 15, mono, a.th.Sub)
		}
	case 3:
		for j, t := range []struct{ name, body, ic, ask string }{
			{"Restart", "Takes the frame back to your photos in a moment.", "restart", "Restart the frame?"},
			{"Power off", "Use the power button to turn it on again.", "power", "Power off the frame?"},
		} {
			y := 230 + j*190
			disc(a.im, pageL+44, y+44, 44, a.th.Surf)
			icon(a.im, t.ic, pageL+44, y+44, 42, a.th.Acc)
			text(a.im, pageL+116, y+40, t.name, 28, med, a.th.Ink)
			text(a.im, pageL+116, y+72, t.body, 20, reg, a.th.Sub)
			a.pillR(pageR, y+44, t.name, "", kSoft, func() {
				a.confirm(t.ask, "Wait for uploads to finish first. The slideshow and all connections will stop.", t.name, func() { a.shutdown(j == 0) })
			})
			a.line(pageL, pageR, y+138)
		}
	}
}

func (a *App) shutdown(restart bool) {
	if a.still || a.fb == nil {
		return
	}
	a.say("One moment", "", nil)
	go func() {
		if e := a.st.Flush(); e != nil {
			logf("save before power change: %v", e)
		}
		time.Sleep(600 * time.Millisecond)
		if e := halt(restart); e != nil {
			logf("power: %v", e)
			a.post(func() { a.say("That did not work. See System, Logs.", "", nil) })
		}
	}()
}
