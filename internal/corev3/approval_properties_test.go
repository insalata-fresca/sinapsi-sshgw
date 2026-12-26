package corev3

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

// Generate a family with a simple independent oracle. Entries have one
// of two exact operands, one option and a known effect ceiling.
func TestRandomApprovals(t *testing.T) {
	rng := rand.New(rand.NewSource(14205))
	coin := func() bool { return rng.Intn(2) == 0 }
	for i := 0; i < 4000; i++ {
		value := fmt.Sprintf("item%d", rng.Intn(500))
		effect := byte(1 + rng.Intn(2))
		n := leaf("apply", Arg{Kind: Text})
		n.Effect = effect
		n.Options = []Option{{Name: "-a"}, {Name: "-b"}}
		q := Request{Op: Decide, Table: Table{Nodes: []Node{n, leaf("show")}}, Command: "apply -a " + value}
		if coin() {
			q.Command = "show;" + q.Command + "&&show"
		}
		applicable := coin()
		if coin() {
			q.Op = Upload
			q.Path = "/data/" + value
			q.Policy.Writable = []string{"/data/*"}
			if applicable {
				q.Server.Roots = []string{"/data"}
			}
			effect = 2
		}
		first := -1
		for j := 0; j < 1+rng.Intn(8); j++ {
			entry := RunEntry{Words: n.Path, Effect: byte(1 + rng.Intn(2)), Options: []string{"-a"}, Args: []string{value}}
			if coin() {
				entry.Args[0] += "x"
			}
			if coin() {
				entry.Options[0] = "-b"
			}
			if coin() {
				entry.Words = []string{"other"}
			}
			upload := "/data/" + entry.Args[0]
			q.Server.Uploads = append(q.Server.Uploads, upload)
			q.Server.Runs = append(q.Server.Runs, entry)
			match := upload == q.Path && applicable
			if q.Op == Decide {
				match = entry.Words[0] == "apply" && entry.Effect >= effect && entry.Options[0] == "-a" && entry.Args[0] == value
			}
			if match && first < 0 {
				first = j
			}
		}
		ticket := Ticket{Kind: CommandTicket, Text: q.Command, Expires: 1}
		if q.Op == Upload {
			ticket.Kind, ticket.Text = UploadTicket, q.Path
		}
		q.Tickets = []Ticket{{Kind: 1, Used: true, Expires: 2, Text: q.Command}}
		yes := rng.Intn(4) == 0
		if yes {
			q.Tickets = append(q.Tickets, ticket)
		}
		blocked := rng.Intn(5) == 0
		if blocked {
			q.Server.Words = []string{value}
		}
		got, _ := Explain(q)
		switch {
		case blocked:
			if got.Decision != Deny {
				t.Fatal("Q5 denied word", i, got)
			}
		case yes:
			if got.Decision != Allow || got.Code != Understood || got.Ticket != 1 {
				t.Fatal("Q2 ticket", i, got)
			}
		case first >= 0:
			if got.Decision != Allow || got.Code != RunsUnasked || got.Ticket != Absent || int(got.Detail) != first {
				t.Fatal("Q2 entry", i, got)
			}
		default:
			if got.Decision != Approval {
				t.Fatal("Q2 approval", i, got)
			}
		}
		if !blocked && got.Class != effect {
			t.Fatal("Q2 class", i, got)
		}
		// Narrow the lists. Nothing else changes.
		k := rng.Intn(len(q.Server.Runs))
		switch rng.Intn(3) {
		case 0:
			q.Server.Runs = q.Server.Runs[:k]
		case 1:
			q.Server.Runs[k].Effect = 1
		case 2:
			q.Server.Runs = nil
		}
		q.Server.Uploads = q.Server.Uploads[:k]
		narrow, _ := Explain(q)
		if (got.Decision == Deny) != (narrow.Decision == Deny) || got.Decision == Approval && narrow.Decision == Allow {
			t.Fatal("Q5 lists", i, got, narrow)
		}
	}
}

func TestRandomPartsAndExtensions(t *testing.T) {
	rng := rand.New(rand.NewSource(14908))
	choices := []string{"show", "show -w", "demo sub", "show -s", "get /hidden/x", "walk", "pick -j", "show bad", "show|walk", "show|show -s", "show|show -w", "show -w|demo sub", "show -w;show"}
	for i := 0; i < 3000; i++ {
		q := demo()
		q.Server.Runs = []RunEntry{{Words: []string{"show"}, Effect: 1, Options: []string{"-w"}}}
		parts := make([]string, 1+rng.Intn(5))
		for j := range parts {
			parts[j] = choices[rng.Intn(len(choices))]
		}
		q.Command = strings.Join(parts, []string{";", " && "}[rng.Intn(2)])
		all, stages := Explain(q)
		writes := 0
		for _, s := range stages {
			if s.Class == Reversible || s.Class == Irreversible {
				writes++
			}
			if all.Decision == Allow && all.Class == Read && s.Class != Read {
				t.Fatal("Q2 read", i)
			}
		}
		split, _ := Cut(q.Command)
		possible := writes <= 1
		for _, p := range split {
			q.Command = p
			a, _ := Explain(q)
			possible = possible && a.Decision != Deny
		}
		if all.Decision != Deny && !possible {
			t.Fatal("Q8", parts, all)
		}

		q = demo()
		q.Server.Words = nil // Generated option numbers must reach the reader.
		opt := fmt.Sprintf("--extra%d", rng.Intn(10000))
		entry := RunEntry{Words: []string{"demo", "sub"}, Effect: 2, Options: []string{opt}}
		q.Table.Nodes[2].Options = []Option{{Name: opt}}
		q.Server.Runs = []RunEntry{entry}
		switch rng.Intn(3) {
		case 0:
			q.Command = "demo " + opt + " sub"
		case 1:
			q.Command = "demo sub " + opt + "x"
		case 2:
			q.Command = "demo new" + opt
		}
		before, _ := Explain(q)
		q.Table.Nodes[1].Options = []Option{{Name: opt}}
		q.Table.Nodes[2].Options = append(q.Table.Nodes[2].Options, Option{Name: opt + "x"})
		q.Table.Nodes = append(q.Table.Nodes, Node{Path: []string{"demo", "new" + opt}, Effect: 1})
		after, _ := Explain(q)
		if before.Class != Unknown || after.Decision != Approval {
			t.Fatal("Q9", q.Command, before, after)
		}
	}
}

func TestRandomSendOrder(t *testing.T) {
	rng := rand.New(rand.NewSource(15010))
	for i := 0; i < 3000; i++ {
		q := demo()
		q.Table.Nodes = append(q.Table.Nodes, Node{Path: []string{"fetch"}, Flags: Sends},
			Node{Path: []string{"remote"}, Kind: Group, Flags: Sends}, Node{Path: []string{"remote", "list"}})
		parts := make([]string, 1+rng.Intn(16))
		write := rng.Intn(len(parts))
		first := -1
		for j := range parts {
			if j == write {
				parts[j] = []string{"show -w", "show -sw", "demo sub"}[rng.Intn(3)]
			} else if rng.Intn(3) == 0 {
				parts[j] = []string{"show -s", "fetch", "remote list"}[rng.Intn(3)]
				if first < 0 && j < write {
					first = j
				}
			} else {
				parts[j] = "show"
			}
		}
		q.Command = strings.Join(parts, []string{";", " && "}[rng.Intn(2)])
		q.Tickets = []Ticket{{Kind: CommandTicket, Text: q.Command, Expires: 1}}
		a, _ := Explain(q)
		if first >= 0 {
			if a.Decision != Deny || a.Code != SendsBeforeWrite || int(a.Stage) != first {
				t.Fatal("Q10", q.Command, a)
			}
		} else if a.Decision != Allow || a.Ticket != 0 || int(a.Stage) != write {
			t.Fatal("Q10 order", q.Command, a)
		}
	}
}
