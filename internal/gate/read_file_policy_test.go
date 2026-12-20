package gate

import "testing"

// Every input from ReadFilePolicyTests at the legacy fixture.
func TestReadFilePolicyTests(t *testing.T) {
	policies := map[string]*ReadFilePolicy{
		"default": mustPolicy(t, nil),
		"allow":   mustPolicy(t, &PolicyConfig{Allow: []string{"/var/log/**"}}),
		"deny":    mustPolicy(t, &PolicyConfig{Allow: []string{"/var/log/**"}, Deny: []string{"/var/log/secret/**"}}),
		"star":    mustPolicy(t, &PolicyConfig{Allow: []string{"/var/log/*"}}),
	}
	const (
		absolute  = "remotePath must be an absolute path"
		escapes   = "remotePath escapes root or contains unresolved '..'"
		secret    = "path blocked by read_file secret denylist"
		allowlist = "path not in read_file allowlist for this server"
		deny      = "path blocked by read_file deny rule"
	)
	cases := []struct{ policy, path, canonical, refusal string }{
		{"default", "etc/hosts", "", absolute},
		{"default", "/a/../../etc/passwd", "", escapes},
		{"default", "/var/log/../log/syslog", "/var/log/syslog", ""},
		{"default", "/etc/ssl/private/server.key", "/etc/ssl/private/server.key", secret},
		{"default", "/home/deploy/.ssh/id_ed25519", "/home/deploy/.ssh/id_ed25519", secret},
		{"default", "/opt/app/config.env", "/opt/app/config.env", secret},
		{"default", "/var/lib/app/app.sqlite", "/var/lib/app/app.sqlite", secret},
		{"default", "/etc/app/secrets/token", "/etc/app/secrets/token", secret},
		{"default", "/srv/tls/cert.pem", "/srv/tls/cert.pem", secret},
		{"default", "/data/vaultwarden/db.sqlite3", "/data/vaultwarden/db.sqlite3", secret},
		{"default", "/data/bitwarden/bwdata/config.json", "/data/bitwarden/bwdata/config.json", secret},
		{"default", "/etc/infisical/infisical.env", "/etc/infisical/infisical.env", secret},
		{"default", "/etc/nats-client/agent.creds", "/etc/nats-client/agent.creds", secret},
		{"default", "/srv/nats-client/seed.nk", "/srv/nats-client/seed.nk", secret},
		{"default", "/etc/mcp-gateway/virtualization-adapter.json", "/etc/mcp-gateway/virtualization-adapter.json", secret},
		{"default", "/etc/mcp-gateway/secondary-inventory-adapter.json", "/etc/mcp-gateway/secondary-inventory-adapter.json", secret},
		{"default", "/etc/mcp-gateway/identity-provider.json", "/etc/mcp-gateway/identity-provider.json", secret},
		{"default", "/etc/mcp-gateway/sshgw.json", "/etc/mcp-gateway/sshgw.json", secret},
		{"default", "/etc/mcp-gateway/virtualization-adapter.json.pre-update", "/etc/mcp-gateway/virtualization-adapter.json.pre-update", secret},
		{"default", "/etc/mcp-gateway/sshgw.json.bak.2000-01-01", "/etc/mcp-gateway/sshgw.json.bak.2000-01-01", secret},
		{"default", "/etc/mcp-gateway/bw-master.cred", "/etc/mcp-gateway/bw-master.cred", secret},
		{"default", "/etc/mcp-gateway/agents/agent.jwk", "/etc/mcp-gateway/agents/agent.jwk", secret},
		{"default", "/opt/svc/master.cred", "/opt/svc/master.cred", secret},
		{"default", "/var/lib/app/agent-keys/agent.jwk", "/var/lib/app/agent-keys/agent.jwk", secret},
		{"default", "/srv/app/agents/id.jwk", "/srv/app/agents/id.jwk", secret},
		{"default", "/var/log/syslog", "/var/log/syslog", ""},
		{"default", "/etc/app/appsettings.json", "/etc/app/appsettings.json", ""},
		{"default", "/srv/web/package.json", "/srv/web/package.json", ""},
		{"default", "/data/nginx/proxy_host/1.conf", "/data/nginx/proxy_host/1.conf", ""},
		{"allow", "/var/log/syslog", "/var/log/syslog", ""},
		{"allow", "/etc/hosts", "/etc/hosts", allowlist},
		{"deny", "/var/log/syslog", "/var/log/syslog", ""},
		{"deny", "/var/log/secret/token", "/var/log/secret/token", deny},
		{"star", "/var/log/syslog", "/var/log/syslog", ""},
		{"star", "/var/log/nginx/access.log", "/var/log/nginx/access.log", allowlist},
	}
	for _, tc := range cases {
		canonical, refusal := policies[tc.policy].Evaluate(tc.path)
		if canonical != tc.canonical || refusal != tc.refusal {
			t.Errorf("Evaluate(%q, %q) = (%q, %q), want (%q, %q)",
				tc.policy, tc.path, canonical, refusal, tc.canonical, tc.refusal)
		}
	}
	t.Logf("%d ported path policy cases", len(cases))
}
