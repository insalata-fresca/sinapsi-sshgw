package rules

import (
	"testing"

	v "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
)

func TestGuestAndServiceDecisions(t *testing.T) {
	snapshot, err := Builtin()
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		command  string
		decision byte
		class    byte
	}{
		{"pct status 900", v.Allow, v.Read},
		{"qm status 900", v.Allow, v.Read},
		{"pct start 900", v.Deny, v.Unknown},
		{"qm stop 900", v.Deny, v.Unknown},
		{"vzdump 900 --mode snapshot --storage example", v.Deny, v.Unknown},
		{"systemctl reload example.service", v.Approval, v.Irreversible},
		{"systemctl restart example.service", v.Approval, v.Irreversible},
		{"systemctl restart scheduled.service", v.Allow, v.Irreversible},
		{"systemctl restart unlisted.service", v.Deny, v.Unknown},
		{"systemctl restart example.service scheduled.service", v.Deny, v.Unknown},
		{"systemctl restart --user example.service", v.Deny, v.Unknown},
		{"systemctl stop example.service", v.Deny, v.Unknown},
	} {
		t.Run(tc.command, func(t *testing.T) {
			q := v.Request{
				Op: v.Decide, Table: snapshot.Table.RowsFor(tc.command),
				TableID: snapshot.TableID, Policy: snapshot.Policy, Command: tc.command,
				Server: v.Server{
					Units: []string{"example.service", "scheduled.service"},
					Runs: []v.RunEntry{{
						Words: []string{"systemctl", "restart"}, Effect: v.Irreversible,
						Args: []string{"scheduled.service"},
					}},
				},
			}
			body, err := v.EncodeRequest4(q)
			if err != nil {
				t.Fatal(err)
			}
			response, err := v.DecodeResponse4(v.Decide, v.Core4(body))
			if err != nil {
				t.Fatal(err)
			}
			if response.Decision != tc.decision || (tc.decision != v.Deny && response.Class != tc.class) {
				t.Fatalf("got decision %d and class %d (code %d), want decision %d and class %d for allowed forms",
					response.Decision, response.Class, response.Code, tc.decision, tc.class)
			}
		})
	}
}
