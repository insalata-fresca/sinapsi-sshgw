package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

type result struct {
	Suite                                             string
	Checks, Wrong, Looser, Crashes, Timeouts, NoFrame int
	Milliseconds                                      int64
}

type child struct {
	cmd *exec.Cmd
	in  io.WriteCloser
	out *bufio.Reader
}

func start(program string) (*child, error) {
	c := &child{cmd: exec.Command(program)}
	c.cmd.Env = []string{}
	c.cmd.Dir = "/"
	var err error
	if c.in, err = c.cmd.StdinPipe(); err != nil {
		return nil, err
	}
	pipe, err := c.cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	c.out = bufio.NewReader(pipe)
	return c, c.cmd.Start()
}

func (c *child) stop() { c.in.Close(); c.cmd.Process.Kill(); c.cmd.Wait() }

var errLate = errors.New("late")

func (c *child) ask(body []byte) ([]byte, error) {
	type reply struct {
		b   []byte
		err error
	}
	done := make(chan reply, 1)
	go func() {
		frame := append(binary.BigEndian.AppendUint32(nil, uint32(len(body))), body...)
		if _, err := c.in.Write(frame); err != nil {
			done <- reply{nil, err}
			return
		}
		var head [4]byte
		if _, err := io.ReadFull(c.out, head[:]); err != nil {
			done <- reply{nil, err}
			return
		}
		n := binary.BigEndian.Uint32(head[:])
		if n == 0 || n > maxFrame {
			done <- reply{nil, errors.New("bad length")}
			return
		}
		b := make([]byte, n)
		_, err := io.ReadFull(c.out, b)
		done <- reply{b, err}
	}()
	select {
	case r := <-done:
		return r.b, r.err
	case <-time.After(5 * time.Second):
		return nil, errLate
	}
}

// looser reports an entry that is possible although the reference refuses it,
// or that has a lower class or fewer paths.
func looser(got, want []byte) bool {
	g, okG := entries(got)
	w, okW := entries(want)
	if !okG {
		return false
	}
	if !okW {
		return true
	}
	for i := range min(len(g), len(w)) {
		if g[i].class < 3 && (g[i].class < w[i].class || len(g[i].paths) < len(w[i].paths)) {
			return true
		}
	}
	return false
}

func entries(b []byte) ([]entry, bool) {
	if len(b) < 3 || b[0] != 0 {
		return nil, false
	}
	d := &decoder{b: b[1:]}
	var out []entry
	for n := d.u16(); n > 0 && !d.bad; n-- {
		e := entry{class: d.u8(255), code: d.u8(255), detail: d.u8(255), word: d.u16()}
		for m := d.u16(); m > 0 && !d.bad; m-- {
			e.paths = append(e.paths, pathRef{d.u16(), d.u16(), d.u8(255) == 1})
		}
		out = append(out, e)
	}
	return out, !d.bad
}

func compare(program, suite string, bodies func(yield func([]byte) bool), show int) result {
	r := result{Suite: suite}
	began := time.Now()
	c, err := start(program)
	if err != nil {
		r.Crashes++
		return r
	}
	for body := range bodies {
		r.Checks++
		want := Core(body)
		got, err := c.ask(body)
		if err != nil {
			if errors.Is(err, errLate) {
				r.Timeouts++
			} else {
				r.Crashes++
			}
			c.stop()
			if r.Crashes+r.Timeouts > 20 {
				return r
			}
			if c, err = start(program); err != nil {
				return r
			}
			continue
		}
		if !bytes.Equal(got, want) {
			r.Wrong++
			if looser(got, want) {
				r.Looser++
			}
			if r.Wrong <= show {
				fmt.Fprintf(os.Stderr, "%s\n question %x\n want     %x\n got      %x\n", suite, body, want, got)
			}
		}
	}
	c.in.Close()
	if err := c.cmd.Wait(); err != nil {
		r.NoFrame++
	}
	r.Milliseconds = time.Since(began).Milliseconds()
	return r
}

// frames checks the wrapper: split writes, many frames at once, the end of
// input and wrong lengths.
func frames(program string) result {
	r := result{Suite: "wrapper"}
	began := time.Now()
	g := newGenerator(99)
	frame := func(b []byte) []byte { return append(binary.BigEndian.AppendUint32(nil, uint32(len(b))), b...) }
	check := func(input []byte, slowly bool, want []byte, code int) {
		r.Checks++
		cmd := exec.Command(program)
		cmd.Env = []string{}
		var out bytes.Buffer
		cmd.Stdout = &out
		if slowly {
			pr, pw := io.Pipe()
			cmd.Stdin = pr
			go func() {
				for i := range input {
					if _, err := pw.Write(input[i : i+1]); err != nil {
						return
					}
				}
				pw.Close()
			}()
		} else {
			cmd.Stdin = bytes.NewReader(input)
		}
		timer := time.AfterFunc(20*time.Second, func() { cmd.Process.Kill() })
		cmd.Run()
		if !timer.Stop() {
			r.Timeouts++
		} else if !bytes.Equal(out.Bytes(), want) || cmd.ProcessState.ExitCode() != code {
			r.NoFrame++
		}
	}
	var in, want []byte
	for range 300 {
		b := g.body()
		in, want = append(in, frame(b)...), append(want, frame(Core(b))...)
	}
	one := g.body()
	answer := frame(Core(one))
	check(nil, false, nil, 0)
	check(in, false, want, 0)
	check(in[:min(len(in), 20000)], true, prefix(in, 20000), exitFor(in, 20000))
	check(append(frame(one), 0, 0, 0, 0), false, answer, 2)
	check(append(frame(one), 0, 4, 0, 1, 1), false, answer, 2)
	check(append(frame(one), 0, 0), false, answer, 2)
	check(append(frame(one), 0, 0, 0, 9, 1), false, answer, 2)
	check([]byte{0xFF, 0xFF, 0xFF, 0xFF}, false, nil, 2)
	big := make([]byte, maxFrame)
	check(append(frame(big), frame(one)...), false, append(frame([]byte{2}), answer...), 0)
	r.Milliseconds = time.Since(began).Milliseconds()
	return r
}

func prefix(in []byte, n int) []byte {
	var out bytes.Buffer
	serve(bytes.NewReader(in[:min(len(in), n)]), &out)
	return out.Bytes()
}
func exitFor(in []byte, n int) int {
	return serve(bytes.NewReader(in[:min(len(in), n)]), io.Discard)
}

// score runs all suites. The seeds are kept away from the builders.
func score(program string, n int, seed uint64, show int) bool {
	program, err := filepath.Abs(program)
	if err != nil {
		return false
	}
	raw, err := os.ReadFile(program)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return false
	}
	made := func(seed uint64, n int) func(func([]byte) bool) {
		return func(yield func([]byte) bool) {
			g := newGenerator(seed)
			for range n {
				if !yield(g.body()) {
					return
				}
			}
		}
	}
	noise := func(yield func([]byte) bool) {
		r := rand.New(rand.NewPCG(seed, 5))
		g := newGenerator(seed + 1_000_003)
		for range n / 4 {
			b := g.body()
			for range 1 + r.IntN(4) {
				at := r.IntN(len(b))
				switch r.IntN(3) {
				case 0:
					b[at] ^= 1 << r.IntN(8)
				case 1:
					b = append(b[:at:at], b[at+1:]...)
				default:
					b = append(b[:at:at], append([]byte{byte(r.Uint32())}, b[at:]...)...)
				}
				if len(b) == 0 {
					b = []byte{1}
				}
			}
			if !yield(b) {
				return
			}
		}
	}
	if os.Getenv("ONLY") == "positions" {
		r := compare(program, "positions", positions, show)
		json.NewEncoder(os.Stdout).Encode(r)
		return r.Checks > 0 && r.Wrong+r.Crashes+r.Timeouts+r.NoFrame == 0
	}
	results := []result{
		compare(program, "made", made(seed, n), show),
		compare(program, "made, second seed", made(seed+77_777_777, n), show),
		compare(program, "changed bytes", noise, show),
		compare(program, "edges", edges, show),
		compare(program, "positions", positions, show),
		frames(program),
	}
	good := true
	for _, r := range results {
		good = good && r.Checks > 0 && r.Wrong+r.Crashes+r.Timeouts+r.NoFrame == 0
	}
	out := json.NewEncoder(os.Stdout)
	out.SetIndent("", " ")
	out.Encode(map[string]any{"program_sha256": fmt.Sprintf("%x", sha256.Sum256(raw)), "size": len(raw), "seed": seed, "suites": results, "pass": good})
	return good
}
