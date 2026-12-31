//go:build unix

package config

import (
	"os"

	"golang.org/x/sys/unix"
)

// openNoFollow never waits for a pipe and refuses a symlink as last component.
func openNoFollow(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
}
