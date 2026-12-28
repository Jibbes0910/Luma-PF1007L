package main

import (
	"slices"
	"testing"
	"time"
)

func TestAlbumSelection(t *testing.T) {
	a := newApp("", "", 30)
	l := a.lib
	one := &Photo{Rel: "a/01.jpg", Album: "a"}
	two := &Photo{Rel: "b/02.jpg", Album: "b"}
	three := &Photo{Rel: "c/03.jpg", Album: "c"}
	l.Photos = []*Photo{one, two, three}
	s := Source{Kind: "albums", Name: "a\nc"}
	a.st.S.Source = s
	if !slices.Equal(a.list(), []*Photo{one, three}) {
		t.Fatal("multi-album")
	}
	l.user.Hidden[three.Rel] = true
	if !slices.Equal(l.Resolve(s, time.Now()), []*Photo{one}) {
		t.Fatal("hidden photo")
	}
	one.W, one.H = 400, 800
	a.st.S.Orient = "landscape"
	if len(a.list()) > 0 {
		t.Fatal("orientation")
	}
}
func TestSharedAlbums(t *testing.T) {
	a := newApp("", "", 30)
	l := a.lib
	p := &Photo{Rel: "a/01.jpg", Album: "a", Also: []string{"b"}}
	q := &Photo{Rel: "b/02.jpg", Album: "b"}
	l.Photos = []*Photo{p, q}
	if len(l.albums()) != 2 || len(l.albums()[1].Photos) != 2 {
		t.Fatal("missing membership")
	}
	for _, s := range []Source{{Kind: "album", Name: "b"}, {Kind: "albums", Name: "a\nb"}, {Kind: "all"}} {
		a.st.S.Source = s
		if !slices.Equal(a.list(), []*Photo{p, q}) {
			t.Fatal("duplicate or missing photo")
		}
	}
	a.st.S.Source = Source{Kind: "album", Name: "a"}
	l.Photos = []*Photo{q}
	if len(a.list()) != 0 {
		t.Fatal("empty album leaked other albums")
	}
}
