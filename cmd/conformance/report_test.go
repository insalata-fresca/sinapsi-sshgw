//go:build linux

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The questions from the text cover every code and every status, without the random ones.
func TestEveryCodeHasAQuestion(t *testing.T) {
	e := &exam{report: report{Questions: map[string]int{}, Sections: map[string]int{}, Codes: map[string]map[string]int{}}}
	for _, x := range written() {
		e.count(x)
	}
	if l := missing(e.Codes); len(l) > 0 {
		t.Fatal("no question for", l)
	}
	t.Log(e.Questions, len(e.Sections), "sections")
}

// The written answers and the Go core are independent of each other. They have to agree.
func TestGoCoreAgrees(t *testing.T) {
	for i, x := range written() {
		if x.want == nil {
			continue
		}
		if got := reference(x.body); !bytes.Equal(got, x.want) {
			t.Errorf("%d, section %s: %s\nexpected %s\ngot      %s", i, x.section, showQuestion(x.body), showAnswer(x.body[0], x.want), showAnswer(x.body[0], got))
		}
	}
}

// Writing and reading a question gives the same bytes, so the readable form can be trusted.
func TestMessages(t *testing.T) {
	n := 0
	for _, x := range written() {
		q, err := readQuestion(x.body)
		if err != nil {
			continue
		}
		n++
		if !bytes.Equal(q.body(), x.body) {
			t.Fatal("changed", showQuestion(x.body))
		}
	}
	if n < 5000 {
		t.Fatal("only", n, "questions are well formed")
	}
}

func TestSameSeedSameQuestions(t *testing.T) {
	real, err := readRules("../../rules/table")
	if err != nil {
		t.Fatal(err)
	}
	a, b, c := newMaker(7, 1, real), newMaker(7, 1, real), newMaker(8, 1, real)
	equal := 0
	for range 300 {
		x := a.body()
		if !bytes.Equal(x, b.body()) {
			t.Fatal("the same seed gives other questions")
		}
		if bytes.Equal(x, c.body()) {
			equal++
		}
	}
	if equal > 30 {
		t.Fatal("two seeds give the same questions")
	}
}

// LOWER in this exam against the table that belongs to the specification.
func TestLower(t *testing.T) {
	data, err := os.ReadFile("../../docs/rattle-stage1-unicode15-lower.tsv")
	if err != nil {
		t.Fatal(err)
	}
	table := map[rune]rune{}
	for line := range strings.Lines(string(data)) {
		f := strings.Fields(line)
		table[hex(t, f[0])] = hex(t, f[1])
	}
	for r := rune(0); r < 0x10000; r++ {
		want, ok := table[r]
		if !ok {
			want = r
		}
		if r >= 0xd800 && r < 0xe000 {
			continue
		}
		if lower(r) != want {
			t.Fatalf("U+%04X gives U+%04X, not U+%04X", r, lower(r), want)
		}
	}
}

func hex(t *testing.T, s string) (r rune) {
	for _, c := range s {
		r = r<<4 | rune(strings.IndexRune("0123456789ABCDEF", c))
	}
	if r < 0 {
		t.Fatal("no hexadecimal number")
	}
	return
}

func TestProgramThatIsNoCore(t *testing.T) {
	dir := t.TempDir()
	program := filepath.Join(dir, "private-name")
	if err := os.WriteFile(program, []byte("#!/bin/false\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	report := filepath.Join(dir, "report")
	var out bytes.Buffer
	args := []string{"-core", program, "-rules", "../../rules/table", "-json", report}
	if run(args, &out) != 1 || !strings.Contains(out.String(), "script") {
		t.Fatal(out.String())
	}
	data, err := os.ReadFile(report)
	var r map[string]any
	if err != nil || json.Unmarshal(data, &r) != nil || r["Passed"] != false {
		t.Fatal("no report")
	}
	if strings.Contains(out.String(), dir) || bytes.Contains(data, []byte(dir)) {
		t.Fatal("the report names a path")
	}
	if run(args, &out) != 2 {
		t.Fatal("an old report was overwritten")
	}
	if run([]string{"-core", program, "-rules", dir}, &out) != 1 {
		t.Fatal("passed without rules")
	}
	if run(nil, &out) != 2 || run([]string{"-core", program, "more"}, &out) != 2 {
		t.Fatal("wrong use has the exit code 2")
	}
}

func TestReportThatCannotBeWritten(t *testing.T) {
	closed, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	// The word passed, in any spelling, only stands in a report that is complete.
	praise := func(s string) bool {
		return strings.Contains(strings.ToLower(strings.ReplaceAll(s, `"Passed":false`, "")), "passed")
	}
	file := func() *os.File {
		f, err := os.Create(filepath.Join(t.TempDir(), "report"))
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	read := func(f *os.File) string {
		b, err := os.ReadFile(f.Name())
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	for _, r := range []report{{Passed: true}, {Differences: 1}, {Problem: "x"}} {
		if writeReport(r, closed, nil) != exitNotWritten {
			t.Error("the text was lost")
		}
		var out bytes.Buffer
		if writeReport(r, &out, closed) != exitNotWritten || !strings.Contains(out.String(), "cannot write the JSON") || praise(out.String()) {
			t.Error("the JSON was lost", out.String())
		}
		full, err := os.OpenFile("/dev/full", os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		out.Reset()
		if writeReport(r, &out, full) != exitNotWritten || praise(out.String()) {
			t.Error("the disk is full", out.String())
		}
		f := file()
		if writeReport(r, full, f) != exitNotWritten || praise(read(f)) || !strings.Contains(read(f), lost) {
			t.Error("the text is lost and the JSON doesn't say so", read(f))
		}
		// The last line alone is lost.
		f = file()
		if writeReport(r, &oneWrite{}, f) != exitNotWritten || praise(read(f)) || !strings.Contains(read(f), lost) {
			t.Error("the last line is lost and the JSON doesn't say so", read(f))
		}
	}
	var out bytes.Buffer
	f := file()
	if writeReport(report{Passed: true}, &out, f) != exitPassed || !strings.HasSuffix(out.String(), "\nPASSED\n") || !strings.Contains(read(f), `"Passed":true`) {
		t.Error("a complete report")
	}
	out.Reset()
	if writeReport(report{Passed: true, Shorter: true}, &out, nil) != exitPassed || strings.HasSuffix(out.String(), "\nPASSED\n") {
		t.Error("a shorter run looks like a whole one")
	}
}

// oneWrite takes one write and then no more.
type oneWrite struct{ n int }

func (w *oneWrite) Write(b []byte) (int, error) {
	if w.n++; w.n > 1 {
		return 0, os.ErrClosed
	}
	return len(b), nil
}

func TestApart(t *testing.T) {
	want := tableBody([32]byte{1, 2, 3}, 5)
	got := bytes.Clone(want)
	got[3] = 9
	if s := apart(opTable, want, got); !strings.Contains(s, "byte 3 of the answer (table id): expected 0x03, got 0x09") {
		t.Error(s)
	}
	if s := apart(opTable, want, want[:34]); !strings.Contains(s, "got nothing") {
		t.Error(s)
	}
}

// Every answer that the exam expects has fields that are allowed.
func TestExpectedAnswersAreWellFormed(t *testing.T) {
	for _, x := range written() {
		if x.want == nil {
			continue
		}
		if _, err := readAnswer(x.body[0], x.want); err != nil {
			t.Fatal(showQuestion(x.body), err)
		}
	}
}

func TestCut(t *testing.T) {
	for c, want := range map[string][]string{
		"a;b&&c": {"a", "b", "c"}, `a ";" ';' "\";"`: {`a ";" ';' "\";"`}, "a|b": {"a|b"}, `"a\\";b`: {`"a\\"`, "b"},
	} {
		if got := cut(c); !slices.Equal(got, want) {
			t.Errorf("%q: %q", c, got)
		}
	}
}

func TestHeavy(t *testing.T) {
	real, err := readRules("../../rules/table")
	if err != nil {
		t.Fatal(err)
	}
	e := &exam{real: real}
	kinds := map[string]int{}
	for _, x := range e.heavy() {
		if kinds[x.note]++; kinds[x.note] == 1 {
			t.Log(showAnswer(opDecide, x.want), showQuestion(x.body))
		}
	}
	if len(kinds) != 3 {
		t.Fatal(kinds)
	}
	t.Log(kinds)
}

// Each field that has a range is looked at, before an answer is used for a promise.
func TestAnswersOutOfRange(t *testing.T) {
	id := [32]byte{1}
	good := answerBody(id, asks(cREVERSIBLE, 0), []check{{"/a", 0}, {"/b", 1}}, true)
	if _, err := readAnswer(opDecide, good); err != nil {
		t.Fatal(err)
	}
	change := func(at int, v byte) []byte { b := bytes.Clone(good); b[at] = v; return b }
	for name, b := range map[string][]byte{
		"decision": change(33, 3), "class": change(34, 6), "class of a refusal": change(34, cUNKNOWN), "code": change(35, 0x10), "code of a refusal": change(35, blank), "no decision for the code": change(33, dDENY),
		"stage": change(38, 16), "word": change(39, 1), "ticket": change(42, 64), "flag": change(len(good)-1, 2), "first flag": change(49, 2),
		"empty": {}, "status": {7}, "long status": {1, 0}, "short": good[:len(good)-1], "long": append(bytes.Clone(good), 0),
		"checks of a refusal": answerBody(id, refuse(blank, none, none), []check{{"/a", 0}}, true),
	} {
		if r, err := readAnswer(opDecide, b); err == nil {
			t.Error(name, "was read as", r)
		}
	}
	if _, err := readAnswer(opTable, tableBody(id, 1025)); err == nil {
		t.Error("1,025 nodes")
	}
	if _, err := readAnswer(opFile, fileBody(id, refuse(blank, none, none), "/a")); err == nil {
		t.Error("a canonical path of a refusal")
	}
}
