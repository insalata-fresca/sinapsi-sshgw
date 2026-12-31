//go:build !unix

package main

import "errors"

func publishProfile(stage, dest string) error {
	return errors.New("init requires a Unix filesystem")
}
