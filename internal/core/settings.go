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

const defaultTimeout = 10 * time.Second

type settings struct {
	path    string
	sum     [32]byte
	timeout time.Duration
	compare bool
}

func parseSettings(env []string) (settings, error) {
	var s settings
	mode := "go"
	s.timeout = defaultTimeout
	var digest string
	var hasPath, hasDigest bool
	for _, entry := range env {
		key, value, _ := strings.Cut(entry, "=")
		switch key {
		case "SSHGW_CORE":
			if value != "go" && value != "external" && value != "compare" {
				return s, errors.New("SSHGW_CORE: expected go, external or compare")
			}
			mode = value
		case "SSHGW_CORE_PATH":
			s.path, hasPath = value, true
		case "SSHGW_CORE_SHA256":
			digest, hasDigest = value, true
		case "SSHGW_CORE_TIMEOUT_MS":
			n, err := strconv.ParseUint(value, 10, 16)
			if err != nil || n < 100 || n > 60000 {
				return s, errors.New("SSHGW_CORE_TIMEOUT_MS: expected 100..60000")
			}
			s.timeout = time.Duration(n) * time.Millisecond
		case "SSHGW_CORE_COMPARE":
			return s, errors.New("SSHGW_CORE_COMPARE was removed: use SSHGW_CORE=compare for both or SSHGW_CORE=external for the program alone")
		default:
			if strings.HasPrefix(key, "SSHGW_CORE") {
				return s, errors.New(key + ": unknown setting")
			}
		}
	}
	if mode == "go" {
		switch {
		case hasPath:
			return s, errors.New("SSHGW_CORE_PATH requires SSHGW_CORE=external or compare")
		case hasDigest:
			return s, errors.New("SSHGW_CORE_SHA256 requires SSHGW_CORE=external or compare")
		}
		return s, nil
	}
	s.compare = mode == "compare"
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
		return newDecider(GoCore{}, s.timeout), nil
	}
	return startExternal(s)
}
