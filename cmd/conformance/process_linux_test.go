//go:build linux

package main

import (
	"os"
	"testing"
)

func TestPin(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	x, err := openCore(exe, "")
	if err != nil {
		t.Fatal(err)
	}
	x.file.Close()
	if _, err := openCore(exe, x.sum); err != nil {
		t.Fatal(err)
	}
	if _, err := openCore(exe, "00"); err == nil {
		t.Fatal("a wrong checksum was accepted")
	}
}
