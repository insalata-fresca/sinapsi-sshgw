package config

import (
	"net/netip"
	"strings"
	"testing"
)

func TestApproverFromEnvironment(t *testing.T) {
	identity := map[string]string{identityPeerEnv: "192.0.2.1", identityCallerHeaderEnv: "X-Caller", identityRoleHeaderEnv: "X-Role", identityRoleEnv: "operator"}
	id := Identity{netip.MustParseAddr("192.0.2.1"), "X-Caller", "X-Role", "operator"}
	const url, file = "https://approver.example.test", "/run/secrets/approver"
	for name, tt := range map[string]struct {
		mode, url, file string
		without         string // an identity setting to leave out, or "all"
		want            Approver
		problem         string
	}{
		"default":           {"", "", "", "all", Approver{}, ""},
		"none":              {"none", url, file, "", Approver{}, ""},
		"none, bad role":    {"none", "", "", identityRoleEnv, Approver{}, identityRoleEnv},
		"http":              {" HTTP ", url, file, "", Approver{true, url, file, id}, ""},
		"http, no identity": {"http", url, file, "all", Approver{}, identityPeerEnv},
		"http, no peer":     {"http", url, file, identityPeerEnv, Approver{}, identityPeerEnv},
		"http, no role":     {"http", url, file, identityRoleEnv, Approver{}, identityRoleEnv},
		"http, no URL":      {"http", "", file, "", Approver{}, approverURLEnv},
		"http, no file":     {"http", url, "", "", Approver{}, approverTokenFileEnv},
		"typo":              {"htpp", url, file, "", Approver{}, approverEnv + ":"},
	} {
		t.Run(name, func(t *testing.T) {
			env := map[string]string{approverEnv: tt.mode, approverURLEnv: tt.url, approverTokenFileEnv: tt.file}
			for key, value := range identity {
				if tt.without == key || tt.without == "all" {
					value = ""
				}
				env[key] = value
			}
			var list []string
			for key, value := range env {
				t.Setenv(key, value)
				list = append(list, key+"="+value)
			}
			if err := CheckEnvironment(list); err != nil {
				t.Fatal(err)
			}
			got, err := ApproverFromEnvironment()
			if got != tt.want || (err == nil) != (tt.problem == "") || err != nil && !strings.Contains(err.Error(), tt.problem) {
				t.Fatal(got, err)
			}
			if err != nil && (strings.Contains(err.Error(), "example.test") || strings.Contains(err.Error(), "htpp")) {
				t.Fatal("an error shows a value")
			}
		})
	}
	// There is no setting for the token itself.
	if err := CheckEnvironment([]string{"SSHGW_APPROVER_TOKEN=secret-value"}); err == nil || strings.Contains(err.Error(), "secret-value") {
		t.Fatal(err)
	}
}
