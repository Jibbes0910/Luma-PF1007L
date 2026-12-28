package main

import (
	"encoding/binary"
	"image"
	"io"
	"os"
)

// Read just the orientation in the first TIFF IFD of a JPEG APP1 segment.
func orientation(f *os.File) int {
	f.Seek(0, 0)
	var head [4]byte
	if _, e := io.ReadFull(f, head[:2]); e != nil || head[0] != 255 || head[1] != 216 {
		return 1
	}
	for i := 0; i < 32; i++ {
		if _, e := io.ReadFull(f, head[:]); e != nil || head[0] != 255 || head[1] == 218 {
			return 1
		}
		n := int(binary.BigEndian.Uint16(head[2:])) - 2
		if n < 0 {
			return 1
		}
		if head[1] != 225 {
			f.Seek(int64(n), 1)
			continue
		}
		data := make([]byte, n)
		if _, e := io.ReadFull(f, data); e != nil {
			return 1
		}
		if n < 14 || string(data[:6]) != "Exif\x00\x00" {
			continue
		}
		b := data[6:]
		var endian binary.ByteOrder = binary.BigEndian
		if string(b[:2]) == "II" {
			endian = binary.LittleEndian
		} else if string(b[:2]) != "MM" {
			return 1
		}
		off := endian.Uint32(b[4:8])
		if off > uint32(len(b)-2) || endian.Uint16(b[2:]) != 42 {
			return 1
		}
		count := int(endian.Uint16(b[off:]))
		b = b[off+2:]
		for j := 0; j < count && len(b) >= 12; j++ {
			if endian.Uint16(b) == 274 && endian.Uint16(b[2:]) == 3 && endian.Uint32(b[4:]) == 1 {
				v := int(endian.Uint16(b[8:]))
				if v >= 1 && v <= 8 {
					return v
				}
				return 1
			}
			b = b[12:]
		}
	}
	return 1
}

// Apply EXIF transforms after downsampling to avoid a second full-size image.
func orient(dst, src *image.RGBA, v int) {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			a, b := x, y
			if v == 2 || v == 3 || v == 7 || v == 8 {
				a = w - 1 - a
			}
			if v == 3 || v == 4 || v == 6 || v == 7 {
				b = h - 1 - b
			}
			if v >= 5 {
				a, b = b, a
			}
			dst.SetRGBA(a, b, src.RGBAAt(x, y))
		}
	}
}
