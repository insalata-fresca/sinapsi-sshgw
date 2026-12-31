package config

import (
	"net/netip"
	"strings"
	"testing"
)

func TestIdentityFromEnvironment(t *testing.T) {
	complete := map[string]string{identityPeerEnv: "192.0.2.1", identityCallerHeaderEnv: "X-Caller", identityRoleHeaderEnv: "X-Role", identityRoleEnv: "operator"}
	for name, tt := range map[string]struct {
		set   map[string]string
		valid bool
	}{
		"complete":            {nil, true},
		"mapped address":      {map[string]string{identityPeerEnv: "::ffff:192.0.2.1"}, true},
		"no peer":             {map[string]string{identityPeerEnv: ""}, false},
		"network":             {map[string]string{identityPeerEnv: "192.0.2.0/24"}, false},
		"any address":         {map[string]string{identityPeerEnv: "0.0.0.0"}, false},
		"no caller header":    {map[string]string{identityCallerHeaderEnv: ""}, false},
		"no role header":      {map[string]string{identityRoleHeaderEnv: ""}, false},
		"same header":         {map[string]string{identityRoleHeaderEnv: "x-caller"}, false},
		"invalid header name": {map[string]string{identityCallerHeaderEnv: "X Caller"}, false},
		"no role":             {map[string]string{identityRoleEnv: ""}, false},
		"two roles":           {map[string]string{identityRoleEnv: "operator,viewer"}, false},
		"space around role":   {map[string]string{identityRoleEnv: " operator"}, false},
	} {
		t.Run(name, func(t *testing.T) {
			var env []string
			for key, value := range complete {
				if other, ok := tt.set[key]; ok {
					value = other
				}
				t.Setenv(key, value)
				env = append(env, key+"="+value)
			}
			if err := CheckEnvironment(env); err != nil {
				t.Fatal(err)
			}
			id, err := IdentityFromEnvironment()
			if (err == nil) != tt.valid || !tt.valid && id != (Identity{}) {
				t.Fatal(id, err)
			}
			if tt.valid && id != (Identity{netip.MustParseAddr("192.0.2.1"), "X-Caller", "X-Role", "operator"}) {
				t.Fatal(id)
			}
			if err != nil && strings.Contains(err.Error(), "192.0.2") {
				t.Fatal("an error shows a value")
			}
		})
	}
	for key := range complete {
		t.Setenv(key, "")
	}
	if id, err := IdentityFromEnvironment(); err != nil || id != (Identity{}) || id.Validate() == nil {
		t.Fatal(id, err)
	}
}
