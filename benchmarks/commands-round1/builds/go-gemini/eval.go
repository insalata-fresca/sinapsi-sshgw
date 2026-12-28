package commands

import "strings"

type chainEntry struct {
	node *Node
	word uint16
}

type usedOpt struct {
	opt  *Option
	word uint16
}

type operand struct {
	word uint16
	val  string
}

type boundArg struct {
	word   uint16
	offset uint16
	val    string
	arg    *Arg
}

func unknownResult(code uint8, detail uint8, word uint16) StageResult {
	return StageResult{
		Class:  ClassUnknown,
		Code:   code,
		Detail: detail,
		Word:   word,
	}
}

func forbiddenResult(code uint8, word uint16) StageResult {
	return StageResult{
		Class: ClassForbidden,
		Code:  code,
		Word:  word,
	}
}

func evalStage(t *Table, words []string, pos int) StageResult {
	// 4.1 The verb
	w0 := words[0]
	verbName := w0
	if slash := strings.LastIndexByte(w0, '/'); slash >= 0 {
		verbName = w0[slash+1:]
		if slash == 0 {
			if !t.hasRootVerbDir {
				return unknownResult(CodeVerbDirectory, 0, 0)
			}
		} else {
			if _, ok := t.verbDirSet[w0[:slash]]; !ok {
				return unknownResult(CodeVerbDirectory, 0, 0)
			}
		}
	}

	curKey := nodeKey{n: 1, p: [maxPathWords]string{verbName}}
	node, ok := t.nodeMap[curKey]
	if !ok {
		return unknownResult(CodeUnknownVerb, 0, 0)
	}

	// 4.2 The walk
	var chain [maxPathWords]chainEntry
	chainLen := 1
	chain[0] = chainEntry{node: node, word: 0}

	var usedOnNode [maxNodeOptions]bool
	var usedOpts []usedOpt
	var optArgs []boundArg
	var ops []operand
	ended := false

	n := len(words)
	i := 1
	for i < n {
		w := words[i]
		if !ended && w == "--" {
			if len(ops) > 0 && (node.Flags&NodeInterleave) == 0 {
				return unknownResult(CodeOptionAfterOperand, 0, uint16(i))
			}
			if node.Kind == KindGroup || (node.Flags&NodeDashDash) == 0 {
				return unknownResult(CodeDashDashRefused, 0, uint16(i))
			}
			ended = true
			i++
		} else if !ended && len(w) >= 2 && w[0] == '-' {
			if len(ops) > 0 && (node.Flags&NodeInterleave) == 0 {
				return unknownResult(CodeOptionAfterOperand, 0, uint16(i))
			}
			nextI, fail := parseOption(node, words, i, &usedOnNode, &usedOpts, &optArgs)
			if fail != nil {
				return *fail
			}
			i = nextI
		} else if node.Kind == KindGroup {
			if curKey.n >= maxPathWords {
				return unknownResult(CodeUnknownSubcommand, 0, uint16(i))
			}
			nextKey := curKey
			nextKey.p[nextKey.n] = w
			nextKey.n++
			nextNode, exists := t.nodeMap[nextKey]
			if !exists {
				return unknownResult(CodeUnknownSubcommand, 0, uint16(i))
			}
			node = nextNode
			curKey = nextKey
			chain[chainLen] = chainEntry{node: node, word: uint16(i)}
			chainLen++
			usedOnNode = [maxNodeOptions]bool{}
			i++
		} else {
			ops = append(ops, operand{word: uint16(i), val: w})
			i++
		}
	}

	if node.Kind == KindGroup {
		return unknownResult(CodeMissingSubcommand, 0, WordNone)
	}

	// 4.4 Operands
	leaf := node
	k := len(ops)
	s := 0
	for _, uo := range usedOpts {
		if (uo.opt.Flags & OptFillsFirst) != 0 {
			s = 1
			break
		}
	}
	if k+s < int(leaf.Min) {
		return unknownResult(CodeTooFewOperands, 0, WordNone)
	}
	if k+s > int(leaf.Max) {
		return unknownResult(CodeTooManyOperands, 0, ops[int(leaf.Max)-s].word)
	}

	var opArgs []boundArg
	if k > 0 {
		opArgs = make([]boundArg, k)
		lastSlot := len(leaf.Slots) - 1
		for x, op := range ops {
			slotIdx := x + s
			if slotIdx > lastSlot {
				slotIdx = lastSlot
			}
			slot := &leaf.Slots[slotIdx]
			if !matchArg(op.val, slot, leaf) {
				return unknownResult(CodeBadArgument, 0, op.word)
			}
			opArgs[x] = boundArg{word: op.word, offset: 0, val: op.val, arg: slot}
		}
	}

	// Merge option arguments and operand arguments in ascending word order.
	args := mergeArgs(optArgs, opArgs)

	// 4.5 Path candidates
	var candidates []PathEntry
	var targetFirstIdx []int
	hasTarget := false
	for _, ba := range args {
		isTarget := (ba.arg.Flags&ArgTarget) != 0 && ba.val != "-"
		if isTarget {
			hasTarget = true
		}
		if ba.arg.Kind == ArgPath && ba.val != "-" {
			if len(candidates) >= maxCandidates {
				return unknownResult(CodeCandidateLimit, 0, WordNone)
			}
			if isTarget {
				targetFirstIdx = append(targetFirstIdx, len(candidates))
			}
			candidates = append(candidates, PathEntry{
				Word:   ba.word,
				Offset: ba.offset,
			})
		}
		if len(ba.arg.Seps) > 0 && len(ba.val) > 1 {
			seps := ba.arg.Seps
			for j := 0; j < len(ba.val)-1; j++ {
				if strings.IndexByte(seps, ba.val[j]) >= 0 {
					if len(candidates) >= maxCandidates {
						return unknownResult(CodeCandidateLimit, 0, WordNone)
					}
					candidates = append(candidates, PathEntry{
						Word:   ba.word,
						Offset: ba.offset + uint16(j+1),
					})
				}
			}
		}
	}

	// 5. Checks on a reading
	// 1. Effect
	hasForbidden := false
	minForbiddenWord := WordNone
	maxEffect := uint8(0)
	needsSelector := false
	sends := false
	recurses := false

	for idx := 0; idx < chainLen; idx++ {
		ce := chain[idx]
		if ce.node.Effect == ClassForbidden {
			if !hasForbidden || ce.word < minForbiddenWord {
				hasForbidden = true
				minForbiddenWord = ce.word
			}
		} else if ce.node.Effect > maxEffect {
			maxEffect = ce.node.Effect
		}
		if (ce.node.Flags & NodeNeedsSelector) != 0 {
			needsSelector = true
		}
		if (ce.node.Flags & NodeSends) != 0 {
			sends = true
		}
		if (ce.node.Flags & NodeRecurses) != 0 {
			recurses = true
		}
	}

	hasSelector := false
	follows := false
	for _, uo := range usedOpts {
		if uo.opt.Effect == ClassForbidden {
			if !hasForbidden || uo.word < minForbiddenWord {
				hasForbidden = true
				minForbiddenWord = uo.word
			}
		} else if uo.opt.Effect > maxEffect {
			maxEffect = uo.opt.Effect
		}
		if (uo.opt.Flags & OptSelector) != 0 {
			hasSelector = true
		}
		if (uo.opt.Flags & OptSends) != 0 {
			sends = true
		}
		if (uo.opt.Flags & OptRecurses) != 0 {
			recurses = true
		}
		if (uo.opt.Flags & OptFollows) != 0 {
			follows = true
		}
	}

	if hasForbidden {
		return forbiddenResult(CodeForbiddenEffect, minForbiddenWord)
	}
	// 2. Selector
	if needsSelector && !hasSelector {
		return forbiddenResult(CodeSelectorMissing, WordNone)
	}
	// 3. Sending
	if pos > 0 && sends {
		return forbiddenResult(CodeSendsAfterPipe, WordNone)
	}
	// 4. Walks
	if recurses {
		if !hasTarget && (leaf.Flags&NodePipeStdin) != 0 && pos > 0 {
			// Check passes, nothing walked.
		} else if follows {
			return forbiddenResult(CodeFollowsLinks, WordNone)
		} else if !hasTarget {
			return forbiddenResult(CodeNoTarget, WordNone)
		}
		for _, ci := range targetFirstIdx {
			candidates[ci].Flags |= PathRecursive
		}
	}

	return StageResult{
		Class: maxEffect,
		Code:  CodeUnderstood,
		Word:  WordNone,
		Paths: candidates,
	}
}

func parseOption(
	node *Node,
	words []string,
	i int,
	usedOnNode *[maxNodeOptions]bool,
	usedOpts *[]usedOpt,
	optArgs *[]boundArg,
) (int, *StageResult) {
	w := words[i]
	longForm := (len(w) >= 2 && w[0] == '-' && w[1] == '-') || (node.Flags&NodeWordStyle) != 0

	if longForm {
		name := w
		hasEq := false
		var val string
		var valOff uint16
		if eq := strings.IndexByte(w, '='); eq >= 0 {
			hasEq = true
			name = w[:eq]
			val = w[eq+1:]
			valOff = uint16(eq + 1)
		}
		opt, ok := node.optMap[name]
		if !ok {
			r := unknownResult(CodeUnknownOption, 0, uint16(i))
			return 0, &r
		}
		if usedOnNode[opt.Index] && (opt.Flags&OptRepeatable) == 0 {
			r := unknownResult(CodeRepeatedOption, 0, uint16(i))
			return 0, &r
		}
		usedOnNode[opt.Index] = true
		*usedOpts = append(*usedOpts, usedOpt{opt: opt, word: uint16(i)})

		if hasEq {
			switch opt.Mode {
			case ModeNone:
				r := unknownResult(CodeUnexpectedValue, 0, uint16(i))
				return 0, &r
			case ModeSeparate:
				r := unknownResult(CodeValueForm, 0, uint16(i))
				return 0, &r
			default:
				if !matchArg(val, &opt.Arg, node) {
					r := unknownResult(CodeBadArgument, 0, uint16(i))
					return 0, &r
				}
				*optArgs = append(*optArgs, boundArg{word: uint16(i), offset: valOff, val: val, arg: &opt.Arg})
				return i + 1, nil
			}
		}

		switch opt.Mode {
		case ModeNone, ModeOptional:
			return i + 1, nil
		case ModeAttached:
			r := unknownResult(CodeMissingValue, 0, uint16(i))
			return 0, &r
		default: // ModeSeparate, ModeEither
			return takeSeparateValue(node, opt, words, i, optArgs)
		}
	}

	// Cluster form
	for j := 1; j < len(w); j++ {
		c := w[j]
		var opt *Option
		if c < 128 {
			opt = node.shortOpts[c]
		}
		if opt == nil {
			r := unknownResult(CodeUnknownOption, c, uint16(i))
			return 0, &r
		}
		if usedOnNode[opt.Index] && (opt.Flags&OptRepeatable) == 0 {
			r := unknownResult(CodeRepeatedOption, 0, uint16(i))
			return 0, &r
		}
		usedOnNode[opt.Index] = true
		*usedOpts = append(*usedOpts, usedOpt{opt: opt, word: uint16(i)})

		if opt.Mode == ModeNone {
			continue
		}

		rest := w[j+1:]
		if len(rest) > 0 {
			if opt.Mode == ModeSeparate || rest[0] == '=' {
				r := unknownResult(CodeValueForm, 0, uint16(i))
				return 0, &r
			}
			if !matchArg(rest, &opt.Arg, node) {
				r := unknownResult(CodeBadArgument, 0, uint16(i))
				return 0, &r
			}
			*optArgs = append(*optArgs, boundArg{word: uint16(i), offset: uint16(j + 1), val: rest, arg: &opt.Arg})
			return i + 1, nil
		}

		switch opt.Mode {
		case ModeOptional:
			return i + 1, nil
		case ModeAttached:
			r := unknownResult(CodeMissingValue, 0, uint16(i))
			return 0, &r
		default: // ModeSeparate, ModeEither
			return takeSeparateValue(node, opt, words, i, optArgs)
		}
	}
	return i + 1, nil
}

func takeSeparateValue(node *Node, opt *Option, words []string, i int, optArgs *[]boundArg) (int, *StageResult) {
	if i+1 == len(words) {
		r := unknownResult(CodeMissingValue, 0, uint16(i))
		return 0, &r
	}
	v := words[i+1]
	if len(v) >= 2 && v[0] == '-' {
		r := unknownResult(CodeOptionLikeValue, 0, uint16(i+1))
		return 0, &r
	}
	if !matchArg(v, &opt.Arg, node) {
		r := unknownResult(CodeBadArgument, 0, uint16(i+1))
		return 0, &r
	}
	*optArgs = append(*optArgs, boundArg{word: uint16(i + 1), offset: 0, val: v, arg: &opt.Arg})
	return i + 2, nil
}

func mergeArgs(a, b []boundArg) []boundArg {
	if len(a) == 0 {
		return b
	}
	if len(b) == 0 {
		return a
	}
	out := make([]boundArg, 0, len(a)+len(b))
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		if a[i].word < b[j].word {
			out = append(out, a[i])
			i++
		} else {
			out = append(out, b[j])
			j++
		}
	}
	out = append(out, a[i:]...)
	out = append(out, b[j:]...)
	return out
}

func matchArg(v string, arg *Arg, node *Node) bool {
	switch arg.Kind {
	case ArgPath:
		if len(v) == 0 {
			return false
		}
		if v == "-" {
			return (node.Flags & NodeStdin) != 0
		}
		return true

	case ArgNumber:
		s := v
		if len(s) > 0 && (s[0] == '+' || s[0] == '-') {
			s = s[1:]
		}
		if len(s) < 1 || len(s) > 18 {
			return false
		}
		for i := 0; i < len(s); i++ {
			if s[i] < '0' || s[i] > '9' {
				return false
			}
		}
		return true

	case ArgWord:
		for _, w := range arg.Words {
			if v == w {
				return true
			}
		}
		return false

	case ArgHost:
		if len(v) < 1 || len(v) > 253 {
			return false
		}
		if !isASCIIAlphaNum(v[0]) && v[0] != ':' {
			return false
		}
		for i := 1; i < len(v); i++ {
			c := v[i]
			if !isASCIIAlphaNum(c) && c != '.' && c != '_' && c != ':' && c != '-' {
				return false
			}
		}
		return true

	case ArgURL:
		sep := strings.Index(v, "://")
		if sep < 0 {
			return false
		}
		if sep+3 >= len(v) {
			return false
		}
		for i := 0; i < len(v); i++ {
			c := v[i]
			if c < 0x21 || c > 0x7E || c == '{' || c == '}' || c == '[' || c == ']' || c == '\\' {
				return false
			}
		}
		scheme := v[:sep]
		for _, w := range arg.Words {
			if len(w) == len(scheme) && equalLowerASCII(scheme, w) {
				return true
			}
		}
		return false

	case ArgText:
		return true

	default:
		return false
	}
}

func equalLowerASCII(s, target string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != target[i] {
			return false
		}
	}
	return true
}
