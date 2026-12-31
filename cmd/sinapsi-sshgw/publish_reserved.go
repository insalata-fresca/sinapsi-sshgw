//go:build unix

package main

import (
	"os"

	"golang.org/x/sys/unix"
)

// publishReserved needs only POSIX. Mkdir claims the name: it fails for any
// existing file, directory or symlink, also a dangling one. The rename then
// replaces the claimed directory with the complete stage in one step. It fails
// if somebody filled the directory or put something else in its place, so it
// never overwrites a file. A crash between the two calls leaves an empty
// directory. Linux uses renameat2 instead, which needs no such claim.
func publishReserved(stage, dest string) error {
	if err := os.Mkdir(dest, 0700); err != nil {
		return err
	}
	// os.Rename refuses every existing directory, also the claimed one.
	err := unix.Rename(stage, dest)
	if err != nil {
		_ = unix.Rmdir(dest) // removes nothing but an empty directory
	}
	return err
}
