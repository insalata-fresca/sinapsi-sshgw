package corev3

import (
	"strings"
	"testing"
)

func TestTextLoad(t *testing.T) {
	if CodeName(0x26) != "TOO_MUCH_TEXT" {
		t.Fatal("code name")
	}
	// Starts two bytes apart give suffix lengths n, n-2, ... . An
	// absolute operand in a second stage adds its length plus three.
	for _, tc := range []struct {
		dir                     string
		starts, size, firstLoad int
		want                    byte
	}{
		{"", 8, 4096, 32736, Understood},
		{"/demo", 4, 4093, 32756, Understood},
		{"", 66, 561, 32500, NetLimit},
		{"/demo", 66, 309, 32435, NetLimit},
	} {
		prefix := strings.Repeat("a=", tc.starts-1)
		first := prefix + strings.Repeat("x", tc.size-len(prefix))
		q := Request{Op: Decide, Table: Table{Nodes: []Node{leaf("demo", Arg{Kind: Text})}}, Directory: tc.dir}
		for k := 0; k <= 1; k++ {
			q.Command = "demo " + first + " | demo /" + strings.Repeat("x", 32768+k-tc.firstLoad-4)
			stages, code, _ := Words(q.Command)
			if code != 0 || textLoad(stages, tc.dir) != 32768+k {
				t.Fatalf("load for %+v offset %d", tc, k)
			}
			got := round(t, q)
			if k == 0 {
				if got.Code != tc.want {
					t.Errorf("at limit %+v: %+v", tc, got.Answer)
				}
			} else if got.Code != 0x26 || got.Class != Unknown || got.Decision != Deny ||
				got.Stage != Absent || got.Word != Absent || got.Detail != 0 || got.Ticket != Absent || len(got.Checks) != 0 {
				t.Errorf("above limit %+v: %+v", tc, got.Answer)
			}
		}
	}
	if got := textLoad([][]string{{"tool", "é=/a", "é"}}, "/é"); got != 33 {
		t.Errorf("mixed relative and absolute byte lengths: %d", got)
	}
}
