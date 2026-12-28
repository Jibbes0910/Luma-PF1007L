// Local, SSH-invoked Unix socket client. No listener or forwarded TCP port.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	if len(os.Args) != 2 {
		os.Exit(2)
	}
	path := os.Args[1]
	if path == "albums" {
		type album struct {
			Name  string `json:"name"`
			Count int    `json:"count"`
		}
		result := []album{}
		const root = "/photos/Photos"
		folders, _ := os.ReadDir(root)
		for _, f := range folders {
			if !f.IsDir() || strings.HasPrefix(f.Name(), ".") {
				continue
			}
			n := 0
			filepath.WalkDir(filepath.Join(root, f.Name()), func(p string, d os.DirEntry, e error) error {
				if e == nil && !d.IsDir() && !strings.HasPrefix(d.Name(), ".") {
					switch strings.ToLower(filepath.Ext(p)) {
					case ".jpg", ".jpeg", ".png":
						n++
					}
				}
				return nil
			})
			result = append(result, album{f.Name(), n})
		}
		json.NewEncoder(os.Stdout).Encode(result)
		return
	}
	method := "GET"
	if strings.HasPrefix(path, "/action?") {
		method = "POST"
	} else if path != "/status" && path != "/preview" {
		os.Exit(2)
	}
	tr := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "unix", "/run/luma.sock")
	}}
	c := http.Client{Transport: tr, Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequest(method, "http://local"+path, nil)
	if err != nil {
		os.Exit(2)
	}
	res, err := c.Do(req)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		fmt.Fprintln(os.Stderr, res.Status)
		os.Exit(1)
	}
	io.Copy(os.Stdout, io.LimitReader(res.Body, 6<<20))
}
