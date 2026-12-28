package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"math"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func fakePhotos(n int) []*Photo {
	var l []*Photo
	for i := 0; i < n; i++ {
		l = append(l, &Photo{Rel: fmt.Sprintf("A/%04d.jpg", i), Album: "A", Meta: Meta{W: 3, H: 2}})
	}
	return l
}

func TestShuffleNeverRepeatsInCycle(t *testing.T) {
	l := fakePhotos(500)
	p := newPlayer(1)
	p.order, p.avoid = "shuffle", true
	p.Start(l, l[7])
	seen := map[string]int{}
	for i := 0; i < 500; i++ {
		if i == 300 { // a rescan and a peek must not disturb the cycle
			p.PeekNext()
			p.Update(l)
		}
		s := p.Next()
		if i == 0 && s[0] != l[7] {
			t.Fatal("did not start at the chosen photo")
		}
		seen[s[0].Rel]++
	}
	if len(seen) != 500 {
		t.Fatalf("%d of 500 shown", len(seen))
	}
	if p.Next() == nil {
		t.Fatal("no second cycle")
	}
}

func TestLookAlikesAreSeparated(t *testing.T) {
	l := fakePhotos(60)
	for i, p := range l {
		p.Hash = uint64(0xffff) << (16 * (i / 15)) // four groups of twins
	}
	for i := 0; i < 20; i++ {
		l = append(l, &Photo{Rel: fmt.Sprintf("B/%d.jpg", i), Album: "B"})
	}
	p := newPlayer(3)
	p.order, p.avoid = "shuffle", true
	p.Start(l, nil)
	a, b := p.Next()[0], p.Next()[0]
	if similar(a, b) {
		t.Fatal("look-alikes back to back at the start of a deck")
	}
}

func TestDateOrderAndPrevious(t *testing.T) {
	l := fakePhotos(3)
	l[2].Taken = time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
	p := newPlayer(1)
	p.order = "date"
	p.Start(l, nil)
	if p.Next()[0] != l[2] || p.Next()[0] != l[0] || p.Prev()[0] != l[2] || p.Next()[0] != l[0] {
		t.Fatal("order")
	}
}

func TestHidingCurrentMovesOn(t *testing.T) {
	l := fakePhotos(4)
	p := newPlayer(1)
	p.order = "album"
	p.Start(l, nil)
	p.Next()
	p.Next()
	p.Reshape([]*Photo{l[0], l[2], l[3]})
	if s := p.Current(); s == nil || s[0] != l[2] {
		t.Fatalf("got %v", s)
	}
	p.Reshape(nil)
	if p.Next() != nil {
		t.Fatal("empty list")
	}
}

func TestTouchMapping(t *testing.T) {
	x, y := defaultCalib.point(rawPt{0, 639}, false)
	if x > 1e-6 || y > 1e-6 {
		t.Fatal(x, y)
	}
	x, y = defaultCalib.point(rawPt{0, 639}, true)
	if x < 1278.99 || y < 798.99 {
		t.Fatal("half turn", x, y)
	}
	// A panel with exchanged and mirrored axes is recovered from four corners.
	for _, flip := range []bool{false, true} {
		var raw [4]rawPt
		for i, c := range calTargets {
			u, v := c[0]/1280, c[1]/800
			raw[i] = rawPt{int(v*900 + 20), int((1 - u) * 600)}
		}
		c, ok := fitCalib(raw, flip)
		if !ok || !c.Swap {
			t.Fatal("fit", c, ok)
		}
		x, y := c.point(rawPt{int(.5*900 + 20), 300}, flip)
		if math.Abs(x-640) > 4 || math.Abs(y-400) > 4 {
			t.Fatal("centre", x, y)
		}
	}
	if _, ok := fitCalib([4]rawPt{{5, 5}, {6, 6}, {5, 6}, {6, 5}}, false); ok {
		t.Fatal("accepted four touches in one place")
	}
}

func TestTouchDecoder(t *testing.T) {
	var b bytes.Buffer
	ev := func(typ, code uint16, v int32) {
		var e [16]byte
		binary.LittleEndian.PutUint16(e[8:], typ)
		binary.LittleEndian.PutUint16(e[10:], code)
		binary.LittleEndian.PutUint32(e[12:], uint32(v))
		b.Write(e[:])
	}
	ev(3, 47, 0)
	ev(3, 57, 9)
	ev(3, 53, 100)
	ev(3, 54, 200)
	ev(3, 47, 1)
	ev(3, 57, 10)
	ev(3, 53, 300)
	ev(3, 54, 400)
	ev(1, 330, 1)
	ev(0, 0, 0)
	ev(3, 57, -1)
	ev(0, 0, 0)
	ev(3, 47, 0)
	ev(3, 57, -1)
	ev(1, 330, 0)
	ev(0, 0, 0)
	ch := make(chan rawFrame, 8)
	decodeTouch(&b, ch)
	want := []int{2, 1, 0}
	for _, n := range want {
		f := <-ch
		if len(f.pts) != n {
			t.Fatalf("want %d contacts, got %v", n, f)
		}
		if n == 1 && f.pts[0] != (rawPt{100, 200}) {
			t.Fatal(f)
		}
	}
}

func TestFramebufferMapping(t *testing.T) {
	im := canvas()
	for y := 0; y < 800; y++ {
		for x := 0; x < 1280; x++ {
			p := im.Pix[im.PixOffset(x, y):]
			p[0], p[1], p[2], p[3] = uint8(x), uint8(y), uint8(x>>8<<4|y>>8), 255
		}
	}
	for _, width := range []int{800, 1280} {
		for _, flip := range []bool{false, true} {
			h := 1024000 / width
			d := &fbDev{mem: make([]byte, width*4*h), stride: width * 4, bpp: 4, width: width, height: h, turned: flip}
			d.Present(im, image.Rect(0, 0, 700, 800), false)
			d.Present(im, image.Rect(700, 0, 1280, 333), false)
			d.Present(im, image.Rect(700, 333, 1280, 800), false)
			for y := 0; y < 800; y += 7 {
				for x := 0; x < 1280; x += 3 {
					a, b := x, y
					if width == 800 {
						a, b = 799-y, x
					}
					if flip {
						a, b = width-1-a, h-1-b
					}
					c, m := im.RGBAAt(x, y), d.mem[b*d.stride+a*4:]
					if m[0] != c.B || m[1] != c.G || m[2] != c.R {
						t.Fatalf("width %d flip %v at %d,%d", width, flip, x, y)
					}
				}
			}
		}
	}
}

func TestSleepWindow(t *testing.T) {
	if !inSleep(30, 1380, 420) || inSleep(600, 1380, 420) || !inSleep(800, 780, 840) || inSleep(840, 780, 840) || inSleep(5, 60, 60) {
		t.Fatal("window")
	}
}

func TestAges(t *testing.T) {
	d := func(s string) time.Time { v, _ := time.Parse("2006-01-02", s); return v }
	if ageOn(d("2018-03-02"), d("2020-03-01")) != 1 || ageOn(d("2018-03-02"), d("2020-03-02")) != 2 || ageOn(d("2018-03-02"), d("2018-03-01")) != -1 {
		t.Fatal("ageOn")
	}
	if s := ageLabel(Person{Name: "X", Birth: "2018-03-02"}, d("2018-05-01")); s != "X, 1 month" {
		t.Fatal(s)
	}
}

func TestEXIFDate(t *testing.T) {
	b := []byte("II*\x00\x08\x00\x00\x00")
	entry := func(tag, typ uint16, n, v uint32) {
		b = binary.LittleEndian.AppendUint16(b, tag)
		b = binary.LittleEndian.AppendUint16(b, typ)
		b = binary.LittleEndian.AppendUint32(b, n)
		b = binary.LittleEndian.AppendUint32(b, v)
	}
	b = append(b, 1, 0)
	entry(0x8769, 4, 1, 26)
	b = append(b, 0, 0, 0, 0) // next directory
	b = append(b, 1, 0)       // at 26
	entry(0x9003, 2, 20, 44)
	b = append(b, 0, 0, 0, 0)
	b = append(b, "2019:06:14 10:11:12\x00"...)
	var m Meta
	parseEXIF(b, &m)
	if m.Taken.Format("2006-01-02 15:04:05") != "2019-06-14 10:11:12" {
		t.Fatal(m.Taken)
	}
	for i := range b { // truncated files must never panic
		parseEXIF(b[:i], &m)
	}
}

func TestSettingsSurviveAndRecover(t *testing.T) {
	dir := filepath.Join(t.TempDir(), ".luma")
	s := newStore(dir, 45)
	s.Save() // not loaded yet: must not write
	if _, e := os.Stat(dir); e == nil {
		t.Fatal("wrote before load")
	}
	s.Load()
	if s.S.Interval != 45 {
		t.Fatal("card interval ignored")
	}
	s.S.Interval, s.S.Brightness = 90, 3
	s.U.Hidden["A/1.jpg"] = true
	s.Save()
	if e := s.Flush(); e != nil {
		t.Fatal(e)
	}
	r := newStore(dir, 30)
	r.Load()
	if r.S.Interval != 90 || r.S.Brightness != 3 || !r.U.Hidden["A/1.jpg"] {
		t.Fatal("not restored")
	}
	os.WriteFile(filepath.Join(dir, "settings.json"), []byte("{broken"), 0600)
	q := newStore(dir, 30)
	q.Load()
	if q.S.Interval != 30 || !q.U.Hidden["A/1.jpg"] {
		t.Fatal("damage spread")
	}
	if _, e := os.Stat(filepath.Join(dir, "settings.json.damaged")); e != nil {
		t.Fatal("damaged file discarded")
	}
}

func testApp(t *testing.T) *App {
	t.Helper()
	dir := t.TempDir()
	if e := writeSamples(dir, 8); e != nil {
		t.Fatal(e)
	}
	return previewApp(dir, true)
}

// Every view renders, and every touch target is on screen and big enough.
func TestEveryView(t *testing.T) {
	a := testApp(t)
	for _, s := range a.shots() {
		a.reset()
		s.set()
		a.settle()
		if a.screen == scPlayer && a.frame == nil {
			t.Errorf("%s: no photo", s.name)
		}
		for _, h := range a.hits {
			if !h.r.In(rect) && !h.mute && h.drag == nil {
				t.Errorf("%s: target %v leaves the screen", s.name, h.r)
			}
			if h.r.Dx() < 56 || h.r.Dy() < 56 {
				t.Errorf("%s: target %v is too small", s.name, h.r)
			}
		}
	}
}

func TestGestures(t *testing.T) {
	a := testApp(t)
	a.reset()
	now := previewNow
	a.nowFn = func() time.Time { return now }
	a.settle()
	at := func(x, y int) rawFrame { return rawFrame{pts: []rawPt{{x * 959 / 1280, 639 - y*639/800}}} }
	pass := func(ms int) { now = now.Add(time.Duration(ms) * time.Millisecond); a.tick(); a.settle() }
	tap := func(x, y int) { a.onTouch(at(x, y)); a.onTouch(rawFrame{}) }

	tap(640, 300)
	if a.controls {
		t.Fatal("single tap did not wait for a double")
	}
	pass(300)
	if !a.controls {
		t.Fatal("tap did not show controls")
	}
	pass(7000)
	if a.controls {
		t.Fatal("controls stayed")
	}
	p := a.current()
	was := a.st.U.Favorites[p.Rel]
	tap(640, 300)
	tap(642, 304)
	if a.st.U.Favorites[p.Rel] == was {
		t.Fatal("double tap")
	}
	pass(300)
	a.onTouch(at(640, 600))
	a.onTouch(at(640, 300))
	a.onTouch(rawFrame{})
	pass(10)
	if len(a.modals) != 1 {
		t.Fatal("swipe up")
	}
	a.pop()
	before := a.target[0]
	a.onTouch(at(900, 400))
	a.onTouch(at(400, 400))
	a.onTouch(rawFrame{})
	if a.target[0] == before {
		t.Fatal("swipe left")
	}
	a.onTouch(at(300, 300))
	pass(700)
	if a.screen != scMenu {
		t.Fatal("long press")
	}
	pass(6000)
	if a.cal == nil {
		t.Fatal("rescue hold")
	}
	a.onTouch(rawFrame{})
	for _, c := range calTargets {
		a.onTouch(at(int(c[0]), int(c[1])))
		a.onTouch(rawFrame{})
	}
	if a.trial == nil {
		t.Fatal("calibration did not finish")
	}
	pass(16000)
	if a.trial != nil || a.st.S.Cal != defaultCalib {
		t.Fatal("unconfirmed calibration kept")
	}
	a.sleep()
	pass(10)
	a.onTouch(at(640, 400))
	a.onTouch(rawFrame{})
	pass(400)
	if a.off || a.controls {
		t.Fatal("waking touch")
	}
}

func TestControlSocketAPI(t *testing.T) {
	a := testApp(t)
	a.reset()
	a.settle()
	stop := make(chan bool)
	defer close(stop)
	go func() {
		for {
			select {
			case f := <-a.tasks:
				f()
			case <-stop:
				return
			}
		}
	}()
	call := func(method, url string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		a.handler().ServeHTTP(w, httptest.NewRequest(method, url, nil))
		return w
	}
	var m map[string]any
	if w := call("GET", "/status"); w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &m) != nil || m["photos"] != float64(len(samples)) {
		t.Fatal(w.Code, w.Body)
	}
	if w := call("GET", "/preview"); w.Code != 200 || !bytes.HasPrefix(w.Body.Bytes(), []byte("\x89PNG")) {
		t.Fatal("preview")
	}
	if call("POST", "/action?name=pause").Code != 200 || call("POST", "/action?name=reboot").Code != 400 || call("GET", "/action?name=next").Code != 405 {
		t.Fatal("actions")
	}
}
