//go:build linux

package main

import (
	"strings"
	"testing"

	p "github.com/insalata-fresca/sinapsi-sshgw/internal/protocol"
)

func TestDecisionPairs(t *testing.T) {
	counts := map[string]int{}
	decisionPairs(func(suite string, a, b []byte) {
		counts[suite]++
		op := p.Op(a[0])
		yes, no := reference(a), reference(b)
		if yes[0] != 0 || no[0] != 0 || a[0] != b[0] {
			t.Errorf("%s pair %d: invalid input or reply", suite, counts[suite])
			return
		}
		left, right := outcome(op, yes), outcome(op, no)
		if suite == "mutations" {
			q, err := p.DecodeWritesQuestion(a[1:])
			v, replyErr := p.DecodeWrites(yes)
			if err != nil || replyErr != nil {
				t.Fatalf("mutation pair %d: invalid frame", counts[suite])
			}
			verb, _, _ := strings.Cut(q.Command, " ")
			switch verb {
			case "find", "sed":
				want := p.ChangedPath{Path: file, AllowDirectory: verb == "find"}
				if len(v.Paths) != 1 || v.Paths[0] != want {
					t.Errorf("mutation pair %d: wrong target", counts[suite])
				}
			}
		}
		switch left {
		case "class-0", "write", "read", "lex-0", "mask-0", "allow":
		default:
			t.Errorf("%s pair %d: first answer %s", suite, counts[suite], left)
		}
		switch right {
		case "protected", "class-3", "class-4", "class-5", "refused", "lex-11", "mask-8", "deny":
		default:
			t.Errorf("%s pair %d: second answer %s", suite, counts[suite], right)
		}
	})
	for _, suite := range []string{"words", "numbers", "endings", "stages", "syntax", "hosts", "maintenance", "prune", "mutations", "directories", "targets", "operands", "urls", "roots"} {
		if counts[suite] == 0 {
			t.Errorf("missing pairs for %s", suite)
		}
	}
	t.Log(counts)
}
