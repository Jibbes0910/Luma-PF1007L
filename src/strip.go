package main

import (
	"encoding/json"
	"image"
	"io"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/image/font/sfnt"
)

// The strip is the quiet line of information along the foot of a photograph.
//
// Two voices share it. The present (clock, today, weather) follows the chosen
// alignment. The photograph's own caption sits on the opposite side, or beneath
// when centred, and always says that it is about the photo: "Taken ..." or
// "Photo location". Everything is measured first, then the picture is burned in
// just enough for the type to read, then the type is drawn.
//
// Like the rest of the text code, this belongs to the UI goroutine.

type stripOptions struct {
	Clock, Today, Icon, Temp, Date, Place, H12, Fahrenheit bool

	Size  int // 0 small, 1 medium, 2 large
	Align int // 0 left, 1 centre, 2 right; the caption takes the other side
}

// The weather file uses lowercase keys, which encoding/json matches to these
// names without tags.
type stripWeather struct {
	City    string
	Updated int64
	Source  string
	Hours   []stripHour
}

type stripHour struct {
	Time int64 // Unix seconds
	C    float64
	Code int // WMO 4677 weather code
	Day  bool
}

const (
	stripW, stripH = 1280, 800
	stripMargin    = 56
	stripBase      = 746 // shared last baseline
	stripGutter    = 72  // least space between the two voices
	stripFeather   = 190 // how far the shadow reaches above the type
	stripMinYear   = 2025
)

type stripScale struct {
	clock int // numeral height
	row   int // today and temperature
	place int // first caption line
	note  int // second caption line
	gap   int // between clock, row and centred caption
}

var stripScales = [3]stripScale{
	{clock: 68, row: 27, place: 25, note: 22, gap: 25},
	{clock: 92, row: 33, place: 29, note: 25, gap: 32},
	{clock: 124, row: 41, place: 34, note: 29, gap: 40},
}

var (
	stripInk  = C{255, 253, 248, 255}
	stripSoft = C{255, 253, 248, 222}
)

// ---- weather data ----

// readStripWeather returns the zero value if the file is missing or malformed.
func readStripWeather(file string) stripWeather {
	f, err := os.Open(file)
	if err != nil {
		return stripWeather{}
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 1<<20))
	if err != nil {
		return stripWeather{}
	}
	var w stripWeather
	if json.Unmarshal(b, &w) != nil {
		return stripWeather{}
	}
	return w
}

// stripCurrent finds the latest plausible sample from the past hour.
func stripCurrent(weather stripWeather, now time.Time) (stripHour, bool) {
	var best stripHour
	found := false
	if now.Year() < stripMinYear {
		return best, false
	}
	t := now.Unix()
	for _, h := range weather.Hours {
		// The range test also rejects NaN.
		if h.Time <= 0 || h.Time > t || t-h.Time >= 3600 || !(h.C >= -95 && h.C <= 65) {
			continue
		}
		if !found || h.Time > best.Time {
			best, found = h, true
		}
	}
	return best, found
}

func stripDegrees(c float64, fahrenheit bool) string {
	if fahrenheit {
		c = c*9/5 + 32
	}
	n := int(math.Round(c))
	if n < 0 {
		return "\u2212" + strconv.Itoa(-n) + "°"
	}
	return strconv.Itoa(n) + "°"
}

// ---- layout ----

// stripMark is a run of text, or a mask when m is set. Its position is relative
// to the left end of the line's baseline.
type stripMark struct {
	m    *image.Alpha
	s    string
	size int
	w    weight
	x, y int
	c    C
}

// stripLine is measured by its ink rather than by advance widths, so edges and
// centres are where the eye finds them.
type stripLine struct {
	marks  []stripMark
	w, top int // top is negative, above the baseline
	x, y   int
}

func (l *stripLine) add(k stripMark, gap, left, right, top int) {
	if right <= left {
		return
	}
	if len(l.marks) > 0 {
		l.w += gap
	}
	k.x = l.w - left
	l.w += right - left
	l.top = min(l.top, top)
	l.marks = append(l.marks, k)
}

func (l *stripLine) text(s string, size int, w weight, gap int, c C) {
	left, right, top := stripTextInk(s, size, w)
	l.add(stripMark{s: s, size: size, w: w, c: c}, gap, left, right, top)
}

// mask places m with its first row y pixels from the baseline.
func (l *stripLine) mask(m *image.Alpha, gap, y int, c C) {
	r := stripMaskInk(m)
	l.add(stripMark{m: m, y: y, c: c}, gap, r.Min.X, r.Max.X, y+r.Min.Y)
}

func (l *stripLine) place(align, y, stripW int) {
	l.y = y
	switch align {
	case 0:
		l.x = stripMargin
	case 1:
		l.x = (stripW - l.w) / 2
	default:
		l.x = stripW - stripMargin - l.w
	}
}

func (l *stripLine) draw(im *image.RGBA, dy int, tint *C) {
	for _, k := range l.marks {
		c := k.c
		if tint != nil {
			c = *tint
		}
		if k.m != nil {
			drawMask(im, k.m, l.x+k.x, l.y+k.y+dy, c)
		} else {
			text(im, l.x+k.x, l.y+dy, k.s, k.size, k.w, c)
		}
	}
}

// stripTextInk returns the painted extent of s for a pen starting at 0, 0.
func stripTextInk(s string, size int, w weight) (left, right, top int) {
	left = math.MaxInt
	dot := 0 // 26.6, stepping exactly as text does
	for _, r := range s {
		g := getGlyph(glyphKey{faceKey{w, size}, r, uint8(dot&63) / 16})
		if g.m != nil && !g.m.Rect.Empty() {
			x := dot>>6 + g.at.X
			left = min(left, x)
			right = max(right, x+g.m.Rect.Dx())
			top = min(top, g.at.Y)
		}
		dot += int(g.adv)
	}
	if left == math.MaxInt {
		return 0, 0, 0
	}
	return left, right, top
}

// stripMaskInk is the visually solid extent of a mask.
func stripMaskInk(m *image.Alpha) image.Rectangle {
	w, h := m.Rect.Dx(), m.Rect.Dy()
	r := image.Rectangle{Min: image.Pt(w, h)} // inside out until ink is found
	for y := 0; y < h; y++ {
		for x, v := range m.Pix[y*m.Stride : y*m.Stride+w] {
			if v >= 96 {
				r.Min.X, r.Min.Y = min(r.Min.X, x), min(r.Min.Y, y)
				r.Max.X, r.Max.Y = max(r.Max.X, x+1), max(r.Max.Y, y+1)
			}
		}
	}
	return r
}

// stripCap is the capital height of the text face.
func stripCap(size int) int { return (size*72 + 50) / 100 }

func stripClock(now time.Time, h12 bool, z stripScale) stripLine {
	var l stripLine
	layout := "15:04"
	if h12 {
		layout = "3:04"
	}
	h := z.clock
	pen := math.Max(3.6, float64(h)*.052)
	for _, r := range now.Format(layout) {
		// Even gaps between ink, not cells: a 1 never leaves a hole.
		m := getMask("strip"+string(r), h, numerals[r], 10, 16, pen)
		l.mask(m, h*135/1000, -h-maskPad, stripInk)
	}
	if h12 {
		l.text(now.Format("PM"), z.row*4/5, med, h*16/100, stripSoft)
	}
	return l
}

func stripPresent(o stripOptions, now time.Time, weather stripWeather, z stripScale) stripLine {
	var l stripLine
	known := now.Year() >= stripMinYear
	if o.Today && known {
		l.text(now.Format("Monday 2 January"), z.row, reg, 0, stripInk)
	}
	hour, ok := stripCurrent(weather, now)
	if !ok {
		return l
	}
	gap := z.row * 95 / 100
	drawn := false
	if o.Icon {
		if name, s := stripSky(hour.Code, hour.Day); s != nil {
			h := z.row * 3 / 2
			m := getMask("strip-"+name, h, s, 24, 24, math.Max(1.9, float64(h)*.052))
			r := stripMaskInk(m)
			l.mask(m, gap, -(stripCap(z.row)+r.Min.Y+r.Max.Y)/2, stripInk)
			gap, drawn = z.row*36/100, true
		}
	}
	if o.Temp {
		l.text(stripDegrees(hour.C, o.Fahrenheit), z.row, med, gap, stripInk)
		// With nothing beside it to give it meaning, a bare number needs a word.
		if !drawn && !o.Today && !o.Clock {
			l.text("outside", z.row, reg, z.row*36/100, stripSoft)
		}
	}
	return l
}

// ---- photo caption ----

func stripTakenOK(taken, now time.Time) bool {
	// Zero and the Unix epoch are what missing metadata looks like.
	if taken.IsZero() || taken.Unix() == 0 || taken.Year() < 1826 {
		return false
	}
	// A day and a half allows for any difference between time zones.
	return now.Year() < stripMinYear || !taken.After(now.Add(36*time.Hour))
}

func stripTaken(taken time.Time, size, width int) string {
	s := "Taken " + taken.Format("2 January 2006")
	if textW(s, size, reg) > width {
		s = "Taken " + taken.Format("2 Jan 2006")
	}
	return fitText(s, size, reg, width)
}

func stripDrawable(s string) bool {
	face(faceKey{med, stripScales[0].place}) // makes sure the font is loaded
	var b sfnt.Buffer
	for _, r := range s {
		if i, err := fonts[med].GlyphIndex(&b, r); r == utf8.RuneError || err != nil || i == 0 {
			return false
		}
	}
	return true
}

// stripPlaceParts tidies a comma separated place name, dropping repeats and any
// part the typeface cannot draw.
func stripPlaceParts(place string) []string {
	var parts []string
	for _, raw := range strings.Split(place, ",") {
		clean := strings.Map(func(r rune) rune {
			if unicode.IsSpace(r) {
				return ' '
			}
			if unicode.Is(unicode.Mn, r) || !unicode.IsPrint(r) {
				return -1
			}
			return r
		}, raw)
		s := strings.Join(strings.Fields(clean), " ")
		same := func(p string) bool { return strings.EqualFold(p, s) }
		if s != "" && stripDrawable(s) && !slices.ContainsFunc(parts, same) {
			parts = append(parts, s)
		}
	}
	return parts
}

// stripFitPlace shortens by meaning before it shortens by letters: the whole
// name, then its two ends, then the most specific part.
func stripFitPlace(parts []string, size, width int) string {
	if full := strings.Join(parts, ", "); textW(full, size, med) <= width {
		return full
	}
	if n := len(parts); n > 2 {
		if ends := parts[0] + ", " + parts[n-1]; textW(ends, size, med) <= width {
			return ends
		}
	}
	return fitText(parts[0], size, med, width)
}

// stripCaption returns the caption's lines, top first.
func stripCaption(parts []string, taken time.Time, dated, oneLine bool, width int, z stripScale) []stripLine {
	const located = "Photo location"
	var a, b stripLine
	if len(parts) == 0 {
		if !dated {
			return nil
		}
		a.text(stripTaken(taken, z.place, width), z.place, reg, 0, stripInk)
		return []stripLine{a}
	}
	note := located
	if dated {
		note = stripTaken(taken, z.note, width)
	}
	if !oneLine {
		a.text(stripFitPlace(parts, z.place, width), z.place, med, 0, stripInk)
		b.text(note, z.note, reg, 0, stripSoft)
		return []stripLine{a, b}
	}
	gap := z.note * 55 / 100
	rest := width - textW(note, z.note, reg) - textW("·", z.note, med) - 2*gap
	a.text(stripFitPlace(parts, z.place, rest), z.place, med, 0, stripInk)
	a.text("·", z.note, med, gap, stripSoft)
	a.text(note, z.note, reg, gap, stripSoft)
	return []stripLine{a}
}

// ---- drawing ----

func drawStrip(im *image.RGBA, opts stripOptions, now time.Time, taken time.Time, place string, weather stripWeather) {
	stripW, stripH := im.Rect.Dx(), im.Rect.Dy()
	stripBase := stripH - 54
	z := stripScales[clampi(opts.Size, 0, 2)]
	align := clampi(opts.Align, 0, 2)
	if stripW < 1000 && (opts.Date || opts.Place) {
		align = 1
	}
	centred := align == 1

	var clock stripLine
	if opts.Clock && now.Year() >= stripMinYear {
		clock = stripClock(now, opts.H12, z)
	}
	row := stripPresent(opts, now, weather, z)

	// The caption is given only the width the present leaves free.
	width := stripW - 2*stripMargin
	if used := max(clock.w, row.w); !centred {
		if used > 0 {
			width -= used + stripGutter
		}
		width = min(width, 600)
	}
	var parts []string
	if opts.Place {
		parts = stripPlaceParts(place)
	}
	caption := stripCaption(parts, taken, opts.Date && stripTakenOK(taken, now), centred, width, z)

	// Compose upwards from the shared baseline.
	var lines []stripLine
	y := stripBase
	for i := len(caption) - 1; i >= 0; i-- {
		l := caption[i]
		l.place(2-align, y, stripW)
		lines = append(lines, l)
		y -= z.note * 3 / 2
	}
	y = stripBase
	if centred && len(caption) > 0 {
		y -= stripCap(z.place) + z.gap
	}
	if row.w > 0 {
		row.place(align, y, stripW)
		lines = append(lines, row)
		y -= stripCap(z.row) + z.gap
	}
	if clock.w > 0 {
		clock.place(align, y, stripW)
		lines = append(lines, clock)
	}
	if len(lines) == 0 {
		return
	}

	top, light := stripH, 0
	for _, l := range lines {
		top = min(top, l.y+l.top)
		light = max(light, stripLight(im, image.Rect(l.x-8, l.y+l.top-8, l.x+l.w+8, l.y+10)))
	}
	// Bring the brightest tones behind the type down to a middle grey. A dark
	// photograph needs little and is given little.
	depth := clampf(1-98/float64(max(light, 1)), .24, .64)
	stripBurn(im, top, depth)

	// A close, faint shadow holds the edges against fine detail.
	edge := C{0, 0, 0, uint8(36 + 90*depth)}
	for i := range lines {
		lines[i].draw(im, 1+z.clock/100, &edge)
	}
	for i := range lines {
		lines[i].draw(im, 0, nil)
	}
}

// stripLight is the 90th percentile luminance of r, 0..255: bright enough to
// respect highlights, steady enough to ignore a few sparkles.
func stripLight(im *image.RGBA, r image.Rectangle) int {
	r = r.Intersect(im.Rect)
	var hist [256]int
	n := 0
	for y := r.Min.Y; y < r.Max.Y; y += 4 {
		for x := r.Min.X; x < r.Max.X; x += 4 {
			p := im.Pix[im.PixOffset(x, y):]
			hist[(uint32(p[0])*77+uint32(p[1])*150+uint32(p[2])*29)>>8]++
			n++
		}
	}
	left := n / 10
	for v := 255; v > 0; v-- {
		if left -= hist[v]; left < 0 {
			return v
		}
	}
	return 0
}

// stripBayer holds 8 x 8 ordered dither thresholds in 16 bit fixed point.
var stripBayer = func() (t [64]uint32) {
	for y := range 8 {
		for x := range 8 {
			v := 0
			for b := range 3 {
				v = v<<2 | ((x^y)>>b&1)<<1 | y>>b&1
			}
			t[y*8+x] = uint32(v)*1024 + 512
		}
	}
	return
}()

// stripBurn darkens the foot of the picture as a printer would, by scaling its
// own tones rather than laying grey on top, so colour survives. The ramp has no
// visible start or end, and dithering keeps skies and walls free of bands.
func stripBurn(im *image.RGBA, top int, depth float64) {
	stripW, stripH := im.Rect.Dx(), im.Rect.Dy()
	y0 := top - stripFeather
	y1 := top + (stripH-top)*3/10
	r := image.Rect(0, y0, stripW, stripH).Intersect(im.Rect)
	if r.Empty() {
		return
	}
	par(r.Dy(), func(a, b int) {
		for y := r.Min.Y + a; y < r.Min.Y+b; y++ {
			t := clampf(float64(y-y0)/float64(y1-y0), 0, 1)
			t = t * t * t * (t*(t*6-15) + 10)
			k := uint32(65536*(1-depth*t) + .5)
			if k >= 65536 {
				continue
			}
			o := im.PixOffset(r.Min.X, y)
			line := im.Pix[o : o+r.Dx()*4]
			dither := stripBayer[(y&7)*8 : (y&7)*8+8]
			for i := 0; i+3 < len(line); i += 4 {
				d := dither[i>>2&7]
				line[i] = uint8((uint32(line[i])*k + d) >> 16)
				line[i+1] = uint8((uint32(line[i+1])*k + d) >> 16)
				line[i+2] = uint8((uint32(line[i+2])*k + d) >> 16)
			}
		}
	})
}

// ---- weather icons, on the 24 unit grid ----

// stripPuffs are the three circles (x, y, radius) a cloud is made of.
var stripPuffs = [3][3]float64{{7, 14.5, 4}, {11.5, 10.5, 5.25}, {17.2, 14.7, 3.8}}

// stripCloud is one unbroken outline, scaled by k and then moved to x, y. The
// angles are where neighbouring puffs meet.
func stripCloud(x, y, k float64) path {
	puff := func(i int, from, to float64) path {
		c := stripPuffs[i]
		return arc(x+c[0]*k, y+c[1]*k, c[2]*k, from, to)
	}
	return join(puff(0, 90, 259.2), puff(1, 179.2, 364.7), puff(2, -97.1, 90), ln(x+7*k, y+18.5*k))
}

func stripSun(x, y, r, in, out float64) shape {
	s := shape{circ(x, y, r)}
	for i := range 8 {
		sin, cos := math.Sincos(float64(i) * math.Pi / 4)
		s = append(s, ln(x+in*cos, y+in*sin, x+out*cos, y+out*sin))
	}
	return s
}

func stripMoon(x, y, k float64) shape {
	return shape{join(arc(x, y, 9*k, 5, 265), arc(x+4.8*k, y-4.8*k, 7*k, 217, 53))}
}

// stripBehind removes what a cloud would hide, leaving a sliver of air around
// it. A ray is kept whole or not at all; curves are cut.
func stripBehind(s shape, x, y, k float64) shape {
	hidden := func(p [2]float64) bool {
		for _, c := range stripPuffs {
			if math.Hypot(p[0]-x-c[0]*k, p[1]-y-c[1]*k) < c[2]*k+1.5 {
				return true
			}
		}
		return false
	}
	var out shape
	for _, p := range s {
		if len(p.p) == 2 {
			if !hidden(p.p[0]) && !hidden(p.p[1]) {
				out = append(out, p)
			}
			continue
		}
		var run path
		cut := func() {
			if len(run.p) > 1 {
				out = append(out, run)
			}
			run = path{}
		}
		for i := 0; i+1 < len(p.p); i++ {
			a, b := p.p[i], p.p[i+1]
			for j := range 7 {
				t := float64(j) / 6
				q := [2]float64{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t}
				if hidden(q) {
					cut()
				} else {
					run.p = append(run.p, q)
				}
			}
		}
		cut()
	}
	return out
}

func stripFlake(x, y, r float64) shape {
	var s shape
	for i := range 3 {
		sin, cos := math.Sincos(float64(i)*math.Pi/3 + math.Pi/2)
		s = append(s, ln(x-r*cos, y-r*sin, x+r*cos, y+r*sin))
	}
	return s
}

// stripSky names and draws a WMO weather code; the shape is nil if the code is
// not one the forecast uses.
func stripSky(code int, day bool) (string, shape) {
	// Weather falls from a slightly smaller, higher cloud.
	under := func(parts ...path) shape {
		return append(shape{stripCloud(1.7, -2.6, .86)}, parts...)
	}
	drop := func(x float64) path { return ln(x+.7, 16.1, x-.7, 20.7) }
	dot := func(x, y float64) path { return circ(x, y, .4) }

	switch code {
	case 0, 1:
		if day {
			return "sun", stripSun(12, 12, 4.5, 7.4, 10)
		}
		return "moon", stripMoon(12, 12, .94)
	case 2:
		const x, y, k = 4.6, 6.6, .8
		if day {
			return "sun-cloud", append(stripBehind(stripSun(9.2, 9.5, 3.5, 5.6, 7.4), x, y, k), stripCloud(x, y, k))
		}
		return "moon-cloud", append(stripBehind(stripMoon(8.6, 9.3, .64), x, y, k), stripCloud(x, y, k))
	case 3:
		return "cloud", shape{stripCloud(0, 0, 1)}
	case 45, 48:
		return "fog", under(ln(4, 17, 20, 17), ln(7, 21, 17, 21))
	case 51, 53, 55:
		return "drizzle", under(ln(8, 16.2, 7.5, 17.8), ln(12.2, 19.2, 11.7, 20.8), ln(16.4, 16.2, 15.9, 17.8))
	case 61, 80:
		return "rain-light", under(drop(9.6), drop(14.6))
	case 63, 65, 81, 82:
		return "rain", under(drop(7.4), drop(12), drop(16.6))
	case 56, 57, 66, 67:
		return "sleet", append(under(drop(7.6)), stripFlake(15, 18.6, 2.8)...)
	case 71, 73, 75, 85, 86:
		return "snow", append(under(dot(6.4, 17.4), dot(17.6, 17.4)), stripFlake(12, 18.8, 2.9)...)
	case 77:
		return "grains", under(dot(8, 17), dot(12, 20), dot(16, 17))
	case 95:
		return "storm", under(ln(13, 15.6, 10.2, 19, 13.8, 19, 11, 22.4))
	case 96, 99:
		return "hail", under(ln(13, 15.6, 10.2, 19, 13.8, 19, 11, 22.4), dot(6.6, 18.2), dot(17.4, 18.2))
	}
	return "", nil
}
