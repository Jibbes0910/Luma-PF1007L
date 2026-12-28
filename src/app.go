package main

import (
	"image"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"time"
)

type screen int

const (
	scPlayer screen = iota
	scMenu
	scGallery
	scSlideshow
	scMemories
	scDisplay
	scConnect
	scSystem
	scCalib
)

type hit struct {
	r    image.Rectangle
	rad  int
	tap  func()
	long func()
	drag func(x, y float64, end bool)
	mute bool // no pressed highlight
}

// modal is one layer above the current screen.
type modal struct {
	draw  func()
	close func()
	swipe string // direction which dismisses it
}

type toast struct {
	text, action string
	act          func()
	until        time.Time
}

type effect struct {
	kind string // "", fade, slide, back
	dur  time.Duration
	at   time.Time
}

// App is owned by one goroutine. Others hand work over through post.
type App struct {
	phone   *phoneSession
	native  nativeEffect
	lastFPS float64
	lib     *Library
	st      *Store
	ld      *Loader
	pl      *Player
	fb      *fbDev
	tasks   chan func()
	nowFn   func() time.Time
	still   bool // previews: no motion, no background work

	im, old, nxt *image.RGBA
	th           Theme
	dirty        bool
	soft         time.Time
	fx           string
	fxDur        time.Duration
	run          effect
	painted      bool
	hits         []hit
	need         []ThumbReq

	screen screen
	tab    [9]int
	pages  map[string]int
	detail []Source
	modals []modal
	msg    toast
	cache  map[string][]*Photo
	flick  func(int) // page turn on the visible page

	controls bool
	ctlUntil time.Time
	playing  bool
	target   Slide
	slide    Slide // what frame shows
	frame    *Frame
	mode     string
	forward  bool
	due      time.Time
	kbAt     time.Time
	sig      string
	fellBack bool
	zoom     struct{ s, x, y float64 }

	off        bool
	motion     motionState
	tall       *image.RGBA
	wasSleep   bool
	awakeUntil time.Time
	level      int
	light      ambientState
	minute     int // whole minutes since 1970

	weather    stripWeather
	weatherOff bool
	demo       *demo
	lastFx     string

	g      gesture
	cal    *calibration
	trial  *trial
	info   SysInfo
	infoAt time.Time
	klog   []string
	inputs bool
	ready  bool

	scanning, again, scanned bool
	nextScan                 time.Time
	hashed                   int
	indexing                 int
}

func newApp(root, data string, interval int) *App {
	a := &App{lib: newLibrary(root, data), st: newStore(data, interval), ld: newLoader(), pl: newPlayer(uint64(time.Now().UnixNano())),
		tasks: make(chan func(), 256), nowFn: time.Now, im: canvas(), pages: map[string]int{}, cache: map[string][]*Photo{},
		playing: true, forward: true, dirty: true, level: -1, mode: "pure"}
	a.lib.user = &a.st.U
	a.zoom.s = 1
	a.ld.onFrame = func() { a.post(func() {}) }
	a.ld.onThumb = func() { a.post(a.softly) }
	a.ld.onHash = func(rel string, h uint64, left int) { a.post(func() { a.gotHash(rel, h, left) }) }
	fill(a.im, rect, C{0, 0, 0, 255})
	return a
}

func (a *App) post(f func())  { a.tasks <- f }
func (a *App) now() time.Time { return a.nowFn() }
func (a *App) save()          { a.st.Save(); a.dirty = true }

// softly redraws soon, folding bursts of thumbnails into one paint.
func (a *App) softly() {
	if a.soft.IsZero() {
		a.soft = a.now().Add(110 * time.Millisecond)
	}
}

// clock is the local time, or zero while the system clock is not set.
func (a *App) clock() time.Time {
	t := a.now()
	if t.Year() < 2024 {
		return time.Time{}
	}
	if z := a.st.S.Zone; z != 0 {
		return t.In(time.FixedZone("", z*60))
	}
	return t
}

func (a *App) safely(f func()) {
	defer func() {
		if r := recover(); r != nil {
			logf("recovered: %v %s", r, debug.Stack())
			a.screen, a.modals, a.detail, a.cal, a.controls = scPlayer, nil, nil, nil, false
			a.demo = nil
			a.g, a.run, a.fx, a.dirty = gesture{eat: a.g.on, on: a.g.on}, effect{}, "", true
		}
	}()
	f()
}

func (a *App) loop(touch <-chan rawFrame) {
	timer := time.NewTimer(0)
	for {
		a.safely(a.tick)
		timer.Reset(a.wait())
		select {
		case f := <-touch:
			a.safely(func() { a.onTouch(f) })
		case f := <-a.tasks:
			a.safely(f)
		case <-timer.C:
		}
		for i := 0; i < 48; i++ { // catch up before painting again
			select {
			case f := <-touch:
				a.safely(func() { a.onTouch(f) })
				continue
			case f := <-a.tasks:
				a.safely(f)
				continue
			default:
			}
			break
		}
	}
}

func (a *App) tick() {
	now := a.now()
	a.gestureTick(now)
	if s := a.phone; s != nil {
		if s.dead.Load() || s.expired() || s.showing && (a.screen != scConnect || len(a.modals) == 0 || a.off) {
			s.stop()
			a.phone = nil
			if s.showing && a.screen == scConnect && len(a.modals) > 0 {
				for len(a.modals) > 0 {
					a.pop()
				}
				a.say("Phone session closed", "", nil)
			} else {
				a.rescan()
			}
		} else if s.showing {
			a.g.last = now
		}
	}
	a.schedule(now)
	a.pollMotion(now)
	if a.trial != nil && now.After(a.trial.until) {
		a.endTrial(false)
	}
	if a.cal != nil && now.After(a.cal.until) {
		a.endCalibration()
	}
	if a.controls && !a.g.on && now.After(a.ctlUntil) {
		a.controls = false
		a.fade(140)
	}
	if a.msg.text != "" && now.After(a.msg.until) {
		a.msg = toast{}
		a.dirty = true
	}
	if a.idleUI() && now.Sub(a.g.last) > 4*time.Minute {
		a.home()
	}
	if !a.still && !a.off && (a.screen == scConnect || a.screen == scSystem) && now.Sub(a.infoAt) > 5*time.Second {
		a.infoAt = now
		a.fetchInfo()
	}
	if !a.nextScan.IsZero() && now.After(a.nextScan) {
		a.rescan()
	}
	a.demoTick(now)
	a.autoplay(now)
	a.ensure()
	a.pump()
	if c := a.clock(); !c.IsZero() && int(c.Unix()/60) != a.minute {
		a.minute = int(c.Unix() / 60)
		a.loadWeather()
		if a.stripLive() || a.screen != scPlayer || a.st.S.Mode == "clock" || a.st.S.Mode == "night" || a.st.S.Mode == "calendar" {
			a.dirty = true
		}
	}
	if !a.soft.IsZero() && !now.Before(a.soft) {
		a.soft, a.dirty = time.Time{}, true
	}
	if a.zooming(now) {
		a.dirty = true
	}
	a.sampleLight(now)
	want := a.brightness(now)
	if want != a.level && (a.screen == scDisplay || len(a.modals) > 0) {
		a.dirty = true
	}
	if want != 0 { // paint first when going dark, light last when waking
		a.paint()
	}
	if want != a.level && a.fb != nil {
		a.level = want
		if e := setBacklight(want); e != nil {
			logf("backlight: %v", e)
		}
	}
	if want == 0 {
		a.paint()
	}
}

func (a *App) idleUI() bool {
	return !a.off && a.cal == nil && a.trial == nil && (a.screen != scPlayer || len(a.modals) > 0)
}

// wait is the time until something has to happen without input.
func (a *App) wait() time.Duration {
	now := a.now()
	d := 20 * time.Second
	at := func(t time.Time) {
		if !t.IsZero() {
			d = min(d, t.Sub(now)+time.Millisecond)
		}
	}
	at(a.soft)
	at(a.nextScan)
	if a.g.on || a.g.tapAt.After(now) || !a.g.tapAt.IsZero() {
		d = min(d, 40*time.Millisecond)
	}
	if c := a.clock(); !c.IsZero() && (a.screen != scPlayer || a.st.S.Mode != "pure" || a.st.S.Sleep || a.stripLive()) {
		at(now.Add(time.Duration(60-c.Second())*time.Second - time.Duration(c.Nanosecond())))
	}
	if a.off {
		return max(d, 5*time.Millisecond)
	}
	at(a.motion.next)
	at(a.light.next)
	if a.awakeUntil.After(now) {
		at(a.awakeUntil)
	}
	if a.demo != nil {
		at(a.demo.next)
		if a.demo.stage == 1 {
			d = min(d, 40*time.Millisecond)
		}
	}
	if a.run.kind != "" {
		if a.fb.nativeOK() {
			at(a.native.next)
		} else {
			d = min(d, 12*time.Millisecond)
		}
	} else if a.zooming(now) {
		d = min(d, 90*time.Millisecond)
	}
	if a.controls {
		at(a.ctlUntil)
	}
	if a.msg.text != "" {
		at(a.msg.until)
	}
	if a.trial != nil {
		at(a.trial.until)
	}
	if a.cal != nil {
		at(a.cal.until)
	}
	if a.playing && a.screen == scPlayer && len(a.modals) == 0 && a.settled() {
		at(a.due)
	}
	if a.screen == scConnect || a.screen == scSystem {
		d = min(d, 5*time.Second)
	}
	if a.run.kind != "" && a.fb.nativeOK() {
		return max(time.Millisecond, d)
	}
	return max(d, 5*time.Millisecond)
}

// ---- playback ----

func (a *App) list() []*Photo {
	l := a.lib.Resolve(a.st.S.Source, a.clock())
	a.fellBack = false
	if len(l) == 0 && a.st.S.Source.Kind != "album" && a.st.S.Source.Kind != "albums" {
		l = a.lib.Resolve(Source{Kind: "all"}, time.Time{})
		a.fellBack = a.st.S.Source.Kind != "all" && len(l) > 0
	}
	if o := a.st.S.Orient; o != "all" {
		l = slices.DeleteFunc(l, func(p *Photo) bool { return p.shape() != o })
	}
	return l
}

func (a *App) configure() {
	s := &a.st.S
	a.pl.order, a.pl.avoid, a.pl.want, a.pl.mixed = s.Order, s.AvoidSimilar, 1, "single"
	a.pl.tall = s.Turn&1 != 0
	a.pl.once = s.Repeat == "off"
	switch s.Mode {
	case "wall":
		a.pl.want = 4
	case "pure", "clock":
		a.pl.mixed = s.Layout
	}
}

// restyle applies changed playback settings while keeping the current photo.
func (a *App) restyle() {
	a.configure()
	a.pl.Reshape(a.list())
	a.target = a.pl.Current()
	a.blankIfEmpty()
	a.unzoom()
	a.save()
}

// relist adopts library changes. The photo on screen stays if it still exists.
func (a *App) relist() {
	clear(a.cache)
	a.configure()
	l := a.list()
	if len(a.target) > 0 && !slices.ContainsFunc(a.target, func(p *Photo) bool { return !slices.Contains(l, p) }) {
		a.pl.Update(l)
	} else if p := a.lib.byRel[a.st.Last]; len(a.target) == 0 && a.st.S.Resume && p != nil && slices.Contains(l, p) {
		a.pl.Start(l, p)
		a.target = a.pl.Next()
	} else {
		a.pl.Reshape(l)
		a.target = a.pl.Current()
	}
	if len(l) == 0 {
		a.target, a.frame, a.slide = nil, nil, nil
	}
	a.dirty = true
}

func (a *App) playFrom(src Source, p *Photo) {
	if src.Kind == "hidden" {
		return
	}
	a.st.S.Source = src
	a.start(p)
	a.playing, a.forward = true, true
	a.save()
	a.home()
	if p != nil {
		a.showControls()
	}
	if a.fellBack {
		a.say("Nothing there right now, playing all photos", "", nil)
	} else if src.Kind != "all" {
		a.say("Playing "+a.lib.Title(src), "", nil)
	}
}

func (a *App) step(forward bool) {
	a.unzoom()
	a.forward = forward
	s := a.pl.Current()
	if forward {
		s = a.pl.Next()
	} else if s = a.pl.Prev(); s == nil {
		a.say("This is the first photo shown", "", nil)
		return
	}
	if s != nil {
		a.target = s
		a.due = a.now().Add(a.interval())
	} else if len(a.pl.list) > 0 { // repeat is off
		a.playing = false
		a.say("All photos have been shown", "Play again", a.restart)
	}
}

func (a *App) interval() time.Duration { return time.Duration(a.st.S.Interval) * time.Second }

// settled reports that the wanted slide is the one on screen.
func (a *App) settled() bool {
	return a.frame != nil && len(a.target) > 0 && a.frame.Key == a.req(a.target, 1).Key
}

func (a *App) autoplay(now time.Time) {
	hold := len(a.pl.list) < 2 || a.zoom.s != 1 || a.st.S.Mode == "night" || a.st.S.Repeat == "one" || a.demo != nil
	if a.playing && !a.off && a.screen == scPlayer && len(a.modals) == 0 && !hold &&
		!a.g.on && a.settled() && !now.Before(a.due) {
		a.step(true)
	} else if a.playing && !now.Before(a.due) && hold {
		a.due = now.Add(a.interval())
	}
}

func (a *App) ensure() {
	if a.off {
		return
	}
	if len(a.target) == 0 {
		if len(a.pl.list) == 0 {
			return
		}
		a.target = a.pl.Next()
		if len(a.target) == 0 { // the last photo of a single round went away
			a.pl.Start(a.pl.list, nil)
			a.target = a.pl.Next()
		}
	}
	q := []FrameReq{a.req(a.target, 1)}
	if a.zoom.s > 1 {
		q = append(q, a.req(a.target, 2))
	} else {
		if s := a.pl.PeekNext(); s != nil {
			q = append(q, a.req(s, 1))
		}
		if s := a.pl.PeekPrev(); s != nil {
			q = append(q, a.req(s, 1))
		}
	}
	sig := ""
	for _, r := range q {
		sig += r.Key + "\n"
	}
	if sig != a.sig {
		a.sig = sig
		a.ld.SetFrames(q)
	}
}

// pump shows the wanted frame as soon as a worker has finished it.
func (a *App) pump() {
	if a.off || len(a.target) == 0 {
		return
	}
	key := a.req(a.target, 1).Key
	if a.frame != nil && a.frame.Key == key {
		a.mode = a.st.S.Mode
		if a.zoom.s > 1 && a.soft.IsZero() && !a.still {
			if f := a.ld.Frame(a.req(a.target, 2).Key); f != nil && f.Im != nil && !a.g.sharp {
				a.g.sharp, a.dirty = true, true
			}
		}
		return
	}
	f := a.ld.Frame(key)
	if f == nil {
		return
	}
	if len(f.Bad) > 0 {
		for _, r := range f.Bad {
			if p := a.lib.byRel[r]; p != nil {
				p.Bad = true
			}
		}
		clear(a.cache)
		l := a.list()
		a.pl.Reshape(l)
		a.target, a.dirty = a.pl.Current(), true
		if len(l) == 0 {
			a.frame, a.slide = nil, nil
		}
		return
	}
	first := a.frame == nil
	a.frame, a.slide, a.mode = f, a.target, a.st.S.Mode
	a.due = a.now().Add(a.interval())
	a.dirty = true
	if !a.still && a.st.S.Resume {
		a.st.saveLast(a.slide[0].Rel, a.now())
	}
	if a.screen == scPlayer && !a.still {
		kind := a.transition()
		if first {
			kind = "fade"
		}
		a.fx, a.fxDur = kind, a.transitionDur()
		switch {
		case kind == "cut":
			a.fx, a.fxDur = "", 0
		case kind == "slide" && !a.forward:
			a.fx = "back"
		case kind == "wipe" && !a.forward:
			a.fx = "unwipe"
		}
		a.kbAt = a.now().Add(a.fxDur)
	}
}

const kbSpan = 9 * time.Second

// zooming is true while the gentle settle of a new photo is running.
func (a *App) zooming(now time.Time) bool {
	return a.st.S.Zoom && !a.still && !a.off && a.frame != nil && a.run.kind == "" && a.screen == scPlayer && len(a.modals) == 0 && !a.controls &&
		(a.mode == "pure" || a.mode == "clock") && a.zoom.s == 1 && now.Sub(a.kbAt) < kbSpan
}

func (a *App) settleScale() float64 {
	if !a.st.S.Zoom || a.still || a.mode != "pure" && a.mode != "clock" {
		return 1
	}
	t := clampf(float64(a.now().Sub(a.kbAt))/float64(kbSpan), 0, 1)
	return 1 + .05*(1-t)*(1-t)*(1-t)
}

func (a *App) unzoom() {
	if a.zoom.s != 1 {
		a.dirty = true
	}
	a.zoom.s, a.zoom.x, a.zoom.y = 1, 640, 400
	a.g.sharp = false
}

func (a *App) current() *Photo {
	if len(a.slide) == 0 {
		return nil
	}
	return a.slide[0]
}

func (a *App) toggleFavorite(p *Photo) {
	if p == nil {
		return
	}
	f := a.st.U.Favorites
	if f[p.Rel] {
		delete(f, p.Rel)
		a.say("Removed from favorites", "", nil)
	} else {
		f[p.Rel] = true
		a.say("Added to favorites", "", nil)
	}
	clear(a.cache)
	a.save()
}

func (a *App) hide(p *Photo) {
	if p == nil {
		return
	}
	a.st.U.Hidden[p.Rel] = true
	a.relist()
	a.save()
	a.say("Photo hidden", "Undo", func() {
		a.unhide(p)
		if a.screen == scPlayer && a.lib.byRel[p.Rel] == p {
			a.pl.Show(p)
			a.target = a.pl.Current()
		}
	})
}

func (a *App) unhide(p *Photo) {
	delete(a.st.U.Hidden, p.Rel)
	a.relist()
	a.save()
}

// ---- navigation ----

func (a *App) fade(ms int) {
	a.dirty = true
	if !a.still {
		a.fx, a.fxDur = "fade", time.Duration(ms)*time.Millisecond
	}
}

func (a *App) goTo(s screen) {
	a.screen, a.modals, a.detail, a.controls, a.demo = s, nil, nil, false, nil
	a.g.last = a.now()
	a.fade(180)
}

func (a *App) home() {
	if a.screen != scPlayer {
		a.due = a.now().Add(a.interval())
	}
	a.goTo(scPlayer)
}

func (a *App) push(m modal) {
	a.modals = append(a.modals, m)
	a.controls = false
	a.fade(150)
}

func (a *App) pop() {
	if n := len(a.modals); n > 0 {
		m := a.modals[n-1]
		a.modals = a.modals[:n-1]
		if m.close != nil {
			m.close()
		}
	}
	if a.screen == scPlayer && len(a.modals) == 0 {
		a.due = a.now().Add(a.interval())
	}
	a.fade(150)
}

func (a *App) open(s Source) { a.detail = append(a.detail, s); a.fade(150) }

func (a *App) showControls() {
	a.controls = true
	a.ctlUntil = a.now().Add(6 * time.Second)
	a.fade(140)
}

func (a *App) say(s, action string, act func()) {
	d := 2600 * time.Millisecond
	if act != nil {
		d = 7 * time.Second
	}
	a.msg = toast{s, action, act, a.now().Add(d)}
	a.dirty = true
}

// ---- power of the panel ----

func inSleep(m, from, to int) bool {
	if from <= to {
		return m >= from && m < to
	}
	return m >= from || m < to
}

func (a *App) schedule(now time.Time) {
	s, c := &a.st.S, a.clock()
	asleep := s.Sleep && !c.IsZero() && inSleep(c.Hour()*60+c.Minute(), s.SleepAt, s.WakeAt)
	if asleep && !a.wasSleep {
		a.awakeUntil = time.Time{}
	}
	if asleep && s.SleepAction == "off" && !a.off && !now.Before(a.awakeUntil) && a.cal == nil {
		a.sleep()
	}
	if !asleep && a.wasSleep && a.off {
		a.wake()
		a.awakeUntil = time.Time{}
	}
	a.wasSleep = asleep
}

func (a *App) sleep() {
	a.home()
	a.off, a.fx, a.run, a.msg = true, "", effect{}, toast{}
	a.dirty = true
}

func (a *App) wake() {
	a.off = false
	a.awakeUntil = a.now().Add(time.Duration(a.st.S.WakeFor) * time.Minute)
	a.due = a.now().Add(a.interval())
	a.dirty = true
}

// ---- painting ----

func (a *App) paint() {
	if a.off {
		if a.dirty {
			a.dirty = false
			fill(a.im, rect, C{0, 0, 0, 255})
			a.present(rect)
		}
		return
	}
	if !a.dirty && a.run.kind == "" {
		return
	}
	if a.fb.nativeOK() {
		a.paintNative()
		return
	}
	if a.dirty {
		a.dirty = false
		start := a.fx != "" && a.painted && !a.still
		if start {
			if a.old == nil {
				a.old, a.nxt = canvas(), canvas()
			}
			copy(a.old.Pix, a.im.Pix)
		}
		a.draw()
		a.painted = true
		if start {
			a.run = effect{a.fx, a.fxDur, a.now()}
		}
		a.fx = ""
		if a.run.kind != "" {
			copy(a.nxt.Pix, a.im.Pix)
		}
	}
	if a.run.kind != "" {
		t := float64(a.now().Sub(a.run.at)) / float64(a.run.dur)
		if t >= 1 {
			copy(a.im.Pix, a.nxt.Pix)
			a.run = effect{}
		} else {
			drawEffect(a.im, a.old, a.nxt, a.run.kind, t)
		}
	}
	a.present(rect)
}

func (a *App) present(r image.Rectangle) {
	if a.fb == nil {
		return
	}
	a.native.valid = false
	a.fb.Present(a.im, r, a.panelFlip())
	if !a.ready && a.inputs {
		a.ready = true
		markReady()
	}
}

// ---- library upkeep ----

func (a *App) rescan() {
	if a.scanning {
		a.again = true
		a.nextScan = a.now().Add(10 * time.Minute)
		return
	}
	a.scanning = true
	a.nextScan = a.now().Add(10 * time.Minute)
	if a.lib.Data != "" && !a.st.loaded && (len(files(a.lib.Root)) > 0 || mounted(filepath.Dir(a.lib.Root))) {
		a.st.Load()
		clear(a.cache)
	}
	known := make(map[string]Meta, len(a.lib.Photos))
	for _, p := range a.lib.Photos {
		m := p.Meta
		if !p.Clocked {
			m.Taken = time.Time{}
		}
		known[p.Rel] = m
	}
	work := func() { scan(a.lib.Root, a.lib.Data, known, func(r scanResult) { a.post(func() { a.gotScan(r) }) }) }
	if a.still {
		work()
	} else {
		go work()
	}
}

func (a *App) gotScan(r scanResult) {
	if len(r.rels) == 0 {
		a.nextScan = a.now().Add(15 * time.Second) // volume may still be mounting
	}
	changed := len(r.rels) != len(a.lib.Photos)
	for _, p := range a.lib.Photos {
		if m, ok := r.metas[p.Rel]; !ok || m.Mod != p.Mod || m.Size != p.Size {
			changed = true
			a.ld.Forget()
			break
		}
	}
	a.lib.Set(r.metas, r.rels, r.dates, r.places)
	for _, p := range a.lib.Photos {
		p.Also = nil
		for _, album := range r.shared[p.Rel] {
			if validFolder(album) && !p.inAlbum(album) {
				p.Also = append(p.Also, album)
			}
		}
	}
	a.relist()
	if !r.done {
		return
	}
	a.scanning, a.scanned = false, true
	if len(r.rels) > 0 {
		a.nextScan = a.now().Add(10 * time.Minute)
	}
	if changed {
		a.lib.saveIndex()
	}
	if a.again {
		a.again = false
		a.rescan()
	}
	if a.still {
		return
	}
	a.loadWeather()
	var idle []ThumbReq
	keep := map[string]bool{}
	for _, p := range a.lib.Photos {
		keep[p.thumbName()] = true
		if p.Hash == 0 {
			idle = append(idle, a.thumbReq(p))
		}
	}
	a.indexing = len(idle)
	a.ld.SetIdle(idle)
	if a.lib.Data != "" && len(keep) > 0 && changed {
		go sweepThumbs(filepath.Join(a.lib.Data, "thumbs"), keep)
	}
}

func (a *App) gotHash(rel string, h uint64, left int) {
	if p := a.lib.byRel[rel]; p != nil {
		p.Hash = h
	}
	a.hashed++
	a.indexing = left
	if left == 0 || a.hashed%100 == 0 {
		a.lib.saveIndex()
	}
}

func (a *App) thumbReq(p *Photo) ThumbReq {
	q := ThumbReq{Rel: p.Rel, Path: p.Path}
	if a.lib.Data != "" {
		q.File = filepath.Join(a.lib.Data, "thumbs", p.thumbName())
	}
	return q
}

func (a *App) fetchInfo() {
	photos := filepath.Dir(a.lib.Root)
	go func() {
		i, k := readInfo(photos), kernelLog()
		a.post(func() { a.info, a.klog, a.dirty = i, k, true })
	}()
}

// photosOf caches resolved sources until the library or its marks change.
func (a *App) photosOf(s Source) []*Photo {
	c := a.clock()
	k := strings.Join([]string{s.Kind, s.Name, c.Format("20060102")}, "|")
	l, ok := a.cache[k]
	if !ok {
		l = a.lib.Resolve(s, c)
		a.cache[k] = l
	}
	return l
}
