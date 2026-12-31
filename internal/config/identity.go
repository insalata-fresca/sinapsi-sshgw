package config

import (
	"errors"
	"net/netip"
	"os"
	"strings"
)

const (
	identityPeerEnv         = "SSHGW_IDENTITY_PEER_IP"
	identityCallerHeaderEnv = "SSHGW_IDENTITY_CALLER_HEADER"
	identityRoleHeaderEnv   = "SSHGW_IDENTITY_ROLE_HEADER"
	identityRoleEnv         = "SSHGW_IDENTITY_ROLE"
)

// Identity says who may name the caller of a request: one peer address, in two
// headers that it sets itself.
type Identity struct {
	Peer                     netip.Addr
	CallerHeader, RoleHeader string
	Role                     string
}

// IdentityFromEnvironment returns the zero value when no setting is present.
func IdentityFromEnvironment() (Identity, error) {
	peer := os.Getenv(identityPeerEnv)
	id := Identity{CallerHeader: os.Getenv(identityCallerHeaderEnv), RoleHeader: os.Getenv(identityRoleHeaderEnv), Role: os.Getenv(identityRoleEnv)}
	if peer == "" && id == (Identity{}) {
		return id, nil
	}
	if addr, err := netip.ParseAddr(peer); err == nil {
		id.Peer = addr.Unmap()
	}
	if err := id.Validate(); err != nil {
		return Identity{}, err
	}
	return id, nil
}

// Validate requires the complete set. Its errors never show a value.
func (id Identity) Validate() error {
	var problems []error
	if !id.Peer.IsValid() || id.Peer.IsUnspecified() || id.Peer != id.Peer.Unmap() {
		problems = append(problems, errors.New(identityPeerEnv+" must be the address of the one trusted peer"))
	}
	if !headerName(id.CallerHeader) || !headerName(id.RoleHeader) || strings.EqualFold(id.CallerHeader, id.RoleHeader) {
		problems = append(problems, errors.New(identityCallerHeaderEnv+" and "+identityRoleHeaderEnv+" must be two different header names"))
	}
	if id.Role == "" || id.Role != strings.TrimSpace(id.Role) || strings.ContainsFunc(id.Role, func(r rune) bool { return r < ' ' || r > '~' || r == ',' }) {
		problems = append(problems, errors.New(identityRoleEnv+" must be one role in printable ASCII without a comma"))
	}
	return errors.Join(problems...)
}

func headerName(name string) bool {
	return name != "" && !strings.ContainsFunc(name, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_')
	})
}
