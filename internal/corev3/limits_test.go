package corev3

import (
	"fmt"
	"strings"
	"testing"
)

func many(n int) []string {
	a := make([]string, n)
	for i := range a {
		a[i] = "x"
	}
	return a
}
func TestLimits(t *testing.T) {
	for name, set := range map[string]func(*Request, int){
		"dirs": func(q *Request, k int) {
			q.Table.VerbDirs = make([]string, 8+k)
			for i := range q.Table.VerbDirs {
				q.Table.VerbDirs[i] = "/" + strings.Repeat("x", 255)
			}
		},
		"dir bytes": func(q *Request, k int) { q.Table.VerbDirs = []string{"/" + strings.Repeat("x", 255+k)} },
		"nodes": func(q *Request, k int) {
			for i := 0; i < 1024+k; i++ {
				q.Table.Nodes = append(q.Table.Nodes, leaf(fmt.Sprint(i)))
			}
		},
		"path count": func(q *Request, k int) { q.Table.Nodes = []Node{{Path: many(4 + k)}} },
		"path bytes": func(q *Request, k int) { q.Table.Nodes = []Node{leaf(strings.Repeat("x", 64+k))} },
		"option bytes": func(q *Request, k int) {
			q.Table.Nodes = []Node{{Path: many(1), Options: []Option{{Name: "--" + strings.Repeat("x", 62+k)}}}}
		},
		"option count": func(q *Request, k int) { options(q, 257-1+k, 1) },
		"option total": func(q *Request, k int) {
			options(q, 256, 32)
			if k == 1 {
				options(q, 1, 1)
			}
		},
		"slots": func(q *Request, k int) {
			n := leaf("x")
			n.Max = 512
			for i := 0; i < 4+k; i++ {
				n.Slots = append(n.Slots, Arg{Kind: Text})
			}
			q.Table.Nodes = []Node{n}
		},
		"parts": func(q *Request, k int) {
			a := Arg{Kind: Pattern}
			for i := 0; i < 8+k; i++ {
				a.Parts = append(a.Parts, Part{Class: Lower})
			}
			q.Table.Nodes = []Node{leaf("x", a)}
		},
		"chars": func(q *Request, k int) {
			q.Table.Nodes = []Node{leaf("x", Arg{Kind: Pattern, Parts: []Part{{Chars: strings.Repeat("a", 32+k)}}})}
		},
		"words": func(q *Request, k int) { q.Table.Nodes = []Node{leaf("x", Arg{Kind: Word, Words: many(128 + k)})} },
		"word length": func(q *Request, k int) {
			q.Table.Nodes = []Node{leaf("x", Arg{Kind: Word, Words: []string{strings.Repeat("a", 64+k)}})}
		},
		"total words": func(q *Request, k int) {
			for i := 0; i < 128; i++ {
				q.Table.Nodes = append(q.Table.Nodes, leaf(fmt.Sprint(i), Arg{Kind: Word, Words: many(128)}))
			}
			q.Table.Nodes = append(q.Table.Nodes, leaf("last", Arg{Kind: Word, Words: many(k)}))
		},
		"glob":        func(q *Request, k int) { q.Policy.Protected = many(1024 + k) },
		"glob length": func(q *Request, k int) { q.Policy.Protected = []string{strings.Repeat("x", 256+k)} },
		"globs": func(q *Request, k int) {
			q.Policy.Protected = many(1024)
			q.Policy.Deny = many(1024)
			q.Policy.Walk = many(k)
			q.Policy.Safe = many(32)
		},
		"safe":        func(q *Request, k int) { q.Policy.Safe = many(32 + k) },
		"safe length": func(q *Request, k int) { q.Policy.Safe = []string{strings.Repeat("x", 256+k)} },
		"writes": func(q *Request, k int) {
			q.Server.Only = true
			for i := 0; i < 256+k; i++ {
				q.Server.Writes = append(q.Server.Writes, many(4))
			}
		},
		"write count": func(q *Request, k int) { q.Server.Only = true; q.Server.Writes = [][]string{many(4 + k)} },
		"write length": func(q *Request, k int) {
			q.Server.Only = true
			q.Server.Writes = [][]string{{strings.Repeat("w", 256+k)}}
		},
		"tickets": func(q *Request, k int) {
			for i := 0; i < 64+k; i++ {
				q.Tickets = append(q.Tickets, Ticket{Kind: 1})
			}
		},
		"context":          func(q *Request, k int) { q.Context = strings.Repeat("x", 1024+k) },
		"content":          func(q *Request, k int) { q.Op = Upload; q.Content = strings.Repeat("x", 1024+k) },
		"directory":        func(q *Request, k int) { q.Directory = "/" + strings.Repeat("x", 1023+k) },
		"command":          func(q *Request, k int) { q.Command = strings.Repeat("x", 8192+k) },
		"path":             func(q *Request, k int) { q.Op = File; q.Path = strings.Repeat("x", 4096+k) },
		"file":             func(q *Request, k int) { q.Op = Parent; q.File = strings.Repeat("x", 4096+k) },
		"parent":           func(q *Request, k int) { q.Op = Parent; q.Parent = strings.Repeat("x", 4096+k) },
		"ticket text":      func(q *Request, k int) { q.Tickets = []Ticket{{Kind: 1, Text: strings.Repeat("x", 8192+k)}} },
		"ticket directory": func(q *Request, k int) { q.Tickets = []Ticket{{Kind: 1, Directory: strings.Repeat("x", 1024+k)}} },
		"ticket context":   func(q *Request, k int) { q.Tickets = []Ticket{{Kind: 1, Context: strings.Repeat("x", 1024+k)}} },
	} {
		t.Run(name, func(t *testing.T) {
			for k, want := range []byte{OK, LimitExceeded} {
				q := Request{Op: Decide}
				set(&q, k)
				status(t, q, want)
			}
		})
	}
	for i := 0; i < 3; i++ {
		for k, want := range []byte{OK, LimitExceeded} {
			q := Request{Op: Decide}
			a := []*[]string{&q.Server.Words, &q.Server.Units, &q.Server.Roots}[i]
			for j := 0; j < 256+k; j++ {
				*a = append(*a, "/x")
			}
			status(t, q, want)
			*a = []string{"/" + strings.Repeat("x", 255+k)}
			status(t, q, want)
		}
	}
}
func options(q *Request, n, rows int) {
	for i := 0; i < rows; i++ {
		node := leaf(fmt.Sprint(len(q.Table.Nodes)))
		for j := 0; j < n; j++ {
			node.Options = append(node.Options, Option{Name: fmt.Sprintf("--%d", j)})
		}
		q.Table.Nodes = append(q.Table.Nodes, node)
	}
}
