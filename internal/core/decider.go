package core

import (
	"fmt"
	p "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
	"path"
	"slices"
	"strings"
)

type statusError byte

func (s statusError) Error() string {
	return "decision core: " + [...]string{"OK", "MALFORMED", "UNKNOWN_OPCODE", "LIMIT_EXCEEDED", "BAD_TABLE", "BAD_POLICY", "BAD_SERVER"}[s]
}

// EncodeRequest enforces both field limits and the frame size. On a limit
// error, measure the independent sections to distinguish an oversized frame.
func Encode(q p.Request) ([]byte, error) {
	body, err := p.EncodeRequest4(q)
	if err == nil {
		return body, nil
	}
	for s := statusError(1); s <= p.BadServer; s++ {
		if err.Error() == fmt.Sprintf("request status %d", s) {
			if s == p.LimitExceeded && size(q) > p.MaxFrame {
				return nil, ErrFrame
			}
			return nil, s
		}
	}
	return nil, ErrRefused
}
func size(q p.Request) int {
	n := 33
	if q.Op == p.TableOp || q.Op == p.Decide {
		b, _ := p.TableBody4(q.TableID, q.Table)
		n = len(b)
	}
	if q.Op == p.TableOp {
		return n
	}
	add := func(list []string) {
		n += 2
		for _, v := range list {
			n += 2 + len(v)
		}
	}
	for _, l := range q.Policy.Lists() {
		add(*l)
	}
	s := q.Server
	add(s.Words)
	add(s.Units)
	add(s.Roots)
	n += 5
	for _, w := range s.Writes {
		add(w)
	}
	for _, r := range s.Runs {
		add(r.Words)
		n++
		add(r.Options)
		add(r.Args)
	}
	add(s.Uploads)
	add(s.Disks)
	if q.Op == p.Decide || q.Op == p.Upload {
		n += 12 + len(q.Context)
		for _, t := range q.Tickets {
			n += 16 + len(t.Context) + len(t.Directory) + len(t.Text)
		}
	}
	switch q.Op {
	case p.Decide:
		n += 4 + len(q.Directory) + len(q.Command)
	case p.File:
		n += 2 + len(q.Path)
	case p.Upload:
		n += 4 + len(q.Path) + len(q.Content)
	case p.Parent:
		n += 4 + len(q.File) + len(q.Parent)
	}
	return n
}

func validateBody(body, b []byte) error {
	q, status := p.DecodeRequest4(body)
	if status != p.OK {
		return ErrRefused
	}
	_, err := validate(q, b)
	return err
}

// Check the wire and references to the question. The selected engine alone
// judges policy. Protocol 4 binds the table, but has no question nonce.
func validate(q p.Request, b []byte) (p.Response, error) {
	bad := func() (p.Response, error) { return p.Response{}, ErrRefused }
	if len(b) == 0 || len(b) > p.MaxFrame {
		return bad()
	}
	r, err := p.DecodeResponse4(q.Op, b)
	if err != nil {
		return bad()
	}
	if r.Status != p.OK {
		return p.Response{}, statusError(r.Status)
	}
	if r.TableID != q.TableID {
		return bad()
	}
	switch q.Op {
	case p.Hello:
		return r, nil
	case p.TableOp:
		if int(r.Nodes) != len(q.Table.Nodes) {
			return bad()
		}
		return r, nil
	case p.File, p.Parent, p.Upload:
		if r.Stage != p.Absent || r.Word != p.Absent {
			return bad()
		}
	case p.Decide:
		stages, _, _ := p.Words(q.Command)
		if r.Stage == p.Absent {
			if r.Word != p.Absent {
				return bad()
			}
		} else if int(r.Stage) >= len(stages) || r.Word != p.Absent && int(r.Word) >= len(stages[r.Stage]) {
			return bad()
		}
		for _, check := range r.Checks {
			if r.Stage == p.Absent || check.Path == "" {
				return bad()
			}
			if check.Disk {
				if !slices.Contains(q.Server.Disks, check.Path) || !slices.Contains(stages[r.Stage], check.Path) {
					return bad()
				}
			} else if !slices.ContainsFunc(stages[r.Stage], func(word string) bool { return strings.HasSuffix(word, check.Path) }) {
				return bad()
			}
		}
	default:
		return bad()
	}
	if r.Decision == p.Deny {
		if r.Class < p.Forbidden || r.Code == p.Understood || r.Code == p.RunsUnasked {
			return bad()
		}
		return r, nil
	}
	if r.Class == p.Read {
		if r.Decision != p.Allow || r.Code != p.Understood || r.Ticket != p.Absent || r.Stage != p.Absent || r.Detail != 0 || len(r.Checks) != 0 || q.Op == p.Upload {
			return bad()
		}
		if q.Op == p.File && (r.Canonical != path.Clean(q.Path) || !path.IsAbs(r.Canonical)) {
			return bad()
		}
		return r, nil
	}
	if r.Class > p.Irreversible || q.Op != p.Decide && q.Op != p.Upload || q.Op == p.Decide && r.Stage == p.Absent || r.Word != p.Absent {
		return bad()
	}
	if r.Decision == p.Approval {
		if r.Code != p.Understood || r.Detail != 0 || r.Ticket != p.Absent {
			return bad()
		}
	} else if r.Code == p.RunsUnasked {
		n := len(q.Server.Runs)
		if q.Op == p.Upload {
			n = len(q.Server.Uploads)
		}
		if int(r.Detail) >= n || r.Ticket != p.Absent {
			return bad()
		}
	} else if r.Code != p.Understood || r.Detail != 0 || int(r.Ticket) >= len(q.Tickets) {
		return bad()
	}
	return r, nil
}
