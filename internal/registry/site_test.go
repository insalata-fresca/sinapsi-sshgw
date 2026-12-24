package registry

import (
	"net/netip"
	"os"
	"strings"
	"testing"
)

func exampleSite(t *testing.T) SitePolicy {
	t.Helper()
	p, err := loadSite("../../site.json.example")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestSiteRequired(t *testing.T) {
	dir := t.TempDir()
	for _, path := range []string{"", dir, dir + "/missing"} {
		if _, err := Load("../../servers.json.example", path); err == nil || !strings.Contains(err.Error(), "SSHGW_SITE_FILE") {
			t.Errorf("site error: %v", err)
		}
	}
	for _, tc := range []struct{ data, key string }{
		{`{}`, "excludedServerNames"},
		{`{"excludedServerNames":[]}`, "excludedAddresses"},
		{`{"excludedServerNames":[],"excludedAddresses":[]}`, "deniedWords"},
		{`{"excludedServerNames":[],"excludedAddresses":[],"deniedWords":[],"extra":[]}`, "extra"},
		{`{"ExcludedAddresses":[]}`, "ExcludedAddresses"},
		{`{"excludedServerNames":null}`, "excludedServerNames"},
		{`{"excludedServerNames":[""]}`, "excludedServerNames"},
		{`{"excludedAddresses":["invalid"]}`, "excludedAddresses"},
		{`{"deniedWords":[null]}`, "deniedWords"},
		{`{"deniedWords":[],"deniedWords":[]}`, "deniedWords"},
		{`{"deniedWords":"x"}`, "deniedWords"},
		{`{} {}`, "JSON"},
	} {
		path := dir + "/site.json"
		if err := os.WriteFile(path, []byte(tc.data), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load("../../servers.json.example", path); err == nil || !strings.Contains(err.Error(), tc.key) {
			t.Errorf("want error naming %s, got %v", tc.key, err)
		}
	}
	if _, err := Load("../../servers.json.example", "../../site.json.example"); err != nil {
		t.Fatal(err)
	}
}

func TestSiteTargets(t *testing.T) {
	p := exampleSite(t)
	for _, value := range []string{"DENIED-HOST.", "Denied-Host.example.org.", "9001", "009001", "CT9001", "ct009001-other", "CT9001-alias.example", "192.0.2.44", "[192.0.2.44]", "[::ffff:192.0.2.44]", "::FFFF:c000:22c"} {
		for _, field := range []string{"name", "host", "uploadEventTarget"} {
			if !p.excludedTarget(value) {
				t.Errorf("missed %s", value)
			}
			_, err := p.ParseJSON([]byte(`[{"` + field + `":"` + value + `"}]`))
			if err == nil {
				t.Errorf("accepted %s as %s", value, field)
			}
		}
	}
	raw := []byte(`[{"name":"app","writeDenyTokens":["local"]}]`)
	r, err := p.ParseJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	e, _ := r.Get("app")
	if !e.ExcludedAddress(netip.MustParseAddr("::ffff:192.0.2.44")) || len(e.SiteDeniedWords) != 2 || len(e.WriteDenyTokens) != 1 {
		t.Fatal("missing site or server policy")
	}
	empty, err := ParseSite([]byte(`{"excludedServerNames":[],"excludedAddresses":[],"deniedWords":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := empty.ParseJSON([]byte(`[{"name":"ct9001","host":"192.0.2.44"}]`)); err != nil {
		t.Fatal(err)
	}
}

func TestLoadSiteExclusions(t *testing.T) {
	dir := t.TempDir()
	write := func(name, data string) string {
		t.Helper()
		file := dir + "/" + name
		if err := os.WriteFile(file, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		return file
	}
	site := write("site.json", `{"excludedServerNames":["unavailable"],"excludedAddresses":["127.0.0.1","::1"],"deniedWords":["sample"]}`)
	for _, tc := range []struct{ name, host, reason string }{
		{"unavailable", "", "excluded target"},
		{"fixture", "localhost", "resolves to an excluded address"},
	} {
		reg := write("servers.json", `[{"name":"`+tc.name+`","host":"`+tc.host+`"}]`)
		if _, err := Load(reg, site); err == nil || !strings.Contains(err.Error(), tc.reason) {
			t.Errorf("want %s, got %v", tc.reason, err)
		}
	}
	reg, err := Load(write("servers.json", `[{"name":"available"}]`), site)
	if err != nil {
		t.Fatal(err)
	}
	e, ok := reg.Get("available")
	if !ok || len(e.SiteDeniedWords) != 1 || e.SiteDeniedWords[0] != "sample" {
		t.Fatal("missing site words")
	}
}

func TestMissingSitePolicy(t *testing.T) {
	if _, err := (SitePolicy{}).ParseJSON([]byte(`[{"name":"fixture"}]`)); err == nil {
		t.Fatal("uninitialized site accepted")
	}
	addr := netip.MustParseAddr("192.0.2.1")
	if !(ServerEntry{}).ExcludedAddress(addr) {
		t.Fatal("missing exclusions allowed a destination")
	}
	site, err := ParseSite([]byte(`{"excludedServerNames":[],"excludedAddresses":[],"deniedWords":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	reg, err := site.ParseJSON([]byte(`[{"name":"fixture"}]`))
	if err != nil {
		t.Fatal(err)
	}
	if reg.All()[0].ExcludedAddress(addr) {
		t.Fatal("explicit empty list blocked a destination")
	}
}
