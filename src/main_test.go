package main

import (
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
)

func TestPhotos(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "one.JPG")
	f, _ := os.Create(p)
	pic := image.NewRGBA(image.Rect(0, 0, 20, 10))
	for y := 0; y < 10; y++ {
		for x := 0; x < 20; x++ {
			pic.Set(x, y, color.White)
		}
	}
	jpeg.Encode(f, pic, nil)
	f.Close()
	if len(files(dir)) != 1 || photo(p) == nil {
		t.Fatal("JPEG")
	}
	data, _ := os.ReadFile(p)
	exif := []byte{255, 225, 0, 34, 'E', 'x', 'i', 'f', 0, 0, 'I', 'I', 42, 0, 8, 0, 0, 0, 1, 0, 18, 1, 3, 0, 1, 0, 0, 0, 6, 0, 0, 0, 0, 0, 0, 0}
	os.WriteFile(p, append(append([]byte{255, 216}, exif...), data[2:]...), 0600)
	im := photo(p)
	if im == nil || im.RGBAAt(640, 20).R < 240 || im.RGBAAt(10, 400).R != 0 {
		t.Fatal("EXIF portrait")
	}
	os.WriteFile(p, []byte("invalid"), 0600)
	if photo(p) != nil {
		t.Fatal("invalid")
	}
}
