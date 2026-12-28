package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	_ "embed"
	"encoding/json"
	"fmt"
	qr "github.com/skip2/go-qrcode"
	"image"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
	"unicode"
)

//go:embed phone.html
var phonePage []byte

type phoneSession struct {
	manager                     *albumManager
	root, host, code, key, peer string
	network                     *net.IPNet
	server                      *http.Server
	deadline                    atomic.Pointer[time.Time]
	choice                      int
	show                        func()
	showing                     bool
	timer                       *time.Timer
	lock                        chan struct{}
	dead                        atomic.Bool
	notify                      func(bool)
	seen                        map[string]bool
}

var phoneTimes = []int{5, 15, 30, 60, 240, 0}
var phoneDurations = []string{"5 minutes", "15 minutes", "30 minutes", "1 hour", "4 hours", "Until I close it"}

func (s *phoneSession) expired() bool {
	t := s.deadline.Load()
	return t != nil && !time.Now().Before(*t)
}
func (s *phoneSession) duration(i int) {
	if s.timer != nil {
		s.timer.Stop()
	}
	s.choice = i
	if phoneTimes[i] == 0 {
		s.deadline.Store(nil)
		return
	}
	delta := time.Duration(phoneTimes[i]) * time.Minute
	t := time.Now().Add(delta)
	s.deadline.Store(&t)
	s.timer = time.AfterFunc(delta, func() {
		if s.deadline.Load() == &t {
			s.stop()
		}
	})
}
func (s *phoneSession) stop() {
	if !s.dead.Swap(true) {
		go s.server.Close()
	}
}

func validFolder(v string) bool {
	if len(v) < 1 || len(v) > 100 || strings.TrimSpace(v) != v || strings.HasPrefix(v, ".") || strings.HasSuffix(v, ".") {
		return false
	}
	for _, r := range v {
		if !unicode.IsLetter(r) && !unicode.IsNumber(r) && !strings.ContainsRune(" -_().", r) {
			return false
		}
	}
	return true
}

func (s *phoneSession) albums() []string {
	folders := []string{}
	entries, _ := os.ReadDir(s.root)
	for _, f := range entries {
		if f.IsDir() && validFolder(f.Name()) {
			folders = append(folders, f.Name())
		}
	}
	return folders
}

func (s *phoneSession) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src blob: data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	if !s.network.Contains(net.ParseIP(ip)) || r.Host != s.host || s.dead.Load() || s.expired() {
		http.NotFound(w, r)
		return
	}
	if r.Method == "GET" && r.URL.Path == "/" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if s.manager != nil {
			w.Write(managePage)
		} else {
			w.Write(phonePage)
		}
		return
	}
	fail := func(n int, m string) { http.Error(w, m, n) }
	if r.Method != "POST" || r.Header.Get("Origin") != "http://"+s.host {
		fail(403, "Scan the QR code on the frame.")
		return
	}
	select {
	case s.lock <- struct{}{}:
		defer func() { <-s.lock }()
	default:
		fail(429, "Busy. Try again in a moment.")
		return
	}
	auth := func(v string) bool {
		return subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+v)) == 1
	}
	if r.URL.Path == "/pair" && s.peer == "" && auth(s.code) {
		s.peer = ip
		s.notify(false)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"key": s.key, "albums": s.albums()})
		return
	}
	if s.peer != ip || !auth(s.key) {
		fail(403, "Open a new QR code on the frame.")
		return
	}
	if s.manager != nil {
		s.manager.handle(s, w, r)
		return
	}
	if r.URL.Path == "/albums" {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"albums": s.albums()})
		return
	}
	if r.URL.Path != "/send" {
		http.NotFound(w, r)
		return
	}
	album := r.URL.Query().Get("album")
	if !validFolder(album) {
		fail(400, "Use a short album name with letters and numbers.")
		return
	}
	const limit = 48 << 20
	if r.ContentLength <= 0 || r.ContentLength > limit {
		fail(413, "Choose a photo under 48 MB.")
		return
	}
	if s.root == photoRoot && !mounted("/photos") {
		fail(503, "Photo storage is unavailable.")
		return
	}
	if free, _ := diskSpace(s.root); free < 128<<20 {
		fail(507, "The frame needs more free space.")
		return
	}
	tmp, err := os.CreateTemp(s.root, ".phone-*")
	if err != nil {
		fail(500, "Cannot save on the card.")
		return
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, h), http.MaxBytesReader(w, r.Body, limit))
	if err != nil || n != r.ContentLength {
		fail(400, "Transfer interrupted.")
		return
	}
	digest := fmt.Sprintf("%x", h.Sum(nil))
	if s.seen[digest] {
		io.WriteString(w, "duplicate")
		return
	}
	tmp.Seek(0, 0)
	cfg, kind, err := image.DecodeConfig(tmp)
	if err != nil || (kind != "jpeg" && kind != "png") || cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > 48000000 || cfg.Width > 24000 || cfg.Height > 24000 {
		fail(415, "Choose a JPEG or PNG up to 48 megapixels.")
		return
	}
	ext := ".jpg"
	if kind == "png" {
		ext = ".png"
	}
	for _, folder := range s.albums() {
		if _, err = os.Stat(filepath.Join(s.root, folder, digest+ext)); err == nil {
			io.WriteString(w, "duplicate")
			return
		}
	}
	tmp.Seek(0, 0)
	if _, _, err = image.Decode(tmp); err != nil {
		fail(415, "This image is incomplete.")
		return
	}
	if tmp.Sync() != nil || tmp.Close() != nil {
		fail(500, "Cannot save this photo.")
		return
	}
	dir := filepath.Join(s.root, album)
	if e := os.Mkdir(dir, 0755); e != nil && !os.IsExist(e) {
		fail(500, "Cannot create this album.")
		return
	}
	if f, e := os.Lstat(dir); e != nil || !f.IsDir() {
		fail(400, "Choose another album.")
		return
	}
	if s.dead.Load() || r.Context().Err() != nil || s.expired() {
		fail(410, "Session closed.")
		return
	}
	if os.Rename(tmp.Name(), filepath.Join(dir, digest+ext)) != nil {
		fail(500, "Cannot save the photo.")
		return
	}
	s.seen[digest] = true
	s.notify(true)
	io.WriteString(w, "added")
}

func (a *App) openPhone()   { a.phoneMode(false) }
func (a *App) openManager() { a.phoneMode(true) }
func (a *App) phoneMode(manage bool) {
	if a.phone != nil && !a.phone.dead.Load() {
		if manage != (a.phone.manager != nil) {
			a.say("Close the active phone session first", "", nil)
			return
		}
		a.phone.show()
		return
	}
	if a.still {
		return
	}
	nic, err := net.InterfaceByName("wlan0")
	var address *net.IPNet
	if err == nil {
		addrs, _ := nic.Addrs()
		for _, addr := range addrs {
			if n, ok := addr.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsPrivate() {
				address = n
				break
			}
		}
	}
	if address == nil {
		a.say("Connect the frame to home Wi-Fi first", "", nil)
		return
	}
	ln, err := net.Listen("tcp4", address.IP.String()+":0")
	if err != nil {
		a.say("Could not start phone upload", "", nil)
		return
	}
	s := &phoneSession{root: photoRoot, host: ln.Addr().String(), code: rand.Text(), key: rand.Text(), network: address, lock: make(chan struct{}, 1), seen: map[string]bool{}}
	if data, e := os.ReadFile(filepath.Join(dataRoot, "imports.json")); e == nil {
		var hashes []string
		if json.Unmarshal(data, &hashes) == nil {
			for _, v := range hashes {
				s.seen[v] = true
			}
		}
	}
	if manage {
		s.manager = newManager(a.lib)
		s.manager.readTrash()
	}
	matrix, e := qr.New("http://"+s.host+"/#"+s.code, qr.Medium)
	if e != nil {
		ln.Close()
		a.say("Could not make a code", "", nil)
		return
	}
	bits := matrix.Bitmap()
	paired, added := false, 0
	s.notify = func(saved bool) {
		a.post(func() {
			paired = true
			if saved {
				added++
				if manage || added == 1 || added%12 == 0 {
					a.rescan()
				}
			}
			a.dirty = true
		})
	}
	s.server = &http.Server{Handler: s, ReadHeaderTimeout: 6 * time.Second, ReadTimeout: 110 * time.Second, WriteTimeout: 130 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192}
	a.phone = s
	go func() { s.server.Serve(ln); s.dead.Store(true) }()
	s.duration(1)
	s.show = func() {
		s.showing = true
		a.push(modal{close: func() {
			s.stop()
			a.phone = nil
			if added > 0 {
				a.rescan()
			}
		}, draw: func() {
			r := image.Rect(100, 105, 1180, 695)
			a.sheet(r, false)
			title := "Phone upload"
			if manage {
				title = "Manage albums"
			}
			text(a.im, 162, 200, title, 40, med, a.th.Ink)
			status := "Scan with your camera"
			if paired {
				status = "Phone connected"
			}
			text(a.im, 162, 276, status, 26, med, a.th.Ink)
			lines := []string{"Join the same Wi-Fi as this frame.", "Scan the code, then choose an album.", "Only photos you select will be sent."}
			if paired {
				lines = []string{"Choose photos on your phone.", "Show photos keeps uploads open.", "Done closes access immediately."}
			}
			if manage {
				lines = []string{"Scan to sign in on your phone.", "This code allows viewing photos,", "moving them to Trash and restoring."}
				if paired {
					lines = []string{"Choose an album on your phone.", "Removed photos go to Trash.", "Tap Done to sign out."}
				}
			}
			for j, v := range lines {
				text(a.im, 162, 326+j*34, v, 21, reg, a.th.Sub)
			}
			text(a.im, 162, 467, "Keep open", 21, med, a.th.Ink)
			a.pillR(625, 460, phoneDurations[s.choice], "clock", kSoft, func() {
				a.pick("Keep open from now", phoneDurations, s.choice, func(i int) { s.duration(i); a.dirty = true })
			})
			text(a.im, 162, 524, "Unencrypted HTTP · Trusted Wi-Fi only", 19, reg, a.th.Sub)
			a.pill(162, 610, "Done", "check", kInk, a.pop)
			if paired {
				a.pill(335, 610, "Show photos", "play", kSoft, func() {
					s.showing = false
					a.home()
					if added > 0 {
						a.rescan()
					}
				})
				disc(a.im, 887, 354, 100, a.th.Surf)
				icon(a.im, "check", 887, 354, 82, a.th.Acc)
				note := plural(added, "photo") + " added"
				if manage {
					note = "Album access enabled"
				}
				textC(a.im, 887, 520, note, 25, med, a.th.Ink)
			} else {
				round(a.im, image.Rect(667, 177, 1107, 617), 24, C{255, 255, 255, 255})
				step := 416 / len(bits)
				start := len(bits) * step / 2
				for y, row := range bits {
					for x, dark := range row {
						if dark {
							u, v := 887-start+x*step, 397-start+y*step
							fill(a.im, image.Rect(u, v, u+step, v+step), C{0, 0, 0, 255})
						}
					}
				}
			}
		}})

	}
	s.show()
}
