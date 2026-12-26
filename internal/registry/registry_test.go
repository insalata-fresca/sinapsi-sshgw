package registry

import (
	"context"
	"net/netip"
	"reflect"
	"strings"
	"testing"
)

const exampleRegistry = `[
  {
    "name": "alpha", "host": "alpha.example.com", "port": 2222, "username": "deploy",
    "privateKey": "/etc/sshgw/keys/example", "certificate": " /cert.pub ", "whitelist": "^uptime$|^df -h$", "pty": true
  },
  {
    "name": "beta", "host": "beta.example.com",
    "readFilePolicy": { "allow": ["/var/log/**"], "deny": ["/var/log/secret/**"] }
  },
  { "host": "nameless.example.com" }
]`

func TestRegistry(t *testing.T) {
	for _, tt := range []struct {
		name  string
		input string
		check func(*testing.T, *Registry)
	}{
		{"parses_and_indexes_by_name_dropping_nameless_entries", exampleRegistry, func(t *testing.T, reg *Registry) {
			all := reg.All()
			if len(all) != 2 || all[0].Name != "alpha" || all[1].Name != "beta" {
				t.Fatalf("unexpected entries: %+v", all)
			}
			for _, name := range []string{"alpha", "beta"} {
				if _, ok := reg.Get(name); !ok {
					t.Errorf("missing %q", name)
				}
			}
		}},
		{"maps_scalar_fields_with_schema_defaults", exampleRegistry, func(t *testing.T, reg *Registry) {
			alpha, _ := reg.Get("alpha")
			if alpha.Host != "alpha.example.com" || alpha.Port != 2222 || alpha.Username != "deploy" ||
				alpha.Whitelist != "^uptime$|^df -h$" || alpha.PrivateKey != "/etc/sshgw/keys/example" ||
				alpha.Certificate != " /cert.pub " || !alpha.Pty {
				t.Errorf("unexpected alpha: %+v", alpha)
			}
			beta, _ := reg.Get("beta")
			if beta.Port != 22 || beta.Username != "root" || beta.Certificate != "" || beta.Pty {
				t.Errorf("unexpected defaults: %+v", beta)
			}
		}},
		{"surfaces_optional_read_file_policy", exampleRegistry, func(t *testing.T, reg *Registry) {
			alpha, _ := reg.Get("alpha")
			beta, _ := reg.Get("beta")
			want := &ReadFilePolicyConfig{Allow: []string{"/var/log/**"}, Deny: []string{"/var/log/secret/**"}}
			if alpha.ReadFilePolicy != nil || !reflect.DeepEqual(beta.ReadFilePolicy, want) {
				t.Fatalf("policy alpha = %+v, beta = %+v", alpha.ReadFilePolicy, beta.ReadFilePolicy)
			}
		}},
		{"property_names_and_lookup_are_case_sensitive", `[
			{"name":" "}, {"name":null},
			{"name":"Alpha", "host":"actual",
			 "readFilePolicy":{"deny":["/x"]}},
			{"name":"alpha", "host":"lower", "certificate":null}
		]`, func(t *testing.T, reg *Registry) {
			upper, okUpper := reg.Get("Alpha")
			lower, okLower := reg.Get("alpha")
			_, okMismatch := reg.Get("ALPHA")
			if len(reg.All()) != 2 || !okUpper || !okLower || okMismatch || upper.Host != "actual" ||
				upper.Port != 22 || len(upper.HostKeyFingerprints) != 0 || upper.ReadFilePolicy == nil ||
				upper.ReadFilePolicy.Allow != nil || !reflect.DeepEqual(upper.ReadFilePolicy.Deny, []string{"/x"}) ||
				lower.Host != "lower" || lower.Certificate != "" {
				t.Fatalf("unexpected entries: %+v", reg.All())
			}
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			reg, err := exampleSite(t).ParseJSON([]byte(tt.input))
			if err != nil {
				t.Fatal(err)
			}
			tt.check(t, reg)
		})
	}
}

func TestRegistryFingerprints(t *testing.T) {
	for _, tt := range []struct {
		name  string
		input string
		want  []string
	}{
		{"single_string", `[{"name":"s","hostKeyFingerprint":"SHA256:abc123"}]`, []string{"SHA256:abc123"}},
		{"array", `[{"name":"s","hostKeyFingerprint":["SHA256:a","SHA256:b"]}]`, []string{"SHA256:a", "SHA256:b"}},
		{"absent_is_nil", `[{"name":"s"}]`, nil},
		{"explicit_null_is_nil", `[{"name":"s","hostKeyFingerprint":null}]`, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			reg, err := exampleSite(t).ParseJSON([]byte(tt.input))
			if err != nil {
				t.Fatal(err)
			}
			entry, ok := reg.Get("s")
			if !ok || !reflect.DeepEqual(entry.HostKeyFingerprints, tt.want) {
				t.Fatalf("fingerprints = %v; want %v", entry.HostKeyFingerprints, tt.want)
			}
		})
	}
}

func TestInvalidRegistry(t *testing.T) {
	for _, tt := range []struct {
		name  string
		input string
	}{
		{"duplicate_name", `[{"name":"s"}, {"name":"s"}]`},
		{"unpaired_high_surrogate_name", `[{"name":"a\ud800"}]`},
		{"unpaired_low_surrogate_name", `[{"name":"a\udc00"}]`},
		{"unpaired_surrogate_followed_by_non_surrogate", `[{"name":"a\ud800\u1234"}]`},
		{"null_root", `null`},
		{"null_entry", `[null]`},
		{"null_port", `[{"name":"s","port":null}]`},
		{"string_port", `[{"name":"s","port":"22"}]`},
		{"null_pty", `[{"name":"s","pty":null}]`},
		{"bad_certificate_type", `[{"name":"s","certificate":42}]`},
		{"bad_certificate_utf8", "[{\"name\":\"s\",\"certificate\":\"\xff\"}]"},
		{"bad_pin_type", `[{"name":"s","hostKeyFingerprint":42}]`},
		{"bad_pin_array_element", `[{"name":"s","hostKeyFingerprint":[true]}]`},
		{"null_pin_array_element", `[{"name":"s","hostKeyFingerprint":[null]}]`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := exampleSite(t).ParseJSON([]byte(tt.input)); err == nil {
				t.Fatal("invalid registry was accepted")
			}
		})
	}
}

func TestRegistryUnicodeNames(t *testing.T) {
	for _, name := range []string{"\ufffd", "😀�", `\\ud800�`} {
		t.Run(name, func(t *testing.T) {
			source := `[{"name":"` + name + `"}]`
			if _, err := exampleSite(t).ParseJSON([]byte(source)); err != nil {
				t.Fatal(err)
			}
		})
	}
	if _, err := exampleSite(t).ParseJSON([]byte(`[{"name":"\ud83d\ude00\ufffd"}]`)); err != nil {
		t.Fatal(err)
	}
}

func TestRegistryRejectsLoneSurrogatesInStrings(t *testing.T) {
	for _, tt := range []struct {
		name  string
		input string
	}{
		{"name", `[{"name":"\ud800"}]`},
		{"host", `[{"name":"s","host":"\ud800"}]`},
		{"username", `[{"name":"s","username":"\ud800"}]`},
		{"privateKey", `[{"name":"s","privateKey":"\ud800"}]`},
		{"certificate", `[{"name":"s","certificate":"\ud800"}]`},
		{"whitelist", `[{"name":"s","whitelist":"\ud800"}]`},
		{"allow", `[{"name":"s","readFilePolicy":{"allow":["\ud800"]}}]`},
		{"deny", `[{"name":"s","readFilePolicy":{"deny":["\ud800"]}}]`},
		{"single_fingerprint", `[{"name":"s","hostKeyFingerprint":"\ud800"}]`},
		{"fingerprint_array", `[{"name":"s","hostKeyFingerprint":["\ud800"]}]`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := exampleSite(t).ParseJSON([]byte(tt.input)); err == nil {
				t.Fatalf("lone surrogate accepted in %s", tt.name)
			}
		})
	}
}
func TestWriteRegistry(t *testing.T) {
	for _, src := range []string{`[{"name":"CT9001-denied-host"}]`, `[{"name":"ct9001-x","writable":true}]`, `[{"name":"a.*","writable":true}]`, `[{"name":"a","writable":"true"}]`, `[{"name":"a","writable":true,"writable":false}]`, `[{"name":"a","writeAllow":null}]`, `[{"name":"a","writeDenyTokens":[""]}]`} {
		if _, err := exampleSite(t).ParseJSON([]byte(src)); err == nil {
			t.Errorf("accepted %s", src)
		}
	}
	reg, err := exampleSite(t).ParseJSON([]byte(`[{"name":"default"},{"name":"app","writable":true,"writeRoots":[],"writeUnits":[],"writeAllow":[],"writeDenyTokens":["9001"]}]`))
	if err != nil {
		t.Fatal(err)
	}
	entries := reg.All()
	if entries[0].Writable || !entries[1].Writable || entries[1].WriteAllow == nil || entries[1].WriteDenyTokens[0] != "9001" {
		t.Fatal("wrong registry write policy")
	}
}

func TestWriteScopeRegistry(t *testing.T) {
	for _, raw := range []string{
		`[{"name":"denied-host"}]`, `[{"name":"alias","host":"192.0.2.44"}]`, `[{"name":"alias","host":"CT9001-denied-host.example"}]`, `[{"name":"alias","uploadEventTarget":"9001"}]`,
		`[{"name":"alias","uploadEventTarget":"CT9001-denied-host"}]`, `[{"name":"app","writeUnits":null}]`,
	} {
		if _, err := exampleSite(t).ParseJSON([]byte(raw)); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
	reg, err := exampleSite(t).ParseJSON([]byte(`[{"name":"CT9002-denied-host-extra","host":"192.0.2.45","writable":true,"writeUnits":["app.service"],"writeRoots":["/srv/app/files"]}]`))
	if err != nil {
		t.Fatal(err)
	}
	e := reg.All()[0]
	if e.WriteUnits[0] != "app.service" || e.WriteRoots[0] != "/srv/app/files" {
		t.Fatal("missing write constraints")
	}
}

func TestMandatoryWriteScopes(t *testing.T) {
	for _, raw := range []string{
		`[{"name":"app","writable":true}]`, `[{"name":"app","writable":true,"writeRoots":[]}]`, `[{"name":"app","writable":true,"writeUnits":[]}]`,
	} {
		if _, err := exampleSite(t).ParseJSON([]byte(raw)); err == nil {
			t.Errorf("accepted missing scope: %s", raw)
		}
	}
	if _, err := exampleSite(t).ParseJSON([]byte(`[{"name":"app","writable":true,"writeRoots":[],"writeUnits":[]}]`)); err != nil {
		t.Fatal(err)
	}
}

func TestRegistryRejectsExcludedDNSAnswers(t *testing.T) {
	reg, err := exampleSite(t).ParseJSON([]byte(`[{"name":"alias","host":"fixture.invalid"}]`))
	if err != nil {
		t.Fatal(err)
	}
	for _, addr := range []string{"192.0.2.44", "::ffff:192.0.2.44"} {
		err := reg.resolve(t.Context(), func(_ context.Context, network, host string) ([]netip.Addr, error) {
			if host != "fixture.invalid" || network != "ip" {
				t.Fatalf("unexpected lookup %s %s", host, network)
			}
			return []netip.Addr{netip.MustParseAddr("127.0.0.1"), netip.MustParseAddr(addr)}, nil
		})
		if err == nil {
			t.Fatal("accepted excluded DNS answer")
		}
	}
}

func TestWriteRuns(t *testing.T) {
	for _, run := range []string{`null`, `{}`, `{"command":"demo","effect":2,"options":[]}`, `{"command":"demo","effect":2,"effect":1,"options":[],"args":[]}`, `{"command":"demo","effect":2,"options":null,"args":[]}`} {
		if _, err := exampleSite(t).ParseJSON([]byte(`[{"name":"app","writeRuns":[` + run + `]}]`)); err == nil {
			t.Error(run)
		}
	}
}

func TestUnknownRegistryKeys(t *testing.T) {
	for _, key := range []string{"Name", "Host", "Certificate", "Port", "hostkeyFingerprint", "unknown", "Writable", "readFilePolcy", "writeDenyToken"} {
		if _, err := exampleSite(t).ParseJSON([]byte(`[{"name":"demo","` + key + `":true}]`)); err == nil || !strings.Contains(err.Error(), key) {
			t.Error(key, err)
		}
	}
	for _, key := range []string{"Allow", "alow"} {
		if _, err := exampleSite(t).ParseJSON([]byte(`[{"name":"demo","readFilePolicy":{"` + key + `":[]}}]`)); err == nil || !strings.Contains(err.Error(), key) {
			t.Error(key, err)
		}
	}
}

func TestDuplicateFields(t *testing.T) {
	for field, raw := range map[string]string{
		"name":           `[{"name":"demo","name":"other"}]`,
		"certificate":    `[{"name":"demo","certificate":"demo","certificate":null}]`,
		"readFilePolicy": `[{"name":"demo","readFilePolicy":{"allow":["/srv/demo"]},"readFilePolicy":{}}]`,
		"deny":           `[{"name":"demo","readFilePolicy":{"deny":["/srv/demo"],"d\u0065ny":[]}}]`,
		"allow":          `[{"name":"demo","readFilePolicy":{"allow":["/srv/demo"],"allow":null}}]`,
	} {
		if _, err := exampleSite(t).ParseJSON([]byte(raw)); err == nil || !strings.Contains(err.Error(), "duplicate") || !strings.Contains(err.Error(), field) {
			t.Errorf("%s: %v", field, err)
		}
	}
}
