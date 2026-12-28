package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/jpeg"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAlbumManagement(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "Photos")
	data := filepath.Join(base, ".luma")
	os.MkdirAll(filepath.Join(root, "Summer"), 0755)
	path := filepath.Join(root, "Summer", "a.jpg")
	f, e := os.Create(path)
	if e != nil {
		t.Fatal(e)
	}
	jpeg.Encode(f, image.NewRGBA(image.Rect(0, 0, 45, 51)), nil)
	f.Close()
	st, _ := os.Stat(path)
	p := &Photo{Rel: "Summer/a.jpg"}
	p.Size = st.Size()
	p.Mod = st.ModTime().Unix()
	l := newLibrary(root, data)
	l.Photos = []*Photo{p}
	m := newManager(l)
	_, netw, _ := net.ParseCIDR("192.168.11.0/24")
	s := phoneSession{root: root, network: netw, host: "192.168.11.2", peer: "192.168.11.3", key: "test", code: "other", lock: make(chan struct{}, 1), notify: func(bool) {}}
	call := func(route, key, body string, want int) []byte {
		r := httptest.NewRequest("POST", "http://"+s.host+route, strings.NewReader(body))
		r.RemoteAddr = s.peer + ":4545"
		r.Header.Set("Authorization", "Bearer "+key)
		r.Header.Set("Origin", "http://"+s.host)
		out := httptest.NewRecorder()
		s.ServeHTTP(out, r)
		if out.Code != want {
			t.Fatal(route, out.Code, out.Body.String())
		}
		return out.Body.Bytes()
	}
	call("/list", "test", "", 404)
	call("/trash", "test", "", 404)
	s.manager = m
	call("/send", "test", "", 404)
	call("/list", "wrong", "", 403)
	id := m.list[0].ID
	body := "[\"" + id + "\"]"
	call("/trash", "test", "[\"../oops\"]", 409)
	call("/trash", "test", "[\""+id+"\",\"bad\"]", 409)
	if _, e := jpeg.Decode(bytes.NewReader(call("/thumb?id="+id, "test", "", 200))); e != nil {
		t.Fatal(e)
	}
	call("/trash", "test", body, 200)
	if _, e := os.Stat(path); !os.IsNotExist(e) {
		t.Fatal("not moved")
	}
	l.Photos = nil
	m = newManager(l)
	m.readTrash()
	s.manager = m
	if len(m.list) != 1 || !m.list[0].Trash {
		t.Fatal("trash not persisted")
	}
	b, _ := json.Marshal([]string{m.list[0].ID})
	os.WriteFile(path, []byte("existing"), 0600)
	call("/restore", "test", string(b), 409)
	if data, _ := os.ReadFile(path); string(data) != "existing" {
		t.Fatal("overwritten")
	}
	os.Remove(path)
	call("/restore", "test", string(b), 200)
	if st2, e := os.Stat(path); e != nil || st2.Size() != st.Size() {
		t.Fatal("missing restore")
	}
}
