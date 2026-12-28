//go:build !linux

package main

import "errors"

func diskSpace(string) (free, size uint64) { return 0, 0 }
func kernelLog() []string                  { return nil }
func halt(bool) error                      { return errors.New("only available on the frame") }

func openAmbient() (func() (int, bool), error) { return nil, errors.New("unsupported light sensor") }
func openMotion() (func() (int, int, error), func(), error) {
	return nil, nil, errors.New("unsupported frame")
}
