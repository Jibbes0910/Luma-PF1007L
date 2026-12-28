package main

import "golang.org/x/sys/cpu"

//go:noescape
func mixNEON(dst, a, b *byte, n, inverse, weight uint32)

func mixBlock(dst, a, b []byte, w uint32) {
	if !cpu.ARM.HasNEON || len(dst)%32 != 0 || len(dst) == 0 {
		mixGeneric(dst, a, b, w)
		return
	}
	_ = a[len(dst)-1]
	_ = b[len(dst)-1]
	mixNEON(&dst[0], &a[0], &b[0], uint32(len(dst)), 256-w, w)
}
