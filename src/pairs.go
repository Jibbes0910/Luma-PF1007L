package main

import (
	"image"
	"math"
	"time"
)

func (p *Player) crosswise(q *Photo) bool {
	if p.tall {
		return q.W > q.H && q.H > 0
	}
	return q.portrait()
}
func shapeRatio(q *Photo, tall bool) float64 {
	if tall {
		return float64(q.H) / float64(q.W)
	}
	return float64(q.W) / float64(q.H)
}
func (p *Player) smartMate(a *Photo) *Photo {
	var best *Photo
	score := math.Inf(1)
	for i, b := range p.deck {
		if p.order != "shuffle" && i >= 6 {
			break
		}
		if b == a || b.Bad || !p.crosswise(b) || b.Rel == a.Rel {
			continue
		}
		same := a.Album == b.Album
		cost := 0.
		if !same {
			cost += 10
		}
		if !a.Taken.IsZero() && !b.Taken.IsZero() {
			ay, am, ad := a.Taken.Date()
			by, bm, bd := b.Taken.Date()
			dt := a.Taken.Sub(b.Taken).Abs()
			if ay != by || am != bm || ad != bd {
				if !same || dt > 7*24*time.Hour {
					continue
				}
				cost += 20
			}
			cost += dt.Hours() / 24
		} else if same {
			cost += 30
		} else {
			continue
		}
		if similar(a, b) {
			if p.avoid {
				continue
			}
			cost += 50
		}
		cost += math.Abs(shapeRatio(a, p.tall) + shapeRatio(b, p.tall) - 1.59)
		if cost < score {
			score = cost
			best = b
		}
	}
	if best == nil {
		return nil
	}
	return p.take(len(p.deck), func(q *Photo) bool { return q == best })
}

func pairSplit(s Slide) int {
	if len(s) != 2 || !s[0].portrait() || !s[1].portrait() {
		return 636
	}
	a, b := float64(s[0].W)/float64(s[0].H), float64(s[1].W)/float64(s[1].H)
	return clampi(int(math.Round(1272*a/(a+b))), 509, 763)
}

func pairCorners(im *image.RGBA, r image.Rectangle, rad int) {
	for j := 0; j < rad; j++ {
		for i := 0; i < rad; i++ {
			cov := 1 - covRound(r.Min.X+i, r.Min.Y+j, r, float64(rad))
			if cov <= 0 {
				continue
			}
			for _, x := range []int{r.Min.X + i, r.Max.X - 1 - i} {
				for _, y := range []int{r.Min.Y + j, r.Max.Y - 1 - j} {
					put(im, x, y, C{255, 255, 255, 255}, cov)
				}
			}
		}
	}
}
