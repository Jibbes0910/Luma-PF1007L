package main

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"math"
	"math/bits"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Photo struct {
	Meta
	Rel, Path, Album string
	Place            string
	Also             []string
	Clocked          bool // Taken carries a time of day
	Bad              bool
}

func (p *Photo) inAlbum(name string) bool { return p.Album == name || slices.Contains(p.Also, name) }
func (p *Photo) portrait() bool           { return p.H > p.W && p.W > 0 }

// shape names the upright pixel shape, "" while it is not known.
func (p *Photo) shape() string {
	switch {
	case p.W < 1 || p.H < 1:
		return ""
	case p.W > p.H:
		return "landscape"
	case p.W < p.H:
		return "portrait"
	}
	return "square"
}

// thumbName changes whenever the original does.
func (p *Photo) thumbName() string {
	h := fnv.New64a()
	fmt.Fprintf(h, "%s|%d|%d", p.Rel, p.Size, p.Mod)
	return fmt.Sprintf("%016x.jpg", h.Sum64())
}

// Library is owned by the UI goroutine.
type Library struct {
	Root   string
	Data   string // "" disables persistence
	Photos []*Photo
	byRel  map[string]*Photo
	user   *UserData
}

func newLibrary(root, data string) *Library {
	return &Library{Root: root, Data: data, byRel: map[string]*Photo{}}
}

func albumOf(rel string) string {
	d := filepath.ToSlash(filepath.Dir(rel))
	if d == "." {
		return "Unsorted"
	}
	return d
}

// Set replaces the listing but keeps Photo identity for unchanged files.
func (l *Library) Set(metas map[string]Meta, rels []string, dates, places map[string]string) {
	next := make(map[string]*Photo, len(rels))
	l.Photos = make([]*Photo, 0, len(rels))
	for _, rel := range rels {
		p := l.byRel[rel]
		m := metas[rel]
		if p == nil {
			p = &Photo{Rel: rel, Path: filepath.Join(l.Root, rel), Album: albumOf(rel)}
		} else if m.Hash == 0 && p.Size == m.Size && p.Mod == m.Mod {
			m.Hash = p.Hash
		}
		p.Meta, p.Bad = m, false
		p.Clocked = !m.Taken.IsZero()
		if !p.Clocked {
			if d, e := time.Parse("2006-01-02", dates[filepath.ToSlash(rel)]); e == nil && saneDate(d) {
				p.Taken = d
			}
		}
		p.Place = strings.TrimSpace(places[filepath.ToSlash(rel)])
		next[rel] = p
		l.Photos = append(l.Photos, p)
	}
	l.byRel = next
}

func (l *Library) visible(keep func(*Photo) bool) []*Photo {
	var out []*Photo
	for _, p := range l.Photos {
		if !p.Bad && !l.user.Hidden[p.Rel] && keep(p) {
			out = append(out, p)
		}
	}
	return out
}

func byDate(a, b *Photo) int {
	az, bz := a.Taken.IsZero(), b.Taken.IsZero()
	switch {
	case az && !bz:
		return 1
	case bz && !az:
		return -1
	}
	if c := a.Taken.Compare(b.Taken); c != 0 {
		return c
	}
	return strings.Compare(a.Rel, b.Rel)
}

func (l *Library) person(id string) (Person, bool) {
	n, _ := strconv.Atoi(id)
	for _, p := range l.user.People {
		if p.ID == n {
			return p, true
		}
	}
	return Person{}, false
}

// ageOn counts whole years; -1 before birth or without dates.
func ageOn(born, d time.Time) int {
	if born.IsZero() || d.IsZero() || d.Year() < born.Year() {
		return -1
	}
	y := d.Year() - born.Year()
	if d.Month() < born.Month() || d.Month() == born.Month() && d.Day() < born.Day() {
		y--
	}
	return y
}

func ageLabel(p Person, d time.Time) string {
	y := ageOn(p.born(), d)
	if y < 0 {
		return ""
	}
	if y == 0 {
		b := p.born()
		m := (d.Year()-b.Year())*12 + int(d.Month()) - int(b.Month())
		if d.Day() < b.Day() {
			m--
		}
		if m < 1 {
			return p.Name + ", newborn"
		}
		return fmt.Sprintf("%s, %s", p.Name, plural(m, "month"))
	}
	return fmt.Sprintf("%s, %s", p.Name, plural(y, "year"))
}

func (l *Library) agesFor(p *Photo) []string {
	var out []string
	for _, w := range l.user.People {
		if w.Album != "" && !p.inAlbum(w.Album) {
			continue
		}
		if s := ageLabel(w, p.Taken); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// Resolve lists a source. now is only consulted for today and week; pass zero
// while the clock is not set.
func (l *Library) Resolve(s Source, now time.Time) []*Photo {
	dated := func(layout string) []*Photo {
		out := l.visible(func(p *Photo) bool { return !p.Taken.IsZero() && p.Taken.Format(layout) == s.Name })
		slices.SortFunc(out, byDate)
		return out
	}
	switch s.Kind {
	case "favorites":
		return l.visible(func(p *Photo) bool { return l.user.Favorites[p.Rel] })
	case "hidden":
		var out []*Photo
		for _, p := range l.Photos {
			if l.user.Hidden[p.Rel] {
				out = append(out, p)
			}
		}
		return out
	case "albums":
		selected := map[string]bool{}
		for _, name := range strings.Split(s.Name, "\n") {
			selected[name] = true
		}
		return l.visible(func(p *Photo) bool {
			return selected[p.Album] || slices.ContainsFunc(p.Also, func(name string) bool { return selected[name] })
		})
	case "album":
		return l.visible(func(p *Photo) bool { return p.inAlbum(s.Name) })
	case "collection":
		for _, c := range l.user.Collections {
			if c.Name != s.Name {
				continue
			}
			var out []*Photo
			for _, r := range c.Photos {
				if p := l.byRel[r]; p != nil && !p.Bad && !l.user.Hidden[r] {
					out = append(out, p)
				}
			}
			return out
		}
		return nil
	case "month":
		return dated("2006-01")
	case "year":
		return dated("2006")
	case "best":
		if len(s.Name) == 4 {
			return l.best(dated("2006"), 36)
		}
		return l.best(dated("2006-01"), 16)
	case "today", "week":
		if now.IsZero() {
			return nil
		}
		span := 0.0
		if s.Kind == "week" {
			span = 3
		}
		out := l.visible(func(p *Photo) bool {
			if p.Taken.IsZero() || p.Taken.Year() >= now.Year() {
				return false
			}
			d := math.Abs(float64(p.Taken.YearDay() - time.Date(p.Taken.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).YearDay()))
			return math.Min(d, 365-d) <= span
		})
		slices.SortFunc(out, func(a, b *Photo) int { return -byDate(a, b) })
		return out
	case "person", "age":
		id, age, _ := strings.Cut(s.Name, ":")
		w, ok := l.person(id)
		if !ok {
			return nil
		}
		want, e := strconv.Atoi(age)
		out := l.visible(func(p *Photo) bool {
			if w.Album != "" && !p.inAlbum(w.Album) {
				return false
			}
			n := ageOn(w.born(), p.Taken)
			return n >= 0 && (e != nil || n == want)
		})
		slices.SortFunc(out, byDate)
		return out
	}
	return l.visible(func(*Photo) bool { return true })
}

// best keeps favourites, then an even spread without look-alikes.
func (l *Library) best(in []*Photo, n int) []*Photo {
	var out []*Photo
	add := func(p *Photo) {
		for _, q := range out {
			if q == p || similar(p, q) {
				return
			}
		}
		out = append(out, p)
	}
	for _, p := range in {
		if l.user.Favorites[p.Rel] && len(out) < n {
			add(p)
		}
	}
	stride := max(1, len(in)/n)
	for off := 0; off < stride && len(out) < n; off++ {
		for i := off; i < len(in) && len(out) < n; i += stride {
			add(in[i])
		}
	}
	slices.SortFunc(out, byDate)
	return out
}

func similar(a, b *Photo) bool {
	if a.Hash != 0 && b.Hash != 0 && bits.OnesCount64(a.Hash^b.Hash) <= 8 {
		return true
	}
	if a.Clocked && b.Clocked && a.Album == b.Album {
		d := a.Taken.Sub(b.Taken)
		return d < 20*time.Second && d > -20*time.Second
	}
	return false
}

type Group struct {
	Key    string
	Photos []*Photo
}

// groups buckets photos by key, in first-seen order.
func groups(in []*Photo, key func(*Photo) string) []Group {
	at := map[string]int{}
	var out []Group
	for _, p := range in {
		k := key(p)
		i, ok := at[k]
		if !ok {
			i = len(out)
			at[k] = i
			out = append(out, Group{Key: k})
		}
		out[i].Photos = append(out[i].Photos, p)
	}
	return out
}

func (l *Library) albums() []Group {
	visible := l.visible(func(*Photo) bool { return true })
	g := groups(visible, func(p *Photo) string { return p.Album })
	byName := map[string]int{}
	for i, group := range g {
		byName[group.Key] = i
	}
	for _, p := range visible {
		for _, album := range p.Also {
			i, ok := byName[album]
			if !ok {
				i = len(g)
				byName[album] = i
				g = append(g, Group{Key: album})
			}
			g[i].Photos = append(g[i].Photos, p)
		}
	}
	slices.SortFunc(g, func(a, b Group) int { return strings.Compare(strings.ToLower(a.Key), strings.ToLower(b.Key)) })
	return g
}

// periods groups dated photos, newest first.
func (l *Library) periods(layout string) []Group {
	in := l.visible(func(p *Photo) bool { return !p.Taken.IsZero() })
	slices.SortFunc(in, func(a, b *Photo) int { return -byDate(a, b) })
	return groups(in, func(p *Photo) string { return p.Taken.Format(layout) })
}

func (l *Library) Title(s Source) string {
	month := func(n string) string {
		if t, e := time.Parse("2006-01", n); e == nil {
			return t.Format("January 2006")
		}
		return n
	}
	switch s.Kind {
	case "favorites":
		return "Favorites"
	case "hidden":
		return "Hidden"
	case "albums":
		return strings.Join(strings.Split(s.Name, "\n"), " · ")
	case "album":
		return strings.ReplaceAll(s.Name, "/", " · ")
	case "collection":
		return s.Name
	case "month":
		return month(s.Name)
	case "year":
		return s.Name
	case "best":
		return "Best of " + month(s.Name)
	case "today":
		return "On this day"
	case "week":
		return "This week, in other years"
	case "person", "age":
		id, age, has := strings.Cut(s.Name, ":")
		w, _ := l.person(id)
		if has {
			if age == "0" {
				return w.Name + ", first year"
			}
			return w.Name + ", age " + age
		}
		return w.Name
	}
	return "All photos"
}

func plural(n int, s string) string {
	if n == 1 {
		return "1 " + s
	}
	return num(n) + " " + s + "s"
}

func num(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// ---- scanning (background goroutine) ----

type scanResult struct {
	metas         map[string]Meta
	rels          []string
	dates, places map[string]string
	shared        map[string][]string
	done          bool
}

func readMap(p string) map[string]string { return readSidecar[string](p) }

func readSidecar[T any](p string) map[string]T {
	m := map[string]T{}
	if b, e := os.ReadFile(p); e == nil {
		if e = json.Unmarshal(b, &m); e != nil {
			logf("%s: %v", filepath.Base(p), e)
			return map[string]T{}
		}
	}
	return m
}

// scan lists root, publishing names first so playback starts at once, then the
// headers of new or changed files.
func scan(root, data string, known map[string]Meta, publish func(scanResult)) {
	if data != "" && len(known) == 0 {
		if b, e := os.ReadFile(filepath.Join(data, "index.json")); e == nil {
			if json.Unmarshal(b, &known) != nil || known == nil {
				known = map[string]Meta{}
			}
		}
	}
	res := scanResult{metas: map[string]Meta{}, dates: map[string]string{}, places: map[string]string{}}
	if data != "" {
		res.shared = readSidecar[[]string](filepath.Join(data, "memberships.json"))
		res.dates = readMap(filepath.Join(data, "dates.json"))
		res.places = readMap(filepath.Join(data, "places.json"))
	}
	var sizes map[string][2]int // read when first needed
	var fresh []string
	for _, p := range files(root) {
		rel, e := filepath.Rel(root, p)
		if e != nil {
			continue
		}
		st, e := os.Stat(p)
		if e != nil {
			continue
		}
		m := known[rel]
		if !m.Read || m.Size != st.Size() || m.Mod != st.ModTime().Unix() {
			m = Meta{Size: st.Size(), Mod: st.ModTime().Unix()}
			if sizes == nil && data != "" {
				sizes = readSidecar[[2]int](filepath.Join(data, "sizes.json"))
			}
			// Shapes are usable at once; the header read below confirms them.
			if v := sizes[filepath.ToSlash(rel)]; v[0] > 0 && v[1] > 0 {
				m.W, m.H = v[0], v[1]
			}
			fresh = append(fresh, rel)
		}
		res.metas[rel] = m
		res.rels = append(res.rels, rel)
	}
	if len(fresh) > 0 {
		first := res
		first.metas = make(map[string]Meta, len(res.metas))
		for k, v := range res.metas {
			first.metas[k] = v
		}
		publish(first)
		for _, rel := range fresh {
			m := res.metas[rel]
			readMeta(filepath.Join(root, rel), &m)
			res.metas[rel] = m
		}
		logf("library: %d new or changed", len(fresh))
	}
	res.done = true
	publish(res)
}

// saveIndex must be called on the UI goroutine; the write happens elsewhere.
func (l *Library) saveIndex() {
	if l.Data == "" || len(l.Photos) == 0 {
		return
	}
	m := make(map[string]Meta, len(l.Photos))
	for _, p := range l.Photos {
		v := p.Meta
		if !p.Clocked {
			v.Taken = time.Time{} // sidecar dates are always read afresh
		}
		m[p.Rel] = v
	}
	go func() {
		b, e := json.Marshal(m)
		if e == nil {
			e = atomicWrite(filepath.Join(l.Data, "index.json"), b)
		}
		if e != nil {
			logf("index: %v", e)
		}
	}()
}

// sweepThumbs removes derived thumbnails whose original is gone.
func sweepThumbs(dir string, keep map[string]bool) {
	list, _ := os.ReadDir(dir)
	for _, d := range list {
		n := d.Name()
		if len(n) == 20 && strings.HasSuffix(n, ".jpg") && !keep[n] {
			os.Remove(filepath.Join(dir, n))
		}
	}
}
