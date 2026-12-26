//go:build linux

// Command conformance checks whether a program is a decision core for protocol 3.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"os/signal"
	"runtime"
	"slices"
	"syscall"
	"time"
)

type options struct {
	program, pin, rules, json string
	seed                      uint64
	random, alone             int
	timeout                   time.Duration
}

func main() {
	// A closed stdout pipe has to reach the report as a write error.
	signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)
	os.Exit(run(os.Args[1:], os.Stdout))
}

func run(args []string, out io.Writer) int {
	var o options
	fs := flag.NewFlagSet("conformance", flag.ContinueOnError)
	fs.SetOutput(out)
	fs.StringVar(&o.program, "core", "", "the program, a native executable")
	fs.StringVar(&o.pin, "sha256", "", "expected SHA-256 of the program")
	fs.StringVar(&o.rules, "rules", "rules/table", "folder with the rule files")
	fs.Uint64Var(&o.seed, "seed", 1, "seed of half of the random questions, the other half has the day as its seed")
	fs.IntVar(&o.random, "random", standardRandom, "number of random questions")
	fs.IntVar(&o.alone, "fresh", standardFresh, "number of questions that are the first one of a process, about")
	fs.DurationVar(&o.timeout, "timeout", 10*time.Second, "time limit for one answer")
	fs.StringVar(&o.json, "json", "", "new file for the report as JSON")
	if err := fs.Parse(args); err != nil {
		return exitWrongCall
	}
	if fs.NArg() != 0 || o.program == "" || o.random < 0 || o.alone < 1 || o.timeout <= 0 {
		fs.Usage()
		return exitWrongCall
	}
	var f *os.File
	if o.json != "" {
		var err error
		if f, err = os.OpenFile(o.json, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600); err != nil {
			fmt.Fprintln(out, "cannot create a new file for the JSON report")
			return exitWrongCall
		}
	}
	code := writeReport(examine(o), out, f)
	if f != nil {
		f.Close() // Sync has already said whether it is written
	}
	return code
}

func daySeed(t time.Time) uint64 {
	y, m, d := t.UTC().Date()
	return uint64(y*10000 + int(m)*100 + d)
}

// A difference is one question with a wrong answer.
type difference struct {
	Kind, Section, Note string `json:",omitempty"`
	Question            string
	Want, Got           string
	Byte                string `json:",omitempty"` // the first byte that differs
	Body                []byte `json:",omitempty"` // the whole question, or everything that was written to the program, in base64
}

type report struct {
	Passed          bool
	Shorter         bool   `json:",omitempty"` // fewer questions than a run without options
	Problem         string `json:",omitempty"` // why the exam ended early
	SHA256          string
	Name, Version   string
	Seeds           []uint64
	Questions       map[string]int            // by kind
	Sections        map[string]int            // the questions from the text, by section
	Codes           map[string]map[string]int // the expected answers, by kind of question
	Missing         []string                  `json:",omitempty"` // codes and statuses that no question asked for
	Frames, Fresh   int
	Differences     int
	Wrong           map[string]int `json:",omitempty"` // all differences, by the operation and the expected answer
	First           []difference   `json:",omitempty"`
	LongestMicros   int64
	LongestQuestion string
}

type exam struct {
	options
	report
	x      *executable
	c      *process
	hello  []byte
	real   *realRules
	broken int
}

// An end stops the exam, because more questions make no sense.
type end string

const (
	maxShown       = 10
	standardRandom = 20000
	standardFresh  = 300
)

func examine(o options) (result report) {
	runtime.LockOSThread() // the parent death signal belongs to the thread
	defer runtime.UnlockOSThread()
	e := &exam{options: o}
	e.report = report{Shorter: o.random < standardRandom || o.alone < standardFresh, Questions: map[string]int{}, Sections: map[string]int{}, Codes: map[string]map[string]int{}}
	defer func() {
		if v := recover(); v != nil {
			s, ok := v.(end)
			if !ok {
				panic(v)
			}
			e.Problem = string(s)
		}
		if e.c != nil {
			e.c.stop() // only after an error that is in the report
		}
		if e.Problem == "" {
			e.Missing = missing(e.Codes)
		}
		e.Passed = e.Problem == "" && e.Differences == 0 && len(e.Missing) == 0
		result = e.report
	}()
	var err error
	if e.real, err = readRules(o.rules); err != nil {
		panic(end("cannot read the rule files: " + err.Error()))
	}
	if e.x, err = openCore(o.program, o.pin); err != nil {
		panic(end(err.Error()))
	}
	defer e.x.file.Close()
	e.SHA256 = e.x.sum
	if err := adopt(); err != nil {
		panic(end(err.Error()))
	}
	e.greet()
	// The checks with a process of their own end every other one, so they
	// stand before and after the long session.
	e.frames()
	texts := written()
	e.start()
	e.ask(texts)
	e.quiet(e.c)
	day := daySeed(time.Now())
	random := e.randoms(o.random, day)
	e.ask(random)
	e.ask(e.heavy())
	e.promises(o.random/4, day)
	// Once more, in another order: an answer doesn't depend on what came before.
	e.repeat(reversed(texts))
	e.quiet(e.c)
	if err := e.close(); err != nil {
		e.differ(difference{Kind: "frames", Section: "11.1", Question: "end of input after many questions", Want: "exit code 0 without more output", Got: err.Error()})
	}
	e.fresh(append(slices.Clone(texts), random...))
	return
}

// greet asks for hello alone, so that a program of another version gets a clear message.
func (e *exam) greet() {
	e.start()
	b, err := e.answer(e.c, question{Op: opHello, Now: 3}.body(), false)
	if err != nil {
		panic(end("no answer to hello: " + err.Error()))
	}
	h, err := readHello(b)
	if err != nil {
		panic(end(err.Error()))
	}
	e.hello, e.Name, e.Version = b, h.Name, h.Version
	if err := e.close(); err != nil {
		e.differ(difference{Kind: "frames", Section: "11.1", Question: "end of input after hello", Want: "exit code 0 without more output", Got: err.Error(), Body: frame(question{Op: opHello, Now: 3}.body())})
	}
}

// close ends the input of the open process and looks at everything that it still does.
func (e *exam) close() error {
	c := e.c
	e.c = nil
	return errors.Join(c.finish(0, true), c.stop())
}

// again starts a new process after the open one has broken off.
func (e *exam) again() {
	if e.broken++; e.broken == maxBroken {
		panic(end(fmt.Sprintf("the program broke off %d times", maxBroken)))
	}
	e.start()
}

func (e *exam) start() {
	if e.c != nil {
		e.c.stop()
	}
	c, err := e.x.start(e.timeout)
	if err != nil {
		panic(end("cannot start the program: " + err.Error()))
	}
	e.c = c
}

// answer asks one question and keeps the longest time.
func (e *exam) answer(c *process, body []byte, split bool) ([]byte, error) {
	begin := time.Now()
	b, err := c.exchange(body, split)
	if d := time.Since(begin).Microseconds(); !split && d > e.LongestMicros {
		e.LongestMicros, e.LongestQuestion = d, showQuestion(body)
	}
	if err != nil {
		return nil, transport(err)
	}
	return b, nil
}

const maxBroken = 5

// put asks a question on the open process and starts a new one if that one breaks.
func (e *exam) put(x item) (got []byte, ok bool) {
	if x.want == nil {
		x.want = e.hello
	}
	got, err := e.answer(e.c, x.body, false)
	if err == nil && bytes.Equal(got, x.want) {
		return got, true
	}
	e.wrong(x, got, err)
	if err != nil {
		e.again()
	}
	return got, false
}

func (e *exam) ask(items []item) {
	for _, x := range items {
		e.count(x)
		e.put(x)
	}
}

func (e *exam) repeat(items []item) {
	for _, x := range items {
		e.Questions["once more"]++
		x.kind = "once more"
		e.put(x)
	}
}

func (e *exam) count(x item) {
	e.Questions[x.kind]++
	if x.kind == "text" {
		e.Sections[x.section]++
	}
	name := outcomeOf(x)
	if e.Codes[name] == nil {
		e.Codes[name] = map[string]int{}
	}
	e.Codes[name][x.kind]++
}

func outcomeOf(x item) string {
	if x.want == nil || x.body[0] == opHello && len(x.want) > 1 {
		return "hello"
	}
	return outcome(x.body[0], x.want)
}

// outcome names what an answer says, for the counts.
func outcome(op byte, b []byte) string {
	r, err := readAnswer(op, b)
	switch {
	case err != nil:
		return "not well formed"
	case r.Status != stOK:
		return "status " + nameOf(statusNames, r.Status)
	case op == opTable:
		return "status OK"
	}
	s := codeName(r.Answer.Code)
	if codes[r.Answer.Code].class == 9 {
		s += " " + nameOf(decisionNames, r.Answer.Decision) + " " + nameOf(classNames, r.Answer.Class)
	}
	return s
}

// missing lists every code of section 9.4 and every status of section 11.3 without a question.
func missing(have map[string]map[string]int) (l []string) {
	need := []string{"hello", "status OK"}
	for _, s := range statusNames[1:] {
		need = append(need, "status "+s)
	}
	for _, c := range slices.Sorted(maps.Keys(codes)) {
		switch n := codes[c].name; c {
		case 0:
			need = append(need, n+" ALLOW READ", n+" APPROVAL REVERSIBLE", n+" APPROVAL IRREVERSIBLE", n+" ALLOW REVERSIBLE", n+" ALLOW IRREVERSIBLE")
		case runsUnasked:
			need = append(need, n+" ALLOW REVERSIBLE", n+" ALLOW IRREVERSIBLE")
		default:
			need = append(need, n)
		}
	}
	for _, n := range need {
		if len(have[n]) == 0 {
			l = append(l, n)
		}
	}
	return
}

func (e *exam) wrong(x item, got []byte, err error) {
	if e.Wrong == nil {
		e.Wrong = map[string]int{}
	}
	e.Wrong[opName(x.body[0])+", expected "+outcomeOf(x)]++
	d := difference{Kind: x.kind, Section: x.section, Note: x.note, Question: showQuestion(x.body), Want: showAnswer(x.body[0], x.want), Got: showAnswer(x.body[0], got), Body: x.body}
	if err != nil {
		d.Got = err.Error()
	} else {
		d.Byte = apart(x.body[0], x.want, got)
	}
	e.differ(d)
}

func (e *exam) differ(d difference) {
	e.Differences++
	if len(e.First) < maxShown {
		e.First = append(e.First, d)
	}
}

// Exit codes of the exam.
const (
	exitPassed = iota
	exitNotPassed
	exitWrongCall
	exitNotWritten // the report is lost or not complete, whatever the result was
)

const lost = "the report could not be written"

// writeReport says that a program has passed only after everything else is written:
// first the text without its last line, then the JSON file, then the last line.
func writeReport(r report, text io.Writer, f *os.File) int {
	if err := writeText(r, text); err != nil {
		writeJSON(r.lost(), f)
		return exitNotWritten
	}
	if f != nil {
		if err := writeJSON(r, f); err != nil {
			fmt.Fprintln(text, "NO RESULT: cannot write the JSON report")
			writeJSON(r.lost(), f)
			return exitNotWritten
		}
	}
	code, last := exitNotPassed, ""
	switch {
	case r.Passed && r.Shorter:
		code, last = exitPassed, "PASSED a run with fewer questions than usual"
	case r.Passed:
		code, last = exitPassed, "PASSED"
	case r.Problem != "":
		last = "NOT PASSED: " + r.Problem
	default:
		last = fmt.Sprintf("NOT PASSED: %d differences, %d kinds of answers without a question", r.Differences, len(r.Missing))
	}
	if _, err := io.WriteString(text, last+"\n"); err != nil {
		writeJSON(r.lost(), f)
		return exitNotWritten
	}
	return code
}

func (r report) lost() report {
	r.Passed, r.Problem = false, lost
	return r
}

// writeJSON replaces what the file holds. Without a file there is nothing to do.
func writeJSON(r report, f *os.File) error {
	if f == nil {
		return nil
	}
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if err := f.Truncate(0); err != nil {
		return err
	}
	if _, err := f.WriteAt(append(b, '\n'), 0); err != nil {
		f.Truncate(0) // half a report could be read as a whole one
		return err
	}
	return f.Sync()
}

// writeText writes everything but the last line.
func writeText(r report, text io.Writer) error {
	out := bufio.NewWriter(text)
	p := func(format string, a ...any) { fmt.Fprintf(out, format+"\n", a...) }
	p("core %s %s, sha256 %s", r.Name, r.Version, r.SHA256)
	p("seeds %v", r.Seeds)
	for _, k := range slices.Sorted(maps.Keys(r.Questions)) {
		p("%7d questions: %s", r.Questions[k], k)
	}
	p("%7d checks of the frame loop, %d questions as the first one of a process", r.Frames, r.Fresh)
	if len(r.Codes) > 0 {
		p("expected answers, by kind of question:")
		for _, c := range slices.Sorted(maps.Keys(r.Codes)) {
			fmt.Fprintf(out, "  %-40s", c)
			for _, k := range slices.Sorted(maps.Keys(r.Codes[c])) {
				fmt.Fprintf(out, " %s %d", k, r.Codes[c][k])
			}
			p("")
		}
	}
	for _, m := range r.Missing {
		p("no question for: %s", m)
	}
	p("longest answer: %.1f ms, %s", float64(r.LongestMicros)/1000, r.LongestQuestion)
	for i, d := range r.First {
		p("difference %d: %s, section %s %s\n  question: %s\n  expected: %s\n  answer:   %s", i+1, d.Kind, d.Section, d.Note, d.Question, d.Want, d.Got)
		if d.Byte != "" {
			p("  differs:  %s", d.Byte)
		}
	}
	if r.Differences > len(r.First) {
		p("and %d more", r.Differences-len(r.First))
	}
	for _, k := range slices.Sorted(maps.Keys(r.Wrong)) {
		p("%7d wrong answers: %s", r.Wrong[k], k)
	}
	return out.Flush()
}
