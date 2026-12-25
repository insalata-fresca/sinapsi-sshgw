//go:build linux

// Command conformance checks a decision program against protocol v2.
package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"os/signal"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/core"
	p "github.com/insalata-fresca/sinapsi-sshgw/internal/protocol"
	"github.com/insalata-fresca/sinapsi-sshgw/rules"
)

const defaultMade = 2000

type options struct {
	program, pin, operations, json string
	seed                           int64
	made, streams                  int
	short, show                    bool
}

func main() {
	// A closed stdout pipe must reach the report writer as a write error.
	signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)
	os.Exit(run(os.Args[1:], os.Stdout))
}

func run(args []string, out io.Writer) int {
	var o options
	fs := flag.NewFlagSet("conformance", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&o.program, "core", "", "native executable")
	fs.StringVar(&o.pin, "sha256", "", "expected SHA-256")
	fs.StringVar(&o.operations, "operations", "", "comma-separated operation names or numbers")
	fs.Int64Var(&o.seed, "seed", 1, "generator seed")
	fs.IntVar(&o.streams, "streams", 0, "legacy processes: 0 automatic, 1 or 8")
	fs.IntVar(&o.made, "made", defaultMade, "generated questions per operation")
	fs.BoolVar(&o.short, "short", false, "sample the legacy corpus")
	fs.StringVar(&o.json, "json", "", "new report file")
	fs.BoolVar(&o.show, "show", false, "include failed input in hex")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 || o.program == "" || o.made < 0 || o.made > 1000000 || (o.streams != 0 && o.streams != 1 && o.streams != 8) {
		fmt.Fprintln(out, "conformance -core PROGRAM [-sha256 HEX] [-operations LIST] [-seed N] [-made 0..1000000] [-short] [-streams 1|8] [-show] [-json FILE]")
		return 2
	}
	var f *os.File
	if o.json != "" {
		var err error
		f, err = os.OpenFile(o.json, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			fmt.Fprintln(out, "cannot create new JSON file")
			return 2
		}
	}
	return writeReport(examine(o), out, f)
}

func writeReport(r report, text io.Writer, f *os.File) int {
	out := bufio.NewWriter(text)
	fmt.Fprintf(out, "pass=%t shortened=%t questions=%d sha256=%s rules=%s\n", r.Pass, r.Shortened, r.Questions, r.CoreSHA256, r.RulesSHA256)
	fmt.Fprintln(out, "repeat with the same binary and", r.Repeat)
	fmt.Fprintln(out, "advertised", r.Advertised, "examined", r.Examined)
	fmt.Fprintln(out, "sources", r.Sources)
	fmt.Fprintln(out, "fresh", r.Fresh, "by suite", r.FreshSuites, "legacy streams", r.Streams)
	for _, op := range slices.Sorted(maps.Keys(r.Expected)) {
		fmt.Fprintln(out, op, r.Expected[op], "generated", r.Generated[op])
	}
	if !r.Pass {
		fmt.Fprintf(out, "failure %s at %s %s #%d request-sha256=%s\n", r.Error, r.Suite, r.Operation, r.Questions, r.RequestSHA256)
		if r.Input != "" {
			fmt.Fprintln(out, "input-hex", r.Input)
		}
	}
	status := 0
	if !r.Pass {
		status = 1
	}
	if f != nil {
		err := json.NewEncoder(f).Encode(r)
		if f.Close() != nil || err != nil {
			fmt.Fprintln(out, "cannot write JSON")
			status = 2
		}
	}
	if out.Flush() != nil {
		return 2
	}
	return status
}

type report struct {
	Fresh, FreshSuites                     map[string]int
	Streams                                int
	Pass, Shortened                        bool
	Questions                              int
	CoreSHA256, RulesSHA256, Repeat        string
	Advertised, Examined                   []string
	Sources                                map[string]int
	Expected, Generated                    map[string]map[string]int
	Error, Suite, Operation, RequestSHA256 string `json:",omitempty"`
	Input                                  string `json:",omitempty"`
}

type exam struct {
	options
	report
	until   time.Time
	x       *executable
	c       *process
	h       p.Hello
	hello   []byte
	ops     []p.Op
	body    []byte
	plan    map[p.Op]*selection
	pool    []*process
	pending []question
	emit    func(question)
}

// Abort the nested generators at the first failure, unwinding all cleanup.
type failure string

func fail(msg string) { panic(failure(msg)) }

func examine(o options) (result report) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	e := &exam{options: o, until: time.Now().Add(20 * time.Minute), plan: map[p.Op]*selection{}}
	e.report = report{Fresh: map[string]int{}, FreshSuites: map[string]int{}, Streams: o.streams, Shortened: o.short || o.made < defaultMade, RulesSHA256: rules.Checksum, Sources: map[string]int{}, Expected: map[string]map[string]int{}, Generated: map[string]map[string]int{}}
	e.Repeat = fmt.Sprintf("-seed %d -made %d -short=%t", o.seed, o.made, o.short)
	defer func() {
		if v := recover(); v != nil {
			e.Error = "internal exam error"
			if f, ok := v.(failure); ok {
				e.Error = string(f)
			}
			if time.Now().After(e.until) {
				e.Error = "too slow: run deadline"
			}
			e.Shortened = true
			if len(e.body) > 0 {
				e.RequestSHA256 = fmt.Sprintf("%x", sha256.Sum256(e.body))
				if e.show {
					e.Input = fmt.Sprintf("%x", e.body)
				}
			}
		} else {
			e.Pass = true
			e.Suite, e.Operation = "", ""
		}
		result = e.report
	}()
	x, err := openCore(o.program, o.pin)
	if err != nil {
		fail(err.Error())
	}
	defer x.file.Close()
	e.emit = e.exchangeQuestion
	e.x = x
	e.CoreSHA256 = x.sum
	e.Repeat += " -sha256 " + x.sum
	if err := adopt(); err != nil {
		fail(err.Error())
	}
	e.session(func() {
		q := p.HelloRequest(rules.Digest)
		e.mark("handshake", q)
		e.hello = e.send(q, true)
		h, err := p.DecodeHello(e.hello)
		if err != nil || h.Protocol != p.Version || h.Rules != [32]byte{} && h.Rules != rules.Digest {
			fail("invalid hello or wrong protocol/rules")
		}
		e.h = h
		e.count("protocol", "hello")
		for _, op := range h.Ops {
			e.Advertised = append(e.Advertised, op.String())
		}
		e.selectOps()
		for _, op := range e.ops {
			e.Examined = append(e.Examined, op.String())
			e.plan[op] = newSelection(o.seed + int64(op))
		}
		e.behaviour()
		e.questions()
		e.replay()
		// Keep the idle observation window independent of the exchange deadline.
		for _, op := range e.ops {
			e.compare("history", sample(op))
			pause := 2 * time.Second
			if e.short {
				pause = 250 * time.Millisecond
			}
			if !e.c.quiet(pause) {
				fail("late output or early exit")
			}
			e.check("fence", "handshake", q, e.hello)
		}
		e.check("final", "handshake", q, e.hello)
		if !e.c.finish(nil, 0, true) {
			fail("unexpected output or wrong exit")
		}
	})
	e.ends()
	e.fresh()
	return
}

func (e *exam) questions() {
	decisionPairs(func(suite string, a, b []byte) {
		e.compare(suite, a)
		e.compare(suite, b)
	})
	e.examples()
	e.positions()
	e.boundaries()
	e.malformed()
	e.interactions()
	e.heldout()
	e.lowerTable()
	e.ruleCases()
	e.fileRules()
	e.optionRules()
	e.texts()
	e.generate()
}

func (e *exam) selectOps() {
	e.ops = e.h.Ops
	if e.operations == "" {
		return
	}
	var ops []p.Op
	var names []string
	for _, s := range strings.Split(e.operations, ",") {
		n, _ := strconv.ParseUint(s, 0, 8)
		var found p.Op
		for _, op := range e.h.Ops {
			if s == op.String() || n == uint64(op) {
				found = op
			}
		}
		if found == 0 || slices.Contains(ops, found) {
			fail("invalid, duplicate or unsupported operation")
		}
		ops = append(ops, found)
		names = append(names, found.String())
	}
	e.ops = ops
	e.Shortened = e.Shortened || len(ops) < len(e.h.Ops)
	e.Repeat += " -operations " + strings.Join(names, ",")
}

func (e *exam) session(fn func()) {
	c, err := e.x.start(e.until)
	if err != nil {
		fail("could not start native executable")
	}
	e.c = c
	defer func() {
		if !c.stop() {
			fail("process cleanup failed")
		}
	}()
	fn()
}

func (e *exam) mark(suite string, q []byte) {
	e.Suite, e.Operation, e.body = suite, p.Op(q[0]).String(), q
	e.Questions++
	if time.Now().After(e.until) {
		fail("too slow: run deadline")
	}
}

func (e *exam) send(q []byte, split bool) []byte {
	got, err := e.c.exchange(q, split)
	if err != nil {
		transport(err)
	}
	return got
}

func (e *exam) count(source, kind string) {
	e.Sources[source]++
	add := func(m map[string]map[string]int) {
		if m[e.Operation] == nil {
			m[e.Operation] = map[string]int{}
		}
		m[e.Operation][kind]++
	}
	add(e.Expected)
	if e.Suite == "made" {
		add(e.Generated)
	}
}

func outcome(op p.Op, b []byte) string {
	if b[0] != 0 {
		return []string{"ok", "malformed", "unknown", "limit", "policy", "mismatch"}[b[0]]
	}
	switch op {
	case p.OpHello:
		return "hello"
	case p.OpPaths:
		return fmt.Sprintf("path-%d", b[1])
	case p.OpWords:
		return fmt.Sprintf("lex-%d", b[1])
	case p.OpVerdict:
		return []string{"deny", "approval", "allow"}[b[1]]
	case p.OpCommands:
		// Stage count follows two flag/string fields.
		i := 1
		for range 2 {
			i += 3 + int(b[i+1])*256 + int(b[i+2])
		}
		a, err := p.DecodeCommands(b, int(b[i])*256+int(b[i+1]))
		if err != nil {
			fail("invalid reference answer")
		}
		if a.RawSecret || a.DirectorySecret {
			return "protected"
		}
		if len(a.Stages) == 0 {
			return "empty"
		}
		var high p.Class
		for _, s := range a.Stages {
			high = max(high, s.Class)
		}
		return fmt.Sprintf("class-%d", high)
	case p.OpWrites:
		a, err := p.DecodeWrites(b)
		if err != nil {
			fail("invalid reference answer")
		}
		if a.Refusal != "" {
			return "refused"
		}
		if a.IsWrite {
			return "write"
		}
		return "read"
	case p.OpNames:
		return fmt.Sprintf("mask-%d", b[1])
	default:
		return []string{"deny", "allow"}[b[1]]
	}
}

func reference(q []byte) []byte {
	b, err := (core.GoCore{}).Exchange(context.Background(), q)
	if err != nil {
		fail("reference error")
	}
	return b
}

func (e *exam) selected(op p.Op) bool { return slices.Contains(e.ops, op) }
func (e *exam) check(suite, source string, q, want []byte) {
	op := p.Op(q[0])
	if op >= 1 && op <= 8 && !e.selected(op) {
		return
	}
	if len(q) > int(e.h.MaxFrame) {
		return
	}
	if want == nil {
		want = reference(q)
		source = "Go"
	}
	e.emit(question{suite, source, q, want})
}

func (e *exam) exchangeQuestion(x question) {
	if len(e.pool) > 0 {
		e.pending = append(e.pending, x)
		if len(e.pending) == len(e.pool) {
			e.flush()
		}
		return
	}
	e.record(x)
	if !matches(x.q, e.send(x.q, false), x.want) {
		fail("wrong answer")
	}
}
func (e *exam) compare(suite string, q []byte) { e.check(suite, "", q, nil) }
