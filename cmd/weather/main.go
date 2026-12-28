// Device-only Open-Meteo sync. No host service or user data required.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

type location struct {
	City                string
	Latitude, Longitude float64
}
type response struct {
	Hourly struct {
		Time    []int64    `json:"time"`
		Celsius []*float64 `json:"temperature_2m"`
		Code    []*int     `json:"weather_code"`
		Day     []*int     `json:"is_day"`
	} `json:"hourly"`
}
type Hour struct {
	Time int64   `json:"time"`
	C    float64 `json:"c"`
	Code int     `json:"code"`
	Day  bool    `json:"day"`
}
type Forecast struct {
	City    string `json:"city"`
	Updated int64  `json:"updated"`
	Source  string `json:"source"`
	Hours   []Hour `json:"hours"`
}

func refresh() error {
	var loc location
	bodyConfig, err := os.ReadFile("/card/weather.json")
	if err != nil {
		return err
	}
	if json.Unmarshal(bodyConfig, &loc) != nil || loc.City == "" || loc.Latitude < -90 || loc.Latitude > 90 || loc.Longitude < -180 || loc.Longitude > 180 {
		return errors.New("invalid weather location")
	}
	endpoint := fmt.Sprintf("https://api.open-meteo.com/v1/forecast?latitude=%.4f&longitude=%.4f&hourly=temperature_2m,weather_code,is_day&timezone=UTC&timeformat=unixtime&forecast_days=4", loc.Latitude, loc.Longitude)
	cl := http.Client{Timeout: 24 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, e := cl.Get(endpoint)
	if e != nil {
		return e
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return errors.New(r.Status)
	}
	var v response
	if e = json.NewDecoder(io.LimitReader(r.Body, 256<<10)).Decode(&v); e != nil {
		return e
	}
	h := v.Hourly
	n := len(h.Time)
	if n == 0 || n != len(h.Celsius) || n != len(h.Code) || n != len(h.Day) {
		return errors.New("incomplete response")
	}
	if t, e := http.ParseTime(r.Header.Get("Date")); e == nil && t.Year() >= 2026 && time.Since(t).Abs() > 2*time.Minute {
		if exec.Command("/bin/date", "-u", "-s", fmt.Sprintf("@%d", t.Unix())).Run() == nil {
			exec.Command("/bin/hwclock", "-u", "-w").Run()
		}
	}
	now := time.Now().Unix()
	f := Forecast{City: loc.City, Updated: now, Source: "Open-Meteo"}
	current := false
	for i, t := range h.Time {
		if t <= now-7200 || t >= now+72*3600 || h.Celsius[i] == nil || h.Code[i] == nil || h.Day[i] == nil {
			continue
		}
		if t <= now && now < t+3600 {
			current = true
		}
		f.Hours = append(f.Hours, Hour{t, *h.Celsius[i], *h.Code[i], *h.Day[i] != 0})
	}
	if !current {
		return errors.New("missing current hour")
	}
	body, e := json.Marshal(f)
	if e != nil {
		return e
	}
	dest := "/photos/.luma/weather.json"
	if e = os.MkdirAll(filepath.Dir(dest), 0700); e != nil {
		return e
	}
	if e = os.WriteFile(dest+".new", body, 0600); e != nil {
		return e
	}
	if e = os.Rename(dest+".new", dest); e != nil {
		return e
	}
	fmt.Printf("Synced %d hours directly at %s\n", len(f.Hours), time.Now().Format(time.RFC3339))
	return nil
}
func main() {
	if e := refresh(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
