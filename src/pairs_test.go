package main

import (
	"image"
	"testing"
	"time"
)

func TestPairing(t *testing.T) {
	pic := func(name string, d int) *Photo {
		p := &Photo{Rel: name, Album: "a"}
		p.W = 600
		p.H = 900
		p.Taken = time.Date(2025, 2, d, 12, 0, 0, 0, time.UTC)
		return p
	}
	a, b, c, d := pic("a", 1), pic("b", 21), pic("c", 2), pic("d", 1)
	p := newPlayer(5)
	p.mixed = "pair"
	p.avoid = true
	p.Start([]*Photo{a, b, c, d}, a)
	s := p.Next()
	if len(s) != 2 || s[0] != a || s[1] != d {
		t.Fatal(s)
	}
	if len(p.Next()) != 1 || len(p.Next()) != 1 || len(p.deck) != 0 || len(p.seen) != 4 {
		t.Fatal("unrelated photos paired or lost")
	}
	a.Hash = 42
	d.Hash = 43
	p.Start([]*Photo{a, d}, a)
	if len(p.Next()) != 1 {
		t.Fatal("duplicates")
	}
	im := image.NewRGBA(image.Rect(0, 0, 64, 64))
	pairCorners(im, im.Rect, 16)
	if im.RGBAAt(0, 0).R != 255 || im.RGBAAt(40, 40).R != 0 {
		t.Fatal("corners")
	}
}
