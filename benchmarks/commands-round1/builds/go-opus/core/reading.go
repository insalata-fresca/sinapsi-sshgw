package core

import "strings"

// argument is an option value or an operand: the end of a word from offset on.
type argument struct {
	word, offset int
	value        string
	arg          *arg // nil for an operand until section 4.4 gives it a slot
}

// reading is what sections 4.1 to 4.4 understand of a stage. Everything is
// added from left to right, so args is in word order.
type reading struct {
	words       []string
	node        *node            // the last node of the chain
	used        map[*option]bool // the used options of all nodes of the chain
	args        []argument
	operands    int   // how many of args are operands
	nodeFlags   uint8 // all flags of the chain
	optionFlags uint8 // all flags of the used options
	effect      class // the highest effect of the chain and the used options
	forbiddenAt int   // the first word with effect 3, if effect is 3
}

// read gives the reading of a stage, or the entry of the first problem.
func read(t *table, words []string) (*reading, *entry) {
	first, stop := verb(t, words[0])
	if stop != nil {
		return nil, stop
	}
	r := &reading{words: words, used: map[*option]bool{}}
	r.enter(first, 0)
	if stop := r.walk(t); stop != nil {
		return nil, stop
	}
	if stop := r.fillSlots(); stop != nil {
		return nil, stop
	}
	return r, nil
}

// verb finds the first node (section 4.1).
func verb(t *table, w string) (*node, *entry) {
	name := w
	if slash := strings.LastIndexByte(w, '/'); slash >= 0 {
		name = w[slash+1:]
		if !t.allowsDir(w[:slash]) {
			return nil, unknown(codeVerbDirectory, 0)
		}
	}
	if n := t.find([]string{name}); n != nil {
		return n, nil
	}
	return nil, unknown(codeUnknownVerb, 0)
}

// allowsDir says whether a verb may follow dir ++ "/". The directory "/" is the
// empty dir here, and "/" ++ "/" is no spelling of it.
func (t *table) allowsDir(dir string) bool {
	for _, d := range t.verbDirs {
		if d == "/" && dir == "" || d != "/" && d == dir {
			return true
		}
	}
	return false
}

// enter appends a node to the chain.
func (r *reading) enter(n *node, word int) {
	r.node = n
	r.nodeFlags |= n.flags
	r.addEffect(n.effect, word)
}

func (r *reading) addEffect(effect class, word int) {
	if effect == classForbidden && r.effect != classForbidden {
		r.forbiddenAt = word
	}
	r.effect = max(r.effect, effect)
}

// walk reads the words after the verb (section 4.2).
func (r *reading) walk(t *table) *entry {
	ended := false
	for i := 1; i < len(r.words); {
		w := r.words[i]
		dashed := !ended && len(w) >= 2 && w[0] == '-'
		if dashed && r.operands > 0 && !r.node.has(nodeInterleave) {
			return unknown(codeOptionAfterOperand, i)
		}
		switch {
		case dashed && w == "--":
			if r.node.kind == kindGroup || !r.node.has(nodeDashDash) {
				return unknown(codeDashDashRefused, i)
			}
			ended = true
			i++
		case dashed:
			next, stop := r.options(i)
			if stop != nil {
				return stop
			}
			i = next
		case r.node.kind == kindGroup:
			path := append(r.node.path[:len(r.node.path):len(r.node.path)], w)
			sub := t.find(path)
			if sub == nil {
				return unknown(codeUnknownSubcommand, i)
			}
			r.enter(sub, i)
			i++
		default:
			r.args = append(r.args, argument{word: i, value: w})
			r.operands++
			i++
		}
	}
	if r.node.kind == kindGroup {
		return unknown(codeMissingSubcommand, noWord)
	}
	return nil
}

// options reads the option word i and gives the index of the next word to read
// (section 4.3).
func (r *reading) options(i int) (next int, stop *entry) {
	if strings.HasPrefix(r.words[i], "--") || r.node.has(nodeWordStyle) {
		return r.longOption(i)
	}
	return r.cluster(i)
}

func (r *reading) longOption(i int) (next int, stop *entry) {
	name, _, attached := strings.Cut(r.words[i], "=")
	o := r.node.find(name)
	if o == nil {
		return 0, unknown(codeUnknownOption, i)
	}
	if stop := r.use(o, i); stop != nil {
		return 0, stop
	}
	switch {
	case !attached:
		return r.valueAfter(o, i)
	case o.mode == modeNone:
		return 0, unknown(codeUnexpectedValue, i)
	case o.mode == modeSeparate:
		return 0, unknown(codeValueForm, i)
	}
	return i + 1, r.addValue(o, i, len(name)+1)
}

func (r *reading) cluster(i int) (next int, stop *entry) {
	w := r.words[i]
	for j := 1; j < len(w); j++ {
		o := r.node.find("-" + w[j:j+1])
		if o == nil {
			stop := unknown(codeUnknownOption, i)
			stop.detail = w[j]
			return 0, stop
		}
		if stop := r.use(o, i); stop != nil {
			return 0, stop
		}
		if o.mode == modeNone {
			continue
		}
		rest := w[j+1:]
		if rest == "" {
			return r.valueAfter(o, i)
		}
		if o.mode == modeSeparate || rest[0] == '=' {
			return 0, unknown(codeValueForm, i)
		}
		return i + 1, r.addValue(o, i, j+1)
	}
	return i + 1, nil
}

// use counts an option as used by word i.
func (r *reading) use(o *option, i int) *entry {
	if r.used[o] && !o.has(optionRepeatable) {
		return unknown(codeRepeatedOption, i)
	}
	r.used[o] = true
	r.optionFlags |= o.flags
	r.addEffect(o.effect, i)
	return nil
}

// valueAfter goes on after an option that ends word i without an attached value.
func (r *reading) valueAfter(o *option, i int) (next int, stop *entry) {
	switch o.mode {
	case modeNone, modeOptional:
		return i + 1, nil
	case modeAttached:
		return 0, unknown(codeMissingValue, i)
	}
	if i+1 == len(r.words) {
		return 0, unknown(codeMissingValue, i)
	}
	if v := r.words[i+1]; len(v) >= 2 && v[0] == '-' {
		return 0, unknown(codeOptionLikeValue, i+1)
	}
	return i + 2, r.addValue(o, i+1, 0)
}

// addValue takes the end of a word from offset on as the value of o.
func (r *reading) addValue(o *option, word, offset int) *entry {
	v := r.words[word][offset:]
	if !o.arg.fits(v, r.node) {
		return unknown(codeBadArgument, word)
	}
	r.args = append(r.args, argument{word: word, offset: offset, value: v, arg: &o.arg})
	return nil
}

// fillSlots counts the operands and checks each against its slot (section 4.4).
func (r *reading) fillSlots() *entry {
	leaf := r.node
	filled := 0
	if r.optionFlags&optionFillsFirst != 0 {
		filled = 1
	}
	if r.operands+filled < leaf.min {
		return unknown(codeTooFewOperands, noWord)
	}
	tooMany := r.operands+filled > leaf.max
	slot := filled
	for i := range r.args {
		a := &r.args[i]
		if a.arg != nil {
			continue
		}
		if tooMany {
			if slot == leaf.max {
				return unknown(codeTooManyOperands, a.word)
			}
		} else {
			a.arg = &leaf.slots[min(slot, len(leaf.slots)-1)]
			if !a.arg.fits(a.value, leaf) {
				return unknown(codeBadArgument, a.word)
			}
		}
		slot++
	}
	return nil
}
