package core

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strconv"
	"strings"
	"testing"

	p "github.com/insalata-fresca/sinapsi-sshgw/internal/protocol"
)

// Check all 1 + 6 + 36 + 216 class sequences, including the empty split.
func TestVerdictFits(t *testing.T) {
	ctx := t.Context()
	var count int
	var visit func([]p.Class)
	visit = func(classes []p.Class) {
		count++
		command := strings.TrimSuffix(strings.Repeat("x | ", len(classes)), " | ")
		l := p.Lexed{Stages: make([][]string, len(classes))}
		for i := range l.Stages {
			l.Stages[i] = []string{"x"}
		}
		q, err := p.VerdictRequest(command, false, classes)
		if err != nil {
			t.Fatal(err)
		}
		b, err := (GoCore{}).Exchange(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		v, err := p.DecodeVerdict(b)
		if err != nil || !verdictFits(command, l, classes, false, v) {
			t.Fatalf("Go verdict %v for %v: %v", v, classes, err)
		}
		allow := p.Verdict{Decision: p.Allow, Decisive: p.NoStage}
		onlyReads := len(classes) > 0 && !slices.ContainsFunc(classes, func(c p.Class) bool { return c != p.ClassRead })
		if verdictFits(command, l, classes, false, allow) != onlyReads {
			t.Fatalf("allow for %v", classes)
		}
		if len(classes) < 3 {
			for c := p.ClassRead; c <= p.ClassSecret; c++ {
				visit(append(classes, c))
			}
		}
	}
	visit(nil)
	if count != 259 {
		t.Fatal(count)
	}
}

func TestStageChecks(t *testing.T) {
	for _, tc := range []struct {
		classes              []p.Class
		decision, tier, kind byte
		index                int
		ok                   bool
	}{
		{[]p.Class{p.ClassReversible, p.ClassIrreversible}, p.Approval, p.TierIrreversible, 0, 0, true},
		{[]p.Class{p.ClassReversible}, p.Approval, p.TierIrreversible, 0, 0, true},
		{[]p.Class{p.ClassReversible, p.ClassIrreversible}, p.Approval, p.TierReversible, 0, 0, false},
		{[]p.Class{p.ClassReversible, p.ClassRead}, p.Approval, p.TierReversible, 0, 1, false},
		{[]p.Class{p.ClassReversible, p.ClassForbidden}, p.Approval, p.TierIrreversible, 0, 0, false},
		{[]p.Class{p.ClassReversible, p.ClassUnknown}, p.Approval, p.TierIrreversible, 0, 0, false},
		{[]p.Class{p.ClassReversible, p.ClassSecret}, p.Approval, p.TierIrreversible, 0, 0, false},
		{[]p.Class{p.ClassForbidden, p.ClassSecret}, p.Deny, p.TierUnknown, p.DenyClassification, 0, false},
		{[]p.Class{p.ClassForbidden, p.ClassSecret}, p.Deny, p.TierUnknown, p.DenySecretPath, 0, false},
		{[]p.Class{p.ClassForbidden, p.ClassSecret}, p.Deny, p.TierUnknown, p.DenySecretPath, 1, true},
		{[]p.Class{p.ClassForbidden, p.ClassUnknown}, p.Deny, p.TierUnknown, p.DenyClassification, 1, true},
		{[]p.Class{p.ClassForbidden, p.ClassRead}, p.Deny, p.TierUnknown, p.DenyClassification, 1, false},
		{[]p.Class{p.ClassForbidden}, p.Deny, p.TierUnknown, p.DenyClassification, 1, false},
	} {
		l := p.Lexed{Stages: make([][]string, len(tc.classes))}
		v := p.Verdict{Decision: tc.decision, Tier: tc.tier, DenyKind: tc.kind, Decisive: tc.index}
		if verdictFits("x", l, tc.classes, false, v) != tc.ok {
			t.Fatal(tc)
		}
	}
	l := p.Lexed{Code: 1}
	v := p.Verdict{Decision: p.Deny, Tier: p.TierUnknown, DenyKind: p.DenyClassification, Cause: p.CauseWords, LexCode: 2, Decisive: p.NoStage}
	if verdictFits("x", l, nil, false, v) {
		t.Fatal("lexer mismatch")
	}
	v.LexCode = 1
	if !verdictFits("x", l, nil, false, v) || verdictFits("x", l, nil, true, v) {
		t.Fatal("raw path")
	}
	v.Cause = p.CauseNoStages
	v.LexCode = 0
	if verdictFits("x", l, nil, false, v) {
		t.Fatal("wrong cause")
	}
}

func TestWordSubsequence(t *testing.T) {
	stages := [][]string{{"a", "β"}, {"", "ab"}}
	for s, want := range map[string]bool{"a 'β' | '' ab": true, "aβab": true, "aβb": false, "aβba": false, "aabβ": false} {
		if wordsFit(s, stages) != want {
			t.Errorf("%q", s)
		}
	}
}

// An alternative core can split differently and choose an earlier decisive
// stage. These answers intentionally differ from the built-in core.
func TestChosenCoreDecides(t *testing.T) {
	d := NewDecider(func(op p.Op) Core {
		return exchange(func(ctx context.Context, b []byte) ([]byte, error) {
			switch op {
			case p.OpWords:
				q, _ := p.WordsRequest("a | b")
				return (GoCore{}).Exchange(ctx, q)
			case p.OpCommands:
				q, err := p.DecodeCommandsQuestion(b[1:])
				if err != nil || len(q.Stages) != 2 || q.Stages[1][0] != "b" {
					t.Fatal("split was replaced")
				}
				return (p.CommandsAnswer{Stages: []p.StageAnswer{{Class: p.ClassReversible, Reason: "first"}, {Class: p.ClassReversible, Reason: "last"}}}).Encode()
			case p.OpVerdict:
				return []byte{0, p.Approval, p.TierIrreversible, p.DenyNone, p.CauseStages, 0, 0, 0}, nil
			case p.OpPaths:
				return []byte{0, byte(p.PathWildcard), 0, 0}, nil
			}
			t.Fatalf("unexpected op %s", op)
			return nil, nil
		})
	})
	a := d.Command(t.Context(), "alpha | beta", "", Policy{})
	if a.Err != nil || a.Decision != Approval || a.Reason != "first" || byte(a.Tier) != p.TierIrreversible {
		t.Fatal(a)
	}
	if x := d.Path(t.Context(), "/srv/report", Policy{}, nil); x.Refusal != "remotePath must not contain wildcard characters" {
		t.Fatal(x)
	}
}

func TestDeciderBoundary(t *testing.T) {
	fs := token.NewFileSet()
	f, err := parser.ParseFile(fs, "decider.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, imp := range f.Imports {
		pkg, _ := strconv.Unquote(imp.Path.Value)
		if strings.HasSuffix(pkg, "/internal/gate") && imp.Name != nil {
			t.Fatal("unexpected gate alias")
		}
	}
	for _, decl := range f.Decls {
		fn, _ := decl.(*ast.FuncDecl)
		ast.Inspect(decl, func(n ast.Node) bool {
			// Local constructors and methods on the WritePolicy alias can
			// reach the engine without spelling the package name.
			if id, ok := n.(*ast.Ident); ok {
				switch id.Name {
				case "GoCore", "Builtin", "Blocks", "VerifiedParent":
					t.Errorf("%s: unexpected engine reference %s", fs.Position(id.Pos()), id.Name)
				}
			}
			if call, ok := n.(*ast.CallExpr); ok {
				if id, ok := call.Fun.(*ast.Ident); ok && id.Name == "answer" {
					t.Errorf("%s: direct engine call", fs.Position(id.Pos()))
				}
			}
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			id, ok := sel.X.(*ast.Ident)
			if !ok || id.Name != "gate" {
				return true
			}
			switch sel.Sel.Name {
			case "PolicyConfig", "WritePolicy", "Result", "Decision", "Tier", "DenyKind", "MutationPath",
				"DecisionAllow", "DecisionDeny", "DecisionRequiresApproval", "DenySecretPath", "DenyClassification", "TierUnknown",
				"TierLabel", "LexReason", "PathReasons", "Lists":
				return true
			case "NewReadFilePolicy":
				if fn != nil && fn.Name.Name == "ValidatePolicy" {
					return true
				}
			}
			t.Errorf("%s: unexpected gate.%s", fs.Position(sel.Pos()), sel.Sel.Name)
			return true
		})
	}
}

// The wire precheck ignores class bytes for invalid input, even if the
// lexer could split it. Such a verdict must still be a denial.
func TestInvalidInputPrecedesStages(t *testing.T) {
	l := p.Lexed{Stages: [][]string{{"\xff"}}}
	classes := []p.Class{p.ClassSecret}
	v := p.Verdict{Decision: p.Deny, Tier: p.TierUnknown, DenyKind: p.DenyClassification, Cause: p.CauseInvalidUTF8, Decisive: p.NoStage}
	if !verdictFits("\xff", l, classes, false, v) {
		t.Fatal("invalid input denial")
	}
	v.Decision = p.Allow
	if verdictFits("\xff", l, classes, false, v) {
		t.Fatal("invalid input allowed")
	}
}
