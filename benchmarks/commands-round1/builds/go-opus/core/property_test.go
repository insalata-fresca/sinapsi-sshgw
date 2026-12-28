package core_test

import (
	"bytes"
	"os"
	"reflect"
	"runtime"
	"strconv"
	"sync"
	"testing"

	"commands/core"
)

// compare checks one body against the oracle, and the promises on the answer.
func compare(t testing.TB, body []byte) (status int, entries []Entry) {
	t.Helper()
	before := bytes.Clone(body)
	response := core.Answer(body)
	if !bytes.Equal(before, body) {
		t.Fatalf("the core changed the body % x", before)
	}
	status, entries, err := decodeResponse(response)
	if err != nil {
		t.Fatalf("%v\n% x", err, body)
	}
	wantStatus, want, readings, table, stages := oracle(body)
	if status != wantStatus || len(entries) != len(want) {
		t.Fatalf("status %d, want %d, %d entries, want %d\n%+v\n%q\n% x", status, wantStatus, len(entries), len(want), table, stages, body)
	}
	for i, e := range entries {
		if e.String() != want[i].String() {
			t.Fatalf("stage %d %q\n got %v\nwant %v\n%+v", i, stages[i], e, want[i], table)
		}
		if e.Class <= POSSIBLE_MAX {
			checkPossible(t, table, stages[i], i, e, readings[i])
		}
	}
	return status, entries
}

// checkPossible checks P1, P2, P3, P5 and P6 on a possible entry.
func checkPossible(t testing.TB, table Table, words []string, pos int, e Entry, r *Reading) {
	t.Helper()
	fail := func(promise string) {
		t.Fatalf("%s does not hold for stage %d %q: %v\n%+v", promise, pos, words, e, table)
	}
	if r == nil || e.Code != 0 || e.Detail != 0 || e.Word != NOWORD {
		fail("section 2")
	}
	// P1: every word has exactly one part in the reading.
	dashes := 0
	for i, role := range r.Roles {
		if role == "--" {
			dashes++
		}
		if role == "" || role == "--" && words[i] != "--" || dashes > 1 {
			fail("P1")
		}
	}
	highest := 0
	sends, follows := false, false
	for _, n := range r.Chain {
		highest = max(highest, n.Effect)
		sends = sends || n.Flags&SENDS != 0
	}
	for _, o := range r.Used {
		highest = max(highest, o.Effect)
		sends = sends || o.Flags&O_SENDS != 0
		follows = follows || o.Flags&O_FOLLOWS != 0
	}
	if e.Class != highest {
		fail("P2")
	}
	reported := map[Path]bool{}
	for i, p := range e.Paths {
		reported[p] = true
		if p.Word >= len(words) || p.Offset >= len(words[p.Word]) || p.Flags > 1 {
			fail("P3 inside")
		}
		if i > 0 {
			if q := e.Paths[i-1]; q.Word > p.Word || q.Word == p.Word && q.Offset >= p.Offset {
				fail("P3 order")
			}
		}
	}
	if pos > 0 && sends {
		fail("P5")
	}
	targets := r.targets()
	if r.recurses() && !(r.Chain[len(r.Chain)-1].Flags&PIPE_STDIN != 0 && pos > 0 && len(targets) == 0) {
		if follows || len(targets) == 0 {
			fail("P6")
		}
		for _, a := range targets {
			if !reported[Path{a.Word, a.From, 1}] {
				fail("P6 target")
			}
		}
	}
}

// rounds is the number of random questions of a test. ROUNDS in the environment
// multiplies it.
func rounds(n int) int {
	if more, err := strconv.Atoi(os.Getenv("ROUNDS")); err == nil {
		n *= more
	}
	return n
}

// eachSeed runs check for every seed below n on all processors.
func eachSeed(n int, check func(g gen)) {
	var group sync.WaitGroup
	workers := runtime.GOMAXPROCS(0)
	for w := range workers {
		group.Go(func() {
			for seed := w; seed < n; seed += workers {
				check(newGen(uint64(seed)))
			}
		})
	}
	group.Wait()
}

// TestRandom compares random questions with the oracle, checks P7 on them, and
// checks that the questions reach every code often enough to mean something.
func TestRandom(t *testing.T) {
	var mutex sync.Mutex
	seen := map[int]int{}
	eachSeed(rounds(200000), func(g gen) {
		table := g.table()
		stages := g.stages(table)
		body := encode(table, stages)
		status, entries := compare(t, body)
		if status != OK {
			t.Errorf("a random table has status %d: %+v", status, table)
			return
		}
		if !bytes.Equal(core.Answer(body), core.Answer(body)) {
			t.Errorf("P7: two answers for %+v %q", table, stages)
		}
		// P7: a stage at another place of another pipeline has the same entry.
		i := g.IntN(len(stages))
		pipeline := [][]string{stages[i]}
		if i > 0 {
			pipeline = [][]string{{"other"}, {"v"}, stages[i]}
		}
		alone := ask(t, table, pipeline...)
		if got := alone[len(alone)-1]; got.String() != entries[i].String() {
			t.Errorf("P7: %v and %v for %+v %q", got, entries[i], table, stages[i])
		}
		mutex.Lock()
		defer mutex.Unlock()
		for _, e := range entries {
			seen[e.Code]++
			seen[-1-e.Class]++
			for _, p := range e.Paths {
				seen[-10-p.Flags]++
			}
		}
	})
	for code, name := range codeNames {
		t.Logf("%-20s %d", name, seen[code])
		if seen[code] < 100 {
			t.Errorf("only %d random stages with %s", seen[code], name)
		}
	}
	for class := range 5 {
		if seen[-1-class] < 1000 {
			t.Errorf("only %d random stages with class %d", seen[-1-class], class)
		}
	}
	if seen[-10] < 1000 || seen[-11] < 1000 {
		t.Errorf("only %d plain and %d recursive paths", seen[-10], seen[-11])
	}
}

// TestSmallerTable checks P4.
func TestSmallerTable(t *testing.T) {
	var mutex sync.Mutex
	same, lost := 0, 0
	eachSeed(rounds(100000), func(g gen) {
		table := g.table()
		stages := g.stages(table)
		larger := ask(t, table, stages...)
		for range 3 {
			less := g.smaller(table)
			for i, e := range ask(t, less, stages...) {
				if e.Class != CLASS_UNKNOWN && !reflect.DeepEqual(e, larger[i]) {
					t.Errorf("P4: %q\n%v with %+v\n%v with %+v", stages[i], e, less, larger[i], table)
				}
				mutex.Lock()
				if e.Class != CLASS_UNKNOWN {
					same++
				} else if larger[i].Class != CLASS_UNKNOWN {
					lost++
				}
				mutex.Unlock()
			}
		}
	})
	if same < 1000 || lost < 1000 {
		t.Errorf("only %d kept and %d lost entries", same, lost)
	}
}

// TestAllShortStages compares every stage of up to four words after the verb,
// made of the words that matter for that verb, with the table of the examples.
func TestAllShortStages(t *testing.T) {
	table := exampleTable(t)
	alphabets := map[string][]string{
		"demo": {"a", "", "-", "--", "-a", "-ab", "-b", "-n", "-n5", "-x", "--alpha", "--mode=fast", "--mode", "fast",
			"--color", "--from=x", "--head", "k=@p", "--push", "--save", "--wipe", "--unsafe"},
		"scan": {"pat", "a", "", "-", "--", "-r", "-R", "-e", "-ep", "-re", "-rr", "-e="},
		"walk": {"a", "-", "", "--", "-a", "-b", "-ab", "-name", "-name=x", "-follow", "-purge", "--purge"},
		"tool": {"show", "send", "set", "drop", "-C", "-Cx", "--quiet", "--brief", "--long", "on", "x", "h.x", "-", "--", ""},
		"get":  {"https://h", "HTTPS://h/=", "https://", "http://h", "-", "--", "", "-a"},
	}
	for verb, alphabet := range alphabets {
		t.Run(verb, func(t *testing.T) {
			t.Parallel()
			var stages [][]string
			flush := func() {
				if len(stages) > 0 {
					compare(t, encode(table, stages))
					compare(t, encode(table, append([][]string{{"demo"}}, stages...)))
				}
				stages = nil
			}
			var extend func(words []string)
			extend = func(words []string) {
				stages = append(stages, words)
				if len(stages) == 15 {
					flush()
				}
				if len(words) == 5 {
					return
				}
				for _, w := range alphabet {
					extend(append(words[:len(words):len(words)], w))
				}
			}
			extend([]string{verb})
			flush()
		})
	}
}

// TestDamagedBodies compares every cut and every change of one byte of some
// small bodies, and random damage of many random bodies.
func TestDamagedBodies(t *testing.T) {
	g := newGen(7)
	small := Table{VerbDirs: []string{"/d"}, Nodes: []Node{
		{Path: []string{"v"}, Kind: GROUP, Options: []Option{{Name: "-a", Mode: SEPARATE, Arg: Arg{Kind: PATH, Flags: TARGET, Seps: "="}}}},
		{Path: []string{"v", "s"}, Effect: 1, Flags: STDIN, Max: 2, Slots: []Arg{{Kind: URL, Words: []string{"on"}}, {Kind: TEXT}},
			Options: []Option{{Name: "--b"}, {Name: "-c", Mode: OPTIONAL, Flags: O_FILLS_FIRST, Arg: Arg{Kind: WORD, Words: []string{"x"}}}}}}}
	bodies := [][]byte{
		encode(small, [][]string{{"/d/v", "-a", "p=q", "s", "-cx", "t"}, {"v", "s"}}),
		encode(g.table(), [][]string{{"v"}}),
		encode(Table{}, nil),
	}
	statuses := map[int]int{}
	try := func(body []byte) {
		status, _ := compare(t, body)
		statuses[status]++
	}
	for _, body := range bodies {
		for i := range body {
			if i > 0 {
				try(body[:i])
				try(append(bytes.Clone(body[:i]), body[i+1:]...))
			}
			changed := bytes.Clone(body)
			for v := range 256 {
				changed[i] = byte(v)
				try(changed)
			}
		}
		try(append(bytes.Clone(body), 0))
	}
	for range rounds(50000) {
		table := g.table()
		body := encode(table, g.stages(table))
		for range 1 + g.IntN(3) {
			i := g.IntN(len(body))
			body[i] = byte([]int{0, 1, 2, 5, 0xFF, g.IntN(256)}[g.IntN(6)])
		}
		body[0] = 1
		try(body)
	}
	for _, status := range []int{OK, MALFORMED, UNKNOWN_OPCODE, BAD_TABLE} {
		if statuses[status] < 100 {
			t.Errorf("only %d damaged bodies with status %d", statuses[status], status)
		}
	}
}

// FuzzAnswer compares the core with the oracle on whatever the fuzzer finds.
func FuzzAnswer(f *testing.F) {
	for seed := range uint64(50) {
		g := newGen(seed)
		table := g.table()
		f.Add(encode(table, g.stages(table)))
	}
	f.Add(encode(exampleTable(f), [][]string{{"scan", "-epat", "-e", "q", "a", "-r"}, {"walk", "a", "-name", "x"}}))
	f.Fuzz(func(t *testing.T, body []byte) {
		if len(body) >= 1 && len(body) <= 262144 {
			compare(t, body)
		}
	})
}
