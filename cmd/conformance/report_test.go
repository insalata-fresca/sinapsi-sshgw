//go:build linux

package main

import (
	"bytes"
	"encoding/json"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"

	p "github.com/insalata-fresca/sinapsi-sshgw/internal/protocol"
)

func TestReport(t *testing.T) {
	dir := t.TempDir()
	program := filepath.Join(dir, "private-name")
	script := []byte("#!/bin/false\n")
	if err := os.WriteFile(program, script, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "report")
	var out bytes.Buffer
	if run([]string{"-core", program, "-json", path}, &out) == 0 {
		t.Fatal("script passed")
	}
	data, err := os.ReadFile(path)
	var r report
	if err != nil || json.Unmarshal(data, &r) != nil || r.Pass || !r.Shortened || !strings.Contains(r.Error, "script") {
		t.Fatal("missing script diagnosis")
	}
	if strings.Contains(out.String(), program) || bytes.Contains(data, []byte(dir)) {
		t.Fatal("path in report")
	}
	if run([]string{"-core", program, "-json", path}, &out) != 2 {
		t.Fatal("overwrote file")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := openCore(exe, "00"); err == nil {
		t.Fatal("wrong pin accepted")
	}
}

func TestGenerated(t *testing.T) {
	for _, op := range p.Ops {
		a, b := rand.New(rand.NewSource(7)), rand.New(rand.NewSource(7))
		counts := map[string]int{}
		for i := range 120 {
			q := made(a, op, i)
			if !bytes.Equal(q, made(b, op, i)) {
				t.Fatal("unstable seed")
			}
			reply := reference(q)
			if reply[0] != 0 {
				t.Fatalf("unexpected status for %s", op)
			}
			counts[outcome(op, reply)]++
		}
		for _, n := range counts {
			if n > 90 {
				t.Errorf("%s: %v", op, counts)
			}
		}
	}
}

func TestJSONReservedBeforeExam(t *testing.T) {
	// With both paths identical, opening the core can see the new report
	// file only if the exam reserved it first.
	path := filepath.Join(t.TempDir(), "result")
	var out bytes.Buffer
	if code := run([]string{"-core", path, "-json", path}, &out); code != 1 || !strings.Contains(out.String(), "missing executable permission") {
		t.Fatalf("report not reserved before opening core: exit %d, %s", code, out.String())
	}
}

func TestReportWriteErrors(t *testing.T) {
	r := report{Pass: true, Shortened: true}
	// A read-only descriptor fails writes without depending on disk space.
	bad, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	if code := writeReport(r, bad, nil); code != 2 {
		t.Errorf("lost text report: exit %d", code)
	}

	var out bytes.Buffer
	if code := writeReport(r, &out, bad); code != 2 || !strings.Contains(out.String(), "pass=true shortened=true") || !strings.Contains(out.String(), "cannot write JSON") {
		t.Fatalf("lost JSON report: exit %d, %s", code, out.String())
	}
}
