package main

import (
	"os"
	"testing"
	"time"
)

func TestAmbientProbe(t *testing.T) {
	if os.Getenv("LUMA_LIGHT_CHECK") != "1" {
		t.Skip()
	}
	read, err := openAmbient()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		v, ok := read()
		t.Log(v, ok)
		if !ok {
			t.Fatal("sensor unavailable")
		}
		time.Sleep(250 * time.Millisecond)
	}
}
