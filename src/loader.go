package main

import (
	"bufio"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

type ThumbReq struct{ Rel, Path, File string }

type thumbEnt struct {
	im   *image.RGBA // nil when the photo cannot be decoded
	used int64
}

const thumbBudget = 20 << 20

// Loader decodes on two workers: one for full frames, one for thumbnails and,
// at a gentle pace, the look-alike index. Requests are replaced, not queued, so
// work for screens already left is dropped.
type Loader struct {
	mu     sync.Mutex
	c      *sync.Cond
	wantF  []FrameReq
	frames map[string]*Frame
	wantT  []ThumbReq
	thumbs map[string]*thumbEnt
	bytes  int
	tick   int64
	idle   []ThumbReq
	resume time.Time

	onFrame func()
	onThumb func()
	onHash  func(rel string, h uint64, left int)
}

func newLoader() *Loader {
	l := &Loader{frames: map[string]*Frame{}, thumbs: map[string]*thumbEnt{}, onFrame: func() {}, onThumb: func() {}, onHash: func(string, uint64, int) {}}
	l.c = sync.NewCond(&l.mu)
	return l
}

func (l *Loader) start() {
	go func() {
		for {
			if !l.stepFrame() {
				l.mu.Lock()
				if l.nextFrame() == nil {
					l.c.Wait()
				}
				l.mu.Unlock()
			}
		}
	}()
	go func() {
		for {
			if l.stepThumb() {
				continue
			}
			t := time.Now()
			if l.stepIdle() {
				time.Sleep(min(3*time.Second, 2*time.Since(t)))
				continue
			}
			l.mu.Lock()
			if len(l.wantT) == 0 && len(l.idle) == 0 {
				l.c.Wait()
				l.mu.Unlock()
			} else {
				l.mu.Unlock()
				time.Sleep(200 * time.Millisecond)
			}
		}
	}()
}

func (l *Loader) SetFrames(q []FrameReq) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.wantF = q
	for k := range l.frames {
		if !slices.ContainsFunc(q, func(r FrameReq) bool { return r.Key == k }) {
			delete(l.frames, k)
		}
	}
	l.c.Broadcast()
}

func (l *Loader) Frame(key string) *Frame {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.frames[key]
}

func (l *Loader) nextFrame() *FrameReq { // locked
	for i := range l.wantF {
		if l.frames[l.wantF[i].Key] == nil {
			q := l.wantF[i]
			return &q
		}
	}
	return nil
}

func (l *Loader) stepFrame() bool {
	l.mu.Lock()
	q := l.nextFrame()
	l.mu.Unlock()
	if q == nil {
		return false
	}
	f := safeCompose(*q)
	l.mu.Lock()
	if slices.ContainsFunc(l.wantF, func(r FrameReq) bool { return r.Key == q.Key }) {
		l.frames[q.Key] = f
	}
	l.mu.Unlock()
	l.onFrame()
	return true
}

func safeCompose(q FrameReq) (f *Frame) {
	defer func() {
		if r := recover(); r != nil {
			logf("compose: %v", r)
			f = &Frame{Key: q.Key, Bad: q.Rels}
		}
	}()
	return compose(q)
}

// Thumb returns a cached thumbnail; known is false until it was attempted.
func (l *Loader) Thumb(rel string) (im *image.RGBA, known bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	t := l.thumbs[rel]
	if t == nil {
		return nil, false
	}
	l.tick++
	t.used = l.tick
	return t.im, true
}

func (l *Loader) SetThumbs(q []ThumbReq) {
	l.mu.Lock()
	l.wantT = q
	if len(q) > 0 {
		l.resume = time.Now().Add(2 * time.Second)
	}
	l.c.Broadcast()
	l.mu.Unlock()
}

func (l *Loader) SetIdle(q []ThumbReq) {
	l.mu.Lock()
	l.idle = q
	l.c.Broadcast()
	l.mu.Unlock()
}

func (l *Loader) Forget() {
	l.mu.Lock()
	clear(l.thumbs)
	l.bytes = 0
	l.mu.Unlock()
}

func (l *Loader) stepThumb() bool {
	l.mu.Lock()
	for len(l.wantT) > 0 && l.thumbs[l.wantT[0].Rel] != nil {
		l.wantT = l.wantT[1:]
	}
	if len(l.wantT) == 0 {
		l.mu.Unlock()
		return false
	}
	q := l.wantT[0]
	l.wantT = l.wantT[1:]
	l.mu.Unlock()
	im := loadThumb(q)
	l.mu.Lock()
	l.tick++
	if old := l.thumbs[q.Rel]; old != nil && old.im != nil {
		l.bytes -= len(old.im.Pix)
	}
	l.thumbs[q.Rel] = &thumbEnt{im, l.tick}
	if im != nil {
		l.bytes += len(im.Pix)
	}
	for l.bytes > thumbBudget {
		key, low := "", int64(1<<62)
		for k, t := range l.thumbs {
			if t.im != nil && t.used < low {
				key, low = k, t.used
			}
		}
		if key == "" {
			break
		}
		l.bytes -= len(l.thumbs[key].im.Pix)
		delete(l.thumbs, key)
	}
	l.mu.Unlock()
	l.onThumb()
	return true
}

func (l *Loader) stepIdle() bool {
	l.mu.Lock()
	if len(l.idle) == 0 || time.Now().Before(l.resume) {
		l.mu.Unlock()
		return false
	}
	q := l.idle[0]
	l.idle = l.idle[1:]
	left := len(l.idle)
	l.mu.Unlock()
	h := uint64(1<<63 | 1) // undecodable: a fixed value so it is not retried
	if im := loadThumb(q); im != nil {
		h = dhash(im)
	}
	l.onHash(q.Rel, h, left)
	return true
}

// loadThumb reads or creates the 360 x 240 covering miniature.
func loadThumb(q ThumbReq) (im *image.RGBA) {
	defer func() {
		if r := recover(); r != nil {
			logf("thumbnail %s: %v", q.Rel, r)
			im = nil
		}
	}()
	if q.File != "" {
		if t := readJPEG(q.File); t != nil {
			return t
		}
	}
	var m Meta
	readMeta(q.Path, &m)
	if m.W < 1 || m.H < 1 {
		return nil
	}
	w, h := thumbSize(m.W, m.H)
	im, e := decodeTo(q.Path, w, h, true)
	if e != nil {
		return nil
	}
	if q.File != "" {
		if e := saveJPEG(q.File, im); e != nil {
			logf("thumbnail: %v", e)
		}
	}
	return im
}

// thumbSize covers 360 x 240, bounded for panoramas.
func thumbSize(w, h int) (int, int) {
	if w*240 > h*360 {
		return clampi(w*240/h, 360, 720), 240
	}
	return 360, clampi(h*360/w, 240, 640)
}

func readJPEG(p string) *image.RGBA {
	f, e := os.Open(p)
	if e != nil {
		return nil
	}
	defer f.Close()
	src, e := jpeg.Decode(bufio.NewReader(f))
	if e != nil || src.Bounds().Dx() > 720 || src.Bounds().Dy() > 720 {
		return nil
	}
	o := image.NewRGBA(image.Rect(0, 0, src.Bounds().Dx(), src.Bounds().Dy()))
	draw.Draw(o, o.Rect, src, src.Bounds().Min, draw.Src)
	return o
}

func saveJPEG(p string, im *image.RGBA) error {
	if e := os.MkdirAll(filepath.Dir(p), 0755); e != nil {
		return e
	}
	tmp := fmt.Sprintf("%s.tmp", p)
	f, e := os.Create(tmp)
	if e != nil {
		return e
	}
	w := bufio.NewWriter(f)
	e = jpeg.Encode(w, im, &jpeg.Options{Quality: 84})
	if e == nil {
		e = w.Flush()
	}
	if c := f.Close(); e == nil {
		e = c
	}
	if e == nil {
		e = os.Rename(tmp, p)
	}
	if e != nil {
		os.Remove(tmp)
	}
	return e
}
