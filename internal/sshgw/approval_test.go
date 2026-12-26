package sshgw

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/core"
	v "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
)

const touchServer = `[{"name":"default","writable":true,"writeUnits":[],"writeRoots":["/srv/demo"],"writeAllow":["touch"]}]`
const touchRuns = `[{"name":"default","writable":true,"writeUnits":[],"writeRoots":["/srv/demo"],"writeAllow":["touch"],"writeRuns":[{"command":"touch","effect":2,"options":[],"args":["/srv/demo/note"]}]}]`

func ackingPublisher(t *testing.T) *Publisher {
	p := &Publisher{queue: make(chan brokerEvent, 8)}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for e := range p.queue {
			if x, ok := e.(writeIntent); ok {
				x.ready <- true
			}
		}
	}()
	t.Cleanup(func() { close(p.queue); <-done })
	return p
}

type raceLost struct{ ticket v.Ticket }

func (a raceLost) Tickets(string, v.Request) []v.Ticket { return []v.Ticket{a.ticket} }
func (a raceLost) Use(v.Ticket) error                   { return errors.New("used by another request") }

// Two requests can get the same unused ticket. Only Use decides who runs.
func TestUseRefusesWrite(t *testing.T) {
	reg, err := testSite(t).ParseJSON([]byte(touchServer))
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeTransport{}
	tools, err := testGateway(t, reg, f, config.Defaults(), false, nil)
	if err != nil {
		t.Fatal(err)
	}
	tools.SetWritePublisher(ackingPublisher(t))
	q := tools.targets["default"].question(v.Decide, tools.rules.TableID)
	tools.approver = raceLost{v.Ticket{Kind: v.CommandTicket, Context: q.Context, Text: "touch /srv/demo/note", Expires: uint64(time.Now().Unix() + 60)}}
	out, _ := callTool(t, tools, "execute-command", `{"cmd":"touch /srv/demo/note"}`)
	if out["ok"] == true || len(f.calls) != 0 {
		t.Fatal("ran after Use refused the ticket", out)
	}
}

// An expired ticket covers nothing, so the question carries the clock.
func TestExpiredTicket(t *testing.T) {
	reg, err := testSite(t).ParseJSON([]byte(touchServer))
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeTransport{}
	tools, err := testGateway(t, reg, f, config.Defaults(), false, nil)
	if err != nil {
		t.Fatal(err)
	}
	tools.SetWritePublisher(ackingPublisher(t))
	q := tools.targets["default"].question(v.Decide, tools.rules.TableID)
	tools.approver = &approval{ticket: v.Ticket{Kind: v.CommandTicket, Context: q.Context, Text: "touch /srv/demo/note", Expires: uint64(time.Now().Unix() - 1)}}
	if out, _ := callTool(t, tools, "execute-command", `{"cmd":"touch /srv/demo/note"}`); out["requiresApproval"] != true || len(f.calls) != 0 {
		t.Fatal(out)
	}
}

// A ticket belongs to one server, one account and one state of the settings.
func TestContextNamesSettings(t *testing.T) {
	seen := map[string]string{}
	for name, raw := range map[string]string{
		"base":    touchServer,
		"runs":    touchRuns,
		"account": `[{"name":"default","username":"other","writable":true,"writeUnits":[],"writeRoots":["/srv/demo"],"writeAllow":["touch"]}]`,
		"host":    `[{"name":"default","host":"192.0.2.9","writable":true,"writeUnits":[],"writeRoots":["/srv/demo"],"writeAllow":["touch"]}]`,
	} {
		reg, err := testSite(t).ParseJSON([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		tools, err := testGateway(t, reg, &fakeTransport{}, config.Defaults(), false, nil)
		if err != nil {
			t.Fatal(err)
		}
		c := tools.targets["default"].question(v.Decide, tools.rules.TableID).Context
		if other, ok := seen[c]; ok {
			t.Errorf("%s and %s have the same context", name, other)
		}
		seen[c] = name
	}
}

func TestUnknownRunField(t *testing.T) {
	for _, field := range []string{`"option":["-f"]`, `"Args":["**"]`} {
		_, err := testSite(t).ParseJSON([]byte(`[{"name":"demo","writeRuns":[{"command":"rm","effect":2,"options":[],"args":["/srv/demo/a"],` + field + `}]}]`))
		if err == nil {
			t.Error("accepted", field)
		}
	}
}

// What an external core alone may not answer: parts that contradict each other.
func TestContradictoryAnswers(t *testing.T) {
	q := v.Request{Op: v.Decide, Command: "touch /srv/demo/note", Server: v.Server{Only: true, Writes: [][]string{{"touch"}}, Runs: []v.RunEntry{{Words: []string{"touch"}, Effect: 2, Args: []string{"/srv/demo/note"}}}}}
	a := v.Absent
	for name, answer := range map[string]v.Answer{
		"allowed and forbidden":   {Decision: v.Allow, Class: v.Forbidden, Code: v.RunsUnasked, Stage: 0, Word: uint16(a), Ticket: uint16(a)},
		"write without a reason":  {Decision: v.Allow, Class: v.Irreversible, Stage: 0, Word: uint16(a), Ticket: uint16(a)},
		"ticket that isn't there": {Decision: v.Allow, Class: v.Irreversible, Stage: 0, Word: uint16(a), Ticket: 0},
		"entry that isn't there":  {Decision: v.Allow, Class: v.Irreversible, Code: v.RunsUnasked, Detail: 1, Stage: 0, Word: uint16(a), Ticket: uint16(a)},
		"read by an entry":        {Decision: v.Allow, Class: v.Read, Code: v.RunsUnasked, Stage: uint16(a), Word: uint16(a), Ticket: uint16(a)},
		"refused but understood":  {Decision: v.Deny, Class: v.Forbidden, Stage: 0, Word: uint16(a), Ticket: uint16(a)},
	} {
		d := core.NewDecider(testEngine(func(context.Context, []byte) ([]byte, error) {
			return v.EncodeResponse(v.Decide, v.Response{Answer: answer})
		}))
		if r, err := d.Ask(t.Context(), q); err == nil {
			t.Error(name, r.Answer)
		}
	}
}
