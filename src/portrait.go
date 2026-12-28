package main

import "image"

func (a *App) fullPortrait() bool {
	return a.portraitPanel() && len(a.modals) == 0 && (a.screen == scMenu || (a.screen == scPlayer && a.frame != nil))
}

// Keep one landscape output surface for the framebuffer and transition kernels.
// Slides are decoded directly at portrait resolution. Existing wide settings
// sheets fit across the middle of the portrait display.
func (a *App) drawPortrait() {
	if a.tall == nil {
		a.tall = image.NewRGBA(image.Rect(0, 0, 800, 1280))
	}
	panel, p := a.im, a.tall
	defer func() { a.im = panel }()
	a.hits, a.need, a.flick = a.hits[:0], nil, nil
	a.th = a.theme()
	if a.fullPortrait() {
		a.im = p
		if a.screen == scMenu {
			a.drawMenu()
		} else if a.st.S.Mode == "night" && !a.controls {
			fill(p, p.Rect, C{0, 0, 0, 255})
			a.im = panel
			a.drawNight()
			blit(p, image.Rect(0, 390, 800, 890), panel, 0, 0, 1.6, 1.6)
			a.im = p
		} else {
			a.tallPhoto(p)
			if a.zoom.s == 1 && !a.controls {
				a.paintStrip()
				switch a.mode {
				case "pure":
					a.drawAges()
				case "clock":
					a.tallClock()
				case "calendar":
					a.im = panel
					a.drawCalendar()
					fill(p, image.Rect(0, 744, 800, 1280), a.th.Bg)
					blit(p, image.Rect(220, 744, 580, 1280), panel, 744, 0, 536.0/360, 800.0/536)
					a.im = p
				}
				if !a.playing {
					disc(p, 748, 52, 24, C{0, 0, 0, 90})
					icon(p, "pause", 748, 52, 22, ivory)
				}
			}
			if a.controls {
				a.drawControls()
			}
		}
		a.drawToast()
		a.ld.SetThumbs(a.need)
	} else {
		fill(p, p.Rect, a.th.Bg)
		if a.frame != nil && a.frame.Im != nil {
			cover(p, p.Rect, 0, a.frame.Im)
			fill(p, p.Rect, withA(a.th.Bg, 149))
		}
		a.drawWide()
		shadow(p, image.Rect(0, 390, 800, 890), 0, 36, 90)
		blit(p, image.Rect(0, 390, 800, 890), panel, 0, 0, 1.6, 1.6)
	}
	orient(panel, p, 8)
}

func (a *App) tallPhoto(p *image.RGBA) {
	src := a.frame.Im
	if src.Rect != p.Rect {
		cover(p, p.Rect, 0, src)
		return
	}
	if z := a.zoom; z.s > 1 {
		k := 1.0
		if a.settled() {
			if f := a.ld.Frame(a.req(a.target, 2).Key); f != nil && f.Im != nil && len(f.Bad) == 0 {
				src, k = f.Im, 2
			}
		}
		blit(p, p.Rect, src, (z.x-400/z.s)*k, (z.y-640/z.s)*k, k/z.s, k/z.s)
	} else if s := a.settleScale(); s > 1 {
		blit(p, p.Rect, src, 400-400/s, 640-640/s, 1/s, 1/s)
	} else {
		copy(p.Pix, src.Pix)
	}
}
func (a *App) tallClock() {
	c := a.clock()
	if c.IsZero() {
		return
	}
	shade(a.im, image.Rect(0, 760, 800, 1280), 0, 190)
	x := digits(a.im, 48, 964, 115, a.timeText(c), ivory)
	if !a.st.S.Clock24 {
		text(a.im, x+10, 1079, c.Format("PM"), 24, med, ivory)
	}
	text(a.im, 48, 1135, c.Format("Monday, 2 January"), 28, reg, ivory)
	one, two := a.captionLines()
	text(a.im, 48, 1190, one, 21, med, ivory)
	text(a.im, 48, 1224, fitText(two, 19, reg, 704), 19, reg, ivory)
}
