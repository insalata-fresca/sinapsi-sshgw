package corev3

import (
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"strings"
)

type Request struct {
	Op                                              byte
	Protocol                                        uint16
	TableID                                         [32]byte
	Table                                           Table
	Policy                                          Policy
	Server                                          Server
	Context                                         string
	Now                                             uint64
	Tickets                                         []Ticket
	Directory, Command, Path, Content, File, Parent string
}
type Response struct {
	Status        byte
	Protocol      uint16
	Name, Version string
	MaxFrame      uint32
	Ops           []byte
	TableID       [32]byte
	Nodes         uint16
	Answer
}

// RowsFor preserves table order and returns each selected row once.
func (t Table) RowsFor(command string) Table {
	stages, _, _ := Words(command)
	verbs := make(map[string]bool, len(stages))
	for _, stage := range stages {
		word := stage[0]
		verbs[word[strings.LastIndexByte(word, '/')+1:]] = true
	}
	selected := Table{VerbDirs: t.VerbDirs}
	for _, n := range t.Nodes {
		if verbs[n.Path[0]] {
			selected.Nodes = append(selected.Nodes, n)
		}
	}
	return selected
}

// Run formats an already approved command for a POSIX shell.
func Run(directory, command string) string {
	if directory == "" {
		return command
	}
	quoted := "'" + strings.ReplaceAll(directory, "'", "'\\''") + "'"
	return "cd -- " + quoted + " && { " + command + " ; }"
}

// CheckRuns uses the complete validated table at startup. The wire may
// carry only a subset of that table, so decoding does not call this check.
func CheckRuns(table Table, entries []RunEntry) error {
	nodes := make(map[string]*Node, len(table.Nodes))
	for i := range table.Nodes {
		n := &table.Nodes[i]
		nodes[strings.Join(n.Path, " ")] = n
	}
	for i, entry := range entries {
		if len(entry.Words) == 0 || entry.Effect < 1 || entry.Effect > 2 {
			return fmt.Errorf("runs[%d]: invalid path or effect", i)
		}
		var last *Node
		var effect byte
		for j := range entry.Words {
			prefix := entry.Words[:j+1]
			last = nodes[strings.Join(prefix, " ")]
			if last == nil || !slices.Equal(last.Path, prefix) ||
				j+1 < len(entry.Words) && last.Kind != Group ||
				j+1 == len(entry.Words) && last.Kind != Leaf && last.Flags&Bare == 0 {
				return fmt.Errorf("runs[%d]: invalid chain", i)
			}
			effect = max(effect, last.Effect)
		}
		canFill, needsValue := false, false
		for _, name := range entry.Options {
			o := option(last, name)
			if o == nil {
				return fmt.Errorf("runs[%d]: missing option on last node", i)
			}
			effect = max(effect, o.Effect)
			canFill = canFill || o.Flags&FillsFirst != 0
			needsValue = needsValue || o.Mode != None && o.Mode != Optional
		}
		if effect == 0 || effect > entry.Effect {
			return fmt.Errorf("runs[%d]: no covered write", i)
		}
		if len(entry.Args) == 0 && (needsValue || last.Min != 0 && !(last.Min == 1 && canFill)) {
			return fmt.Errorf("runs[%d]: missing argument globs", i)
		}
	}
	return nil
}

func (d *codec) flag(f *bool) {
	var v byte
	if *f {
		v = 1
	}
	d.u8(&v, 1)
	if d.read {
		*f = v == 1
	}
}
func (d *codec) u64(v *uint64) {
	var b [8]byte
	binary.BigEndian.PutUint64(b[:], *v)
	d.raw(b[:])
	if d.read {
		*v = binary.BigEndian.Uint64(b[:])
	}
}
func (d *codec) server(s *Server) {
	d.strings(&s.Words, 256, 256)
	d.strings(&s.Units, 256, 256)
	d.strings(&s.Roots, 256, 256)
	d.flag(&s.Only)
	sequence(d, &s.Writes, 256, func(w *[]string) { d.strings(w, 4, 256) })
	sequence(d, &s.Runs, 64, func(r *RunEntry) {
		d.strings(&r.Words, 4, 256)
		d.u8(&r.Effect, 255)
		d.strings(&r.Options, 32, 64)
		d.strings(&r.Args, 32, 256)
	})
	d.strings(&s.Uploads, 256, 256)
	if d.v4 {
		d.strings(&s.Disks, 256, 256)
	} else {
		d.only4(len(s.Disks) > 0)
	}
}
func (d *codec) request(q *Request) byte {
	d.op(&q.Op)
	if d.malformed {
		return Malformed
	}
	switch q.Op {
	case Hello:
		d.u16(&q.Protocol)
		d.raw(q.TableID[:])
		return d.status()
	case TableOp, Decide, File, Upload, Parent:
	default:
		return UnknownOpcode
	}
	d.raw(q.TableID[:])
	if q.Op == TableOp || q.Op == Decide {
		d.table(&q.Table)
	}
	if q.Op != TableOp {
		d.policy(&q.Policy)
		d.server(&q.Server)
	}
	if q.Op == Decide || q.Op == Upload {
		d.str(&q.Context, 1024)
		d.u64(&q.Now)
		sequence(d, &q.Tickets, 64, func(t *Ticket) {
			d.u8(&t.Kind, 2)
			if t.Kind == 0 {
				d.malformed = true
			}
			d.str(&t.Context, 1024)
			d.str(&t.Directory, 1024)
			d.str(&t.Text, 8192)
			d.u64(&t.Expires)
			d.flag(&t.Used)
		})
	}
	switch q.Op {
	case Decide:
		d.str(&q.Directory, 1024)
		d.str(&q.Command, 8192)
	case File:
		d.str(&q.Path, 4096)
	case Upload:
		d.str(&q.Path, 4096)
		d.str(&q.Content, 1024)
	case Parent:
		d.str(&q.File, 4096)
		d.str(&q.Parent, 4096)
	}
	if status := d.status(); status != OK {
		return status
	}
	if q.Op == TableOp || q.Op == Decide {
		bad := false
		q.Table.Problems(func(int, string) { bad = true })
		if bad {
			return BadTable
		}
	}
	if q.Op != TableOp {
		if !q.Policy.Valid() {
			return BadPolicy
		}
		if !q.Server.valid() {
			return BadServer
		}
	}
	return OK
}
func EncodeRequest(q Request) ([]byte, error) { return encodeRequest(codec{}, q) }
func encodeRequest(d codec, q Request) ([]byte, error) {
	if status := d.request(&q); status != OK {
		return nil, fmt.Errorf("request status %d", status)
	}
	return d.buf, nil
}
func DecodeRequest(body []byte) (Request, byte) { return decodeRequest(codec{}, body) }
func decodeRequest(d codec, body []byte) (Request, byte) {
	if len(body) > MaxFrame {
		return Request{}, LimitExceeded
	}
	d.read, d.buf = true, body
	var q Request
	status := d.request(&q)
	return q, status
}
func label(s string) bool {
	if len(s) < 1 || len(s) > 64 {
		return false
	}
	for i := range s {
		if !letter(s[i]) && !digit(s[i]) && !strings.ContainsRune("._+-", rune(s[i])) {
			return false
		}
	}
	return true
}
func (d *codec) response(op byte, r *Response) error {
	d.u8(&r.Status, BadServer)
	if r.Status == OK {
		if op == Hello {
			d.u16(&r.Protocol)
			d.str(&r.Name, 64)
			d.str(&r.Version, 64)
			d.raw(r.TableID[:])
			var size [4]byte
			binary.BigEndian.PutUint32(size[:], r.MaxFrame)
			d.raw(size[:])
			if d.read {
				r.MaxFrame = binary.BigEndian.Uint32(size[:])
			}
			sequence(d, &r.Ops, 5, func(b *byte) { d.u8(b, 255) })
			protocol, ops := d.version()
			if r.Protocol != protocol || !label(r.Name) || !label(r.Version) || r.TableID != [32]byte{} || r.MaxFrame != MaxFrame || !slices.Equal(r.Ops, ops) {
				d.malformed = true
			}
		} else {
			d.raw(r.TableID[:])
			if op == TableOp {
				d.u16(&r.Nodes)
				if r.Nodes > 1024 {
					d.malformed = true
				}
			} else {
				d.u8(&r.Decision, Allow)
				d.u8(&r.Class, Secret)
				d.u8(&r.Code, 255)
				d.u8(&r.Detail, 255)
				d.u16(&r.Stage)
				d.u16(&r.Word)
				d.u16(&r.Ticket)
				if CodeName(r.Code) == "" || !d.v4 && (r.Code == ValuesDiffer || r.Code == ExcludedOption) || r.Stage != Absent && r.Stage >= 16 || r.Word != Absent && r.Word >= 256 || r.Ticket != Absent && r.Ticket >= 64 {
					d.malformed = true
				}
				switch op {
				case Decide:
					sequence(d, &r.Checks, 256, d.check)
				case File:
					d.str(&r.Canonical, 4096)
				case Upload, Parent:
				default:
					d.malformed = true
				}
				if r.Decision == Deny && (len(r.Checks) > 0 || r.Ticket != Absent) || r.Decision != Allow && r.Canonical != "" {
					d.malformed = true
				}
			}
		}
	}
	if d.status() != OK {
		return errors.New("invalid response")
	}
	return nil
}
func EncodeResponse(op byte, r Response) ([]byte, error) { return encodeResponse(codec{}, op, r) }
func encodeResponse(d codec, op byte, r Response) ([]byte, error) {
	if err := d.response(op, &r); err != nil {
		return nil, err
	}
	return d.buf, nil
}
func DecodeResponse(op byte, body []byte) (Response, error) {
	return decodeResponse(codec{}, op, body)
}
func decodeResponse(d codec, op byte, body []byte) (Response, error) {
	d.read, d.buf = true, body
	var r Response
	if err := d.response(op, &r); err != nil {
		return Response{}, err
	}
	return r, nil
}

// Core answers a question of protocol 3.
func Core(body []byte) []byte { return respond(codec{}, body) }
func respond(d codec, body []byte) []byte {
	q, status := decodeRequest(d, body)
	if status != OK {
		return []byte{status}
	}
	r := Response{TableID: q.TableID}
	switch q.Op {
	case Hello:
		protocol, ops := d.version()
		r = Response{Protocol: protocol, Name: "go", Version: fmt.Sprintf("%d.0", protocol), MaxFrame: MaxFrame, Ops: ops}
	case TableOp:
		r.Nodes = uint16(len(q.Table.Nodes))
	default:
		r.Answer, _ = Explain(q)
	}
	b, err := encodeResponse(d, q.Op, r)
	if err != nil {
		return []byte{Malformed}
	}
	return b
}
