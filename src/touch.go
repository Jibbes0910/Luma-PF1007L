package main

import (
	"encoding/binary"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type rawPt struct{ x, y int }
type rawFrame struct{ pts []rawPt }

func findTouch() string {
	paths, _ := filepath.Glob("/dev/input/event*")
	for _, p := range paths {
		n, _ := os.ReadFile("/sys/class/input/" + filepath.Base(p) + "/device/name")
		if strings.Contains(strings.ToLower(string(n)), "silead") {
			return p
		}
	}
	return ""
}

// readTouch follows the touch panel for the life of the process.
func readTouch(out chan<- rawFrame, ready func(bool)) {
	for {
		if p := findTouch(); p != "" {
			if f, e := os.Open(p); e == nil {
				logf("touch: %s", p)
				ready(true)
				e = decodeTouch(f, out)
				f.Close()
				ready(false)
				logf("touch lost: %v", e)
				out <- rawFrame{}
			}
		}
		time.Sleep(2 * time.Second)
	}
}

// decodeTouch turns 16 byte ARM input events into complete contact frames.
func decodeTouch(r io.Reader, out chan<- rawFrame) error {
	type slot struct {
		on   bool
		x, y int
	}
	var slots [10]slot
	var single slot
	cur, last, mt, drop := 0, 0, false, false
	buf := make([]byte, 16*64)
	have := 0
	for {
		n, e := r.Read(buf[have:])
		have += n
		used := 0
		for ; used+16 <= have; used += 16 {
			b := buf[used:]
			typ, code := binary.LittleEndian.Uint16(b[8:]), binary.LittleEndian.Uint16(b[10:])
			v := int(int32(binary.LittleEndian.Uint32(b[12:])))
			if drop && !(typ == 0 && code == 0) {
				continue
			}
			switch typ {
			case 1:
				if code == 330 {
					single.on = v != 0
					if v == 0 {
						for i := range slots {
							slots[i].on = false
						}
					}
				}
			case 3:
				switch code {
				case 0:
					single.x = v
				case 1:
					single.y = v
				case 47:
					cur, mt = v, true
				case 53, 54, 57:
					mt = true
					if cur < 0 || cur >= len(slots) {
						break
					}
					s := &slots[cur]
					switch code {
					case 53:
						s.x, s.on = v, true
					case 54:
						s.y, s.on = v, true
					case 57:
						s.on = v >= 0
					}
				}
			case 0:
				if code == 3 { // SYN_DROPPED: forget everything until the next report
					slots, single.on, drop = [10]slot{}, false, true
					continue
				}
				if code != 0 {
					continue
				}
				drop = false
				var f rawFrame
				if mt {
					for _, s := range slots {
						if s.on {
							f.pts = append(f.pts, rawPt{s.x, s.y})
						}
					}
				} else if single.on {
					f.pts = append(f.pts, rawPt{single.x, single.y})
				}
				if len(f.pts) != last {
					last = len(f.pts)
					out <- f // presses and releases are never lost
				} else if last > 0 {
					select {
					case out <- f:
					default:
					}
				}
			}
		}
		copy(buf, buf[used:have])
		have -= used
		if e != nil {
			return e
		}
	}
}

// Calib maps raw panel units to 0..1 screen units in the orientation chosen by
// /card/flip.txt. The in-app half turn is applied afterwards.
type Calib struct {
	Swap bool    `json:"swap"`
	AX   float64 `json:"ax"`
	BX   float64 `json:"bx"`
	AY   float64 `json:"ay"`
	BY   float64 `json:"by"`
}

const rawW, rawH = 959.0, 639.0

var defaultCalib = Calib{AX: 1 / rawW, AY: -1 / rawH, BY: 1}

func (c Calib) point(p rawPt, flip bool) (float64, float64) {
	h, v := float64(p.x), float64(p.y)
	if c.Swap {
		h, v = v, h
	}
	u, w := c.AX*h+c.BX, c.AY*v+c.BY
	if flip {
		u, w = 1-u, 1-w
	}
	return clampf(u*1280, 0, 1279), clampf(w*800, 0, 799)
}

func (c Calib) invertX() Calib { c.AX, c.BX = -c.AX, 1-c.BX; return c }
func (c Calib) invertY() Calib { c.AY, c.BY = -c.AY, 1-c.BY; return c }
func (c Calib) swapped() Calib {
	k := rawW / rawH
	if c.Swap {
		k = 1 / k
	}
	c.Swap = !c.Swap
	c.AX *= k
	c.AY /= k
	return c
}

// Corner targets in screen pixels: top left, top right, bottom right, bottom left.
var calTargets = [4][2]float64{{96, 96}, {1184, 96}, {1184, 704}, {96, 704}}

// fitCalib solves axis order, direction and scale from four corner touches.
func fitCalib(raw [4]rawPt, flip bool) (Calib, bool) {
	var c Calib
	f := func(i int, y bool) float64 {
		if y {
			return float64(raw[i].y)
		}
		return float64(raw[i].x)
	}
	across := func(y bool) float64 { return (f(1, y) + f(2, y) - f(0, y) - f(3, y)) / 2 }
	down := func(y bool) float64 { return (f(2, y) + f(3, y) - f(0, y) - f(1, y)) / 2 }
	c.Swap = math.Abs(across(true)) > math.Abs(across(false))
	dh, dv := across(c.Swap), down(!c.Swap)
	if math.Abs(dh) < 150 || math.Abs(dv) < 150 {
		return c, false
	}
	u0, u1, v0, v1 := calTargets[0][0]/1280, calTargets[1][0]/1280, calTargets[0][1]/800, calTargets[2][1]/800
	if flip {
		u0, u1, v0, v1 = 1-u0, 1-u1, 1-v0, 1-v1
	}
	c.AX = (u1 - u0) / dh
	c.BX = u0 - c.AX*(f(0, c.Swap)+f(3, c.Swap))/2
	c.AY = (v1 - v0) / dv
	c.BY = v0 - c.AY*(f(0, !c.Swap)+f(1, !c.Swap))/2
	for i, t := range calTargets {
		x, y := c.point(raw[i], flip)
		if math.Hypot(x-t[0], y-t[1]) > 90 {
			return c, false
		}
	}
	return c, true
}
