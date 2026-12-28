package main

import (
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// ask runs f on the UI goroutine and waits for it.
func (a *App) ask(f func()) error {
	done := make(chan struct{})
	limit := time.After(4 * time.Second)
	select {
	case a.tasks <- func() { defer close(done); f() }:
	case <-limit:
		return errors.New("busy")
	}
	select {
	case <-done:
		return nil
	case <-limit:
		return errors.New("busy")
	}
}

func (a *App) statusMap() map[string]any {
	m := map[string]any{
		"ready": a.ready, "playing": a.playing, "screen_off": a.off, "mode": a.st.S.Mode, "source": a.st.S.Source,
		"interval": a.st.S.Interval, "brightness": a.st.S.Brightness, "photos": len(a.lib.Photos), "scanning": a.scanning,
		"index_left": a.indexing, "clock_set": !a.clock().IsZero(), "touch": a.inputs, "menu_open": a.screen != scPlayer,
	}
	if p := a.current(); p != nil {
		m["photo"] = p.Rel
		m["title"] = p.Album + " · " + strings.TrimSuffix(filepath.Base(p.Rel), filepath.Ext(p.Rel))
		m["index"] = slices.Index(a.pl.list, p) + 1
		m["favorite"] = a.st.U.Favorites[p.Rel]
	}
	m["count"] = len(a.pl.list)
	m["transition_fps"] = a.lastFPS
	m["paused"] = !a.playing
	m["rotation_lock"] = a.st.S.RotationLock
	m["turn"] = a.st.S.Turn
	m["accelerometer"] = a.motion.read != nil
	m["auto_brightness"] = a.st.S.AutoBrightness
	m["ambient_active"] = a.light.level > 0
	if a.light.count > 0 {
		m["ambient_raw"] = a.light.raw
	}
	m["brightness"] = max(0, a.level) * 10
	m["address"] = strings.TrimSpace(strings.TrimPrefix(rawStatus(), "Wi-Fi   /   "))
	m["screen"] = int(a.screen)
	m["layout"] = a.st.S.Layout
	m["orientation"] = a.st.S.Orient
	m["layer"] = len(a.modals)
	return m
}

// action performs one remote command on the UI goroutine.
func (a *App) action(name string) bool {
	if a.off && (name == "next" || name == "prev" || name == "menu" || name == "play") {
		a.wake()
	}
	switch name {
	case "next":
		a.step(true)
	case "prev":
		a.step(false)
	case "play":
		a.setPlaying(true)
		a.due = a.now().Add(a.interval())
	case "pause":
		a.setPlaying(false)
	case "menu":
		a.goTo(scMenu)
	case "close":
		a.home()
	case "favorite":
		a.toggleFavorite(a.current())
	case "rescan":
		a.rescan()
	default:
		return false
	}
	a.dirty = true
	return true
}

func (a *App) handler() http.Handler {
	mux := http.NewServeMux()
	reply := func(w http.ResponseWriter, code int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		json.NewEncoder(w).Encode(v)
	}
	fail := func(w http.ResponseWriter, code int, s string) { reply(w, code, map[string]string{"error": s}) }
	mux.HandleFunc("GET /status", func(w http.ResponseWriter, _ *http.Request) {
		var m map[string]any
		if e := a.ask(func() { m = a.statusMap() }); e != nil {
			fail(w, 503, e.Error())
			return
		}
		reply(w, 200, m)
	})
	mux.HandleFunc("GET /preview", func(w http.ResponseWriter, _ *http.Request) {
		im := canvas()
		if e := a.ask(func() { copy(im.Pix, a.im.Pix) }); e != nil {
			fail(w, 503, e.Error())
			return
		}
		w.Header().Set("Content-Type", "image/png")
		(&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(w, image.Image(im))
	})
	mux.HandleFunc("POST /action", func(w http.ResponseWriter, r *http.Request) {
		ok := false
		if e := a.ask(func() {
			q := r.URL.Query()
			if q.Get("name") == "tap" {
				x, ex := strconv.Atoi(q.Get("x"))
				y, ey := strconv.Atoi(q.Get("y"))
				ok = ex == nil && ey == nil && x >= 0 && y >= 0 && x < 1280 && y < 800
				if ok {
					a.remoteTap(a.panelPoint(float64(x), float64(y)))
				}
			} else {
				a.g.last = a.now()
				ok = a.action(q.Get("name"))
			}
		}); e != nil {
			fail(w, 503, e.Error())
			return
		}
		if !ok {
			fail(w, 400, "unknown action")
			return
		}
		reply(w, 200, map[string]bool{"ok": true})
	})
	return mux
}

// serve offers the control interface on a private Unix socket only.
func serve(a *App, path string) {
	for {
		if st, e := os.Lstat(path); e == nil && st.Mode()&os.ModeSocket != 0 {
			os.Remove(path)
		}
		old := unix.Umask(0177)
		l, e := net.Listen("unix", path)
		unix.Umask(old)
		if e == nil {
			if e = os.Chmod(path, 0600); e == nil {
				s := &http.Server{Handler: a.handler(), ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 20 * time.Second, MaxHeaderBytes: 8 << 10}
				e = s.Serve(l)
			}
			l.Close()
		}
		logf("control socket: %v", e)
		time.Sleep(5 * time.Second)
	}
}
