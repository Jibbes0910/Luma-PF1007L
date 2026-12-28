package main

import (
	"fmt"
	"os"
	"testing"
	"time"
)

func TestFrameRate(t *testing.T) {
	if os.Getenv("LUMA_BENCH") == "" {
		t.Skip()
	}
	a, b, d := canvas(), canvas(), canvas()
	for i := range a.Pix {
		a.Pix[i] = byte(i)
		b.Pix[i] = byte(i * 19)
		if i%4 == 3 {
			a.Pix[i] = 255
			b.Pix[i] = 255
		}
	}
	fb := fbDev{width: 800, height: 1280, bpp: 4, stride: 3200, mem: make([]byte, len(a.Pix))}
	for _, kind := range []string{"fade", "slide", "wipe", "black"} {
		start := time.Now()
		for i := 0; i < 20; i++ {
			drawEffect(d, a, b, kind, float64(i)/20)
			fb.Present(d, rect, false)
		}
		fmt.Println(kind, time.Since(start)/20)
	}
}
func TestNative(t *testing.T) {
	a, b, d := canvas(), canvas(), canvas()
	for i := range a.Pix {
		a.Pix[i] = byte(i*19 + i/127)
		b.Pix[i] = byte(i*5 + i/75)
		if i%4 == 3 {
			a.Pix[i] = 255
			b.Pix[i] = 255
		}
	}
	fb := fbDev{width: 800, height: 1280, bpp: 4, stride: 3200, mem: make([]byte, len(a.Pix))}
	actual := make([]byte, len(a.Pix))
	var n nativeEffect
	for _, flip := range []bool{false, true} {
		start := time.Now()
		n.prepare(a, b, flip)
		if os.Getenv("LUMA_BENCH") != "" {
			fmt.Println("prepare", time.Since(start))
		}
		for _, kind := range []string{"fade", "slide", "wipe", "black", "back", "unwipe"} {
			for _, v := range []float64{.23, .64, 1} {
				drawEffect(d, a, b, kind, v)
				fb.Present(d, rect, flip)
				n.render(actual, kind, v)
				for i, c := range actual {
					if c != fb.mem[i] {
						t.Fatal(kind, flip, v, i, c, fb.mem[i])
					}
				}
			}
			if os.Getenv("LUMA_BENCH") != "" && !flip {
				start := time.Now()
				for i := 0; i < 40; i++ {
					n.render(actual, kind, float64(i)/40)
				}
				fmt.Println("native", kind, time.Since(start)/40)
			}
		}
	}
}
