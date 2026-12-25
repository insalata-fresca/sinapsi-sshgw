//go:build !linux

package core

import "errors"

func startExternal(settings) (*Decider, error) {
	return nil, errors.New("SSHGW_CORE=external is available only on Linux")
}
