package main

import (
	"strconv"
	"testing"
	"time"
)

func TestGrowingLibrary(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	const n = 25000
	photos := make([]*Photo, n)
	for i := range photos {
		p := &Photo{Rel: strconv.Itoa(i), Album: strconv.Itoa((i / 53) % 120)}
		p.W, p.H = 900, 1200
		switch i % 5 {
		case 0:
			p.W = 1600
		case 1:
			p.W = 1200
		}
		if i%7 != 0 {
			p.Taken = time.Date(2014, 1, 1+i/9, i%9, 0, 0, 0, time.UTC)
		}
		photos[i] = p
	}
	p := newPlayer(325)
	p.order = "shuffle"
	p.mixed = "pair"
	p.avoid = true
	p.Start(photos[:n/4], nil)
	seen := map[string]bool{}
	pairs := 0
	for i := 0; len(seen) < n; i++ {
		if i == 200 {
			p.PeekNext()
			p.Update(photos)
		}
		if len(p.deck) == 0 {
			t.Fatal("deck prematurely empty", i, len(seen))
		}
		s := p.Next()
		if len(s) == 2 {
			pairs++
			if !s[0].portrait() || !s[1].portrait() {
				t.Fatal("bad pair")
			}
		}
		for _, q := range s {
			if seen[q.Rel] {
				t.Fatal("repeat", q.Rel, i)
			}
			seen[q.Rel] = true
		}
	}
	if pairs < 5000 || len(p.deck) != 0 || len(p.hist) > 161 {
		t.Fatal(pairs, len(p.deck), len(p.hist))
	}
	t.Log(len(seen), "photos,", pairs, "pairs,", len(p.hist), "slides in history")
}
