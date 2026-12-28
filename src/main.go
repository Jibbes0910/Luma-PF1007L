package main

import (
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	"image/png"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/image/draw"
)

const (
	photoRoot = "/photos/Photos"
	dataRoot  = "/photos/.luma"
	readyFile = "/run/luma.ready"
	sockFile  = "/run/luma.sock"
)

var rect = image.Rect(0, 0, 1280, 800)

func solid(c color.RGBA) *image.Uniform { return image.NewUniform(c) }
func canvas() *image.RGBA               { return image.NewRGBA(rect) }

func rawStatus() string {
	data, _ := os.ReadFile("/run/status")
	return strings.TrimSpace(string(data))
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

func value(p string) int {
	b, _ := os.ReadFile(p)
	i, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	return i
}

func cardInterval() int {
	if n := value("/card/seconds.txt"); n >= 3 && n <= 86400 {
		return n
	}
	return 30
}

func display() {
	os.Remove(readyFile)
	a := newApp(photoRoot, dataRoot, cardInterval())
	a.fb = openFB()
	if read, err := openAmbient(); err == nil {
		a.light.read = read
	} else {
		logf("ambient: %v", err)
	}
	a.rescan()
	a.ld.start()
	go a.st.writer()
	touch := make(chan rawFrame, 64)
	go readTouch(touch, func(ok bool) { a.post(func() { a.inputs, a.dirty = ok, true }) })
	go serve(a, sockFile)
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		<-quit
		a.st.Flush()
		os.Remove(readyFile)
		os.Exit(0)
	}()
	a.loop(touch)
}

func markReady() {
	if e := os.WriteFile(readyFile, []byte("ready\n"), 0644); e != nil {
		logf("ready: %v", e)
	}
}

// check reports what the frame would use, without drawing or changing anything.
func check() int {
	bad := 0
	say := func(ok bool, name, detail string) {
		mark := "ok  "
		if !ok {
			mark = "MISS"
			bad = 1
		}
		fmt.Printf("%s  %-12s %s\n", mark, name, detail)
	}
	fb := "/sys/class/graphics/fb0/"
	size, _ := os.ReadFile(fb + "virtual_size")
	_, e := os.Stat("/dev/fb0")
	say(e == nil, "framebuffer", fmt.Sprintf("%s, %d bpp, stride %d", strings.TrimSpace(string(size)), value(fb+"bits_per_pixel"), value(fb+"stride")))
	t := findTouch()
	say(t != "", "touch", t)
	_, e = os.Stat(backlight)
	say(e == nil, "backlight", backlight)
	n := len(files(photoRoot))
	say(n > 0, "photos", plural(n, "photo"))
	st, e := os.Stat(dataRoot)
	fmt.Printf("info  settings     present=%v\n", e == nil && st.IsDir())
	fmt.Printf("info  interval     %d s from the card\n", cardInterval())
	return bad
}

const usage = `luma --display                      run on the frame
luma --preview DIR [--library DIR]  write interface previews as PNG
luma --check                        report detected hardware
luma OUT.png [PHOTO]                render one photo
`

func main() {
	debug.SetMemoryLimit(140 << 20)
	debug.SetGCPercent(60)
	args := os.Args[1:]
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, usage)
		return
	}
	var out, lib string
	for i := 0; i < len(args) && strings.HasPrefix(args[i], "--"); i++ {
		switch args[i] {
		case "--display":
			display()
			return
		case "--check":
			os.Exit(check())
		case "--preview", "--library":
			if i+1 >= len(args) {
				fmt.Fprint(os.Stderr, usage)
				os.Exit(2)
			}
			if args[i] == "--preview" {
				out = args[i+1]
			} else {
				lib = args[i+1]
			}
			i++
		default:
			fmt.Fprint(os.Stderr, usage)
			os.Exit(2)
		}
	}
	if out != "" {
		if e := preview(out, lib); e != nil {
			fmt.Fprintln(os.Stderr, e)
			os.Exit(1)
		}
		return
	}
	if strings.HasPrefix(args[0], "--") {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	var im *image.RGBA
	if len(args) > 1 {
		if im = photo(args[1]); im == nil {
			os.Exit(1)
		}
	} else {
		a := newApp("", "", 30)
		a.scanned, a.still = true, true
		a.draw()
		im = a.im
	}
	if e := writePNG(args[0], im); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}

func writePNG(p string, im image.Image) error {
	f, e := os.Create(p)
	if e != nil {
		return e
	}
	e = (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(f, im)
	if c := f.Close(); e == nil {
		e = c
	}
	return e
}
