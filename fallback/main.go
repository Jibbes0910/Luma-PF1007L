package main

import (
	"encoding/binary"
	"fmt"
	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"golang.org/x/sys/unix"
	"image"
	"image/color"
	_ "image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"time"
)

var rect = image.Rect(0, 0, 1280, 800)

func solid(c color.RGBA) *image.Uniform { return image.NewUniform(c) }
func canvas() *image.RGBA               { return image.NewRGBA(rect) }
func status() string {
	data, _ := os.ReadFile("/run/status")
	if len(data) == 0 {
		return "LOCAL PHOTOS"
	}
	return strings.TrimSpace(string(data))
}
func welcome(msg string) *image.RGBA {
	im := canvas()
	bg := color.RGBA{19, 37, 42, 255}
	fg := color.RGBA{247, 241, 222, 255}
	gold := color.RGBA{255, 182, 115, 255}
	draw.Draw(im, rect, solid(bg), image.Point{}, draw.Src)
	f, _ := opentype.Parse(goregular.TTF)
	label := func(x, y int, size float64, c color.RGBA, s string) {
		face, _ := opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72})
		defer face.Close()
		d := font.Drawer{Dst: im, Src: solid(c), Face: face, Dot: fixed.P(x, y)}
		d.DrawString(s)
	}
	for y := 0; y < 800; y++ {
		for x := 810; x < 1280; x++ {
			if (x-1060)*(x-1060)+(y-310)*(y-310) < 126*126 {
				im.SetRGBA(x, y, gold)
			}
			if y > 680-(x-810)*3/4 {
				im.SetRGBA(x, y, color.RGBA{64, 118, 116, 255})
			}
			if y > 460+(x-810)/2 {
				im.SetRGBA(x, y, color.RGBA{37, 78, 82, 255})
			}
		}
	}
	label(85, 123, 24, gold, "P H O T O   F R A M E     /     0 1")
	title, subtitle := "Ready for photos", "Add JPEG or PNG files on the microSD card, then restart."
	if strings.HasPrefix(msg, "Connected") {
		title = "Frame online"
		subtitle = "The slideshow will resume automatically."
	}
	label(81, 330, 68, fg, title)
	label(85, 415, 30, fg, msg)
	label(85, 472, 26, fg, subtitle)
	label(85, 706, 21, gold, status())
	return im
}
func photo(p string) *image.RGBA {
	f, e := os.Open(p)
	if e != nil {
		return nil
	}
	defer f.Close()
	cfg, _, e := image.DecodeConfig(f)
	if e != nil || cfg.Width < 1 || cfg.Height < 1 || int64(cfg.Width)*int64(cfg.Height) > 48000000 {
		return nil
	}
	v := orientation(f)
	f.Seek(0, 0)
	src, _, e := image.Decode(f)
	if e != nil {
		return nil
	}
	W, H := 1280, 800
	if v >= 5 {
		W, H = H, W
	}
	w, h := W, H
	if cfg.Width*h > cfg.Height*w {
		h = max(1, cfg.Height*w/cfg.Width)
	} else {
		w = max(1, cfg.Width*h/cfg.Height)
	}
	im := image.NewRGBA(image.Rect(0, 0, W, H))
	draw.ApproxBiLinear.Scale(im, image.Rect(0, 0, w, h).Add(image.Pt((W-w)/2, (H-h)/2)), src, src.Bounds(), draw.Src, nil)
	if v != 1 {
		out := canvas()
		orient(out, im, v)
		return out
	}
	return im
}
func files(dir string) []string {
	var a []string
	filepath.WalkDir(dir, func(p string, d os.DirEntry, e error) error {
		if e != nil {
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		switch strings.ToLower(filepath.Ext(p)) {
		case ".jpg", ".jpeg", ".png":
			if d.Type().IsRegular() {
				a = append(a, p)
			}
		}
		return nil
	})
	return a
}
func tap(ch chan bool) {
	for {
		paths, _ := filepath.Glob("/dev/input/event*")
		for _, p := range paths {
			n, _ := os.ReadFile("/sys/class/input/" + filepath.Base(p) + "/device/name")
			if !strings.Contains(strings.ToLower(string(n)), "silead") {
				continue
			}
			f, e := os.Open(p)
			if e != nil {
				continue
			}
			var b [16]byte
			for {
				k, e := f.Read(b[:])
				if e != nil {
					break
				}
				if k == 16 && binary.LittleEndian.Uint16(b[8:]) == 1 && binary.LittleEndian.Uint16(b[10:]) == 330 && b[12] == 1 {
					select {
					case ch <- true:
					default:
					}
				}
			}
			f.Close()
		}
		time.Sleep(2 * time.Second)
	}
}
func value(p string) int {
	b, _ := os.ReadFile(p)
	i, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	return i
}
func run() {
	var fb []byte
	var stride, bpp, width, height int
	for {
		time.Sleep(time.Second)
		f, e := os.OpenFile("/dev/fb0", os.O_RDWR, 0)
		if e != nil {
			continue
		}
		base := "/sys/class/graphics/fb0/"
		bpp = value(base+"bits_per_pixel") / 8
		stride = value(base + "stride")
		sz, _ := os.ReadFile(base + "virtual_size")
		fmt.Sscanf(string(sz), "%d,%d", &width, &height)
		if (width == 800 && height >= 1280 || width == 1280 && height >= 800) && (bpp == 4 || bpp == 2) && stride >= width*bpp {
			fb, e = unix.Mmap(int(f.Fd()), 0, stride*(1024000/width), unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
			if e == nil {
				f.Close()
				break
			}
		}
		f.Close()
	}
	defer unix.Munmap(fb)
	flip := false
	show := func(im *image.RGBA) {
		for y := 0; y < 800; y++ {
			for x := 0; x < 1280; x++ {
				a, b := x, y
				if width == 800 {
					a, b = 799-y, x
				}
				if flip {
					a, b = width-1-a, 1024000/width-1-b
				}
				i := b*stride + a*bpp
				c := im.RGBAAt(x, y)
				if bpp == 4 {
					fb[i], fb[i+1], fb[i+2], fb[i+3] = c.B, c.G, c.R, 255
				} else {
					binary.LittleEndian.PutUint16(fb[i:], uint16(c.R>>3)<<11|uint16(c.G>>2)<<5|uint16(c.B>>3))
				}
			}
		}
	}
	flip = value("/card/flip.txt") == 1
	delay := value("/card/seconds.txt")
	if delay < 3 || delay > 86400 {
		delay = 30
	}
	ch := make(chan bool, 1)
	go tap(ch)
	announced := false
	started := time.Now()
	for {
		paths := files("/photos/Photos")
		count := 0
		for _, p := range paths {
			im := photo(p)
			if im == nil {
				continue
			}
			count++
			show(im)
			if !announced && time.Since(started) < 3*time.Minute {
				for n := 0; n < delay; n++ {
					if strings.HasPrefix(status(), "Wi-Fi   /   ") {
						show(welcome("Connected to your local network."))
						time.Sleep(12 * time.Second)
						show(im)
						announced = true
						break
					}
					select {
					case <-ch:
						n = delay
					case <-time.After(time.Second):
					}
				}
				continue
			}
			select {
			case <-ch:
			case <-time.After(time.Duration(delay) * time.Second):
			}
		}
		if count == 0 {
			show(welcome("Open Photos on the FRAMEPICS volume."))
			time.Sleep(3 * time.Second)
		}
	}
}
func main() {
	debug.SetMemoryLimit(360 << 20)
	if len(os.Args) < 2 || os.Args[1] != "--display" {
		if len(os.Args) < 2 {
			return
		}
		im := welcome("Open Photos on the FRAMEPICS volume.")
		if len(os.Args) > 2 {
			im = photo(os.Args[2])
			if im == nil {
				os.Exit(1)
			}
		}
		f, e := os.Create(os.Args[1])
		if e != nil {
			panic(e)
		}
		defer f.Close()
		if png.Encode(f, im) != nil {
			os.Exit(1)
		}
		return
	}
	for {
		func() { defer func() { recover() }(); run() }()
		time.Sleep(time.Second)
	}
}
