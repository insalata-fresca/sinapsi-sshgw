package core

// decoder reads the payload of a request from left to right. The first problem
// sets malformed; from then on every read gives a zero value and every list ends.
type decoder struct {
	rest      string
	malformed bool
}

// decode reads a whole payload (section 7.2). ok is false if it is MALFORMED.
func decode(payload string) (t *table, stages [][]string, ok bool) {
	d := &decoder{rest: payload}
	t = &table{
		verbDirs: list(d, (*decoder).bytes),
		nodes:    list(d, (*decoder).node),
	}
	stages = list(d, (*decoder).words)
	return t, stages, !d.malformed && d.rest == ""
}

func (d *decoder) take(n int) string {
	if d.malformed || n > len(d.rest) {
		d.malformed = true
		return ""
	}
	taken := d.rest[:n]
	d.rest = d.rest[n:]
	return taken
}

func (d *decoder) u8() uint8 {
	b := d.take(1)
	if b == "" {
		return 0
	}
	return b[0]
}

func (d *decoder) u16() int {
	high, low := d.u8(), d.u8()
	return int(high)<<8 | int(low)
}

// within reads a byte that must lie in low..high.
func (d *decoder) within(low, high uint8) uint8 {
	b := d.u8()
	if b < low || b > high {
		d.malformed = true
	}
	return b
}

func (d *decoder) bytes() string { return d.take(d.u16()) }

func list[T any](d *decoder, item func(*decoder) T) []T {
	var items []T
	for n := d.u16(); n > 0 && !d.malformed; n-- {
		items = append(items, item(d))
	}
	return items
}

// words reads the path of a node or a stage: a list that must not be empty.
func (d *decoder) words() []string {
	words := list(d, (*decoder).bytes)
	if len(words) == 0 {
		d.malformed = true
	}
	return words
}

// Go evaluates the calls in a composite literal from left to right, so the
// fields below are read in the order in which they are written.

func (d *decoder) node() node {
	return node{
		path:    d.words(),
		kind:    d.within(kindLeaf, kindGroup),
		effect:  d.within(classRead, classForbidden),
		flags:   d.u8(),
		min:     d.u16(),
		max:     d.u16(),
		slots:   list(d, (*decoder).arg),
		options: list(d, (*decoder).option),
	}
}

func (d *decoder) option() option {
	o := option{
		name:   d.bytes(),
		mode:   d.within(modeNone, modeOptional),
		effect: d.within(classRead, classForbidden),
		flags:  d.within(0, optionFlagsMask),
	}
	if o.mode != modeNone {
		o.arg = d.arg()
	}
	return o
}

func (d *decoder) arg() arg {
	return arg{
		kind:  d.within(argPath, argText),
		flags: d.within(0, argFlagsMask),
		seps:  d.bytes(),
		words: list(d, (*decoder).bytes),
	}
}

// Limits of section 7.4.
const (
	maxVerbDirs      = 8
	maxVerbDirBytes  = 256
	maxNodes         = 512
	maxPathWords     = 4
	maxNodeOptions   = 128
	maxTableOptions  = 4096
	maxNameBytes     = 64
	maxSlots         = 4
	maxSeps          = 4
	maxListStrings   = 64
	maxTableStrings  = 2048
	maxStages        = 16
	maxStageWords    = 512
	maxWordBytes     = 4096
	maxAllWordsBytes = 24576
)

func withinLimits(t *table, stages [][]string) bool {
	if len(t.verbDirs) > maxVerbDirs || !eachAtMost(t.verbDirs, maxVerbDirBytes) || len(t.nodes) > maxNodes {
		return false
	}
	options, strings := 0, 0
	argFits := func(a *arg) bool {
		strings += len(a.words)
		return len(a.seps) <= maxSeps && len(a.words) <= maxListStrings && eachAtMost(a.words, maxNameBytes)
	}
	for i := range t.nodes {
		n := &t.nodes[i]
		options += len(n.options)
		if len(n.path) > maxPathWords || !eachAtMost(n.path, maxNameBytes) ||
			len(n.slots) > maxSlots || len(n.options) > maxNodeOptions {
			return false
		}
		for j := range n.slots {
			if !argFits(&n.slots[j]) {
				return false
			}
		}
		for j := range n.options {
			if len(n.options[j].name) > maxNameBytes || !argFits(&n.options[j].arg) {
				return false
			}
		}
	}
	words, bytes := 0, 0
	for _, stage := range stages {
		if !eachAtMost(stage, maxWordBytes) {
			return false
		}
		words += len(stage)
		for _, w := range stage {
			bytes += len(w)
		}
	}
	return options <= maxTableOptions && strings <= maxTableStrings &&
		len(stages) <= maxStages && words <= maxStageWords && bytes <= maxAllWordsBytes
}

func eachAtMost(words []string, size int) bool {
	for _, w := range words {
		if len(w) > size {
			return false
		}
	}
	return true
}
