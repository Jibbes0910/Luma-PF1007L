package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

// Source names a set of photos: all, favorites, hidden, album, collection,
// month, year, best, today, week, person or age.
type Source struct {
	Kind string `json:"kind"`
	Name string `json:"name,omitempty"`
}

// Look is how a single photo meets the screen. Albums may have their own.
type Look struct {
	Backing  string `json:"backing"`   // fill crops, black and blur fit
	Portrait string `json:"portrait"`  // same, or a backing just for portraits
	CropX    int    `json:"crop_x"`    // percent, 0 keeps the left edge
	CropY    int    `json:"crop_y"`    // percent, 0 keeps the top edge
	CropZoom int    `json:"crop_zoom"` // percent, 100 crops no more than needed
}

var defaultLook = Look{Backing: "fill", Portrait: "same", CropX: 50, CropY: 50, CropZoom: 100}

func (l *Look) sanitize() {
	if !slices.Contains(backings, l.Backing) {
		l.Backing = defaultLook.Backing
	}
	if !slices.Contains(portraits, l.Portrait) {
		l.Portrait = defaultLook.Portrait
	}
	l.CropX, l.CropY = clampi(l.CropX, 0, 100), clampi(l.CropY, 0, 100)
	l.CropZoom = clampi(l.CropZoom, 100, 200)
}

const (
	settingsVersion = 2 // 2 made Fill screen the default
	maxInterval     = 7 * 86400
)

type Settings struct {
	Look
	Version        int    `json:"version"`
	Interval       int    `json:"interval"`
	Order          string `json:"order"`
	Orient         string `json:"orientation"`
	Repeat         string `json:"repeat"`
	Resume         bool   `json:"resume"`
	Transition     string `json:"transition"`
	TransitionMS   int    `json:"transition_ms"`
	Zoom           bool   `json:"gentle_zoom"`
	Layout         string `json:"layout"`
	Rounded        bool   `json:"rounded_pairs"`
	AvoidSimilar   bool   `json:"avoid_similar"`
	Captions       bool   `json:"captions"`
	Ages           bool   `json:"ages"`
	Mode           string `json:"mode"`
	Theme          string `json:"theme"`
	Accent         string `json:"accent"`
	AutoBrightness bool   `json:"auto_brightness"`
	Brightness     int    `json:"brightness"`
	Night          int    `json:"night_brightness"`
	Sleep          bool   `json:"sleep"`
	SleepAt        int    `json:"sleep_at"`
	WakeAt         int    `json:"wake_at"`
	WakeFor        int    `json:"wake_for"`
	SleepAction    string `json:"sleep_action"`
	SleepLevel     int    `json:"sleep_brightness"`
	RotationLock   bool   `json:"rotation_lock"`
	Turn           int    `json:"turn"`
	PortraitFlip   bool   `json:"portrait_flip"`
	Flip           bool   `json:"flip"`
	Clock24        bool   `json:"clock24"`
	Zone           int    `json:"zone_minutes"`
	Source         Source `json:"source"`
	Cal            Calib  `json:"touch"`

	StripOn bool         `json:"strip_on"`
	Strip   stripOptions `json:"strip"` // H12 follows Clock24
}

type Person struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Birth string `json:"birth"`
	Album string `json:"album,omitempty"`
}

func (p Person) born() time.Time { t, _ := time.Parse("2006-01-02", p.Birth); return t }

type Collection struct {
	Name   string   `json:"name"`
	Photos []string `json:"photos"`
}

type UserData struct {
	Favorites   map[string]bool `json:"favorites"`
	Hidden      map[string]bool `json:"hidden"`
	People      []Person        `json:"people"`
	Collections []Collection    `json:"collections"`
	Looks       map[string]Look `json:"looks,omitempty"` // by album
}

var (
	orders      = []string{"shuffle", "date", "album", "newest"}
	orients     = []string{"all", "landscape", "portrait", "square"}
	repeats     = []string{"all", "one", "off"}
	transitions = []string{"fade", "slide", "cut", "black", "wipe", "shuffle"}
	backings    = []string{"blur", "black", "fill"}
	portraits   = []string{"same", "fill", "blur", "black"}
	sleepActs   = []string{"off", "dim"}
	layouts     = []string{"single", "pair", "mosaic"}
	modes       = []string{"pure", "clock", "wall", "mat", "night", "calendar"}
	modeNames   = []string{"Pure photo", "Ambient clock", "Gallery wall", "Art mat", "Nightstand", "Calendar"}
	modeIcons   = []string{"gallery", "clock", "wall", "mat", "moon", "calendar"}
	themes      = []string{"auto", "dark", "light"}
	accents     = []string{"warm", "photo"}
)

func defaults(interval int) Settings {
	return Settings{Look: defaultLook, Version: settingsVersion, Interval: interval, Order: "shuffle", Orient: "all", Repeat: "all", Resume: true,
		Transition: "fade", TransitionMS: 900, Layout: "single", AvoidSimilar: true,
		Ages: true, Mode: "pure", Theme: "auto", Accent: "warm", RotationLock: true, AutoBrightness: true, Brightness: 8, Night: 1, SleepAt: 23 * 60, WakeAt: 7 * 60, WakeFor: 15,
		SleepAction: "off", SleepLevel: 1, Clock24: true, Source: Source{Kind: "all"}, Cal: defaultCalib,
		StripOn: true, Strip: stripOptions{Clock: true, Temp: true}}
}

func (s *Settings) sanitize(interval int) {
	s.Turn &= 3
	d := defaults(interval)
	pick := func(v *string, ok []string, def string) {
		if !slices.Contains(ok, *v) {
			*v = def
		}
	}
	pick(&s.Order, orders, d.Order)
	pick(&s.Transition, transitions, d.Transition)
	pick(&s.Orient, orients, d.Orient)
	pick(&s.Repeat, repeats, d.Repeat)
	pick(&s.SleepAction, sleepActs, d.SleepAction)
	pick(&s.Layout, layouts, d.Layout)
	pick(&s.Mode, modes, d.Mode)
	pick(&s.Theme, themes, d.Theme)
	pick(&s.Accent, accents, d.Accent)
	s.Look.sanitize()
	if s.Interval < 3 || s.Interval > maxInterval {
		s.Interval = interval
	}
	s.TransitionMS = clampi(s.TransitionMS, 200, 5000)
	s.SleepLevel = clampi(s.SleepLevel, 1, 10)
	s.Strip.Size, s.Strip.Align = clampi(s.Strip.Size, 0, 2), clampi(s.Strip.Align, 0, 2)
	s.Brightness = clampi(s.Brightness, 1, 10)
	s.Night = clampi(s.Night, 1, 10)
	s.SleepAt = clampi(s.SleepAt, 0, 1439)
	s.WakeAt = clampi(s.WakeAt, 0, 1439)
	s.WakeFor = clampi(s.WakeFor, 1, 240)
	s.Zone = clampi(s.Zone, -12*60, 14*60)
	if s.Source.Kind == "" || s.Source.Kind == "hidden" {
		s.Source = d.Source
	}
	if s.Cal.AX == 0 || s.Cal.AY == 0 {
		s.Cal = d.Cal
	}
}

// Store owns persistent state. An empty dir keeps everything in memory.
type Store struct {
	S    Settings
	U    UserData
	Last string // photo to resume with

	lastAt   time.Time
	dir      string
	interval int
	loaded   bool

	mu   sync.Mutex
	pend map[string][]byte
	err  error
	wake chan struct{}
	wmu  sync.Mutex
}

func newStore(dir string, interval int) *Store {
	s := &Store{dir: dir, interval: interval, S: defaults(interval), pend: map[string][]byte{}, wake: make(chan struct{}, 1)}
	s.U.fix()
	return s
}

func (u *UserData) fix() {
	if u.Favorites == nil {
		u.Favorites = map[string]bool{}
	}
	if u.Hidden == nil {
		u.Hidden = map[string]bool{}
	}
	if u.Looks == nil {
		u.Looks = map[string]Look{}
	}
	for k, l := range u.Looks {
		l.sanitize()
		u.Looks[k] = l
	}
}

// Load must only be called once the photo volume is really there, so defaults
// never replace saved data on a late mount.
func (s *Store) Load() {
	if s.loaded || s.dir == "" {
		return
	}
	if e := os.MkdirAll(s.dir, 0755); e != nil {
		logf("settings: %v", e)
		return
	}
	set := defaults(s.interval)
	set.Version = 0 // files from before versions do not name one
	if !s.read("settings.json", &set) {
		set = defaults(s.interval)
	}
	if set.Version < 2 && set.Backing == "blur" { // the old default, not a choice
		set.Backing = defaultLook.Backing
	}
	set.Version = settingsVersion
	set.sanitize(s.interval)
	var u UserData
	if !s.read("library.json", &u) {
		u = UserData{}
	}
	u.fix()
	s.read("resume.json", &s.Last)
	s.S, s.U, s.loaded = set, u, true
}

// saveLast remembers the photo on screen, at most every five minutes to spare
// the flash.
func (s *Store) saveLast(rel string, now time.Time) {
	if rel == s.Last || !s.lastAt.IsZero() && now.Sub(s.lastAt) < 5*time.Minute {
		return
	}
	s.Last, s.lastAt = rel, now
	s.queue("resume.json", rel)
}

func (s *Store) read(name string, v any) bool {
	p := filepath.Join(s.dir, name)
	b, e := os.ReadFile(p)
	if errors.Is(e, fs.ErrNotExist) {
		return false
	}
	if e == nil {
		e = json.Unmarshal(b, v)
	}
	if e != nil {
		logf("%s unreadable, kept as %s.damaged: %v", name, name, e)
		os.Rename(p, p+".damaged")
		return false
	}
	return true
}

// Save queues both documents; the writer goroutine coalesces bursts.
func (s *Store) Save() {
	s.queue("settings.json", s.S)
	s.queue("library.json", s.U)
}

func (s *Store) queue(name string, v any) {
	if !s.loaded {
		return
	}
	b, e := json.MarshalIndent(v, "", " ")
	if e != nil {
		logf("save %s: %v", name, e)
		return
	}
	s.mu.Lock()
	s.pend[name] = b
	s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *Store) writer() {
	for range s.wake {
		time.Sleep(500 * time.Millisecond)
		if e := s.Flush(); e != nil {
			logf("save failed: %v", e)
		}
	}
}

func (s *Store) Flush() error {
	s.wmu.Lock()
	defer s.wmu.Unlock()
	s.mu.Lock()
	todo := s.pend
	s.pend = map[string][]byte{}
	s.mu.Unlock()
	var first error
	for name, b := range todo {
		if e := atomicWrite(filepath.Join(s.dir, name), b); e != nil {
			if first == nil {
				first = e
			}
			s.mu.Lock()
			if _, newer := s.pend[name]; !newer {
				s.pend[name] = b // retried with the next save
			}
			s.mu.Unlock()
		}
	}
	s.mu.Lock()
	s.err = first
	s.mu.Unlock()
	return first
}

func (s *Store) Err() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.err
}

func atomicWrite(p string, b []byte) error {
	f, e := os.CreateTemp(filepath.Dir(p), ".tmp-*")
	if e != nil {
		return e
	}
	tmp := f.Name()
	_, e = f.Write(b)
	if e == nil {
		e = f.Sync()
	}
	if c := f.Close(); e == nil {
		e = c
	}
	if e == nil {
		e = os.Rename(tmp, p)
	}
	if e != nil {
		os.Remove(tmp)
		return e
	}
	if d, e := os.Open(filepath.Dir(p)); e == nil {
		d.Sync()
		d.Close()
	}
	return nil
}
