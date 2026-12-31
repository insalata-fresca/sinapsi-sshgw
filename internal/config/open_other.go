//go:build !unix

package config

import (
	"errors"
	"os"
)

func openNoFollow(string) (*os.File, error) {
	return nil, errors.New("requires Unix file permissions and no-follow opens")
}
