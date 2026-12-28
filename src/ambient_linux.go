package main

import (
	"errors"
	"golang.org/x/sys/unix"
	"os"
	"strings"
	"time"
	"unsafe"
)

// PF1007L LRADC0. Keep each peripheral access a single aligned word.
//
//go:noinline
func lightWord(p []byte, offset int) uint32 { return *(*uint32)(unsafe.Pointer(&p[offset])) }

//go:noinline
func configureLight(p []byte) { *(*uint32)(unsafe.Pointer(&p[0x800])) = 0x00c00041 }

func openAmbient() (func() (int, bool), error) {
	const device = "/sys/bus/platform/devices/1c22800.lradc/"
	const driver = "/sys/bus/platform/drivers/sun4i-a10-lradc-keys/"
	model, _ := os.ReadFile("/proc/device-tree/model")
	compatible, _ := os.ReadFile(device + "of_node/compatible")
	if !strings.Contains(string(model), "PF1007L") || strings.TrimRight(string(compatible), "\x00") != "allwinner,sun4i-a10-lradc-keys" {
		return nil, errors.New("unsupported light sensor")
	}
	f, err := os.OpenFile("/dev/mem", os.O_RDWR|unix.O_SYNC, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if _, err = os.Stat(device + "driver"); err == nil {
		if err = os.WriteFile(driver+"unbind", []byte("1c22800.lradc"), 0); err != nil {
			return nil, err
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	p, err := unix.Mmap(int(f.Fd()), 0x01c22000, 4096, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
	if err != nil {
		return nil, err
	}
	if lightWord(p, 0x800) != 0x00c00041 {
		configureLight(p)
		time.Sleep(100 * time.Millisecond)
	}
	if err = unix.Mprotect(p, unix.PROT_READ); err != nil {
		unix.Munmap(p)
		return nil, err
	}
	return func() (int, bool) { return int(lightWord(p, 0x80c) & 63), lightWord(p, 0x800) == 0x00c00041 }, nil
}
