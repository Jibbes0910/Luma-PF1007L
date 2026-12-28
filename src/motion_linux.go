package main

import (
	"encoding/binary"
	"errors"
	"golang.org/x/sys/unix"
	"os"
	"strings"
)

func readMotion(f *os.File, reg byte, b []byte) error {
	if _, e := f.Write([]byte{reg}); e != nil {
		return e
	}
	n, e := f.Read(b)
	if e != nil {
		return e
	}
	if n != len(b) {
		return errors.New("short accelerometer read")
	}
	return nil
}

func openMotion() (func() (int, int, error), func(), error) {
	model, _ := os.ReadFile("/proc/device-tree/model")
	if !strings.Contains(string(model), "PF1007L") {
		return nil, nil, errors.New("unsupported frame")
	}
	f, e := os.OpenFile("/dev/i2c-1", os.O_RDWR, 0)
	if e != nil {
		return nil, nil, e
	}
	fail := func(e error) (func() (int, int, error), func(), error) { f.Close(); return nil, nil, e }
	if e = unix.IoctlSetInt(int(f.Fd()), 0x703, 0x19); e != nil {
		return fail(e)
	}
	var id, old [1]byte
	if e = readMotion(f, 0x0f, id[:]); e != nil {
		return fail(e)
	}
	if id[0] != 0x11 {
		return fail(errors.New("unexpected accelerometer ID"))
	}
	if e = readMotion(f, 0x20, old[:]); e != nil {
		return fail(e)
	}
	// SC7A20, 10 Hz with all axes enabled.
	if _, e = f.Write([]byte{0x20, 0x27}); e != nil {
		return fail(e)
	}
	return func() (int, int, error) {
		var b [6]byte
		if err := readMotion(f, 0x28|0x80, b[:]); err != nil {
			return 0, 0, err
		}
		return int(int16(binary.LittleEndian.Uint16(b[:]))) / 16, int(int16(binary.LittleEndian.Uint16(b[2:]))) / 16, nil
	}, func() { f.Write([]byte{0x20, old[0]}); f.Close() }, nil
}
