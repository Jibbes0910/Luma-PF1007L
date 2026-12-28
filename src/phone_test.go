package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPhoneSession(t *testing.T) {
	_, network, _ := net.ParseCIDR("192.168.10.0/24")
	s := phoneSession{root: t.TempDir(), host: "192.168.10.50:9999", network: network, key: "session", code: "one-time", lock: make(chan struct{}, 1), seen: map[string]bool{}, notify: func(bool) {}}
	var photo bytes.Buffer
	png.Encode(&photo, image.NewRGBA(image.Rect(0, 0, 20, 20)))
	post := func(path, token string, data []byte, want int) string {
		r := httptest.NewRequest("POST", "http://"+s.host+path, bytes.NewReader(data))
		r.RemoteAddr = "192.168.10.20:62000"
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Origin", "http://"+s.host)
		out := httptest.NewRecorder()
		s.ServeHTTP(out, r)
		if out.Code != want {
			t.Fatal(path, out.Code, out.Body.String())
		}
		return out.Body.String()
	}
	path := "/send?album=Summer"
	post(path, "", nil, 403)
	post("/pair", "wrong", nil, 403)
	var result map[string]any
	if json.Unmarshal([]byte(post("/pair", s.code, nil, 200)), &result) != nil || result["key"] != s.key {
		t.Fatal("pairing")
	}
	post("/pair", s.code, nil, 403)
	post("/send?album=../oops", s.key, photo.Bytes(), 400)
	post(path, s.key, []byte("not an image"), 415)
	if post(path, s.key, photo.Bytes(), 200) != "added" {
		t.Fatal("save")
	}
	if post("/send?album=Other", s.key, photo.Bytes(), 200) != "duplicate" {
		t.Fatal("duplicate")
	}
	clear(s.seen)
	if post(path, s.key, photo.Bytes(), 200) != "duplicate" {
		t.Fatal("on disk")
	}
	entries, _ := os.ReadDir(filepath.Join(s.root, "Summer"))
	if len(entries) != 1 {
		t.Fatal("count")
	}
	s.duration(1)
	if s.deadline.Load() == nil || s.expired() {
		t.Fatal("timer")
	}
	s.duration(5)
	if s.deadline.Load() != nil || s.expired() {
		t.Fatal("manual close")
	}
	past := time.Now().Add(-time.Minute)
	s.deadline.Store(&past)
	post(path, s.key, photo.Bytes(), 404)
}
