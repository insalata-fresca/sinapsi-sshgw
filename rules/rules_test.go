package rules

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"
)

func TestEmbedded(t *testing.T) {
	f, err := Load(data)
	if err != nil || Checksum != fmt.Sprintf("%x", sha256.Sum256(data)) {
		t.Fatal("rules identity", err)
	}
	seen := map[string]bool{}
	for _, list := range [][]Row{f.ProtectedPaths, f.GlobalDeny} {
		for _, row := range list {
			if row.Origin == "example" {
				seen[row.Name] = true
			}
		}
	}
	for _, name := range []string{"**/mcp-gateway", "**/mcp-gateway/**", "**/nats-client/**", "**/agents/**", "**/agent-keys/**"} {
		if !seen[name] {
			t.Fatal("missing example", name)
		}
	}
}

func TestReject(t *testing.T) {
	for _, raw := range [][]byte{nil, {}, []byte("{}"), []byte("null"), data[:len(data)/2], append(bytes.Clone(data), '0')} {
		if _, err := Load(raw); err == nil {
			t.Fatal("invalid file accepted")
		}
	}
	for _, tc := range [][2]string{
		{`"format"`, `"Format"`},
		{`"ls": {"kind"`, `" ls": {"kind"`},
		{`"**/id_*"`, `"**/id_* "`},
		{`"--connect-timeout"`, `"timeout"`},
		{`"--alt-svc"`, `"alt-svc"`},
		{`"/opt/"`, `"opt/"`},
		{`"/opt/"`, `"/opt"`},
		{`"/opt/"`, `"/"`},
		{`"ls": {"kind"`, `"mkdir": {"kind"`},
		{`"version": 1`, `"version": 1, "version": 1`},
		{`"kind": "leaf"`, `"kind": "other"`},
		{`"kind": "leaf"`, `"kind": "leaf", "extra": true`},
		{`"kind": "leaf"`, `"kind": "leaf", "k\u0069nd": "leaf"`},
		{`"ls": {"kind"`, `"": {"kind"`},
		{`"**/id_*"`, `""`},
		{`"**/id_*"`, `null`},
		{`"**/id_*"`, `"\ud800"`},
		{`"**/id_*"`, `{"source":"example"}`},
		{`"**/id_*"`, `{"name":"a","name":"b"}`},
		{`"**/id_*"`, `{"name":"a","origin":"other"}`},
		{`"**/id_*"`, `"` + strings.Repeat("a", 257) + `"`},
	} {
		raw := bytes.Replace(data, []byte(tc[0]), []byte(tc[1]), 1)
		if bytes.Equal(raw, data) {
			t.Fatalf("missing fixture %q", tc[0])
		}
		if _, err := Load(raw); err == nil {
			t.Errorf("accepted %s", tc[1])
		}
	}
}
