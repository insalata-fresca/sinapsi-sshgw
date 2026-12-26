package corev3

import (
	"reflect"
	"strings"
	"testing"
)

func leaf(name string, a ...Arg) Node {
	n := Node{Path: []string{name}, Slots: a}
	if len(a) > 0 {
		n.Min = 1
		n.Max = 2
	}
	return n
}
func demo() Request {
	num := Arg{Kind: Number}
	show := leaf("show", num)
	show.Min = 0
	show.Options = []Option{
		{Name: "-a"}, {Name: "--all"}, {Name: "-b", Mode: Separate, Arg: num}, {Name: "--num", Mode: Attached, Arg: num},
		{Name: "-c", Mode: Either, Arg: num, Needs: "-a", Plain: []string{"1"}},
		{Name: "-f", Flags: Follows}, {Name: "-s", Flags: OptSends}, {Name: "-r", Flags: OptRecurses}, {Name: "-w", Effect: 1},
	}
	group := Node{Kind: Group, Path: []string{"demo"}}
	sub := leaf("demo")
	sub.Path = append(sub.Path, "sub")
	sub.Effect = 2
	write := leaf("put", Arg{Kind: Path, Flags: Write | Folder})
	write.Effect = 1
	walk := leaf("walk", Arg{Kind: Path, Flags: Target})
	walk.Flags = Recurses | PipeStdin
	walk.Min = 0
	walk.Options = []Option{{Name: "-f", Flags: Follows}}
	forb := leaf("stop")
	forb.Effect = 3
	pick := leaf("pick")
	pick.Flags = NeedsSelector
	pick.Options = []Option{{Name: "-j", Flags: Selector}}
	return Request{Op: Decide, Table: Table{VerbDirs: []string{"/bin", "/"}, Nodes: []Node{show, group, sub, write, walk, forb, pick, leaf("get", Arg{Kind: Path})}},
		Policy: Policy{Protected: []string{"/hidden/**"}, Walk: []string{"/read/**"}, Writable: []string{"/srv/demo/**"}},
		Server: Server{Roots: []string{"/srv/demo"}, Words: []string{"avoid", "42"}}}
}
func round(t testing.TB, q Request) Response {
	t.Helper()
	b, e := EncodeRequest(q)
	if e != nil {
		t.Fatal(e)
	}
	a := Core(b)
	r, e := DecodeResponse(q.Op, a)
	if e != nil || r.Status != OK {
		t.Fatalf("op %d: %v %x", q.Op, e, a)
	}
	if q.Op >= Decide {
		direct, _ := Explain(q)
		if !reflect.DeepEqual(r.Answer, direct) {
			t.Fatalf("wire %+v direct %+v", r.Answer, direct)
		}
	}
	return r
}
func TestCodes(t *testing.T) {
	for _, tc := range []struct {
		cmd  string
		code byte
		word uint16
	}{
		{"show", 0, Absent}, {"other", 1, 0}, {"//show", 2, 0}, {"demo other", 3, 1}, {"demo", 4, Absent},
		{"show -x", 5, 1}, {"show --all=x", 6, 1}, {"show -b", 7, 1}, {"show -b2", 8, 1}, {"show -b -2", 9, 2},
		{"show -aa", 10, 1}, {"show --", 11, 1}, {"show 1 -a", 12, 2}, {"show -b x", 13, 2}, {"get", 14, Absent}, {"show 1 2 3", 15, 3},
		{"stop", 17, 0}, {"pick", 18, Absent}, {"show|show -s", 19, Absent}, {"walk -f", 20, Absent}, {"walk", 21, Absent}, {"show -c2", 22, Absent},
		{"\xff", 32, Absent}, {" ", 33, Absent}, {"a\x80", 32, Absent}, {"a\x00", 34, Absent}, {"'", 35, Absent}, {">/dev/null", 36, Absent}, {strings.Repeat("a ", 257), 37, Absent},
		{"get " + strings.Repeat("a=", 64) + "a", 48, 1}, {"get /hidden/x", 49, 1},
		{"get /x42y999", 66, 1}, {"get AVOID", 66, 1}, {"walk abc", 69, 1}, {"put relative", 70, 1},
		{"show -c1", 0, Absent}, {"show -ac2", 0, Absent}, {"/show --num=1", 0, Absent}, {"/bin/show", 0, Absent},
		{"show -c=1", 8, 1}, {"show --num", 7, 1}, {"show -b -", 13, 2}, {"show 1 --", 12, 2},
		{"show | walk -f", 0, Absent}, {"pick -j", 0, Absent}, {"show --num=", 13, 1}, {"show --bad", 5, 1},
	} {
		q := demo()
		q.Command = tc.cmd
		r := round(t, q)
		if r.Code != tc.code || r.Word != tc.word {
			t.Errorf("%.60q got %+v want code %d word %d", tc.cmd, r.Answer, tc.code, tc.word)
		}
	}
	q := demo()
	q.Command = "show"
	check := func(code byte) {
		t.Helper()
		if r := round(t, q); r.Code != code {
			t.Errorf("got %+v want %d", r.Answer, code)
		}
	}
	q.Directory = "."
	check(64)
	q.Directory = "/hidden/x"
	check(65)
	q.Directory = "/avoid"
	check(66)
	q.Directory = ""
	q.Policy.Allow = []string{"/ok/**"}
	q.Command = "get file"
	check(67)
	q.Directory = "/other"
	check(68)
	q.Directory = ""
	q.Policy.Allow = nil
	q.Command = "put /srv/demo/file"
	q.Server.Only = true
	check(71)
	q.Server.Writes = [][]string{{"put"}}
	q.Directory = "/ok"
	q.Command += " | show"
	check(72)
	q.Op = Upload
	q.Path = "/"
	check(73)
	q.Op = Parent
	q.File = "/srv/demo/f"
	check(74)
	q.Parent = "/srv/demo"
	check(0)
	q.Op = File
	q.Path = "/a/../b"
	if r := round(t, q); r.Canonical != "/b" {
		t.Fatal(r)
	}
	q.Path = "/\xff"
	check(68)
}
func TestArguments(t *testing.T) {
	x := evaluation{q: &Request{Server: Server{Units: []string{"demo.service", "-a", "test"}}}}
	n := &Node{}
	for _, tc := range []struct {
		a       Arg
		yes, no []string
	}{
		{Arg{Kind: Host, Words: []string{"@", "+"}}, []string{"@demo.invalid", "+demo.invalid", "192.0.2.1.:80", "2001:db8::1", strings.Repeat("a", 253)}, []string{"demo..invalid", "demo.invalid..:80", ":80", "::ffff:1", "::192.0.2.1", "1.2", "000.0.0.0", "0x", "256.0.0.0", "1.:80", strings.Repeat("a", 254)}},
		{Arg{Kind: URL, Words: []string{"https"}}, []string{"HTTPS://demo.invalid/a", "https://demo.invalid?q"}, []string{"http://demo.invalid", "https://@demo.invalid", "https://demo.invalid/{}"}},
		{Arg{Kind: Listed}, []string{"demo.service", "test"}, []string{"-a", "demo", "other"}},
		{Arg{Kind: Number}, []string{"+1", "-0", strings.Repeat("0", 18)}, []string{"", "+", strings.Repeat("1", 19)}},
		{Arg{Kind: Word, Words: []string{"one"}}, []string{"one"}, []string{"One", ""}},
		{Arg{Kind: Text}, []string{"", "a b"}, nil},
		{Arg{Kind: Pattern, Parts: []Part{{Words: []string{"name", "size"}}, {Repeat: Any, Words: []string{"name", "size"}, Lead: ","}}}, []string{"size", "name,size"}, []string{"", "name,"}},
		{Arg{Kind: Pattern, Parts: []Part{{Repeat: Some, Class: 7}, {Words: []string{"@"}}, {Repeat: Some, Class: 7}}}, []string{"a1@B"}, []string{"a@", "@b"}},
		{Arg{Kind: Pattern, Parts: []Part{{Repeat: Some, Words: []string{"aa", "a", "%s"}, Chars: "."}, {Repeat: Maybe, Words: []string{"ab"}}}}, []string{"%s.", "aab", strings.Repeat("a", 1024)}, []string{"", "%x", strings.Repeat("a", 1025)}},
	} {
		for i, list := range [][]string{tc.yes, tc.no} {
			for _, v := range list {
				if x.fits(v, tc.a, n) != (i == 0) {
					t.Errorf("kind %d: %.40q", tc.a.Kind, v)
				}
			}
		}
	}
}
