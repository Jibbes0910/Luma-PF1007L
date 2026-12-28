package main

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ---- log ----

var logBook struct {
	sync.Mutex
	lines []string
}

func logf(format string, v ...any) {
	s := time.Now().Format("15:04:05  ") + strings.ReplaceAll(fmt.Sprintf(format, v...), "\n", " / ")
	fmt.Fprintln(os.Stderr, "luma:", s)
	logBook.Lock()
	logBook.lines = append(logBook.lines, s)
	if len(logBook.lines) > 300 {
		logBook.lines = append([]string(nil), logBook.lines[100:]...)
	}
	logBook.Unlock()
}

func logLines() []string {
	logBook.Lock()
	defer logBook.Unlock()
	return append([]string(nil), logBook.lines...)
}

// ---- readings ----

// SysInfo holds real readings only. Empty strings mean "not available".
type SysInfo struct {
	Status     string // /run/status
	Addrs      []string
	Signal     string
	SSH        bool
	SSHKnown   bool
	Mounted    bool
	PhotosFree uint64
	PhotosSize uint64
	MemTotal   int64 // kB
	MemFree    int64
	Self       int64
	Load       string
	Temp       string
	Uptime     time.Duration
	Kernel     string
	Backlight  bool
	Touch      string
}

func readInfo(photos string) SysInfo {
	var s SysInfo
	b, _ := os.ReadFile("/run/status")
	s.Status = strings.TrimSpace(string(b))
	if ifs, e := net.Interfaces(); e == nil {
		for _, i := range ifs {
			if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
				continue
			}
			as, _ := i.Addrs()
			for _, a := range as {
				if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil {
					s.Addrs = append(s.Addrs, n.IP.String())
				}
			}
		}
	}
	for _, l := range fileLines("/proc/net/wireless") {
		if f := strings.Fields(l); len(f) > 3 && strings.HasSuffix(f[0], ":") {
			if v, e := strconv.ParseFloat(strings.TrimSuffix(f[3], "."), 64); e == nil && v < 0 {
				s.Signal = fmt.Sprintf("%.0f dBm", v)
			}
		}
	}
	for _, p := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		for _, l := range fileLines(p) {
			s.SSHKnown = true
			if f := strings.Fields(l); len(f) > 3 && strings.HasSuffix(f[1], ":0016") && f[3] == "0A" {
				s.SSH = true
			}
		}
	}
	s.Mounted = mounted(photos)
	s.PhotosFree, s.PhotosSize = diskSpace(photos)
	kb := func(p, key string) int64 {
		for _, l := range fileLines(p) {
			if f := strings.Fields(l); len(f) > 1 && f[0] == key {
				n, _ := strconv.ParseInt(f[1], 10, 64)
				return n
			}
		}
		return 0
	}
	s.MemTotal, s.MemFree, s.Self = kb("/proc/meminfo", "MemTotal:"), kb("/proc/meminfo", "MemAvailable:"), kb("/proc/self/status", "VmRSS:")
	if l := fileLines("/proc/loadavg"); len(l) > 0 {
		if f := strings.Fields(l[0]); len(f) > 0 {
			s.Load = f[0] + " on " + plural(runtime.NumCPU(), "core")
		}
	}
	zones, _ := filepath.Glob("/sys/class/thermal/thermal_zone*/temp")
	if len(zones) > 0 {
		if v := value(zones[0]); v > 1000 {
			s.Temp = fmt.Sprintf("%.0f °C", float64(v)/1000)
		} else if v > 0 {
			s.Temp = fmt.Sprintf("%d °C", v)
		}
	}
	if l := fileLines("/proc/uptime"); len(l) > 0 {
		if v, e := strconv.ParseFloat(strings.Fields(l[0] + " 0")[0], 64); e == nil {
			s.Uptime = time.Duration(v) * time.Second
		}
	}
	if l := fileLines("/proc/sys/kernel/osrelease"); len(l) > 0 {
		s.Kernel = "Linux " + l[0]
	}
	_, e := os.Stat(backlight)
	s.Backlight = e == nil
	s.Touch = findTouch()
	return s
}

func fileLines(p string) []string {
	f, e := os.Open(p)
	if e != nil {
		return nil
	}
	defer f.Close()
	var out []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		out = append(out, sc.Text())
	}
	return out
}

func mounted(p string) bool {
	for _, l := range fileLines("/proc/mounts") {
		if f := strings.Fields(l); len(f) > 1 && f[1] == p {
			return true
		}
	}
	return false
}

func bytesText(n uint64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.0f MB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%.0f KB", float64(n)/1024)
}

func durText(d time.Duration) string {
	m := int(d.Minutes())
	switch {
	case m >= 1440:
		return plural(m/1440, "day") + " " + plural(m/60%24, "hour")
	case m >= 60:
		return plural(m/60, "hour") + " " + plural(m%60, "minute")
	}
	return plural(m, "minute")
}

func everyText(s int) string {
	switch {
	case s%3600 == 0:
		return plural(s/3600, "hour")
	case s%60 == 0:
		return plural(s/60, "minute")
	}
	return plural(s, "second")
}
