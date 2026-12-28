package main

import (
	"encoding/binary"
	"fmt"
	"image"
	"os"
	"strconv"
	"time"

	"golang.org/x/sys/unix"
)

const backlight = "/sys/class/backlight/backlight/brightness"

type fbDev struct {
	mem                        []byte
	stride, bpp, width, height int
	turned                     bool // /card/flip.txt
}

// openFB waits for a usable framebuffer.
func openFB() *fbDev {
	for {
		f, e := os.OpenFile("/dev/fb0", os.O_RDWR, 0)
		if e == nil {
			d := &fbDev{}
			base := "/sys/class/graphics/fb0/"
			d.bpp = value(base+"bits_per_pixel") / 8
			d.stride = value(base + "stride")
			sz, _ := os.ReadFile(base + "virtual_size")
			fmt.Sscanf(string(sz), "%d,%d", &d.width, &d.height)
			if (d.width == 800 && d.height >= 1280 || d.width == 1280 && d.height >= 800) && (d.bpp == 4 || d.bpp == 2) && d.stride >= d.width*d.bpp {
				d.mem, e = unix.Mmap(int(f.Fd()), 0, d.stride*(1024000/d.width), unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
				if e == nil {
					f.Close()
					d.turned = value("/card/flip.txt") == 1
					return d
				}
			}
			f.Close()
		}
		time.Sleep(time.Second)
	}
}

// Present copies the logical rectangle r. Pixels are gathered in small cached
// strips so framebuffer memory is only ever written, in order.
func (d *fbDev) Present(im *image.RGBA, r image.Rectangle, flip bool) {
	r = r.Intersect(rect)
	if r.Empty() {
		return
	}
	flip = flip != d.turned
	if d.width == 800 {
		const n = 16
		h, rb := r.Dy(), r.Dy()*d.bpp
		a0 := 800 - r.Max.Y
		if flip {
			a0 = r.Min.Y
		}
		strips := (r.Dx() + n - 1) / n
		// par only fans out for 48 rows or more; scale so strips count as rows.
		par(strips*n, func(from, to int) {
			buf := make([]byte, n*rb)
			for s := (from + n - 1) / n; s*n < to; s++ {
				x0 := r.Min.X + s*n
				w := min(n, r.Max.X-x0)
				for j := 0; j < h; j++ {
					y := r.Min.Y + j
					a := h - 1 - j
					if flip {
						a = j
					}
					src := im.Pix[y*im.Stride+x0*4:][:w*4]
					for i := 0; i < w; i++ {
						d.pixel(buf[i*rb+a*d.bpp:], src[i*4:])
					}
				}
				for i := 0; i < w; i++ {
					b := x0 + i
					if flip {
						b = 1279 - b
					}
					copy(d.mem[b*d.stride+a0*d.bpp:][:rb], buf[i*rb:])
				}
			}
		})
		return
	}
	row := make([]byte, r.Dx()*d.bpp)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		src := im.Pix[y*im.Stride+r.Min.X*4:][:r.Dx()*4]
		b, a := y, r.Min.X
		if flip {
			b, a = 799-y, 1280-r.Max.X
		}
		for i := 0; i < r.Dx(); i++ {
			k := i
			if flip {
				k = r.Dx() - 1 - i
			}
			d.pixel(row[k*d.bpp:], src[i*4:])
		}
		copy(d.mem[b*d.stride+a*d.bpp:], row)
	}
}

func (d *fbDev) pixel(dst, s []byte) {
	if d.bpp == 4 {
		v := binary.LittleEndian.Uint32(s)
		binary.LittleEndian.PutUint32(dst, v&0xff00|(v&0xff)<<16|(v>>16)&0xff|0xff000000)
		return
	}
	binary.LittleEndian.PutUint16(dst, uint16(s[0]>>3)<<11|uint16(s[1]>>2)<<5|uint16(s[2]>>3))
}

func setBacklight(n int) error {
	return os.WriteFile(backlight, []byte(strconv.Itoa(clampi(n, 0, 10))), 0644)
}
