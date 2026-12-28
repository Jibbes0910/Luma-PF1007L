package main

import (
	"fmt"
	"image"
	"slices"
	"strings"
)

// chooseAlbums lets any combination of folders play. All stands for the whole
// library, so albums added later join by themselves.
func (a *App) chooseAlbums() {
	g := a.lib.albums()
	if len(g) == 0 {
		a.say("Every folder inside Photos becomes an album", "", nil)
		return
	}
	on := map[string]bool{}
	src := a.st.S.Source
	names := strings.Split(src.Name, "\n")
	for _, v := range g {
		on[v.Key] = src.Kind == "all" || (src.Kind == "album" || src.Kind == "albums") && slices.Contains(names, v.Key)
	}
	const rows, per = 5, 10
	page, pages := 0, (len(g)+per-1)/per
	a.push(modal{swipe: "down", draw: func() {
		r := image.Rect(210, 36, 1070, 764)
		a.sheet(r, true)
		x0, x1 := r.Min.X+32, r.Max.X-32
		var picked []string
		unique := map[*Photo]bool{}
		for _, v := range g {
			if on[v.Key] {
				picked = append(picked, v.Key)
				for _, p := range v.Photos {
					unique[p] = true
				}
			}
		}
		all := len(picked) == len(g)
		text(a.im, x0+8, 96, "Albums to play", 28, med, a.th.Ink)
		text(a.im, x0+8, 126, fmt.Sprintf("%d of %s, %s", len(picked), plural(len(g), "album"), plural(len(unique), "photo")), 18, reg, a.th.Sub)
		a.softBtn(x1-28, 92, "close", a.pop)
		w := (x1 - x0 - 16) / 2
		for i := page * per; i < min(len(g), page*per+per); i++ {
			v, j := g[i], i-page*per
			x, y := x0+j/rows*(w+16), 156+j%rows*96
			b := image.Rect(x, y, x+w, y+88)
			if on[v.Key] {
				round(a.im, b, 20, withA(a.th.Ink, 24))
				disc(a.im, b.Max.X-34, y+44, 17, a.th.Acc)
				icon(a.im, "check", b.Max.X-34, y+44, 22, a.th.OnAcc)
			} else {
				ring(a.im, image.Rect(b.Max.X-51, y+27, b.Max.X-17, y+61), 17, 2, withA(a.th.Ink, 90))
			}
			a.tile(image.Rect(x+10, y+10, x+112, y+78), 12, v.Photos[0])
			text(a.im, x+128, y+41, fitText(a.lib.Title(Source{Kind: "album", Name: v.Key}), 21, med, w-196), 21, med, a.th.Ink)
			text(a.im, x+128, y+66, plural(len(v.Photos), "photo"), 16, reg, a.th.Sub)
			a.tap(b, 20, func() { on[v.Key] = !on[v.Key] })
		}
		cy := r.Max.Y - 62
		label := "All"
		if all {
			label = "Clear"
		}
		a.pill(x0, cy, label, "", kSoft, func() {
			for _, v := range g {
				on[v.Key] = !all
			}
		})
		if pages > 1 {
			a.softBtn(540, cy, "back", func() { page = max(0, page-1) })
			a.softBtn(740, cy, "forward", func() { page = min(pages-1, page+1) })
			textC(a.im, 640, cy+6, fmt.Sprintf("%d of %d", page+1, pages), 18, reg, a.th.Sub)
		}
		a.pillR(x1, cy, "Apply", "play", kInk, func() {
			s := Source{Kind: "albums", Name: strings.Join(picked, "\n")}
			switch {
			case len(picked) == 0:
				a.say("Choose at least one album", "", nil)
				return
			case all:
				s = Source{Kind: "all"}
			case len(picked) == 1:
				s = Source{Kind: "album", Name: picked[0]}
			}
			a.playFrom(s, nil)
		})
	}})
}
