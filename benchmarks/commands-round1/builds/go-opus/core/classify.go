package core

import "strings"

// class says what a stage does (section 2). The effects of the table are classes too.
type class = uint8

const (
	classRead         class = 0
	classReversible   class = 1
	classIrreversible class = 2
	classForbidden    class = 3
	classUnknown      class = 4
)

// code is the reason for classForbidden and classUnknown (section 6).
type code = uint8

const (
	codeUnderstood         code = 0x00
	codeUnknownVerb        code = 0x01
	codeVerbDirectory      code = 0x02
	codeUnknownSubcommand  code = 0x03
	codeMissingSubcommand  code = 0x04
	codeUnknownOption      code = 0x05
	codeUnexpectedValue    code = 0x06
	codeMissingValue       code = 0x07
	codeValueForm          code = 0x08
	codeOptionLikeValue    code = 0x09
	codeRepeatedOption     code = 0x0A
	codeDashDashRefused    code = 0x0B
	codeOptionAfterOperand code = 0x0C
	codeBadArgument        code = 0x0D
	codeTooFewOperands     code = 0x0E
	codeTooManyOperands    code = 0x0F
	codeCandidateLimit     code = 0x10
	codeForbiddenEffect    code = 0x11
	codeSelectorMissing    code = 0x12
	codeSendsAfterPipe     code = 0x13
	codeFollowsLinks       code = 0x14
	codeNoTarget           code = 0x15
)

const maxCandidates = 64

func unknown(c code, word int) *entry {
	return &entry{class: classUnknown, code: c, word: word}
}

func forbidden(c code, word int) *entry {
	return &entry{class: classForbidden, code: c, word: word}
}

// classify gives the entry of the stage number pos.
func classify(t *table, words []string, pos int) *entry {
	r, stop := read(t, words)
	if stop != nil {
		return stop
	}
	paths := r.candidates()
	if len(paths) > maxCandidates {
		return unknown(codeCandidateLimit, noWord)
	}
	if stop := r.check(pos > 0); stop != nil {
		return stop
	}
	return &entry{class: r.effect, code: codeUnderstood, word: noWord, paths: paths}
}

func (r *reading) recurses() bool {
	return r.nodeFlags&nodeRecurses != 0 || r.optionFlags&optionRecurses != 0
}

// isTarget says whether a walk starts at this argument.
func (a *argument) isTarget() bool {
	return a.arg.flags&argTarget != 0 && a.value != "-"
}

// candidates lists where the arguments may hold a path (section 4.5).
func (r *reading) candidates() []path {
	var paths []path
	for i := range r.args {
		a := &r.args[i]
		if a.arg.kind == argPath && a.value != "-" {
			p := path{word: a.word, offset: a.offset}
			if r.recurses() && a.isTarget() {
				p.flags = flagRecursive
			}
			paths = append(paths, p)
		}
		for j := 1; j < len(a.value); j++ {
			if strings.IndexByte(a.arg.seps, a.value[j-1]) >= 0 {
				paths = append(paths, path{word: a.word, offset: a.offset + j})
			}
		}
	}
	return paths
}

// check refuses readings that are understood but never allowed (section 5).
func (r *reading) check(afterPipe bool) *entry {
	if r.effect == classForbidden {
		return forbidden(codeForbiddenEffect, r.forbiddenAt)
	}
	if r.nodeFlags&nodeNeedsSelector != 0 && r.optionFlags&optionSelector == 0 {
		return forbidden(codeSelectorMissing, noWord)
	}
	if afterPipe && (r.nodeFlags&nodeSends != 0 || r.optionFlags&optionSends != 0) {
		return forbidden(codeSendsAfterPipe, noWord)
	}
	if !r.recurses() {
		return nil
	}
	hasTarget := false
	for i := range r.args {
		hasTarget = hasTarget || r.args[i].isTarget()
	}
	switch {
	case !hasTarget && afterPipe && r.node.has(nodePipeStdin):
		return nil // it reads the pipe and walks nothing
	case r.optionFlags&optionFollows != 0:
		return forbidden(codeFollowsLinks, noWord)
	case !hasTarget:
		return forbidden(codeNoTarget, noWord)
	}
	return nil
}
