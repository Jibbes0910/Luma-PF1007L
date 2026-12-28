package main

import (
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFrameGeometry(t *testing.T) {
	for _, flip := range []bool{false, true} {
		dev := fbDev{stride: 3200, width: 800, height: 1280, bpp: 4, mem: make([]byte, 3200*1280)}
		im := image.NewRGBA(image.Rect(0, 0, 1280, 800))
		for y := 0; y < 800; y++ {
			for x := 0; x < 1280; x++ {
				im.SetRGBA(x, y, color.RGBA{byte(x + 1), byte(y + 1), byte(x*y + 1), 255})
			}
		}
		for _, r := range []image.Rectangle{image.Rect(0, 0, 1280, 800), image.Rect(19, 5, 700, 797), image.Rect(1277, 797, 1280, 800)} {
			clear(dev.mem)
			dev.Present(im, r, flip)
			for y := 0; y < 800; y++ {
				for x := 0; x < 1280; x++ {
					a, b := 799-y, x
					if flip {
						a, b = 799-a, 1279-b
					}
					at := b*3200 + a*4
					p := dev.mem[at : at+4]
					if !image.Pt(x, y).In(r) {
						if p[3] != 0 {
							t.Fatal("outside dirty region")
						}
						continue
					}
					c := im.RGBAAt(x, y)
					if p[0] != c.B || p[1] != c.G || p[2] != c.R || p[3] != 255 {
						t.Fatalf("bad BGR pixel %d,%d flip=%t", x, y, flip)
					}
				}
			}
		}
	}
}
func TestFillHasNoBlackBars(t *testing.T) {
	for _, dim := range [][2]int{{331, 650}, {640, 330}, {731, 731}, {800, 100}, {2100, 1800}} {
		file := filepath.Join(t.TempDir(), "solid.jpg")
		w, h := dim[0], dim[1]
		out := image.NewRGBA(image.Rect(0, 0, w, h))
		for i := range out.Pix {
			out.Pix[i] = 255
		}
		f, err := os.Create(file)
		if err != nil {
			t.Fatal(err)
		}
		if err = jpeg.Encode(f, out, nil); err != nil {
			t.Fatal(err)
		}
		f.Close()
		im, e := decodeTo(file, 1280, 800, true)
		if e != nil {
			t.Fatal(e)
		}
		if im.Rect.Dx() != 1280 || im.Rect.Dy() != 800 {
			t.Fatal("bad fill", dim, im.Rect)
		}
		for _, v := range im.Pix {
			if v < 240 {
				t.Fatalf("bars in %v", dim)
			}
		}
	}
}
func TestLocalCalendarClock(t *testing.T) {
	loc, e := time.LoadLocation("Europe/Berlin")
	if e != nil {
		t.Skip("no zone database on build host")
	}
	for month, expect := range map[time.Month]int{time.December: 1, time.July: 2} {
		if time.Date(2026, month, 1, 0, 0, 0, 0, time.UTC).In(loc).Hour() != expect {
			t.Fatal(month)
		}
	}
}
