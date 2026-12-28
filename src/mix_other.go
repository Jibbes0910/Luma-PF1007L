//go:build !arm

package main

func mixBlock(d, a, b []byte, w uint32) { mixGeneric(d, a, b, w) }
