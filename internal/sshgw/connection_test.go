package sshgw

import (
	"strings"
	"testing"
)

func TestSshgwValidationTests(t *testing.T) {
	groups := []struct {
		name     string
		validate func(*string) string
		want     string
		inputs   []*string
	}{
		{"connection", ValidateConnectionName, "", stringPointers("alpha", "beta-01", "prod_node.2")},
		{"connection", ValidateConnectionName, "connectionName is required", append(stringPointers("", "   "), nil)},
		{"connection", ValidateConnectionName, "connectionName too long (129 chars; max 128)", stringPointers(strings.Repeat("a", 129))},
		{"connection", ValidateConnectionName, "connectionName contains control characters", stringPointers("bad\nname", "bad\tname", "bad\rname", "bad\x00name")},
	}
	for _, g := range groups {
		for _, v := range g.inputs {
			if got := g.validate(v); got != g.want {
				t.Fatal(got)
			}
		}
	}
}
func stringPointers(ss ...string) []*string {
	var out []*string
	for _, s := range ss {
		out = append(out, &s)
	}
	return out
}
