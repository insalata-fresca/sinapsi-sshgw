package corev3

import (
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func round4(t testing.TB, q Request) Answer {
	t.Helper()
	b, err := EncodeRequest4(q)
	if err != nil {
		t.Fatal(err)
	}
	r, err := DecodeResponse4(q.Op, Core4(b))
	if err != nil || r.Status != OK {
		t.Fatalf("%v %+v", err, r)
	}
	if direct, _ := Explain(q); !reflect.DeepEqual(r.Answer, direct) {
		t.Fatalf("wire %+v direct %+v", r.Answer, direct)
	}
	return r.Answer
}

// disks protects /dev. Its rows are the partition row and smaller ones for single rules.
func disks() Request {
	q := sample()
	q.Policy = Policy{Protected: []string{"/dev/**", "/~/secret"}, Writable: []string{"/srv/demo/**"}, Walk: []string{"/read/**"}}
	q.Server = Server{Roots: []string{"/srv/demo"}, Disks: []string{demoDisk}}
	disk, word := Arg{Kind: Disk}, Arg{Kind: Word, Words: []string{"x", "y"}, KeySep: ':'}

	part := &q.Table.Nodes[len(q.Table.Nodes)-1]
	part.Options = append(part.Options, Option{Name: "--delete", Mode: Attached, Flags: Selector, Effect: 2, Excludes: "--new",
		Arg: Arg{Kind: Pattern, Parts: []Part{{Chars: "123456789"}, {Repeat: Maybe, Class: Digit}, {Repeat: Maybe, Class: Digit}}}})
	part.Options[0].Excludes = "--delete"
	part.Options[1].Excludes = "--print"

	use := leaf("use", disk, Arg{Kind: Text})
	use.Flags = DashDash | Interleave
	use.Options = []Option{{Name: "-d", Mode: Either, Arg: disk}, {Name: "-o", Mode: Optional, Arg: disk}}

	group := Node{Path: []string{"tool"}, Kind: Group, Options: []Option{
		{Name: "-k", Mode: Separate, Arg: word}, {Name: "-w", Effect: 1}, {Name: "-q", Excludes: "-w"},
	}}
	change := leaf("tool", disk)
	change.Path = []string{"tool", "change"}
	change.Max, change.Flags = 1, DiskCheck
	change.Options = []Option{{Name: "-k", Mode: Either, Arg: word}, {Name: "-w"}, {Name: "-d", Mode: Separate, Arg: disk}}

	walk := leaf("scan", Arg{Kind: Path, Flags: Target})
	walk.Flags = Recurses
	walk.Options = []Option{{Name: "-k", Mode: Separate, Arg: word, Flags: Repeatable}, {Name: "-f", Flags: Follows}}
	pair := leaf("pair")
	pair.Options = []Option{{Name: "-a", Mode: Attached, Arg: Arg{Kind: Number}, Needs: "-b", Plain: []string{"1"}, Excludes: "-c"}, {Name: "-b"}, {Name: "-c"}}
	q.Table.Nodes = append(q.Table.Nodes, use, group, change, walk, pair)
	return q
}

func TestEvaluation4(t *testing.T) {
	const d = demoDisk
	for _, tc := range []struct {
		cmd    string
		code   byte
		word   uint16
		checks int
	}{
		// The net: a listed disk waits for the reading, everything else is refused at once.
		{"use " + d, 0, Absent, 0}, {"use -- " + d, 0, Absent, 0}, {"use -d " + d + " " + d, 0, Absent, 0},
		{"use '" + d + "'", 0, Absent, 0},
		{"use " + d + " /dev/sda", NetRefused, 2, 0},
		{"get " + d + " /dev/sda", NetRefused, 2, 0},
		{"use " + d + " x=" + d, NetRefused, 2, 0},
		{"use -d" + d + " " + d, NetRefused, 1, 0}, {"use --x=" + d, NetRefused, 1, 0},
		{"use " + d + "/", NetRefused, 1, 0}, {"use /" + d, NetRefused, 1, 0},
		// Without a complete reading its own code stays.
		{"other " + d, UnknownVerb, 0, 0}, {"tool " + d, UnknownSubcommand, 1, 0},
		{"get " + d + " x y", TooManyOperands, 3, 0}, {"use -d " + d, TooFewOperands, Absent, 0},
		// The binding comes before needs, and counts for each word.
		{"get " + d, NetRefused, 1, 0}, {"get x " + d, NetRefused, 2, 0},
		{"use " + d + " " + d, NetRefused, 2, 0}, {"use " + d + " " + d + " -d " + d, NetRefused, 2, 0},

		// Keys: the whole stage, in word order, and after the walk checks.
		{"tool -k a:x change -k a:y " + d, 0, Absent, 0}, {"tool -k a:x change -kb:x " + d, ValuesDiffer, 4, 0},
		{"tool -k a:x change -k A:x " + d, ValuesDiffer, 5, 0},
		{"tool -k a change " + d, BadArgument, 2, 0}, {"tool -k :x change " + d, BadArgument, 2, 0},
		{"tool -k a:z change " + d, BadArgument, 2, 0}, {"tool -k a:b:x change " + d, BadArgument, 2, 0},
		{"scan -k a:x -k a:x -k b:x -k c:x /read/a", ValuesDiffer, 6, 0},
		{"scan -k a:x -k b:x -f /read/a", FollowsLinks, Absent, 0},
		{"scan -k a:x -k b:x /other", ValuesDiffer, 4, 0}, {"scan -k a:x -k a:x /other", WalkRefused, 5, 0},

		// Options that exclude each other, on one node only.
		{"tool -q change -w " + d, 0, Absent, 0}, {"tool -q -w change " + d, ExcludedOption, Absent, 0},
		{"tool -w -q change " + d, ExcludedOption, Absent, 0},
		{"pair -a1", 0, Absent, 0}, {"pair -a2 -b", 0, Absent, 0}, {"pair -a1 -c", ExcludedOption, Absent, 0},
		{"pair -a2 -c", NeedsOption, Absent, 0},

		// A disk check belongs to the operand, and to a write alone.
		{"tool -w change " + d, 0, Absent, 1}, {"tool change " + d, 0, Absent, 0},
		{"tool -w change -d " + d + " " + d, 0, Absent, 1},
		{"tool -w change " + d + " ; tool change " + d, 0, Absent, 1},
		{"tool -w change " + d + " ; tool -w change " + d, SeveralWrites, Absent, 0},
	} {
		q := disks()
		q.Command = tc.cmd
		a := round4(t, q)
		if a.Code != tc.code || a.Word != tc.word || len(a.Checks) != tc.checks {
			t.Errorf("%s: %s word %d, %d checks, want %s word %d, %d checks", tc.cmd, CodeName(a.Code), a.Word, len(a.Checks), CodeName(tc.code), tc.word, tc.checks)
		}
		class := map[byte]byte{NetRefused: Secret, WalkRefused: Secret, ValuesDiffer: Forbidden, FollowsLinks: Forbidden, SeveralWrites: Forbidden,
			Understood: byte(min(tc.checks, 1))}
		if want, ok := class[tc.code]; !ok && a.Class != Unknown || ok && a.Class != want {
			t.Errorf("%s: class %d", tc.cmd, a.Class)
		}
		for _, k := range a.Checks {
			if k != (Check{Path: d, Disk: true}) {
				t.Errorf("%s: check %+v", tc.cmd, k)
			}
		}
	}
}

// Without a protected /dev the net says nothing, and the list still decides.
func TestDiskWithoutNet(t *testing.T) {
	q := disks()
	q.Policy.Protected = nil
	for cmd, code := range map[string]byte{
		"use " + demoDisk: 0, "use " + demoDisk + " " + demoDisk: 0,
		"use /dev/disk/by-id/example-disk-b": BadArgument, "use /dev/sda": BadArgument, "use " + strings.ToUpper(demoDisk): BadArgument,
		"use -d" + demoDisk + " " + demoDisk: BadArgument, "use -o" + demoDisk + " " + demoDisk: BadArgument, "use -d " + demoDisk + " " + demoDisk: 0,
	} {
		q.Command = cmd
		if a := round4(t, q); a.Code != code {
			t.Errorf("%s: %+v", cmd, a)
		}
	}
	q.Server.Disks = nil
	q.Command = "use " + demoDisk
	if a := round4(t, q); a.Code != BadArgument {
		t.Error(a)
	}
}

// Only the whole word of a listed disk is deferred, no other candidate in it.
func TestOtherCandidatesInDisk(t *testing.T) {
	const dir = "/dev/disk/by-id/"
	for name, code := range map[string]byte{
		"a=open": 0, "a=secret": NetRefused, "a:secret": NetRefused, "a@SECRET": NetRefused, "secret": 0,
		strings.Repeat("=", 63) + "a": 0, strings.Repeat("=", 64) + "a": NetLimit,
	} {
		q := disks()
		q.Server.Disks = []string{dir + name}
		q.Command = "use " + dir + name
		if a := round4(t, q); a.Code != code {
			t.Errorf("%s: %s, want %s", name, CodeName(a.Code), CodeName(code))
		}
	}
}

func TestArguments4(t *testing.T) {
	x := evaluation{q: &Request{Server: Server{Disks: []string{demoDisk}}}}
	for _, tc := range []struct {
		a       Arg
		yes, no []string
	}{
		{Arg{Kind: Disk}, []string{demoDisk}, []string{"", demoDisk + "x", demoDisk + "-part1", "example-disk-a", strings.ToUpper(demoDisk)}},
		{Arg{Kind: Range, RangeSep: '-', Step: 1}, []string{"1-2", "9-10", "999999999999998-999999999999999"},
			[]string{"", "-", "1", "1-", "-2", "2-1", "1-1", "0-1", "1-02", "01-2", "1-2-3", "1--2", "1:2", "1-2 ", "+1-2", "1-0x9", "1-1000000000000000", "1-18446744073709551618", "1-²"}},
		{Arg{Kind: Range, RangeSep: '-', Step: 999_999_999_999_998}, []string{"999999999999998-999999999999999"}, []string{"1-2", "999999999999999-999999999999999"}},
		{Arg{Kind: Range, KeySep: '=', RangeSep: ',', Step: 8}, []string{"a=8,9", "0=16,17", "é=8,9"}, []string{"8,9", "=8,9", "a=", "a=9,10", "a=b=8,9", "a,8=9"}},
		{Arg{Kind: Number, KeySep: ':', KeyMax: 65535}, []string{"1:0", "65535:-7"}, []string{"65536:1", "0:1", "01:1", "+1:1", "a:1", ":1", "1", "1:", "1:1:1", "18446744073709551617:1"}},
		{Arg{Kind: Text, KeySep: ':'}, []string{"a:", "a::", " :b"}, []string{"", "a", ":", ":a"}},
		{Arg{Kind: Pattern, KeySep: '/', Parts: []Part{{Repeat: Some, Class: Digit}}}, []string{"a/1", "b/" + strings.Repeat("1", 1024)}, []string{"a/", "a/b", "1", "a/1/1"}},
	} {
		for i, list := range [][]string{tc.yes, tc.no} {
			for _, v := range list {
				if x.fits(v, tc.a, &Node{}) != (i == 0) {
					t.Errorf("kind %d key %q: %.40q", tc.a.Kind, tc.a.KeySep, v)
				}
			}
		}
	}
}

// Every command of up to four words after the verb, against the row read as a regular expression.
func TestPartitionLanguage(t *testing.T) {
	q := disks()
	const d = " " + demoDisk
	want := regexp.MustCompile(`^sgdisk( --print| --delete=[1-9][0-9]{0,2}|( --new=1:2048:4095 --typecode=1:BF01| --typecode=1:BF01 --new=1:2048:4095)|( --new=2:4096:4097 --typecode=2:BF01| --typecode=2:BF01 --new=2:4096:4097))` + regexp.QuoteMeta(d) + `$`)
	words := []string{d, " --print", " --delete=1", " --delete=0", " --new=1:2048:4095", " --new=2:4096:4097", " --new=1:2049:4095",
		" --typecode=1:BF01", " --typecode=2:BF01", " --typecode=1:BF02", " /dev/sda", " -", " --"}
	possible, total := 0, 0
	var visit func(string, int)
	visit = func(cmd string, left int) {
		q.Command = cmd
		a, _ := Explain(q)
		total++
		if (a.Decision != Deny) != want.MatchString(cmd) {
			t.Fatalf("%s: %+v", cmd, a)
		}
		if a.Decision != Deny {
			possible++
			if write := !strings.Contains(cmd, "--print"); write != (a.Decision == Approval) || write != (len(a.Checks) == 1) {
				t.Fatalf("%s: %+v", cmd, a)
			}
		}
		if left > 0 {
			for _, w := range words {
				visit(cmd+w, left-1)
			}
		}
	}
	visit("sgdisk", 4)
	if possible != 6 {
		t.Errorf("%d of %d commands possible", possible, total)
	}
}

// Q5 and P4 for the new forms.
func TestNarrowing4(t *testing.T) {
	other := "/dev/disk/by-id/example-disk-b"
	for _, cmd := range []string{"use " + demoDisk, "use " + other, "get " + demoDisk, "sgdisk --delete=1 " + demoDisk, "sgdisk --delete=1 " + other,
		"tool -k a:x change -k a:y " + demoDisk, "tool -k a:x change -k b:y " + demoDisk, "use " + demoDisk + " " + other} {
		q := disks()
		q.Command = cmd
		before := round4(t, q)
		q.Server.Disks = nil
		if a := round4(t, q); before.Decision == Deny && a.Decision != Deny {
			t.Error("a shorter list allows", cmd)
		}
		q.Server.Disks = []string{demoDisk, other}
		after := round4(t, q)
		if isUse := cmd == "use "+other || cmd == "sgdisk --delete=1 "+other; (before.Decision == Deny && after.Decision != Deny) != isUse {
			t.Error("a longer list", cmd, after)
		}

		q = disks()
		q.Command = cmd
		q.Table.Nodes = slices.Clone(q.Table.Nodes)
		for i, n := range q.Table.Nodes {
			n.Options = slices.Clone(n.Options)
			for j, o := range n.Options {
				if len(o.Arg.Words) > 1 {
					n.Options[j].Arg.Words = o.Arg.Words[:1]
				}
			}
			q.Table.Nodes[i] = n
		}
		if a := round4(t, q); a.Class != Unknown && !reflect.DeepEqual(a, before) {
			t.Error("P4", cmd, a, before)
		}
	}
}
