package config

import (
	"errors"
	"os"
	"strings"
)

const (
	approverEnv          = "SSHGW_APPROVER"
	approverURLEnv       = "SSHGW_APPROVER_URL"
	approverTokenFileEnv = "SSHGW_APPROVER_TOKEN_FILE"
)

// Approver holds the settings of the HTTP approver. HTTP is false by default,
// and then no other field is set.
type Approver struct {
	HTTP           bool
	URL, TokenFile string
	Identity       Identity
}

// ApproverFromEnvironment checks the identity settings also without an
// approver. With one they are required, unless the client authenticates with a
// token. ClientFromEnvironment checks that mode.
func ApproverFromEnvironment() (Approver, error) {
	id, err := IdentityFromEnvironment()
	switch strings.ToLower(strings.TrimSpace(os.Getenv(approverEnv))) {
	case "", "none":
		return Approver{}, err
	case "http":
	default:
		return Approver{}, errors.Join(errors.New(approverEnv+": expected none or http"), err)
	}
	if _, client := os.LookupEnv(clientTokenFileEnv); err == nil && id == (Identity{}) && !client {
		err = errors.Join(errors.New(approverEnv+"=http needs the identity settings or "+clientTokenFileEnv), id.Validate())
	}
	a := Approver{HTTP: true, URL: os.Getenv(approverURLEnv), TokenFile: os.Getenv(approverTokenFileEnv), Identity: id}
	for _, setting := range []struct{ name, value string }{{approverURLEnv, a.URL}, {approverTokenFileEnv, a.TokenFile}} {
		if setting.value == "" {
			err = errors.Join(err, errors.New(approverEnv+"=http needs "+setting.name))
		}
	}
	if err != nil {
		return Approver{}, err
	}
	return a, nil
}
