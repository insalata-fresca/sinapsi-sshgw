package core

import (
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type settings struct {
	path    string
	sum     [32]byte
	timeout time.Duration
	compare bool
}

func parseSettings(env []string) (settings, error) {
	var s settings
	mode := "go"
	s.timeout = time.Second
	var digest string
	var hasPath, hasDigest, hasCompare bool
	for _, entry := range env {
		key, value, _ := strings.Cut(entry, "=")
		switch key {
		case "SSHGW_CORE":
			if value != "go" && value != "external" {
				return s, errors.New("SSHGW_CORE: expected go or external")
			}
			mode = value
		case "SSHGW_CORE_PATH":
			s.path, hasPath = value, true
		case "SSHGW_CORE_SHA256":
			digest, hasDigest = value, true
		case "SSHGW_CORE_TIMEOUT_MS":
			n, err := strconv.ParseUint(value, 10, 16)
			if err != nil || n < 10 || n > 5000 {
				return s, errors.New("SSHGW_CORE_TIMEOUT_MS: expected 10..5000")
			}
			s.timeout = time.Duration(n) * time.Millisecond
		case "SSHGW_CORE_COMPARE":
			if value != "true" && value != "false" {
				return s, errors.New("SSHGW_CORE_COMPARE: expected true or false")
			}
			s.compare, hasCompare = value == "true", true
		default:
			if strings.HasPrefix(key, "SSHGW_CORE") {
				return s, errors.New(key + ": unknown setting")
			}
		}
	}
	if mode == "go" {
		switch {
		case hasPath:
			return s, errors.New("SSHGW_CORE_PATH requires SSHGW_CORE=external")
		case hasDigest:
			return s, errors.New("SSHGW_CORE_SHA256 requires SSHGW_CORE=external")
		case hasCompare:
			return s, errors.New("SSHGW_CORE_COMPARE requires SSHGW_CORE=external")
		}
		return s, nil
	}
	if !hasCompare {
		s.compare = true
	}
	if !filepath.IsAbs(s.path) {
		return s, errors.New("SSHGW_CORE_PATH: expected absolute path")
	}
	if len(digest) != 64 {
		return s, errors.New("SSHGW_CORE_SHA256: expected 64 hex digits")
	}
	if _, err := hex.Decode(s.sum[:], []byte(digest)); err != nil {
		return s, errors.New("SSHGW_CORE_SHA256: expected 64 hex digits")
	}
	return s, nil
}

// FromEnvironment completes the handshake before the gateway starts serving.
// The caller must close the decider on every exit path.
func FromEnvironment() (*Decider, error) {
	s, err := parseSettings(os.Environ())
	if err != nil {
		return nil, err
	}
	if s.path == "" {
		return Builtin(), nil
	}
	return startExternal(s)
}
