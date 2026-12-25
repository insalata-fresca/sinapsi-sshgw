//go:build linux

package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"math/rand"
	"regexp"
	"slices"
	"time"

	p "github.com/insalata-fresca/sinapsi-sshgw/internal/protocol"
	"github.com/insalata-fresca/sinapsi-sshgw/rules"
)

type question struct {
	suite, source string
	q, want       []byte
}

type reservoir struct {
	seen  int
	items []question
}

type selection struct {
	rng      *rand.Rand
	reasons  map[string]bool
	required []question
	samples  map[string]*reservoir
	order    []string
}

func newSelection(seed int64) *selection {
	return &selection{rng: rand.New(rand.NewSource(seed)), reasons: map[string]bool{}, samples: map[string]*reservoir{}}
}

var quoted = regexp.MustCompile("'[^']*'")

// Use answer categories and diagnostic templates, never the diagnostic
// itself in a report. Different paths in the same template count once.
func (s *selection) keep(x question, kind string) {
	reason := func(k string) {
		if !s.reasons[k] {
			s.required = append(s.required, x)
			s.reasons[k] = true
		}
	}
	reason(kind)
	if x.want[0] == 0 {
		switch p.Op(x.q[0]) {
		case p.OpWords:
			reason(fmt.Sprint(x.want[1:3]))
		case p.OpVerdict:
			reason(fmt.Sprint(x.want[1:6]))
		case p.OpCommands:
			q, _ := p.DecodeCommandsQuestion(x.q[1:])
			a, _ := p.DecodeCommands(x.want, len(q.Stages))
			if a.DirectorySecret {
				reason("directory " + quoted.ReplaceAllString(a.DirectoryReason, "_"))
			}
			if a.RawSecret {
				reason("raw")
			}
			for _, st := range a.Stages {
				reason(fmt.Sprintf("%d %s", st.Class, quoted.ReplaceAllString(st.Reason, "_")))
			}
		case p.OpWrites:
			a, _ := p.DecodeWrites(x.want)
			reason(a.Refusal)
			if len(a.Paths) > 0 {
				reason(fmt.Sprint(a.Paths[0].AllowDirectory))
			}
		}
	}
	// A separate reservoir for each suite prevents legacy data from
	// crowding out positions, limits and long near misses.
	limit := 12
	switch x.suite {
	case "limits", "text":
		limit = 128
	case "positions":
		limit = 96
	case "made":
		limit = 200
	case "examples", "interactions", "rules":
		limit = 32
	}
	r := s.samples[x.suite]
	if r == nil {
		r = &reservoir{}
		s.samples[x.suite] = r
		s.order = append(s.order, x.suite)
	}
	r.seen++
	if len(r.items) < limit {
		r.items = append(r.items, x)
	} else if i := s.rng.Intn(r.seen); i < limit {
		r.items[i] = x
	}
}

func (s *selection) cases(op p.Op) []question {
	var out []question
	seen := map[[32]byte]bool{}
	add := func(x question) {
		k := sha256.Sum256(x.q)
		if !seen[k] {
			seen[k] = true
			out = append(out, x)
		}
	}
	for _, x := range s.required {
		add(x)
	}
	for _, suite := range s.order {
		for _, x := range s.samples[suite].items {
			add(x)
		}
	}
	// Reduced -made runs still get a minimum number of distinct starts.
	for i := 0; len(out) < 200; i++ {
		q := made(s.rng, op, i)
		add(question{"minimum", "Go", q, reference(q)})
	}
	return out
}

func challenge() []byte {
	d := rules.Digest
	d[0] ^= 1
	if d == [32]byte{} {
		d[1] = 1
	}
	return p.HelloRequest(d)
}

func (e *exam) fresh() {
	h := challenge()
	for _, op := range e.ops {
		cases := e.plan[op].cases(op)
		for batch := range slices.Chunk(cases, 4) {
			e.group(len(batch), func(cs []*process) {
				for i, c := range cs {
					x := batch[i]
					e.mark("fresh", h)
					e.count("handshake", "hello")
					got, err := c.request(h, false, false)
					if err != nil {
						transport(err)
					}
					if !bytes.Equal(got, e.hello) {
						fail("changed hello")
					}
					e.mark("fresh", x.q)
					e.count(x.source, outcome(op, x.want))
					e.Fresh[op.String()]++
					e.FreshSuites[x.suite]++
					got, err = c.request(x.q, false, true)
					if err != nil {
						transport(err)
					}
					if !matches(x.q, got, x.want) {
						fail("wrong answer")
					}
					if !c.finish(nil, 0, false) {
						fail("unexpected output or wrong exit")
					}
				}
			})
		}
	}
}

// Reap adopted descendants only after all direct children have been
// waited for. No unrelated child shares this supervisor.
func (e *exam) group(n int, fn func([]*process)) {
	var cs []*process
	defer func() {
		ok := true
		for _, c := range cs {
			if !c.terminate() {
				ok = false
			}
		}
		if !ok || !reap() {
			fail("process cleanup failed")
		}
	}()
	for range n {
		if time.Now().After(e.until) {
			fail("too slow: run deadline")
		}
		c, err := e.x.start(e.until)
		if err != nil {
			fail("could not start native executable")
		}
		cs = append(cs, c)
	}
	fn(cs)
}
