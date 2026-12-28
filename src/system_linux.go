package main

import (
	"strings"

	"golang.org/x/sys/unix"
)

func diskSpace(p string) (free, size uint64) {
	var s unix.Statfs_t
	if unix.Statfs(p, &s) != nil {
		return 0, 0
	}
	return s.Bavail * uint64(s.Bsize), s.Blocks * uint64(s.Bsize)
}

func kernelLog() []string {
	b := make([]byte, 64<<10)
	n, e := unix.Klogctl(3, b) // SYSLOG_ACTION_READ_ALL
	if e != nil || n <= 0 {
		return nil
	}
	l := strings.Split(strings.TrimSpace(string(b[:n])), "\n")
	if len(l) > 1 {
		l = l[1:] // usually cut in the middle
	}
	for i, s := range l {
		if strings.HasPrefix(s, "<") {
			if _, rest, ok := strings.Cut(s, ">"); ok {
				l[i] = rest
			}
		}
	}
	return l
}

// halt is only reached from the confirmation dialog. Storage is synced and, if
// the kernel allows it, made read-only first.
func halt(restart bool) error {
	unix.Sync()
	if e := unix.Mount("", "/photos", "", unix.MS_REMOUNT|unix.MS_RDONLY, ""); e != nil {
		logf("photos stay writable: %v", e)
		unix.Sync()
	}
	cmd := unix.LINUX_REBOOT_CMD_POWER_OFF
	if restart {
		cmd = unix.LINUX_REBOOT_CMD_RESTART
	}
	return unix.Reboot(cmd)
}
