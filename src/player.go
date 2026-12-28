package main

import (
	"math/rand/v2"
	"slices"
	"strings"
)

type Slide []*Photo

// Player deals photos from a deck. Every photo is dealt once per cycle, also
// when the list changes half way through.
type Player struct {
	list  []*Photo
	deck  []*Photo
	seen  map[string]bool
	hist  []Slide
	at    int // current slide in hist, -1 before the first
	order string
	avoid bool
	once  bool // stop after one cycle
	want  int  // photos per slide for wall
	tall  bool
	mixed string // single, pair, mosaic
	rng   *rand.Rand
}

func newPlayer(seed uint64) *Player {
	return &Player{at: -1, seen: map[string]bool{}, want: 1, mixed: "single", rng: rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))}
}

func (p *Player) sorted() []*Photo {
	d := slices.Clone(p.list)
	switch p.order {
	case "shuffle":
		p.rng.Shuffle(len(d), func(i, j int) { d[i], d[j] = d[j], d[i] })
	case "date":
		slices.SortStableFunc(d, byDate)
	case "newest":
		slices.SortStableFunc(d, func(a, b *Photo) int {
			if a.Taken.IsZero() || b.Taken.IsZero() { // undated stay last
				return byDate(a, b)
			}
			return byDate(b, a)
		})
	default:
		slices.SortStableFunc(d, func(a, b *Photo) int { return strings.Compare(a.Rel, b.Rel) })
	}
	return d
}

// Start begins a new cycle, optionally at one photo.
func (p *Player) Start(list []*Photo, from *Photo) {
	p.list = list
	clear(p.seen)
	p.deck = p.sorted()
	p.hist, p.at = nil, -1
	if i := slices.Index(p.deck, from); from != nil && i >= 0 {
		if p.order == "shuffle" {
			p.deck = append([]*Photo{from}, slices.Delete(p.deck, i, i+1)...)
		} else {
			p.deck = append(slices.Clone(p.deck[i:]), p.deck[:i]...)
		}
	}
}

// Update adopts a changed list, order or layout without repeating photos.
func (p *Player) Update(list []*Photo) {
	p.list = list
	ok := make(map[*Photo]bool, len(list))
	for _, q := range list {
		ok[q] = true
	}
	p.forget(p.at + 1)
	kept := p.hist[:0]
	at := p.at
	for i, s := range p.hist {
		s = slices.DeleteFunc(slices.Clone(s), func(q *Photo) bool { return !ok[q] })
		if len(s) == 0 {
			if i <= p.at {
				at--
			}
			continue
		}
		kept = append(kept, s)
	}
	p.hist, p.at = kept, at
	all := p.sorted()
	if s := p.Current(); s != nil && p.order != "shuffle" {
		if i := slices.Index(all, s[len(s)-1]); i >= 0 {
			all = append(slices.Clone(all[i+1:]), all[:i+1]...)
		}
	}
	p.deck = slices.DeleteFunc(all, func(q *Photo) bool { return p.seen[q.Rel] })
}

// forget drops slides from index i on and returns their photos to the cycle.
func (p *Player) forget(i int) {
	i = clampi(i, 0, len(p.hist))
	for _, s := range p.hist[i:] {
		for _, q := range s {
			delete(p.seen, q.Rel)
		}
	}
	p.hist = p.hist[:i]
}

func (p *Player) Current() Slide {
	if p.at < 0 || p.at >= len(p.hist) {
		return nil
	}
	return p.hist[p.at]
}

func (p *Player) recent() []*Photo {
	var r []*Photo
	for i := len(p.hist) - 1; i >= 0 && len(r) < 12; i-- {
		r = append(r, p.hist[i]...)
	}
	return r
}

// take removes the first acceptable photo within reach of the deck's top.
func (p *Player) take(reach int, ok func(*Photo) bool) *Photo {
	for i := 0; i < len(p.deck) && i < reach; i++ {
		if q := p.deck[i]; ok(q) {
			p.deck = slices.Delete(p.deck, i, i+1)
			p.seen[q.Rel] = true
			return q
		}
	}
	return nil
}

func (p *Player) deal() Slide {
	if len(p.list) == 0 || p.once && len(p.deck) == 0 {
		return nil
	}
	recent := p.recent()
	if len(p.deck) == 0 {
		clear(p.seen)
		p.deck = p.sorted()
		if p.order == "shuffle" { // do not reopen with what was just on screen
			n := min(len(recent), len(p.deck)/2)
			var tail []*Photo
			p.deck = slices.DeleteFunc(p.deck, func(q *Photo) bool {
				if slices.Contains(recent[:n], q) {
					tail = append(tail, q)
					return true
				}
				return false
			})
			p.deck = append(p.deck, tail...)
		}
	}
	any := func(*Photo) bool { return true }
	reach := 1
	if p.order == "shuffle" && p.avoid {
		reach = 60
	}
	first := p.take(reach, func(q *Photo) bool {
		return !p.avoid || !slices.ContainsFunc(recent, func(r *Photo) bool { return similar(q, r) })
	})
	if first == nil {
		first = p.take(1, any)
	}
	s := Slide{first}
	near := 6
	if p.order == "shuffle" {
		near = 80
	}
	add := func(n int, ok func(*Photo) bool) {
		for len(s) < n {
			q := p.take(near, func(q *Photo) bool {
				return ok(q) && !slices.ContainsFunc(s, func(r *Photo) bool { return p.avoid && similar(q, r) })
			})
			if q == nil {
				return
			}
			s = append(s, q)
		}
	}
	switch {
	case p.want > 1:
		add(p.want, any)
	case p.mixed == "pair" && p.crosswise(first):
		if mate := p.smartMate(first); mate != nil {
			s = append(s, mate)
		}
	case p.mixed == "mosaic" && p.crosswise(first):
		add(3, p.crosswise)
	case p.mixed == "mosaic":
		add(3, func(q *Photo) bool { return !p.crosswise(q) })
		if len(s) == 2 { // a lone pair of landscapes would be cropped too hard
			p.deck = append([]*Photo{s[1]}, p.deck...)
			delete(p.seen, s[1].Rel)
			s = s[:1]
		}
	}
	return s
}

// PeekNext returns the upcoming slide without moving to it.
func (p *Player) PeekNext() Slide {
	if p.at+1 >= len(p.hist) {
		s := p.deal()
		if s == nil {
			return nil
		}
		p.hist = append(p.hist, s)
	}
	return p.hist[p.at+1]
}

func (p *Player) Next() Slide {
	s := p.PeekNext()
	if s == nil {
		return nil
	}
	p.at++
	if p.at > 160 {
		p.hist = slices.Clone(p.hist[60:])
		p.at -= 60
	}
	return s
}

func (p *Player) PeekPrev() Slide {
	if p.at < 1 {
		return nil
	}
	return p.hist[p.at-1]
}

func (p *Player) Prev() Slide {
	s := p.PeekPrev()
	if s != nil {
		p.at--
	}
	return s
}

// Show inserts one photo as the slide after the current one and moves to it.
func (p *Player) Show(q *Photo) {
	p.forget(p.at + 1)
	p.deck = slices.DeleteFunc(p.deck, func(r *Photo) bool { return r == q })
	p.seen[q.Rel] = true
	p.hist = append(p.hist, Slide{q})
	p.at = len(p.hist) - 1
}

// Reshape rebuilds the current slide for a new layout, keeping its first photo.
func (p *Player) Reshape(list []*Photo) {
	s := p.Current()
	if s == nil {
		p.Update(list)
		return
	}
	p.forget(p.at)
	p.at--
	p.Update(list)
	if i := slices.Index(p.deck, s[0]); i >= 0 {
		p.deck = append([]*Photo{s[0]}, slices.Delete(p.deck, i, i+1)...)
	} else if slices.Contains(list, s[0]) {
		p.deck = append([]*Photo{s[0]}, p.deck...)
	}
	avoid := p.avoid
	p.avoid = false
	p.Next()
	p.avoid = avoid
}
