package main

import (
	"encoding/binary"
	"image"
	"io"
	"os"
	"strings"
	"time"
)

// Meta is what Luma remembers about a file. Size and Mod validate the entry.
type Meta struct {
	Size  int64     `json:"s"`
	Mod   int64     `json:"m"`
	W     int       `json:"w"`
	H     int       `json:"h"`
	Taken time.Time `json:"t,omitzero"`
	GPS   bool      `json:"g,omitempty"`
	Lat   float64   `json:"la,omitempty"`
	Lon   float64   `json:"lo,omitempty"`
	Hash  uint64    `json:"x,omitempty"`
	Read  bool      `json:"r"`
}

type tiff struct {
	b []byte
	o binary.ByteOrder
}

// ifd visits the entries of one directory; val is the inline or referenced data.
func (t tiff) ifd(off uint32, visit func(tag, typ uint16, val []byte)) {
	if uint64(off)+2 > uint64(len(t.b)) {
		return
	}
	n := int(t.o.Uint16(t.b[off:]))
	sizes := [...]uint64{0, 1, 1, 2, 4, 8, 1, 1, 2, 4, 8, 4, 8}
	for i := 0; i < n; i++ {
		p := uint64(off) + 2 + uint64(i)*12
		if p+12 > uint64(len(t.b)) {
			return
		}
		e := t.b[p : p+12]
		typ := t.o.Uint16(e[2:])
		if int(typ) >= len(sizes) {
			continue
		}
		size := uint64(t.o.Uint32(e[4:])) * sizes[typ]
		if size <= 4 {
			visit(t.o.Uint16(e), typ, e[8:8+size])
			continue
		}
		at := uint64(t.o.Uint32(e[8:]))
		if at+size <= uint64(len(t.b)) {
			visit(t.o.Uint16(e), typ, t.b[at:at+size])
		}
	}
}

func (t tiff) degrees(v []byte) (float64, bool) {
	if len(v) < 24 {
		return 0, false
	}
	d, scale := 0.0, 1.0
	for i := 0; i < 3; i++ {
		den := t.o.Uint32(v[i*8+4:])
		if den == 0 {
			return 0, false
		}
		d += float64(t.o.Uint32(v[i*8:])) / float64(den) / scale
		scale *= 60
	}
	return d, true
}

func parseEXIF(b []byte, m *Meta) {
	if len(b) < 8 {
		return
	}
	t := tiff{b, binary.BigEndian}
	if string(b[:2]) == "II" {
		t.o = binary.LittleEndian
	} else if string(b[:2]) != "MM" {
		return
	}
	var exif, gps uint32
	t.ifd(t.o.Uint32(b[4:]), func(tag, typ uint16, v []byte) {
		if typ == 4 && len(v) == 4 {
			switch tag {
			case 0x8769:
				exif = t.o.Uint32(v)
			case 0x8825:
				gps = t.o.Uint32(v)
			}
		}
	})
	if exif != 0 {
		t.ifd(exif, func(tag, typ uint16, v []byte) {
			if tag != 0x9003 || typ != 2 {
				return
			}
			s := strings.TrimRight(string(v), "\x00 ")
			if d, e := time.Parse("2006:01:02 15:04:05", s); e == nil && saneDate(d) {
				m.Taken = d
			}
		})
	}
	if gps != 0 {
		var ns, ew string
		var lat, lon float64
		var a, o bool
		t.ifd(gps, func(tag, typ uint16, v []byte) {
			switch {
			case tag == 1 && len(v) > 0:
				ns = string(v[:1])
			case tag == 3 && len(v) > 0:
				ew = string(v[:1])
			case tag == 2 && typ == 5:
				lat, a = t.degrees(v)
			case tag == 4 && typ == 5:
				lon, o = t.degrees(v)
			}
		})
		if a && o && lat <= 90 && lon <= 180 && (lat != 0 || lon != 0) && ns != "" && ew != "" {
			if ns == "S" {
				lat = -lat
			}
			if ew == "W" {
				lon = -lon
			}
			m.GPS, m.Lat, m.Lon = true, lat, lon
		}
	}
}

func saneDate(d time.Time) bool { return d.Year() >= 1826 && d.Year() <= 2200 }

// exifBlock returns the TIFF part of the first Exif APP1 segment.
func exifBlock(f io.ReadSeeker) []byte {
	f.Seek(0, io.SeekStart)
	var h [4]byte
	if _, e := io.ReadFull(f, h[:2]); e != nil || h[0] != 255 || h[1] != 216 {
		return nil
	}
	for i := 0; i < 32; i++ {
		if _, e := io.ReadFull(f, h[:]); e != nil || h[0] != 255 || h[1] == 218 {
			return nil
		}
		n := int(binary.BigEndian.Uint16(h[2:])) - 2
		if n < 0 {
			return nil
		}
		if h[1] != 225 {
			f.Seek(int64(n), io.SeekCurrent)
			continue
		}
		d := make([]byte, n)
		if _, e := io.ReadFull(f, d); e != nil {
			return nil
		}
		if n > 14 && string(d[:6]) == "Exif\x00\x00" {
			return d[6:]
		}
	}
	return nil
}

func readMeta(p string, m *Meta) {
	m.Read = true
	f, e := os.Open(p)
	if e != nil {
		m.Read = false
		return
	}
	defer f.Close()
	if cfg, _, e := image.DecodeConfig(f); e == nil {
		m.W, m.H = cfg.Width, cfg.Height
		if orientation(f) >= 5 {
			m.W, m.H = m.H, m.W
		}
	}
	parseEXIF(exifBlock(f), m)
}
