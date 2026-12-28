package main

import (
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"image/jpeg"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

//go:embed manage.html
var managePage []byte

// The client only ever sends session-local IDs. Paths come from a snapshot
// made by the frame, never from URL or request-body fields.
type managedPhoto struct {
	ID        string   `json:"id"`
	Also      []string `json:"also,omitempty"`
	Album     string   `json:"album"`
	Name      string   `json:"name"`
	Date      string   `json:"date"`
	Trash     bool     `json:"trash"`
	rel       string
	size, mod int64
}
type albumManager struct {
	root, trash, cache string
	shared             map[string][]string
	items              map[string]*managedPhoto
	list               []*managedPhoto
}

func (m *albumManager) add(rel string, size, mod int64, day string, trash bool) {
	if !filepath.IsLocal(rel) || filepath.Clean(rel) != rel {
		return
	}
	for _, part := range strings.Split(rel, "/") {
		if strings.HasPrefix(part, ".") {
			return
		}
	}
	switch strings.ToLower(filepath.Ext(rel)) {
	case ".jpg", ".jpeg", ".png":
	default:
		return
	}
	v := &managedPhoto{ID: rand.Text(), Also: m.shared[rel], Album: albumOf(rel), Name: filepath.Base(rel), Date: day, Trash: trash, rel: rel, size: size, mod: mod}
	m.items[v.ID] = v
	m.list = append(m.list, v)
}

func newManager(l *Library) *albumManager {
	m := &albumManager{shared: readSidecar[[]string](filepath.Join(l.Data, "memberships.json")), root: l.Root, trash: filepath.Join(l.Data, "trash"), cache: filepath.Join(l.Data, "thumbs"), items: make(map[string]*managedPhoto)}
	for _, p := range l.Photos {
		day := ""
		if !p.Taken.IsZero() {
			day = p.Taken.Format("2006-01-02")
		}
		m.add(p.Rel, p.Size, p.Mod, day, false)
	}
	return m
}
func (m *albumManager) readTrash() {
	filepath.WalkDir(m.trash, func(path string, d os.DirEntry, e error) error {
		if e != nil || !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(m.trash, path)
		if err != nil {
			return nil
		}
		if st, err := d.Info(); err == nil {
			m.add(rel, st.Size(), st.ModTime().Unix(), "", true)
		}
		return nil
	})
}

// Reject stale selections or a path through a symbolic link. The photo
// volume is FAT, so no hard links and no case-sensitive alias on restore.
func (m *albumManager) paths(v *managedPhoto) (string, string, bool) {
	a, b := m.root, m.trash
	if v.Trash {
		a, b = b, a
	}
	for _, root := range []string{a, b} {
		part := root
		for _, c := range strings.Split(filepath.Dir(v.rel), "/") {
			part = filepath.Join(part, c)
			inf, err := os.Lstat(part)
			if os.IsNotExist(err) && root == b {
				break
			}
			if err != nil || !inf.IsDir() {
				return "", "", false
			}
		}
	}
	src, dst := filepath.Join(a, v.rel), filepath.Join(b, v.rel)
	st, e := os.Lstat(src)
	return src, dst, e == nil && st.Mode().IsRegular() && st.Size() == v.size && st.ModTime().Unix() == v.mod
}

func (m *albumManager) handle(s *phoneSession, w http.ResponseWriter, r *http.Request) {
	fail := func(code int, msg string) { http.Error(w, msg, code) }
	w.Header().Set("Content-Type", "application/json")
	switch r.URL.Path {
	case "/ping":
		w.Write([]byte("{}"))
		return
	case "/logout":
		w.Write([]byte("{}"))
		time.AfterFunc(150*time.Millisecond, s.stop)
		return
	case "/list":
		json.NewEncoder(w).Encode(m.list)
		return
	case "/thumb", "/detail":
		v := m.items[r.URL.Query().Get("id")]
		if v == nil {
			http.NotFound(w, r)
			return
		}
		src, _, ok := m.paths(v)
		if !ok {
			fail(409, "This photo has changed.")
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		if r.URL.Path == "/thumb" {
			p := &Photo{Rel: v.rel}
			p.Size, p.Mod = v.size, v.mod
			if data, e := os.ReadFile(filepath.Join(m.cache, p.thumbName())); e == nil {
				w.Write(data)
				return
			}
		}
		side := 360
		if r.URL.Path == "/detail" {
			side = 1280
		}
		im, e := decodeTo(src, side, side, false)
		if e != nil {
			fail(415, "Cannot preview this photo.")
			return
		}
		jpeg.Encode(w, im, &jpeg.Options{Quality: 86})
		return
	case "/trash", "/restore":
		var ids []string
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&ids) != nil || len(ids) < 1 || len(ids) > 100 {
			fail(400, "Choose 1 to 100 photos.")
			return
		}
		restore := r.URL.Path == "/restore"
		type change struct {
			v        *managedPhoto
			src, dst string
		}
		var batch []change
		for _, id := range ids {
			v := m.items[id]
			if v == nil || v.Trash != restore || slices.ContainsFunc(batch, func(c change) bool { return c.v == v }) {
				fail(409, "Selection changed. Refresh the album.")
				return
			}
			src, dst, ok := m.paths(v)
			if !ok {
				fail(409, "A photo changed. Reopen Manage albums.")
				return
			}
			if _, err := os.Lstat(dst); !os.IsNotExist(err) {
				fail(409, "A matching filename already exists. Nothing was overwritten.")
				return
			}
			batch = append(batch, change{v, src, dst})
		}
		moved := 0
		for _, c := range batch {
			if s.dead.Load() || s.expired() || r.Context().Err() != nil {
				break
			}
			if os.MkdirAll(filepath.Dir(c.dst), 0700) != nil {
				break
			}
			if _, err := os.Lstat(c.dst); !os.IsNotExist(err) {
				break
			}
			if os.Rename(c.src, c.dst) != nil {
				break
			}
			c.v.Trash = !restore
			moved++
		}
		if moved > 0 {
			s.notify(true)
		}
		json.NewEncoder(w).Encode(map[string]int{"moved": moved})
		return
	default:
		http.NotFound(w, r)
	}
}
