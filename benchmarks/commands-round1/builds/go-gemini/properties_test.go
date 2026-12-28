package commands

import (
	"bytes"
	"fmt"
	"math/rand"
	"reflect"
	"strings"
	"testing"
)

func genValidTable(rng *rand.Rand) Table {
	var tbl Table
	vdPool := []string{"/", "/bin", "/usr/bin", "/opt/demo/bin", "/a/b"}
	nvd := rng.Intn(4)
	for i := 0; i < nvd; i++ {
		tbl.VerbDirs = append(tbl.VerbDirs, vdPool[rng.Intn(len(vdPool))])
	}

	verbs := []string{"v0", "v1", "v2", "grp"}
	usedPaths := map[string]bool{}

	addNode := func(path []string, kind uint8) {
		key := strings.Join(path, "\x00")
		if usedPaths[key] {
			return
		}
		usedPaths[key] = true

		n := Node{
			Path:   path,
			Kind:   kind,
			Effect: uint8(rng.Intn(4)),
			Flags:  uint8(rng.Intn(256)),
		}

		if kind == KindLeaf {
			if rng.Intn(5) == 0 {
				n.Min = 0
				n.Max = 0
			} else {
				nSlots := 1 + rng.Intn(4)
				for s := 0; s < nSlots; s++ {
					n.Slots = append(n.Slots, genValidArg(rng))
				}
				n.Max = uint16(1 + rng.Intn(8))
				n.Min = uint16(rng.Intn(int(n.Max) + 1))
			}
		}

		wordStyle := (n.Flags & NodeWordStyle) != 0
		optNames := []string{"-a", "-b", "-c", "-n", "--opt1", "--opt2", "--flag"}
		if wordStyle {
			optNames = append(optNames, "-word", "-mode")
		}
		usedOpts := map[string]bool{}
		nOpts := rng.Intn(6)
		for i := 0; i < nOpts; i++ {
			name := optNames[rng.Intn(len(optNames))]
			if usedOpts[name] {
				continue
			}
			usedOpts[name] = true
			mode := uint8(rng.Intn(5))
			oflags := uint8(rng.Intn(64))
			if kind == KindGroup || len(n.Slots) < 2 {
				oflags &^= OptFillsFirst
			}
			o := Option{
				Name:   name,
				Mode:   mode,
				Effect: uint8(rng.Intn(4)),
				Flags:  oflags,
			}
			if mode != ModeNone {
				o.Arg = genValidArg(rng)
			}
			n.Options = append(n.Options, o)
		}
		tbl.Nodes = append(tbl.Nodes, n)
	}

	for _, v := range verbs {
		if v == "grp" {
			addNode([]string{"grp"}, KindGroup)
			addNode([]string{"grp", "s0"}, KindLeaf)
			addNode([]string{"grp", "s1"}, KindGroup)
			addNode([]string{"grp", "s1", "leaf"}, KindLeaf)
		} else {
			addNode([]string{v}, KindLeaf)
		}
	}
	return tbl
}

func genValidArg(rng *rand.Rand) Arg {
	kind := uint8(1 + rng.Intn(6))
	var flags uint8
	if kind == ArgPath && rng.Intn(2) == 0 {
		flags = ArgTarget
	}
	sepsPool := []string{"", "@", "=", "@=", ":,;"}
	seps := sepsPool[rng.Intn(len(sepsPool))]
	var words []string
	if kind == ArgWord {
		words = []string{"on", "off", "fast", "slow"}[:1+rng.Intn(4)]
	} else if kind == ArgURL {
		words = []string{"http", "https"}[:1+rng.Intn(2)]
	}
	return Arg{Kind: kind, Flags: flags, Seps: seps, Words: words}
}

func genStageForTable(rng *rand.Rand, tbl Table) []string {
	wordPool := []string{
		"v0", "v1", "v2", "grp", "s0", "s1", "leaf",
		"/bin/v0", "/v0", "/opt/demo/bin/grp", "./v0", "//v0",
		"-a", "-b", "-c", "-ab", "-aa", "-n", "-n5", "-n=5", "-word", "-mode",
		"--opt1", "--opt2", "--flag", "--opt1=fast", "--opt1=on", "--opt1=",
		"--", "-", "", "a", "b", "x@y", "k=@/p", "123", "-5", "on", "off",
		"host.invalid", "https://h.invalid/p", "HTTPS://a", "bad\x00word",
	}
	nWords := 1 + rng.Intn(8)
	st := make([]string, nWords)
	if len(tbl.Nodes) > 0 && rng.Intn(4) != 0 {
		node := tbl.Nodes[rng.Intn(len(tbl.Nodes))]
		st[0] = node.Path[0]
		if len(tbl.VerbDirs) > 0 && rng.Intn(3) == 0 {
			vd := tbl.VerbDirs[rng.Intn(len(tbl.VerbDirs))]
			if vd == "/" {
				st[0] = "/" + node.Path[0]
			} else {
				st[0] = vd + "/" + node.Path[0]
			}
		}
		k := 1
		for pi := 1; pi < len(node.Path) && k < nWords; pi++ {
			st[k] = node.Path[pi]
			k++
		}
		for ; k < nWords; k++ {
			st[k] = wordPool[rng.Intn(len(wordPool))]
		}
	} else {
		for i := range st {
			st[i] = wordPool[rng.Intn(len(wordPool))]
		}
	}
	return st
}

// shrinkTable produces T' by removing random nodes, options, arg words, and verbDirs from T.
func shrinkTable(rng *rand.Rand, tbl Table) Table {
	out := cloneTable(tbl)
	if len(out.VerbDirs) > 0 && rng.Intn(2) == 0 {
		idx := rng.Intn(len(out.VerbDirs))
		out.VerbDirs = append(out.VerbDirs[:idx], out.VerbDirs[idx+1:]...)
	}
	if len(out.Nodes) > 0 && rng.Intn(2) == 0 {
		idx := rng.Intn(len(out.Nodes))
		out.Nodes = append(out.Nodes[:idx], out.Nodes[idx+1:]...)
	}
	for i := range out.Nodes {
		if len(out.Nodes[i].Options) > 0 && rng.Intn(2) == 0 {
			idx := rng.Intn(len(out.Nodes[i].Options))
			out.Nodes[i].Options = append(out.Nodes[i].Options[:idx], out.Nodes[i].Options[idx+1:]...)
		}
		for j := range out.Nodes[i].Slots {
			if len(out.Nodes[i].Slots[j].Words) > 0 && rng.Intn(2) == 0 {
				w := out.Nodes[i].Slots[j].Words
				idx := rng.Intn(len(w))
				out.Nodes[i].Slots[j].Words = append(w[:idx], w[idx+1:]...)
			}
		}
		for j := range out.Nodes[i].Options {
			if len(out.Nodes[i].Options[j].Arg.Words) > 0 && rng.Intn(2) == 0 {
				w := out.Nodes[i].Options[j].Arg.Words
				idx := rng.Intn(len(w))
				out.Nodes[i].Options[j].Arg.Words = append(w[:idx], w[idx+1:]...)
			}
		}
	}
	return out
}

// verifyPromises checks P1, P2, P3, P5, P6 on a single stage result, and P7 properties.
func verifyStagePromises(t *testing.T, tbl Table, stage []string, pos int, res StageResult) {
	t.Helper()
	// Basic invariants for all classes
	if res.Class <= ClassIrreversible {
		if res.Code != CodeUnderstood || res.Detail != 0 || res.Word != WordNone {
			t.Fatalf("possible result has unexpected code/detail/word: %+v", res)
		}
	} else {
		if len(res.Paths) != 0 {
			t.Fatalf("non-possible result (class=%d) has non-empty paths: %+v", res.Class, res)
		}
		return
	}

	// P3: paths strictly ascending in (word, offset), in bounds, non-empty, <= 64
	if len(res.Paths) > maxCandidates {
		t.Fatalf("P3: > 64 paths: %d", len(res.Paths))
	}
	for i, p := range res.Paths {
		if int(p.Word) >= len(stage) {
			t.Fatalf("P3: path word %d out of range %d", p.Word, len(stage))
		}
		if int(p.Offset) >= len(stage[p.Word]) {
			t.Fatalf("P3: path offset %d >= len(word %q)=%d", p.Offset, stage[p.Word], len(stage[p.Word]))
		}
		if (p.Flags &^ PathRecursive) != 0 {
			t.Fatalf("P3: invalid path flags 0x%02x", p.Flags)
		}
		if i > 0 {
			prev := res.Paths[i-1]
			if p.Word < prev.Word || (p.Word == prev.Word && p.Offset <= prev.Offset) {
				t.Fatalf("P3: paths not strictly ascending: %+v then %+v", prev, p)
			}
		}
	}

	// Independently replay reading to verify P1, P2, P5, P6
	// Validate verb is in table
	w0 := stage[0]
	verbName := w0
	if slash := strings.LastIndexByte(w0, '/'); slash >= 0 {
		verbName = w0[slash+1:]
		foundVD := false
		for _, vd := range tbl.VerbDirs {
			if (vd == "/" && w0 == "/"+verbName) || (vd != "/" && w0 == vd+"/"+verbName) {
				foundVD = true
				break
			}
		}
		if !foundVD {
			t.Fatalf("P1: verb %q passed without matching verbDir", w0)
		}
	}
	findNode := func(path []string) *Node {
		for i := range tbl.Nodes {
			if reflect.DeepEqual(tbl.Nodes[i].Path, path) {
				return &tbl.Nodes[i]
			}
		}
		return nil
	}
	cur := findNode([]string{verbName})
	if cur == nil {
		t.Fatalf("P1: verb %q not in table", verbName)
	}
	chain := []*Node{cur}
	var usedOpts []*Option
	var argSpecs []struct {
		word   uint16
		offset uint16
		val    string
		arg    Arg
	}
	ended := false
	var ops []struct {
		word uint16
		val  string
	}
	for i := 1; i < len(stage); {
		w := stage[i]
		if !ended && w == "--" {
			if cur.Kind == KindGroup || (cur.Flags&NodeDashDash) == 0 {
				t.Fatalf("P1: -- passed on node without DASHDASH")
			}
			ended = true
			i++
		} else if !ended && len(w) >= 2 && w[0] == '-' {
			findOpt := func(name string) *Option {
				for oi := range cur.Options {
					if cur.Options[oi].Name == name {
						return &cur.Options[oi]
					}
				}
				return nil
			}
			if strings.HasPrefix(w, "--") || (cur.Flags&NodeWordStyle) != 0 {
				name := w
				hasEq := false
				val := ""
				off := uint16(0)
				if eq := strings.IndexByte(w, '='); eq >= 0 {
					hasEq = true
					name = w[:eq]
					val = w[eq+1:]
					off = uint16(eq + 1)
				}
				o := findOpt(name)
				if o == nil {
					t.Fatalf("P1: unknown option %q passed", name)
				}
				usedOpts = append(usedOpts, o)
				if hasEq {
					argSpecs = append(argSpecs, struct {
						word   uint16
						offset uint16
						val    string
						arg    Arg
					}{uint16(i), off, val, o.Arg})
					i++
				} else if o.Mode == ModeSeparate || o.Mode == ModeEither {
					argSpecs = append(argSpecs, struct {
						word   uint16
						offset uint16
						val    string
						arg    Arg
					}{uint16(i + 1), 0, stage[i+1], o.Arg})
					i += 2
				} else {
					i++
				}
			} else {
				adv := 1
				for j := 1; j < len(w); j++ {
					o := findOpt("-" + string(w[j]))
					if o == nil {
						t.Fatalf("P1: unknown cluster option %q passed", w)
					}
					usedOpts = append(usedOpts, o)
					if o.Mode != ModeNone {
						rest := w[j+1:]
						if len(rest) > 0 {
							argSpecs = append(argSpecs, struct {
								word   uint16
								offset uint16
								val    string
								arg    Arg
							}{uint16(i), uint16(j + 1), rest, o.Arg})
						} else if o.Mode == ModeSeparate || o.Mode == ModeEither {
							argSpecs = append(argSpecs, struct {
								word   uint16
								offset uint16
								val    string
								arg    Arg
							}{uint16(i + 1), 0, stage[i+1], o.Arg})
							adv = 2
						}
						break
					}
				}
				i += adv
			}
		} else if cur.Kind == KindGroup {
			nextPath := append(append([]string(nil), cur.Path...), w)
			next := findNode(nextPath)
			if next == nil {
				t.Fatalf("P1: unknown subcommand %v passed", nextPath)
			}
			cur = next
			chain = append(chain, cur)
			i++
		} else {
			ops = append(ops, struct {
				word uint16
				val  string
			}{uint16(i), w})
			i++
		}
	}
	if cur.Kind == KindGroup {
		t.Fatalf("P1: ended on GROUP")
	}

	// P2: highest effect
	maxEff := uint8(0)
	sends := false
	recurses := false
	follows := false
	for _, n := range chain {
		if n.Effect == ClassForbidden {
			t.Fatalf("P2: forbidden node effect passed")
		}
		if n.Effect > maxEff {
			maxEff = n.Effect
		}
		if (n.Flags & NodeSends) != 0 {
			sends = true
		}
		if (n.Flags & NodeRecurses) != 0 {
			recurses = true
		}
	}
	fills := 0
	for _, o := range usedOpts {
		if o.Effect == ClassForbidden {
			t.Fatalf("P2: forbidden option effect passed")
		}
		if o.Effect > maxEff {
			maxEff = o.Effect
		}
		if (o.Flags & OptSends) != 0 {
			sends = true
		}
		if (o.Flags & OptRecurses) != 0 {
			recurses = true
		}
		if (o.Flags & OptFollows) != 0 {
			follows = true
		}
		if (o.Flags & OptFillsFirst) != 0 {
			fills = 1
		}
	}
	if res.Class != maxEff {
		t.Fatalf("P2: class=%d, want maxEffect=%d", res.Class, maxEff)
	}

	// P5: no sending after pipe
	if pos > 0 && sends {
		t.Fatalf("P5: sends passed at pos=%d", pos)
	}

	// Collect targets for P6
	for x, op := range ops {
		slotIdx := x + fills
		if slotIdx >= len(cur.Slots) {
			slotIdx = len(cur.Slots) - 1
		}
		argSpecs = append(argSpecs, struct {
			word   uint16
			offset uint16
			val    string
			arg    Arg
		}{op.word, 0, op.val, cur.Slots[slotIdx]})
	}
	var targetFirst []PathEntry
	for _, as := range argSpecs {
		if (as.arg.Flags&ArgTarget) != 0 && as.val != "-" {
			targetFirst = append(targetFirst, PathEntry{Word: as.word, Offset: as.offset, Flags: PathRecursive})
		}
	}

	// P6: walks are bounded
	if recurses {
		if len(targetFirst) == 0 {
			if !(pos > 0 && (cur.Flags&NodePipeStdin) != 0) {
				t.Fatalf("P6: recurses without target passed without PIPE_STDIN+pos>0")
			}
			for _, p := range res.Paths {
				if (p.Flags & PathRecursive) != 0 {
					t.Fatalf("P6: PIPE_STDIN walk marked path recursive: %+v", p)
				}
			}
		} else {
			if follows {
				t.Fatalf("P6: recurses with target and FOLLOWS passed")
			}
			for _, tf := range targetFirst {
				found := false
				for _, p := range res.Paths {
					if p == tf {
						found = true
						break
					}
				}
				if !found {
					t.Fatalf("P6: target %+v not reported with RECURSIVE in %+v", tf, res.Paths)
				}
			}
		}
	} else {
		for _, p := range res.Paths {
			if (p.Flags & PathRecursive) != 0 {
				t.Fatalf("P6: non-recursive reading marked path recursive: %+v", p)
			}
		}
	}
}

func TestPromisesP1ToP7(t *testing.T) {
	rng := rand.New(rand.NewSource(20261225))
	possibleCount := 0
	forbiddenCount := 0
	unknownCount := 0

	for iter := 0; iter < 400; iter++ {
		tbl := genValidTable(rng)
		nStages := 1 + rng.Intn(4)
		stages := make([][]string, nStages)
		for s := 0; s < nStages; s++ {
			stages[s] = genStageForTable(rng, tbl)
		}

		req := encodeRequest(tbl, stages)
		resp1 := Process(req)
		resp2 := Process(req)
		// P7: determinism
		if !bytes.Equal(resp1, resp2) {
			t.Fatalf("P7: nondeterministic output on iter %d", iter)
		}
		st, entries, err := decodeResponse(resp1)
		if err != nil || st != StatusOK {
			t.Fatalf("iter %d: unexpected status=%d err=%v", iter, st, err)
		}
		// P7: one entry per stage
		if len(entries) != len(stages) {
			t.Fatalf("P7: entries=%d != stages=%d", len(entries), len(stages))
		}

		for pos, e := range entries {
			switch {
			case e.Class <= ClassIrreversible:
				possibleCount++
			case e.Class == ClassForbidden:
				forbiddenCount++
			default:
				unknownCount++
			}
			verifyStagePromises(t, tbl, stages[pos], pos, e)

			// P7: stage independence (running stage alone at same pos gives identical answer)
			soloStages := make([][]string, pos+1)
			for k := 0; k < pos; k++ {
				soloStages[k] = []string{"nonexistent"}
			}
			soloStages[pos] = stages[pos]
			soloRes := mustOK(t, tbl, soloStages)[pos]
			if !reflect.DeepEqual(e, soloRes) {
				t.Fatalf("P7: stage %d depended on other stages: %+v vs %+v", pos, e, soloRes)
			}
		}

		// P4: monotonicity under shrinking T -> T'
		for sh := 0; sh < 3; sh++ {
			smaller := shrinkTable(rng, tbl)
			respS := Process(encodeRequest(smaller, stages))
			stS, entriesS, errS := decodeResponse(respS)
			if errS != nil {
				t.Fatalf("P4 decode error: %v", errS)
			}
			if stS != StatusOK {
				continue // skip if shrinking somehow made bad table (shouldn't happen)
			}
			for pos := range stages {
				if entriesS[pos].Class != ClassUnknown {
					if !reflect.DeepEqual(entriesS[pos], entries[pos]) {
						t.Fatalf("P4 violated at iter=%d pos=%d stage=%q:\n T': %+v\n T:  %+v",
							iter, pos, stages[pos], entriesS[pos], entries[pos])
					}
				}
			}
		}
	}

	if possibleCount == 0 || forbiddenCount == 0 || unknownCount == 0 {
		t.Fatalf("generator did not cover all classes: possible=%d forbidden=%d unknown=%d",
			possibleCount, forbiddenCount, unknownCount)
	}
}

func TestP7RandomRawBodiesNoPanic(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	// Random raw bytes across lengths 1..4096 plus boundary 262144
	lengths := []int{1, 2, 3, 4, 5, 16, 64, 256, 1024, 4096, MaxFrameLen}
	for _, n := range lengths {
		for trial := 0; trial < 20; trial++ {
			if n == MaxFrameLen && trial >= 3 {
				break
			}
			buf := make([]byte, n)
			rng.Read(buf)
			if trial%2 == 0 {
				buf[0] = OpAnalyze
			}
			r1 := Process(buf)
			r2 := Process(buf)
			if !bytes.Equal(r1, r2) {
				t.Fatalf("P7: nondeterminism on raw len=%d", n)
			}
			if _, _, err := decodeResponse(r1); err != nil {
				t.Fatalf("P7: invalid response on raw len=%d: %v", n, err)
			}
		}
	}
	_ = fmt.Sprint()
}
