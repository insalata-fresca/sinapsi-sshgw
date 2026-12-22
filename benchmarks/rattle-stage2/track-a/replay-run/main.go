// Command replay-run drives one filter over a file of length-prefixed request frames.
//
//	replay-run verify FILTER FRAMES OUT         one lockstep pass, restarting the filter after any
//	                                            failure; writes OUT.resp and OUT.json
//	replay-run bench  FILTER FRAMES OUT PASSES  one warm-up pass, PASSES lockstep passes timed per
//	                                            frame, then three streaming passes; writes OUT.json
//
// OUT.resp holds every response in the same framing. A frame without a response is recorded as
// the length 0xFFFFFFFF. Two builds agree exactly when their OUT.resp files are equal.
//
// Peak resident memory is read from /proc, so it is reported on Linux only.
package main

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"syscall"
	"time"
)

const (
	maxFrame    = 65536
	frameWait   = 20 * time.Second
	streamPass  = 3
	noResponse  = 0xFFFFFFFF
	usageString = "usage: replay-run verify FILTER FRAMES OUT\n       replay-run bench FILTER FRAMES OUT PASSES"
)

type proc struct {
	cmd *exec.Cmd
	in  io.WriteCloser
	out *bufio.Reader
	err bytes.Buffer
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "replay-run:", err)
		os.Exit(1)
	}
}

func start(path string) *proc {
	p := &proc{cmd: exec.Command(path)}
	in, err := p.cmd.StdinPipe()
	must(err)
	out, err := p.cmd.StdoutPipe()
	must(err)
	p.in, p.out = in, bufio.NewReaderSize(out, 1<<17)
	p.cmd.Stderr = &p.err
	must(p.cmd.Start())
	return p
}

func (p *proc) read() ([]byte, error) {
	var h [4]byte
	if _, err := io.ReadFull(p.out, h[:]); err != nil {
		return nil, err
	}
	n := binary.BigEndian.Uint32(h[:])
	if n > maxFrame {
		p.cmd.Process.Kill()
		return nil, fmt.Errorf("response length %d is above the cap", n)
	}
	b := make([]byte, n)
	_, err := io.ReadFull(p.out, b)
	return b, err
}

func (p *proc) ask(f []byte) ([]byte, error) {
	if _, err := p.in.Write(f); err != nil {
		return nil, err
	}
	t := time.AfterFunc(frameWait, func() { p.cmd.Process.Kill() })
	defer t.Stop()
	return p.read()
}

// peak reads the filter's own high-water mark. ru_maxrss would inherit the
// resident size of this runner at fork.
func (p *proc) peak() int64 {
	b, _ := os.ReadFile(fmt.Sprintf("/proc/%d/status", p.cmd.Process.Pid))
	_, rest, ok := bytes.Cut(b, []byte("VmHWM:"))
	if !ok {
		return 0
	}
	n, _ := strconv.ParseInt(string(bytes.Fields(rest)[0]), 10, 64)
	return n
}

func (p *proc) finish() (int, string, int64) {
	rss := p.peak()
	p.in.Close()
	rest, _ := io.ReadAll(p.out)
	p.cmd.Wait()
	ws := p.cmd.ProcessState.Sys().(syscall.WaitStatus)
	code, sig := ws.ExitStatus(), ""
	if ws.Signaled() {
		sig = ws.Signal().String()
	}
	if len(rest) > 0 {
		sig += fmt.Sprintf(" trailing=%d", len(rest))
	}
	return code, sig, rss
}

type failure struct {
	Frame  int
	Exit   int
	Signal string
	Stderr int
}

type result struct {
	Frames, Responses, StderrBytes int
	Failures                       []failure
	FinalExit                      int
	FinalSignal                    string
	MaxRSSKiB                      int64
	P50us, P95us, P99us, Maxus     float64
	Meanus                         float64
	Samples                        int
	StreamFPS                      []float64
	KindUs                         map[string][4]float64
}

func pct(v []int64, q float64) float64 { return float64(v[int(q*float64(len(v)-1))]) / 1000 }

// load splits the file into frames, each with its length prefix.
func load(path string) ([][]byte, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var fr [][]byte
	for i := 0; i < len(raw); {
		if len(raw)-i < 4 {
			return nil, errors.New("truncated frame header")
		}
		n := int(binary.BigEndian.Uint32(raw[i:]))
		if n == 0 || n > maxFrame || len(raw)-i-4 < n {
			return nil, fmt.Errorf("bad frame length %d at byte %d", n, i)
		}
		fr = append(fr, raw[i:i+4+n])
		i += 4 + n
	}
	if len(fr) == 0 {
		return nil, errors.New("no frames")
	}
	return fr, nil
}

func verify(path string, fr [][]byte, out string, r *result) *proc {
	o, err := os.Create(out + ".resp")
	must(err)
	w := bufio.NewWriter(o)
	p := start(path)
	for i, f := range fr {
		b, err := p.ask(f)
		var h [4]byte
		if err != nil {
			c, s, m := p.finish()
			r.Failures = append(r.Failures, failure{i, c, s, p.err.Len()})
			r.StderrBytes += p.err.Len()
			r.MaxRSSKiB = max(r.MaxRSSKiB, m)
			binary.BigEndian.PutUint32(h[:], noResponse)
			w.Write(h[:])
			p = start(path)
			continue
		}
		r.Responses++
		binary.BigEndian.PutUint32(h[:], uint32(len(b)))
		w.Write(h[:])
		w.Write(b)
	}
	must(w.Flush())
	must(o.Close())
	return p
}

func bench(path string, fr [][]byte, passes int, r *result) *proc {
	p := start(path)
	for _, f := range fr { // warm-up
		_, err := p.ask(f)
		must(err)
	}
	var all []int64
	kind := map[byte][]int64{}
	var sum int64
	for k := 0; k < passes; k++ {
		for _, f := range fr {
			t := time.Now()
			_, err := p.ask(f)
			d := time.Since(t).Nanoseconds()
			must(err)
			all = append(all, d)
			kind[f[4]] = append(kind[f[4]], d)
			sum += d
			r.Responses++
		}
	}
	for k := 0; k < streamPass; k++ {
		t := time.Now()
		go func() {
			w := bufio.NewWriterSize(p.in, 1<<16)
			for _, f := range fr {
				w.Write(f)
			}
			w.Flush()
		}()
		for range fr {
			_, err := p.read()
			must(err)
		}
		r.StreamFPS = append(r.StreamFPS, float64(len(fr))/time.Since(t).Seconds())
	}
	sort.Slice(all, func(i, j int) bool { return all[i] < all[j] })
	r.Samples = len(all)
	r.Meanus = float64(sum) / float64(len(all)) / 1000
	r.P50us, r.P95us, r.P99us, r.Maxus = pct(all, .5), pct(all, .95), pct(all, .99), pct(all, 1)
	r.KindUs = map[string][4]float64{}
	for k, v := range kind {
		sort.Slice(v, func(i, j int) bool { return v[i] < v[j] })
		r.KindUs[fmt.Sprintf("0x%02x", k)] = [4]float64{pct(v, .5), pct(v, .95), pct(v, .99), pct(v, 1)}
	}
	return p
}

func main() {
	a := os.Args[1:]
	passes := 0
	switch {
	case len(a) == 4 && a[0] == "verify":
	case len(a) == 5 && a[0] == "bench":
		passes, _ = strconv.Atoi(a[4])
		if passes > 0 {
			break
		}
		fallthrough
	default:
		fmt.Fprintln(os.Stderr, usageString)
		os.Exit(2)
	}
	fr, err := load(a[2])
	must(err)

	r := result{Frames: len(fr)}
	var p *proc
	if a[0] == "verify" {
		p = verify(a[1], fr, a[3], &r)
	} else {
		p = bench(a[1], fr, passes, &r)
	}
	var m int64
	r.FinalExit, r.FinalSignal, m = p.finish()
	r.StderrBytes += p.err.Len()
	r.MaxRSSKiB = max(r.MaxRSSKiB, m)
	j, err := json.Marshal(r)
	must(err)
	must(os.WriteFile(a[3]+".json", append(j, '\n'), 0o600))
	fmt.Printf("%s: %d frames, %d responses, %d failures, exit %d\n", a[0], r.Frames, r.Responses, len(r.Failures), r.FinalExit)
	if len(r.Failures) > 0 || r.FinalExit != 0 || r.FinalSignal != "" {
		os.Exit(1)
	}
}
