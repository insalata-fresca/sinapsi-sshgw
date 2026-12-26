package corev3_test

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	c "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/rulefile"
)

// Retain one witness per reachable length. Repeated parts may extend a
// witness already made by that part. Every item consumes at least one byte.
func longestValue(t *testing.T, parts []c.Part) string {
	t.Helper()
	const limit = 1024
	cur := make([]string, limit+1)
	empty := true
	for _, p := range parts {
		items := slices.Clone(p.Words)
		switch {
		case p.Class&c.Lower != 0:
			items = append([]string{"x"}, items...)
		case p.Class&c.Digit != 0:
			items = append([]string{"1"}, items...)
		case p.Class&c.Upper != 0:
			items = append([]string{"X"}, items...)
		case p.Chars != "":
			items = append([]string{p.Chars[:1]}, items...)
		}
		// Prefer equal-length items that do not spawn more net starts.
		// A repeated timestamp directive can otherwise exhaust the load.
		slices.SortStableFunc(items, func(a, b string) int {
			return strings.Count(a, "@") - strings.Count(b, "@")
		})
		next := make([]string, limit+1)
		for i := 0; i < limit; i++ {
			v := cur[i]
			if v == "" && p.Repeat >= c.Any {
				v = next[i]
			}
			if v == "" && (i != 0 || !empty) {
				continue
			}
			for _, item := range items {
				j := i + len(p.Lead) + len(item)
				if j <= limit && next[j] == "" {
					next[j] = v + p.Lead + item
				}
			}
		}
		if p.Repeat == c.Maybe || p.Repeat == c.Any {
			for i, v := range cur {
				if next[i] == "" {
					next[i] = v
				}
			}
		} else {
			empty = false
		}
		cur = next
	}
	for i := limit; i > 0; i-- {
		if v := cur[i]; v != "" && c.MatchForTest(parts, v) {
			return v
		}
	}
	t.Fatal("pattern has no nonempty witness")
	return ""
}

func patternCommands(t *testing.T, table c.Table, visit func(string, string)) {
	t.Helper()
	quote := func(s string) string {
		if strings.Contains(s, "'") {
			t.Fatal("fixture needs quoting")
		}
		return "'" + s + "'"
	}
	for _, n := range table.Nodes {
		base := strings.Join(n.Path, " ")
		for _, o := range n.Options {
			if o.Arg.Kind != c.Pattern {
				continue
			}
			sep := " "
			if o.Mode == c.Attached || o.Mode == c.Optional {
				sep = ""
				if strings.HasPrefix(o.Name, "--") || n.Flags&c.WordStyle != 0 {
					sep = "="
				}
			}
			label := base + " " + o.Name
			visit(label, label+sep+quote(longestValue(t, o.Arg.Parts)))
		}
		for i, a := range n.Slots {
			if a.Kind != c.Pattern {
				continue
			}
			cmd := base
			for j := 0; j < max(i+1, int(n.Min)); j++ {
				arg := n.Slots[min(j, len(n.Slots)-1)]
				value := "x"
				switch {
				case i == j:
					value = longestValue(t, a.Parts)
				case arg.Kind == c.Host:
					value = "demo.invalid"
				case arg.Kind == c.Word:
					value = arg.Words[0]
				case arg.Kind == c.Pattern:
					value = longestValue(t, arg.Parts)
				case arg.Kind == c.Number:
					value = "1"
				}
				cmd += " " + quote(value)
			}
			visit(fmt.Sprintf("%s slot %d", base, i), cmd)
		}
	}
}

// Use real mandatory runs. Keep the suffix unprotected so each candidate
// visits the lists. Omit bytes that would create additional starts.
func globTail(p c.Policy) (string, int) {
	hidden := c.HiddenForTest(p)
	tail := "x"
	count := 0
	for _, list := range [][]string{p.Protected, p.GlobalDeny, p.Deny} {
		for _, g := range list {
			s := c.FixedForTest(g)
			if !strings.Contains(tail, s) {
				trial := tail + s + "x"
				if len(trial) > 4062 || strings.ContainsAny(s, "':=@") || hidden("/"+trial) {
					continue
				}
				tail = trial
			}
			count++
		}
	}
	return tail + strings.Repeat("x", 4062-len(tail)), count
}

// Fill the net lists with additional copies of their real patterns.
// Keep safe separate and preserve the other lists and their order.
func fullPolicy(t *testing.T, p c.Policy) c.Policy {
	t.Helper()
	count := 0
	for i, list := range p.Lists() {
		if i != 1 {
			count += len(*list)
		}
	}
	for _, dst := range []*[]string{&p.Protected, &p.GlobalDeny} {
		src := *dst
		*dst = slices.Clone(src)
		for i := 0; count < 2048 && len(*dst) < 1024; i++ {
			*dst = append(*dst, src[i%len(src)])
			count++
		}
	}
	if count != 2048 || len(p.Protected) != 1024 {
		t.Fatal("policy fixture no longer reaches both limits")
	}
	return p
}

func publicRules(t *testing.T) rulefile.Rules {
	t.Helper()
	files, err := filepath.Glob("../../rules/table/*.txt")
	if err != nil {
		t.Fatal(err)
	}
	r, err := rulefile.Read(files...)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// The first 63 entries cover the first 31 arguments only.
// The command fills all 8192 bytes.
func writeQuestion(q c.Request) c.Request {
	q.Directory = ""
	q.Server.Roots = []string{"/srv/demo"}
	q.Command = "touch" + strings.Repeat(" /srv/demo/"+strings.Repeat("x", 245), 31) + " /srv/demo/" + strings.Repeat("y", 240)
	for i := 0; i < 64; i++ {
		entry := c.RunEntry{Words: []string{"touch"}, Effect: 2}
		for j := 0; j < 31; j++ {
			entry.Args = append(entry.Args, fmt.Sprintf("**%s", strings.Repeat("x", 1+i+j)))
		}
		last := "/srv/demo/x*"
		if i == 63 {
			last = "/srv/demo/*"
		}
		entry.Args = append(entry.Args, last)
		q.Server.Runs = append(q.Server.Runs, entry)
	}
	return q
}

func TestWorstQuestion(t *testing.T) {
	r := publicRules(t)
	tail, count := globTail(r.Policy)
	// Starts at 0..6, 20 and 4083 cost 8*(4096+3)-41+16.
	prefix := "======" + strings.Repeat("x", 13) + "="
	suffix := "=" + strings.Repeat("x", 13)
	short := "echo" + strings.Repeat(" xx", 63) + strings.Repeat(" x", 192)
	cases := []struct {
		name, cmd, dir string
		load           int
	}{
		{"long", "echo " + prefix + strings.Repeat("x", 4062) + suffix, "", 32767},
		{"short", short, "/" + strings.Repeat("d", 121), 32766},
		{"directory", "echo" + strings.Repeat(" x", 31) + " /" + strings.Repeat("x", 833), "/" + strings.Repeat("d", 1023), 32767},
		{"globs", "echo '" + prefix + tail + suffix + "'", "", 32767},
		{"clean", "echo '" + prefix + "x//" + tail[:len(tail)-3] + suffix + "'", "", 32767},
	}
	// Cleaning can double the two-second matching budget. Allow one
	// further second for shared runners. Race instrumentation skews time.
	// Measure the complete core call, excluding test data generation.
	const bound = 5 * time.Second
	var longest time.Duration
	var slowest string
	measure := func(t *testing.T, name string, q c.Request, load int) {
		body, err := c.EncodeRequest(q)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		words, code, _ := c.Words(q.Command)
		if code != 0 || load != 0 && c.TextLoadForTest(words, q.Directory) != load {
			t.Fatalf("%s: invalid fixture, code %d load %d", name, code, c.TextLoadForTest(words, q.Directory))
		}
		start := time.Now()
		answer := c.Core(body)
		elapsed := time.Since(start)
		a, err := c.DecodeResponse(c.Decide, answer)
		if err != nil || a.Status != c.OK || load != 0 && a.Decision != c.Allow {
			t.Fatalf("%s: %v status %d code %s", name, err, a.Status, c.CodeName(a.Code))
		}
		if len(q.Server.Runs) != 0 && (a.Code != c.RunsUnasked || a.Detail != 63 || len(a.Checks) != 32) {
			t.Fatalf("%s: incomplete write coverage", name)
		}
		if load == 0 {
			switch a.Code {
			case c.Understood, c.TooFewOperands, c.MissingSubcommand, c.NeedsOption, c.SelectorMissing,
				c.NoTarget, c.ForbiddenEffect, c.WalkRefused, c.WriteNotListed:
			default:
				t.Errorf("%s: verify pattern reached, got %s at %d", name, c.CodeName(a.Code), a.Word)
			}
		} else {
			t.Logf("%s load %d: %v", name, load, elapsed)
		}
		if elapsed > longest {
			longest, slowest = elapsed, name
		}
	}
	t.Logf("%d nodes, mandatory runs from %d globs", len(r.Table.Nodes), count)
	for _, mode := range []string{"public", "full"} {
		q := c.Request{Op: c.Decide, Table: r.Table, TableID: r.TableID, Policy: r.Policy}
		if mode == "full" {
			q.Policy = fullPolicy(t, r.Policy)
		}
		for _, tc := range cases {
			t.Run(mode+"/"+tc.name, func(t *testing.T) {
				q.Command, q.Directory = tc.cmd, tc.dir
				measure(t, mode+" "+tc.name, q, tc.load)
			})
		}
		q.Directory = ""
		t.Run(mode+"/runs", func(t *testing.T) {
			write := writeQuestion(q)
			if len(write.Command) != 8192 || c.CheckRuns(q.Table, write.Server.Runs) != nil {
				t.Fatal("write fixture")
			}
			measure(t, mode+" runs", write, 8251)
		})
		n := 0
		patternCommands(t, r.Table, func(label, cmd string) {
			t.Run(mode+"/"+label, func(t *testing.T) {
				q.Command = cmd
				measure(t, mode+" "+label, q, 0)
			})
			n++
		})
		if n == 0 {
			t.Fatal("missing patterns")
		}
		t.Logf("%s: %d pattern arguments", mode, n)
	}
	t.Logf("longest %v (%s), ten times %v", longest, slowest, 10*longest)
	if !c.RaceEnabledForTest && longest > bound {
		t.Errorf("answer exceeded %v", bound)
	}
}
