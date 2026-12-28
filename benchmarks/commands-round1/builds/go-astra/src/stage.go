package main

import "strings"

const (
	understood byte = iota
	unknownVerb
	verbDirectory
	unknownSubcommand
	missingSubcommand
	unknownOption
	unexpectedValue
	missingValue
	valueForm
	optionLikeValue
	repeatedOption
	dashDashRefused
	optionAfterOperand
	badArgument
	tooFewOperands
	tooManyOperands
	candidateLimit
	forbiddenEffect
	selectorMissing
	sendsAfterPipe
	followsLinks
	noTarget
)

const noWord = 0xffff

type candidate struct {
	word, offset int
	flags        byte
}

type entry struct {
	class, code, detail byte
	word                int
	paths               []candidate
}

func stop(code byte, i int) entry {
	class := byte(4)
	if code >= forbiddenEffect {
		class = 3
	}
	return entry{class: class, code: code, word: i}
}

// One slot per input word keeps option values and deferred operands in order.
type argument struct {
	spec   *arg
	offset int
}

type reading struct {
	words                          []string
	args                           []argument
	used                           map[*option]bool
	nodeFlags, optionFlags, effect byte
	forbiddenAt                    int
}

func (r *reading) observe(effect byte, i int) {
	if effect > r.effect {
		r.effect = effect
		if effect == 3 {
			r.forbiddenAt = i
		}
	}
}

func optionLike(s string) bool { return len(s) >= 2 && s[0] == '-' }

func (t table) classify(words []string, pos int) entry {
	key := words[0]
	if j := strings.LastIndexByte(key, '/'); j >= 0 {
		if !t.prefixes[key[:j+1]] {
			return stop(verbDirectory, 0)
		}
		key = key[j+1:]
	}
	n := t.nodes[key]
	if n == nil {
		return stop(unknownVerb, 0)
	}

	r := reading{words: words, args: make([]argument, len(words)), used: make(map[*option]bool), nodeFlags: n.flags}
	r.observe(n.effect, 0)
	var ops []int
	ended := false
	for i := 1; i < len(words); i++ {
		w := words[i]
		if !ended && optionLike(w) {
			if len(ops) > 0 && n.flags&interleave == 0 {
				return stop(optionAfterOperand, i)
			}
			if w == "--" {
				if n.kind == group || n.flags&dashDash == 0 {
					return stop(dashDashRefused, i)
				}
				ended = true
			} else {
				last, err := r.readOption(n, i)
				if err.code != understood {
					return err
				}
				i = last
			}
		} else if n.kind == group {
			if strings.Contains(w, "/") {
				return stop(unknownSubcommand, i)
			}
			key += "/" + w
			n = t.nodes[key]
			if n == nil {
				return stop(unknownSubcommand, i)
			}
			r.observe(n.effect, i)
			r.nodeFlags |= n.flags
		} else {
			ops = append(ops, i)
		}
	}
	if n.kind == group {
		return stop(missingSubcommand, noWord)
	}

	shift := 0
	if r.optionFlags&fillsFirst != 0 {
		shift = 1
	}
	if len(ops)+shift < n.min {
		return stop(tooFewOperands, noWord)
	}
	if len(ops)+shift > n.max {
		return stop(tooManyOperands, ops[n.max-shift])
	}
	for j, i := range ops {
		a := &n.slots[min(j+shift, len(n.slots)-1)]
		if !a.fits(words[i], n) {
			return stop(badArgument, i)
		}
		r.args[i] = argument{a, 0}
	}
	return r.check(n, pos)
}

// Return the last word consumed. Only NONE can continue a cluster.
func (r *reading) readOption(n *node, i int) (int, entry) {
	w := r.words[i]
	long := w[1] == '-' || n.flags&wordStyle != 0
	for j := 1; j < len(w); j++ {
		name := "-" + w[j:j+1]
		offset := j + 1
		hasValue := offset < len(w)
		if long {
			name, _, hasValue = strings.Cut(w, "=")
			offset = len(name) + 1
		}
		o := n.byName[name]
		if o == nil {
			e := stop(unknownOption, i)
			if !long {
				e.detail = w[j]
			}
			return i, e
		}
		if r.used[o] && o.flags&repeatable == 0 {
			return i, stop(repeatedOption, i)
		}
		r.used[o] = true
		r.observe(o.effect, i)
		r.optionFlags |= o.flags

		if o.mode == none {
			if !long {
				continue
			}
			if hasValue {
				return i, stop(unexpectedValue, i)
			}
			return i, entry{}
		}
		if hasValue {
			if o.mode == separate || (!long && w[offset] == '=') {
				return i, stop(valueForm, i)
			}
		} else {
			if o.mode == optional {
				return i, entry{}
			}
			if o.mode == attached || i+1 == len(r.words) {
				return i, stop(missingValue, i)
			}
			i++
			offset = 0
			if optionLike(r.words[i]) {
				return i, stop(optionLikeValue, i)
			}
		}
		if !o.arg.fits(r.words[i][offset:], n) {
			return i, stop(badArgument, i)
		}
		r.args[i] = argument{&o.arg, offset}
		return i, entry{}
	}
	return i, entry{}
}

func (r *reading) check(leaf *node, pos int) entry {
	nf, of := r.nodeFlags, r.optionFlags
	walks := nf&recurses != 0 || of&optRecurses != 0
	target := false
	var paths []candidate
	for i, val := range r.args {
		a, b := val.spec, val.offset
		if a == nil {
			continue
		}
		v := r.words[i][b:]
		if a.kind == path && v != "-" {
			target = target || a.flags != 0
			p := candidate{word: i, offset: b}
			if walks {
				p.flags = a.flags
			}
			paths = append(paths, p)
		}
		for j := 0; j+1 < len(v); j++ {
			if strings.IndexByte(a.seps, v[j]) >= 0 {
				paths = append(paths, candidate{i, b + j + 1, 0})
				if len(paths) > 64 {
					return stop(candidateLimit, noWord)
				}
			}
		}
		if len(paths) > 64 {
			return stop(candidateLimit, noWord)
		}
	}
	if r.effect == 3 {
		return stop(forbiddenEffect, r.forbiddenAt)
	}
	if nf&needsSelector != 0 && of&selector == 0 {
		return stop(selectorMissing, noWord)
	}
	if pos > 0 && (nf&sends != 0 || of&optSends != 0) {
		return stop(sendsAfterPipe, noWord)
	}
	if walks && !(!target && leaf.flags&pipeStdin != 0 && pos > 0) {
		if of&follows != 0 {
			return stop(followsLinks, noWord)
		}
		if !target {
			return stop(noTarget, noWord)
		}
	}
	return entry{class: r.effect, word: noWord, paths: paths}
}
