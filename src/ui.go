package main

import (
	"fmt"
	"image"
	"slices"
)

type Theme struct {
	Bg, Surf, Raise, Ink, Sub, Line, Acc, OnAcc, Glass, Danger C
}

var (
	darkTheme = Theme{Bg: C{22, 20, 18, 255}, Surf: C{36, 33, 30, 255}, Raise: C{44, 40, 36, 255}, Ink: C{245, 239, 230, 255}, Sub: C{178, 169, 157, 255},
		Line: C{245, 239, 230, 28}, Acc: C{231, 172, 114, 255}, OnAcc: C{34, 24, 15, 255}, Glass: C{25, 22, 20, 208}, Danger: C{236, 128, 106, 255}}
	lightTheme = Theme{Bg: C{246, 242, 235, 255}, Surf: C{233, 227, 217, 255}, Raise: C{253, 251, 247, 255}, Ink: C{36, 32, 28, 255}, Sub: C{104, 95, 84, 255},
		Line: C{36, 32, 28, 34}, Acc: C{168, 88, 40, 255}, OnAcc: C{255, 250, 243, 255}, Glass: C{248, 244, 237, 216}, Danger: C{176, 54, 38, 255}}
	ivory = C{250, 245, 236, 255}
)

func (a *App) dark() bool {
	switch a.st.S.Theme {
	case "dark":
		return true
	case "light":
		return false
	}
	c := a.clock()
	return c.IsZero() || c.Hour() < 7 || c.Hour() >= 19
}

func (a *App) theme() Theme {
	d := a.dark()
	t := lightTheme
	if d {
		t = darkTheme
	}
	if a.st.S.Accent == "photo" && a.frame != nil && a.frame.HasHue {
		if d {
			t.Acc = hsl(a.frame.Hue, .56, .70)
		} else {
			t.Acc = hsl(a.frame.Hue, .58, .32)
		}
	}
	return t
}

// ---- widgets: each draws itself and registers its touch area ----

func (a *App) tap(r image.Rectangle, rad int, f func()) {
	a.hits = append(a.hits, hit{r: r, rad: rad, tap: f})
}

const (
	kSoft = iota
	kInk
	kDanger
)

func pillW(label, ic string) int {
	w := textW(label, 20, med) + 56
	if ic != "" {
		w += 34
	}
	return w
}

// pill is a 60 px high button starting at x; it returns its right edge.
func (a *App) pill(x, cy int, label, ic string, kind int, f func()) int {
	r := image.Rect(x, cy-30, x+pillW(label, ic), cy+30)
	a.pillIn(r, label, ic, kind, f)
	return r.Max.X
}

func (a *App) pillR(x1, cy int, label, ic string, kind int, f func()) int {
	x := x1 - pillW(label, ic)
	a.pill(x, cy, label, ic, kind, f)
	return x
}

func (a *App) pillIn(r image.Rectangle, label, ic string, kind int, f func()) {
	bg, fg := withA(a.th.Ink, 24), a.th.Ink
	switch kind {
	case kInk:
		bg, fg = a.th.Ink, a.th.Bg
	case kDanger:
		bg, fg = a.th.Danger, a.th.OnAcc
	}
	rad := r.Dy() / 2
	round(a.im, r, rad, bg)
	cy := (r.Min.Y + r.Max.Y) / 2
	label = fitText(label, 20, med, r.Dx()-40)
	w := textW(label, 20, med)
	if ic != "" {
		w += 34
	}
	x := (r.Min.X + r.Max.X - w) / 2
	if ic != "" {
		icon(a.im, ic, x+12, cy, 24, fg)
		x += 34
	}
	text(a.im, x, cy+7, label, 20, med, fg)
	a.tap(r, rad, f)
}

func (a *App) roundBtn(cx, cy, rad int, ic string, bg, fg C, f func()) {
	disc(a.im, cx, cy, rad, bg)
	icon(a.im, ic, cx, cy, rad*4/5+4, fg)
	r := max(rad, 30)
	a.tap(image.Rect(cx-r, cy-r, cx+r, cy+r), r, f)
}

func (a *App) softBtn(cx, cy int, ic string, f func()) {
	a.roundBtn(cx, cy, 30, ic, withA(a.th.Ink, 24), a.th.Ink, f)
}

func segsW(labels []string) int {
	w := 8
	for _, l := range labels {
		w += max(76, textW(l, 19, med)+40)
	}
	return w
}

// segs is a segmented control, 60 px high, starting at x.
func (a *App) segs(x, cy int, labels []string, sel int, f func(int)) {
	round(a.im, image.Rect(x, cy-30, x+segsW(labels), cy+30), 30, withA(a.th.Ink, 20))
	x += 4
	for i, l := range labels {
		tw := textW(l, 19, med)
		w := max(76, tw+40)
		c := a.th.Sub
		if i == sel {
			round(a.im, image.Rect(x, cy-26, x+w, cy+26), 26, a.th.Ink)
			c = a.th.Bg
		}
		text(a.im, x+(w-tw)/2, cy+7, l, 19, med, c)
		a.tap(image.Rect(x, cy-30, x+w, cy+30), 28, func() { f(i) })
		x += w
	}
}

func (a *App) segsR(x1, cy int, labels []string, sel int, f func(int)) {
	a.segs(x1-segsW(labels), cy, labels, sel, f)
}

// choice binds a segmented control to a string setting.
func (a *App) choice(x1, cy int, labels, values []string, v *string, done func()) {
	a.segsR(x1, cy, labels, slices.Index(values, *v), func(i int) { *v = values[i]; done() })
}

func (a *App) toggle(x1, cy int, on bool, f func()) {
	r := image.Rect(x1-72, cy-21, x1, cy+21)
	if on {
		round(a.im, r, 21, a.th.Acc)
		disc(a.im, x1-21, cy, 16, a.th.OnAcc)
	} else {
		round(a.im, r, 21, withA(a.th.Ink, 48))
		disc(a.im, x1-51, cy, 16, a.th.Ink)
	}
	a.tap(image.Rect(x1-88, cy-32, x1+8, cy+32), 32, f)
}

func (a *App) stepper(x1, cy, w int, label string, by func(int)) {
	r := image.Rect(x1-w, cy-30, x1, cy+30)
	round(a.im, r, 30, withA(a.th.Ink, 20))
	icon(a.im, "minus", r.Min.X+32, cy, 24, a.th.Ink)
	icon(a.im, "plus", r.Max.X-32, cy, 24, a.th.Ink)
	textC(a.im, (r.Min.X+r.Max.X)/2, cy+7, fitText(label, 20, med, w-128), 20, med, a.th.Ink)
	a.tap(image.Rect(r.Min.X, r.Min.Y, r.Min.X+66, r.Max.Y), 30, func() { by(-1) })
	a.tap(image.Rect(r.Max.X-66, r.Min.Y, r.Max.X, r.Max.Y), 30, func() { by(1) })
}

// level is the broad brightness slider with ten detents.
func (a *App) levelBar(r image.Rectangle, ic string, v int, set func(int, bool)) {
	rad := r.Dy() / 2
	round(a.im, r, rad, withA(a.th.Ink, 26))
	w := r.Dy() + (r.Dx()-r.Dy())*(v-1)/9
	round(a.im, image.Rect(r.Min.X, r.Min.Y, r.Min.X+w, r.Max.Y), rad, a.th.Ink)
	cy := (r.Min.Y + r.Max.Y) / 2
	icon(a.im, ic, r.Min.X+rad, cy, 28, a.th.Bg)
	if v < 9 {
		textR(a.im, r.Max.X-26, cy+7, fmt.Sprint(v), 20, med, a.th.Sub)
	} else {
		textR(a.im, r.Min.X+w-26, cy+7, fmt.Sprint(v), 20, med, a.th.Bg)
	}
	a.hits = append(a.hits, hit{r: r.Inset(-6), drag: func(x, _ float64, end bool) {
		t := (x - float64(r.Min.X+rad)) / float64(r.Dx()-2*rad)
		set(clampi(int(t*9+1.5), 1, 10), end)
	}})
}

// row draws a settings label; the control goes on its right side.
func (a *App) row(cy int, title, hint string) {
	if hint == "" {
		text(a.im, 152, cy+8, title, 23, reg, a.th.Ink)
		return
	}
	text(a.im, 152, cy-3, title, 23, reg, a.th.Ink)
	text(a.im, 152, cy+22, hint, 17, reg, a.th.Sub)
}

func (a *App) line(x0, x1, y int) { fill(a.im, image.Rect(x0, y, x1, y+1), a.th.Line) }

func (a *App) empty(ic, title, body string) {
	cx, y := 696, 330
	disc(a.im, cx, y, 58, a.th.Surf)
	icon(a.im, ic, cx, y, 48, a.th.Acc)
	textC(a.im, cx, y+112, title, 30, med, a.th.Ink)
	for i, l := range wrap(body, 20, reg, 620) {
		textC(a.im, cx, y+154+i*30, l, 20, reg, a.th.Sub)
	}
}

// thumb asks for a miniature; missing ones arrive with a later paint.
func (a *App) thumb(p *Photo) *image.RGBA {
	im, known := a.ld.Thumb(p.Rel)
	if !known {
		a.need = append(a.need, a.thumbReq(p))
	}
	return im
}

func (a *App) tile(r image.Rectangle, rad int, p *Photo) {
	if p != nil {
		if im := a.thumb(p); im != nil {
			cover(a.im, r, rad, im)
			return
		}
	}
	round(a.im, r, rad, a.th.Surf)
	icon(a.im, "gallery", (r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2, 34, withA(a.th.Sub, 90))
}

// sheet starts a modal panel. Touches outside dismiss it.
func (a *App) sheet(r image.Rectangle, dismiss bool) {
	a.hits = a.hits[:0]
	a.hits = append(a.hits, hit{r: rect, mute: true, tap: func() {
		if dismiss {
			a.pop()
		}
	}})
	a.hits = append(a.hits, hit{r: r, mute: true})
	if a.screen == scPlayer && a.frame != nil {
		fill(a.im, rect, C{8, 7, 6, 70})
		shadow(a.im, r, 32, 40, 90)
		frost(a.im, r, 32, a.frame.Small, a.th.Glass)
	} else {
		fill(a.im, rect, C{8, 7, 6, 130})
		shadow(a.im, r, 32, 40, 90)
		round(a.im, r, 32, a.th.Raise)
	}
	ring(a.im, r, 32, 1, withA(a.th.Ink, 26))
}

// pager draws the page control along the bottom and returns the page to show.
func (a *App) pager(key string, pages int) int {
	p := clampi(a.pages[key], 0, max(0, pages-1))
	a.pages[key] = p
	if pages < 2 {
		return p
	}
	turn := func(d int) {
		if n := clampi(p+d, 0, pages-1); n != p {
			a.pages[key] = n
			a.fade(140)
		}
	}
	a.flick = turn
	const cy = 756
	dim := func(on bool) C {
		if on {
			return a.th.Ink
		}
		return withA(a.th.Ink, 70)
	}
	a.roundBtn(182, cy, 30, "back", withA(a.th.Ink, 20), dim(p > 0), func() { turn(-1) })
	a.roundBtn(1210, cy, 30, "forward", withA(a.th.Ink, 20), dim(p < pages-1), func() { turn(1) })
	x0, x1 := 252, 1000
	round(a.im, image.Rect(x0, cy-2, x1, cy+3), 2, withA(a.th.Ink, 46))
	kx := x0 + (x1-x0)*p/(pages-1)
	round(a.im, image.Rect(x0, cy-2, kx, cy+3), 2, a.th.Acc)
	disc(a.im, kx, cy, 12, a.th.Acc)
	textR(a.im, 1162, cy+6, num(p+1)+" of "+num(pages), 18, reg, a.th.Sub)
	a.hits = append(a.hits, hit{r: image.Rect(x0-24, cy-32, x1+24, cy+32), drag: func(x, _ float64, _ bool) {
		t := clampf((x-float64(x0))/float64(x1-x0), 0, 1)
		a.pages[key] = int(t*float64(pages-1) + .5)
	}})
	return p
}

// ---- modals ----

func (a *App) confirm(title, body, yes string, act func()) {
	a.push(modal{draw: func() {
		r := image.Rect(340, 236, 940, 564)
		a.sheet(r, true)
		text(a.im, r.Min.X+44, r.Min.Y+76, title, 32, med, a.th.Ink)
		for i, l := range wrap(body, 20, reg, r.Dx()-88) {
			text(a.im, r.Min.X+44, r.Min.Y+122+i*30, l, 20, reg, a.th.Sub)
		}
		a.pillIn(image.Rect(r.Min.X+44, r.Max.Y-108, r.Min.X+292, r.Max.Y-44), "Cancel", "", kSoft, a.pop)
		a.pillIn(image.Rect(r.Max.X-292, r.Max.Y-108, r.Max.X-44, r.Max.Y-44), yes, "", kDanger, func() { a.pop(); act() })
	}})
}

// pick shows a paged list.
func (a *App) pick(title string, items []string, sel int, f func(int)) {
	page := max(0, sel) / 6
	a.push(modal{swipe: "down", draw: func() {
		r := image.Rect(330, 60, 950, 740)
		a.sheet(r, true)
		text(a.im, r.Min.X+44, r.Min.Y+66, fitText(title, 28, med, 440), 28, med, a.th.Ink)
		a.softBtn(r.Max.X-58, r.Min.Y+56, "close", a.pop)
		pages := (len(items) + 5) / 6
		for i := page * 6; i < min(len(items), page*6+6); i++ {
			y := r.Min.Y + 112 + (i-page*6)*76
			b := image.Rect(r.Min.X+24, y, r.Max.X-24, y+72)
			if i == sel {
				round(a.im, b, 20, withA(a.th.Ink, 24))
				icon(a.im, "check", b.Max.X-36, y+36, 26, a.th.Acc)
			}
			text(a.im, b.Min.X+22, y+44, fitText(items[i], 23, reg, b.Dx()-100), 23, reg, a.th.Ink)
			a.tap(b, 20, func() { a.pop(); f(i) })
		}
		if pages > 1 {
			cy := r.Max.Y - 56
			a.softBtn(r.Min.X+66, cy, "back", func() { page = max(0, page-1) })
			a.softBtn(r.Max.X-66, cy, "forward", func() { page = min(pages-1, page+1) })
			textC(a.im, 640, cy+6, fmt.Sprintf("%d of %d", page+1, pages), 18, reg, a.th.Sub)
		}
	}})
}

var keyRows = [3][4]string{
	{"1234567890", "qwertyuiop", "asdfghjkl'", "zxcvbnm-.&"},
	{"1234567890", "QWERTYUIOP", "ASDFGHJKL'", "ZXCVBNM-.&"},
	{"àáâãäåæçèé", "êëìíîïðñòó", "ôõöøùúûüýß", "ÀÁÄÅÇÉÑÖØÜ"},
}

func (a *App) keyboard(title, value string, f func(string)) {
	v := []rune(value)
	layer := 0
	if len(v) == 0 {
		layer = 1
	}
	a.push(modal{draw: func() {
		a.hits = append(a.hits[:0], hit{r: rect, mute: true})
		fill(a.im, rect, a.th.Bg)
		text(a.im, 88, 92, title, 32, med, a.th.Ink)
		a.softBtn(1166, 80, "close", a.pop)
		field := image.Rect(84, 144, 1196, 236)
		round(a.im, field, 24, a.th.Surf)
		x := text(a.im, 116, 203, string(v), 36, reg, a.th.Ink)
		fill(a.im, image.Rect(x+3, 168, x+6, 212), a.th.Acc)
		for j, row := range keyRows[layer] {
			i := 0
			for _, k := range row {
				b := image.Rect(84+i*112, 272+j*92, 84+i*112+104, 272+j*92+84)
				round(a.im, b, 18, a.th.Surf)
				textC(a.im, b.Min.X+52, b.Min.Y+53, string(k), 30, reg, a.th.Ink)
				a.tap(b, 18, func() {
					if len(v) < 28 {
						v = append(v, k)
					}
					if layer == 1 {
						layer = 0
					}
				})
				i++
			}
		}
		y := 272 + 4*92
		key := func(x0, x1 int, on bool, draw func(cx, cy int, c C), act func()) {
			b := image.Rect(x0, y, x1, y+84)
			bg, fg := a.th.Raise, a.th.Ink
			if on {
				bg, fg = a.th.Ink, a.th.Bg
			}
			round(a.im, b, 18, bg)
			draw((x0+x1)/2, y+42, fg)
			a.tap(b, 18, act)
		}
		ic := func(n string) func(int, int, C) {
			return func(cx, cy int, c C) { icon(a.im, n, cx, cy, 32, c) }
		}
		word := func(s string) func(int, int, C) {
			return func(cx, cy int, c C) { textC(a.im, cx, cy+8, s, 22, med, c) }
		}
		flip := func(n int) func() {
			return func() {
				if layer == n {
					layer = 0
				} else {
					layer = n
				}
			}
		}
		key(84, 224, layer == 1, ic("shift"), flip(1))
		key(232, 372, layer == 2, word("áéü"), flip(2))
		key(380, 820, false, word("space"), func() {
			if n := len(v); n > 0 && n < 28 && v[n-1] != ' ' {
				v = append(v, ' ')
				layer = 1
			}
		})
		key(828, 968, false, ic("delete"), func() { v = v[:max(0, len(v)-1)] })
		key(976, 1196, true, word("Done"), func() {
			for len(v) > 0 && v[len(v)-1] == ' ' {
				v = v[:len(v)-1]
			}
			if len(v) == 0 {
				a.say("Type a name first", "", nil)
				return
			}
			a.pop()
			f(string(v))
		})
	}})
}

func (a *App) drawTrial() {
	r := image.Rect(340, 200, 940, 600)
	a.sheet(r, false)
	disc(a.im, 640, 278, 40, withA(a.th.Ink, 22))
	icon(a.im, "touch", 640, 278, 40, a.th.Acc)
	textC(a.im, 640, 368, "Does touch feel right?", 32, med, a.th.Ink)
	textC(a.im, 640, 408, "Without an answer the previous setting returns.", 20, reg, a.th.Sub)
	a.pillIn(image.Rect(384, 492, 632, 556), "Go back", "", kSoft, func() { a.endTrial(false) })
	a.pillIn(image.Rect(648, 492, 896, 556), "Keep", "check", kInk, func() { a.endTrial(true) })
}

func (a *App) drawToast() {
	if a.msg.text == "" {
		return
	}
	s := fitText(a.msg.text, 20, med, 640)
	w := textW(s, 20, med) + 64
	aw := 0
	if a.msg.action != "" {
		aw = textW(a.msg.action, 20, med) + 88
	}
	cx, h := a.im.Rect.Dx()/2, a.im.Rect.Dy()
	cy := h - 56
	if a.controls && a.screen == scPlayer {
		cy = h - 188
	} else if a.screen != scPlayer {
		cy = 660
	}
	r := image.Rect(cx-(w+aw)/2, cy-32, cx+(w+aw)/2, cy+32)
	shadow(a.im, r, 32, 26, 80)
	round(a.im, r, 32, C{32, 29, 26, 255})
	ring(a.im, r, 32, 1, C{255, 255, 255, 34})
	text(a.im, r.Min.X+32, cy+7, s, 20, med, ivory)
	if act := a.msg.act; act != nil {
		b := image.Rect(r.Max.X-aw, r.Min.Y, r.Max.X, r.Max.Y)
		icon(a.im, "undo", b.Min.X+30, cy, 24, darkTheme.Acc)
		text(a.im, b.Min.X+50, cy+7, a.msg.action, 20, med, darkTheme.Acc)
		a.tap(b, 32, func() { a.msg = toast{}; act() })
	}
}
