package config

import (
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/approver"
)

const (
	clientTokenFileEnv  = "SSHGW_CLIENT_TOKEN_FILE"
	clientCallerEnv     = "SSHGW_CLIENT_CALLER"
	defaultClientCaller = "local-operator"
)

// Client is the one MCP client that authenticates with a bearer token on a
// loopback listener. The zero value means that this mode is off. The token
// stays private to this type and never appears in a formatted value.
type Client struct {
	caller, token string
	digest        [sha256.Size]byte
}

// NewClient checks both values. Its errors never show them.
func NewClient(caller, token string) (Client, error) {
	var problems []error
	if !approver.ValidScope(caller) || strings.ContainsFunc(caller, notPlain) {
		problems = append(problems, errors.New(clientCallerEnv+" must be 1 to 256 printable ASCII characters without spaces or commas"))
	}
	if !approver.ValidToken(token) {
		problems = append(problems, fmt.Errorf("%s must hold one token of %d to %d printable ASCII characters without spaces or commas", clientTokenFileEnv, approver.MinTokenBytes, approver.MaxTokenBytes))
	} else if strings.Contains(caller, token) {
		// The caller is written to the audit and sent to the approver.
		problems = append(problems, errors.New(clientCallerEnv+" must not contain the client token"))
	}
	if len(problems) > 0 {
		return Client{}, errors.Join(problems...)
	}
	return Client{caller, token, sha256.Sum256([]byte(token))}, nil
}

// ClientFromEnvironment reads the token once. A setting that is present but
// empty is an error, because its owner expects requests to be authenticated.
func ClientFromEnvironment() (Client, error) {
	path, enabled := os.LookupEnv(clientTokenFileEnv)
	caller, named := os.LookupEnv(clientCallerEnv)
	if !enabled {
		if named {
			return Client{}, errors.New(clientCallerEnv + " needs " + clientTokenFileEnv)
		}
		return Client{}, nil
	}
	if !named {
		caller = defaultClientCaller
	}
	var problems []error
	for _, name := range []string{identityPeerEnv, identityCallerHeaderEnv, identityRoleHeaderEnv, identityRoleEnv} {
		if os.Getenv(name) != "" {
			problems = append(problems, errors.New(clientTokenFileEnv+" conflicts with "+name+": choose one way to identify the caller"))
		}
	}
	var client Client
	token, err := readClientToken(path)
	if err == nil {
		client, err = NewClient(caller, token)
	}
	if err != nil {
		problems = append(problems, err)
	}
	if len(problems) > 0 {
		return Client{}, errors.Join(problems...)
	}
	return client, nil
}

func readClientToken(path string) (string, error) {
	f, err := openNoFollow(path)
	if err != nil {
		return "", errors.New("cannot open " + clientTokenFileEnv + ": it must name a readable regular file that is not a symlink")
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return "", errors.New(clientTokenFileEnv + " must name a regular file")
	}
	if mode := info.Mode().Perm(); mode != 0600 && mode != 0400 {
		return "", errors.New(clientTokenFileEnv + " must have mode 0600 or 0400")
	}
	raw, err := io.ReadAll(io.LimitReader(f, approver.MaxTokenBytes+3))
	if err != nil {
		return "", errors.New("cannot read " + clientTokenFileEnv)
	}
	return approver.TrimToken(raw), nil
}

func notPlain(r rune) bool { return r <= ' ' || r > '~' || r == ',' }

func (c Client) Enabled() bool { return c.token != "" }

// Caller names whoever presents the token.
func (c Client) Caller() string { return c.caller }

// Verify compares digests, so that the time tells nothing about the token or
// its length. It accepts nothing when the mode is off.
func (c Client) Verify(token string) bool {
	digest := sha256.Sum256([]byte(token))
	return subtle.ConstantTimeCompare(digest[:], c.digest[:]) == 1 && c.Enabled()
}

// CarriesToken reports whether a text contains the token.
func (c Client) CarriesToken(text string) bool {
	return c.Enabled() && strings.Contains(text, c.token)
}

// CheckListener requires a literal loopback address when the mode is on. A
// name such as localhost could resolve to something else.
func (c Client) CheckListener(addr string) error {
	if !c.Enabled() {
		return nil
	}
	if host, _, err := net.SplitHostPort(addr); err != nil || host != "127.0.0.1" && host != "::1" {
		return errors.New(clientTokenFileEnv + " needs LISTEN_ADDR or SSHGW_MCP_HOST with the literal address 127.0.0.1 or ::1")
	}
	return nil
}

// CheckApprover compares the client with the credential that the approver
// client has loaded and will send. It never reads the file again, because a
// rotated file could hold something else. Its errors never show a value.
func (c Client) CheckApprover(a interface{ CarriesToken(string) bool }) error {
	if !c.Enabled() {
		return nil
	}
	var problems []error
	if a.CarriesToken(c.token) {
		problems = append(problems, errors.New(clientTokenFileEnv+" and "+approverTokenFileEnv+" must hold different tokens, and the client token must not contain the other"))
	}
	if a.CarriesToken(c.caller) {
		problems = append(problems, errors.New(clientCallerEnv+" must not contain the approver token"))
	}
	return errors.Join(problems...)
}

// Format keeps the token out of every fmt verb.
func (c Client) Format(s fmt.State, _ rune) {
	fmt.Fprintf(s, "client(enabled=%t)", c.Enabled())
}
