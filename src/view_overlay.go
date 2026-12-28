package main

import (
	"fmt"
	"image"
	"slices"
	"strconv"
	"time"
)

// ---- photo overlay ----

func (a *App) drawOverlay() {
	s := &a.st.S
	o := &s.Strip
	note := ""
	if s.Mode != "pure" {
		note = "Appears with the Pure photo style"
	} else if (o.Icon || o.Temp) && !a.weatherNow().Current {
		note = "No current weather, so none is shown"
	}
	if note != "" {
		textR(a.im, pageR, 78, note, 19, reg, a.th.Sub)
	}

	r := image.Rect(pageL, 190, pageL+640, 590)
	a.overlayTile(r)
	a.row(640, "Position", "")
	a.segsR(r.Max.X, 640, []string{"Left", "Center", "Right"}, o.Align, func(i int) { o.Align = i; a.save() })
	a.row(716, "Size", "")
	a.segsR(r.Max.X, 716, []string{"Small", "Medium", "Large"}, o.Size, func(i int) { o.Size = i; a.save() })

	const x0 = 840
	y := 212
	name := func(s string) { text(a.im, x0, y+7, s, 21, reg, a.th.Ink) }
	for i, t := range []struct {
		name string
		v    *bool
	}{{"Show overlay", &s.StripOn}, {"Time", &o.Clock}, {"Today's date", &o.Today}, {"Weather icon", &o.Icon}, {"Temperature", &o.Temp},
		{"Photo date", &o.Date}, {"Photo place", &o.Place}} {
		name(t.name)
		a.toggle(pageR, y, *t.v, func() { *t.v = !*t.v; a.save() })
		if i == 0 || i == 4 || i == 6 {
			a.line(x0, pageR, y+33)
		}
		y += 66
	}
	pair := func(label string, l []string, second bool, set func(bool)) {
		name(label)
		sel := 0
		if second {
			sel = 1
		}
		a.segsR(pageR, y, l, sel, func(i int) { set(i == 1); a.save() })
		y += 66
	}
	pair("Time format", []string{"24 h", "12 h"}, !s.Clock24, func(v bool) { s.Clock24 = !v })
	pair("Degrees", []string{"°C", "°F"}, o.Fahrenheit, func(v bool) { o.Fahrenheit = v })
}

// overlayTile draws the real strip over the current photo, at half size.
func (a *App) overlayTile(r image.Rectangle) {
	if scratch == nil {
		scratch = canvas()
	}
	p := a.current()
	if a.frame != nil && a.frame.Im != nil && a.mode == "pure" {
		cover(scratch, rect, 0, a.frame.Im)
	} else {
		fill(scratch, rect, C{70, 66, 62, 255})
		if p != nil {
			if im := a.thumb(p); im != nil {
				cover(scratch, rect, 0, im)
			}
		}
	}
	if a.st.S.StripOn {
		taken, place := captionOf(a.slide)
		drawStrip(scratch, a.stripOpts(), a.clock(), taken, place, a.weather)
	}
	t := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	blit(t, t.Rect, scratch, 0, 0, 1280/float64(r.Dx()), 800/float64(r.Dy()))
	roundCopy(a.im, r, 18, t, image.Point{})
	ring(a.im, r, 18, 1, withA(a.th.Ink, 34))
}

// ---- weather ----

func (a *App) drawWeather() {
	w := a.weatherNow()
	disc(a.im, pageL+56, 254, 56, a.th.Surf)
	head, sub := "No current weather", "The last forecast has expired"
	switch {
	case w.Current:
		head, sub = stripDegrees(w.Hour.C, a.st.S.Strip.Fahrenheit)+"C", "Outside now"
		if a.st.S.Strip.Fahrenheit {
			head = stripDegrees(w.Hour.C, true) + "F"
		}
	case a.clock().IsZero():
		sub = "Appears once the time is set"
	case w.Off:
		sub = "Refreshing is switched off"
	case w.Updated.IsZero():
		sub = "Waiting for the first refresh"
	}
	name, sky := stripSky(w.Hour.Code, w.Hour.Day)
	if w.Current && sky != nil {
		m := getMask("strip-"+name, 60, sky, 24, 24, 3.2)
		drawMask(a.im, m, pageL+56-m.Rect.Dx()/2, 254-m.Rect.Dy()/2, a.th.Acc)
	} else {
		icon(a.im, "sun", pageL+56, 254, 52, a.th.Sub)
	}
	text(a.im, pageL+144, 256, head, 44, med, a.th.Ink)
	text(a.im, pageL+144, 294, sub, 20, reg, a.th.Sub)

	last := "Not yet"
	if u := w.Updated; !u.IsZero() {
		last = u.Format("2 January") + ", " + a.minutesText(u.Hour()*60+u.Minute())
	}
	a.facts(388, 76, []fact{{"City", w.City}, {"Last refresh", last}, {"Weather data by", "Open-Meteo"}})
	a.line(pageL, pageR, 578)
	hint := "Refreshed hourly by this frame"
	if w.Off {
		hint = "Off. Stored hours still show until they expire."
	}
	a.row(628, "Refresh weather", hint)
	a.toggle(pageR, 628, !w.Off, func() {
		if e := a.setWeatherRefresh(w.Off); e != nil {
			a.say("Not changed: "+e.Error(), "", nil)
		}
	})
}

// ---- night schedule ----

func (a *App) drawSchedule() {
	s := &a.st.S
	y := func(i int) int { return 226 + i*90 }
	note := "Daytime brightness returns by itself"
	if a.clock().IsZero() {
		note = "Starts working once the time is set"
	} else if s.SleepAt == s.WakeAt {
		note = "From and until are the same, so nothing happens"
	}
	a.row(y(0), "Night schedule", note)
	a.toggle(pageR, y(0), s.Sleep, func() {
		s.Sleep = !s.Sleep
		a.awakeUntil = a.now().Add(time.Duration(s.WakeFor) * time.Minute)
		a.save()
	})
	a.row(y(1), "From", "")
	a.pillR(pageR, y(1), a.minutesText(s.SleepAt), "moon", kSoft, func() { a.editTime("Night begins", &s.SleepAt) })
	a.row(y(2), "Until", "")
	a.pillR(pageR, y(2), a.minutesText(s.WakeAt), "sun", kSoft, func() { a.editTime("Night ends", &s.WakeAt) })
	a.row(y(3), "At night", map[string]string{"off": "The screen goes dark and photos pause", "dim": "Photos keep playing, quietly lit"}[s.SleepAction])
	a.choice(pageR, y(3), []string{"Screen off", "Dim"}, sleepActs, &s.SleepAction, a.save)
	a.row(y(4), "After a touch, stay awake", "A touch always brings the light back")
	w := []int{1, 5, 15, 30, 60}
	a.segsR(pageR, y(4), []string{"1 min", "5 min", "15 min", "30 min", "1 hour"}, slices.Index(w, s.WakeFor), func(i int) { s.WakeFor = w[i]; a.save() })
	rows := 4
	if s.SleepAction == "dim" {
		rows = 5
		a.row(y(5), "Dimmed brightness", "Nightstand keeps its own, under Light")
		a.stepper(pageR, y(5), 240, strconv.Itoa(s.SleepLevel)+" of 10", func(d int) { s.SleepLevel = clampi(s.SleepLevel+d, 1, 10); a.save() })
	}
	for i := range rows {
		a.line(pageL, pageR, y(i)+45)
	}
}

// editTime sets minutes since midnight to the minute.
func (a *App) editTime(title string, v *int) {
	hour := func() string {
		if a.st.S.Clock24 {
			return fmt.Sprintf("%02d", *v/60)
		}
		return time.Date(2000, 1, 1, *v/60, 0, 0, 0, time.UTC).Format("3 PM")
	}
	a.dial(title, "Local time, summer time included", []dialCol{
		{"hour", false, hour, func(d int) { *v = (*v + d*60 + 1440) % 1440; a.save() }},
		{"minute", true, func() string { return fmt.Sprintf("%02d", *v%60) }, func(d int) { *v = *v/60*60 + (*v%60+d+60)%60; a.save() }},
	}, nil)
}
