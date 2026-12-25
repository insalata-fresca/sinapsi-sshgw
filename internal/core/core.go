// Package core connects the gateway to pure decision engines.
package core

import (
	"context"
	"errors"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/gate"
	p "github.com/insalata-fresca/sinapsi-sshgw/internal/protocol"
	"github.com/insalata-fresca/sinapsi-sshgw/rules"
)

// Core answers pure questions. Same rules and same question give the same answer.
type Core interface {
	Exchange(ctx context.Context, body []byte) ([]byte, error)
}

// GoCore is stateless. Its zero value uses the embedded rules.
type GoCore struct{}

func (GoCore) Exchange(ctx context.Context, body []byte) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(body) == 0 {
		return p.Refusal(p.StatusMalformed), nil
	}
	op := p.Op(body[0])
	if len(body) > p.FrameLimit(op) {
		return p.Refusal(p.StatusLimit), nil
	}
	if op >= p.OpPaths && op <= p.OpVerdict {
		return gate.Stage1(body), nil
	}
	b, err := answer(op, body[1:])
	if err != nil {
		return p.Refusal(p.StatusFor(err)), nil
	}
	return b, nil
}

func answer(op p.Op, payload []byte) ([]byte, error) {
	switch op {
	case p.OpHello:
		if _, _, err := p.DecodeHelloQuestion(payload); err != nil {
			return nil, err
		}
		return (p.Hello{Protocol: p.Version, Name: "go", Version: "1", Rules: rules.Digest, MaxFrame: p.MaxFrame, Ops: p.Ops}).Encode()
	case p.OpCommands:
		q, err := p.DecodeCommandsQuestion(payload)
		if err != nil {
			return nil, err
		}
		// A command that only splits in the write grammar still has stage and word limits.
		if len(q.Stages) == 0 && gate.WriteLimit(q.Command) {
			return p.Refusal(p.StatusLimit), nil
		}
		policy, err := gate.NewReadFilePolicy(&gate.PolicyConfig{Allow: q.Allow, Deny: q.Deny})
		if err != nil {
			return p.Refusal(p.StatusBadPolicy), nil
		}
		return gate.NewAuthorizer(policy).Commands(q).Encode()
	case p.OpWrites:
		q, err := p.DecodeWritesQuestion(payload)
		if err != nil {
			return nil, err
		}
		if q.Read != p.Allow && gate.WriteLimit(q.Command) {
			return p.Refusal(p.StatusLimit), nil
		}
		policy, err := gate.NewReadFilePolicy(&gate.PolicyConfig{Allow: q.Allow, Deny: q.Deny})
		if err != nil {
			return p.Refusal(p.StatusBadPolicy), nil
		}
		w := gate.WritePolicy{Allow: q.Policy.Prefixes, DenyTokens: q.Policy.Tokens, Units: q.Policy.Units, Roots: q.Policy.Roots, SiteDeniedWords: q.Policy.SiteWords}
		var a p.WritesAnswer
		a.IsWrite, a.Refusal = gate.NewAuthorizer(policy).Writable(q.Command, q.Directory, gate.Result{Decision: gate.Decision(q.Read)}, w)
		if a.IsWrite && a.Refusal == "" {
			files, known := w.MutationPaths(q.Command)
			a.PathsKnown = known
			for _, file := range files {
				a.Paths = append(a.Paths, p.ChangedPath(file))
			}
		}
		return a.Encode()
	case p.OpNames:
		path, words, err := p.DecodeNamesQuestion(payload)
		if err != nil {
			return nil, err
		}
		return p.NamesAnswer(gate.Names(path, words)), nil
	case p.OpUploads:
		q, err := p.DecodeUploadsQuestion(payload)
		if err != nil {
			return nil, err
		}
		policy, err := gate.NewReadFilePolicy(&gate.PolicyConfig{Allow: q.Allow, Deny: q.Deny})
		if err != nil {
			return p.Refusal(p.StatusBadPolicy), nil
		}
		w := gate.WritePolicy{SiteDeniedWords: q.Words}
		return p.FlagAnswer(!w.Blocks(q.Path) && policy.AllowsUpload(q.Path)), nil
	case p.OpParents:
		q, err := p.DecodeParentsQuestion(payload)
		if err != nil {
			return nil, err
		}
		w := gate.WritePolicy{Roots: q.Roots, SiteDeniedWords: q.Words}
		return p.FlagAnswer(w.VerifiedParent(q.File, q.Parent)), nil
	}
	return p.Refusal(p.StatusUnknownOpcode), nil
}

var ErrRefused = errors.New("decision core refused")
var ErrDisagree = errors.New("cores disagree")

type Decider struct {
	route    func(p.Op) Core
	external *external
}

func NewDecider(route func(p.Op) Core) *Decider { return &Decider{route: route} }
func Builtin() *Decider                         { return NewDecider(func(p.Op) Core { return GoCore{} }) }

// Validate the response before releasing its session. This includes checks
// that depend on earlier answers to the same tool call.
func (d *Decider) ask(ctx context.Context, check func([]byte) error) func([]byte, error) error {
	return func(body []byte, err error) (result error) {
		// A failing route or core must still reach the normal refusal audit.
		defer func() {
			if recover() != nil {
				result = ErrRefused
			}
		}()
		if err == p.ErrLimit {
			return err
		}
		if err != nil || len(body) == 0 || ctx.Err() != nil || d == nil || d.route == nil {
			return ErrRefused
		}
		op := p.Op(body[0])
		c := d.route(op)
		if e, ok := c.(*external); ok {
			return e.ask(ctx, body, check)
		}
		if c == nil || ctx.Err() != nil {
			return ErrRefused
		}
		answer, err := c.Exchange(ctx, body)
		if errors.Is(err, ErrDisagree) {
			return ErrDisagree
		}
		if err != nil || ctx.Err() != nil || len(answer) == 0 || len(answer) > p.FrameLimit(op) {
			return ErrRefused
		}
		return check(answer)
	}
}

// Name identifies the built-in engine without a protocol exchange.
func (GoCore) Name() string { return "go" }

// CoreNames uses the same route as Exchange. A wrapper can supply a display
// name without extending the wire interface or sending a health probe.
func (d *Decider) CoreNames() map[string]string {
	names := make(map[string]string, len(p.Ops))
	for _, op := range p.Ops {
		names[op.String()] = d.coreName(op)
	}
	return names
}

func (d *Decider) coreName(op p.Op) (name string) {
	defer func() {
		if recover() != nil {
			name = "unavailable"
		}
	}()
	if d == nil || d.route == nil {
		return "unavailable"
	}
	c := d.route(op)
	if c == nil {
		return "unavailable"
	}
	if named, ok := c.(interface{ Name() string }); ok {
		return named.Name()
	}
	return "external"
}
