package corev3

import (
	"os/exec"
	"reflect"
	"testing"
)

func TestRunShells(t *testing.T) {
	for _, shell := range []string{"dash", "bash", "busybox"} {
		t.Run(shell, func(t *testing.T) {
			bin, err := exec.LookPath(shell)
			if err != nil {
				t.Skip("shell unavailable in test image")
			}
			dir := t.TempDir()
			for _, missing := range []bool{true, false} {
				target := dir
				if missing {
					target += "/missing"
				}
				args := []string{"-c", Run(target, "pwd ; pwd")}
				if shell == "busybox" {
					args = append([]string{"sh"}, args...)
				}
				out, err := exec.Command(bin, args...).Output()
				if missing {
					if err == nil || len(out) != 0 {
						t.Fatalf("missing directory: %q, %v", out, err)
					}
				} else if err != nil || string(out) != dir+"\n"+dir+"\n" {
					t.Fatalf("existing directory: %q, %v", out, err)
				}
			}
		})
	}
}

func TestClientParts(t *testing.T) {
	q := demo()
	q.Command = "/bin/show | show ; demo sub && get /x"
	want, _ := Explain(q)
	q.Table = q.Table.RowsFor(q.Command)
	if len(q.Table.Nodes) != 4 || !reflect.DeepEqual(round(t, q).Answer, want) {
		t.Fatal("selected rows")
	}
	if len(q.Table.RowsFor("show;get '").Nodes) != 0 {
		t.Fatal("split failed")
	}
	for _, tc := range []struct{ dir, want string }{
		{"", "a ; b"},
		{"/demo", "cd -- '/demo' && { a ; b ; }"},
		{"/a'b", "cd -- '/a'\\''b' && { a ; b ; }"},
	} {
		if got := Run(tc.dir, "a ; b"); got != tc.want {
			t.Errorf("%q", got)
		}
	}
}

func TestCheckRuns(t *testing.T) {
	table := demo().Table
	test := func(ok bool, r RunEntry) {
		t.Helper()
		if e := CheckRuns(table, []RunEntry{r}); (e == nil) != ok {
			t.Errorf("entry %+v want %v got %v", r, ok, e)
		}
	}
	sub := RunEntry{Words: []string{"demo", "sub"}, Effect: 2}
	test(true, sub)
	test(false, RunEntry{})
	test(false, RunEntry{Words: []string{"demo sub"}, Effect: 2})
	test(false, RunEntry{Words: []string{"demo"}, Effect: 2})
	test(false, RunEntry{Words: []string{"demo", "other"}, Effect: 2})
	test(false, RunEntry{Words: []string{"demo", "sub"}, Effect: 1})
	test(false, RunEntry{Words: []string{"show"}, Effect: 1})
	test(false, RunEntry{Words: []string{"show"}, Effect: 1, Options: []string{"-a"}})
	test(false, RunEntry{Words: []string{"show"}, Effect: 1, Options: []string{"-w", "-z"}})
	test(true, RunEntry{Words: []string{"show"}, Effect: 1, Options: []string{"-w"}})
	table.Nodes[0].Options = append(table.Nodes[0].Options, Option{Name: "-z", Effect: 2})
	test(false, RunEntry{Words: []string{"show"}, Effect: 1, Options: []string{"-z"}})
	test(false, RunEntry{Words: []string{"show"}, Effect: 1, Options: []string{"-w", "-z"}})
	for _, name := range []string{"-b", "--num", "-c"} {
		entry := RunEntry{Words: []string{"show"}, Effect: 1, Options: []string{"-w", name}}
		test(false, entry)
		entry.Args = []string{"1"}
		test(true, entry)
	}
	test(true, RunEntry{Words: []string{"show"}, Effect: 2, Options: []string{"-z"}})
	test(false, RunEntry{Words: []string{"put"}, Effect: 2})
	test(true, RunEntry{Words: []string{"put"}, Effect: 2, Args: []string{"**"}})
	parent := &table.Nodes[1]
	parent.Effect = 2
	parent.Flags = Bare
	parent.Options = []Option{{Name: "-p"}}
	test(true, RunEntry{Words: []string{"demo"}, Effect: 2})
	table.Nodes[2].Effect = 0
	test(true, sub)
	test(false, RunEntry{Words: sub.Words, Effect: 1})
	test(false, RunEntry{Words: sub.Words, Effect: 2, Options: []string{"-p"}})
	parent.Kind, parent.Flags = Leaf, 0
	test(false, sub)
	table.Nodes = table.Nodes[2:]
	test(false, sub)

	n := leaf("fill", Arg{Kind: Text}, Arg{Kind: Text})
	n.Effect = 1
	n.Options = []Option{{Name: "-f", Flags: FillsFirst}}
	table.Nodes = []Node{n}
	r := RunEntry{Words: n.Path, Effect: 1, Options: []string{"-f"}}
	test(true, r)
	test(false, RunEntry{Words: n.Path, Effect: 1})
	o := &n.Options[0]
	o.Mode, o.Arg = Optional, Arg{Kind: Text}
	test(true, r)
	o.Mode = Separate
	test(false, r)
	o.Mode, o.Effect = Optional, 2
	test(false, r)
	o.Effect = 1
	o.Flags = 0
	test(false, r)
	o.Flags = FillsFirst
	table.Nodes[0].Min = 2
	test(false, r)
}
