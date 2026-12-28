package commands

import (
	"encoding/binary"
	"fmt"
)

func appendBytes(b []byte, s string) []byte {
	b = binary.BigEndian.AppendUint16(b, uint16(len(s)))
	return append(b, s...)
}

func appendArg(b []byte, a Arg) []byte {
	b = append(b, a.Kind, a.Flags)
	b = appendBytes(b, a.Seps)
	b = binary.BigEndian.AppendUint16(b, uint16(len(a.Words)))
	for _, w := range a.Words {
		b = appendBytes(b, w)
	}
	return b
}

func encodeRequest(t Table, stages [][]string) []byte {
	var b []byte
	b = append(b, OpAnalyze)
	b = binary.BigEndian.AppendUint16(b, uint16(len(t.VerbDirs)))
	for _, vd := range t.VerbDirs {
		b = appendBytes(b, vd)
	}
	b = binary.BigEndian.AppendUint16(b, uint16(len(t.Nodes)))
	for _, n := range t.Nodes {
		b = binary.BigEndian.AppendUint16(b, uint16(len(n.Path)))
		for _, pw := range n.Path {
			b = appendBytes(b, pw)
		}
		b = append(b, n.Kind, n.Effect, n.Flags)
		b = binary.BigEndian.AppendUint16(b, n.Min)
		b = binary.BigEndian.AppendUint16(b, n.Max)
		b = binary.BigEndian.AppendUint16(b, uint16(len(n.Slots)))
		for _, s := range n.Slots {
			b = appendArg(b, s)
		}
		b = binary.BigEndian.AppendUint16(b, uint16(len(n.Options)))
		for _, o := range n.Options {
			b = appendBytes(b, o.Name)
			b = append(b, o.Mode, o.Effect, o.Flags)
			if o.Mode != ModeNone {
				b = appendArg(b, o.Arg)
			}
		}
	}
	b = binary.BigEndian.AppendUint16(b, uint16(len(stages)))
	for _, st := range stages {
		b = binary.BigEndian.AppendUint16(b, uint16(len(st)))
		for _, w := range st {
			b = appendBytes(b, w)
		}
	}
	return b
}

func decodeResponse(body []byte) (uint8, []StageResult, error) {
	if len(body) == 0 {
		return 0, nil, fmt.Errorf("empty response")
	}
	status := body[0]
	if status != StatusOK {
		if len(body) != 1 {
			return status, nil, fmt.Errorf("non-OK status %d has length %d", status, len(body))
		}
		return status, nil, nil
	}
	if len(body) < 3 {
		return status, nil, fmt.Errorf("short OK response")
	}
	pos := 1
	count := int(binary.BigEndian.Uint16(body[pos : pos+2]))
	pos += 2
	entries := make([]StageResult, count)
	for i := 0; i < count; i++ {
		if pos+7 > len(body) {
			return status, nil, fmt.Errorf("truncated entry %d", i)
		}
		e := StageResult{
			Class:  body[pos],
			Code:   body[pos+1],
			Detail: body[pos+2],
			Word:   binary.BigEndian.Uint16(body[pos+3 : pos+5]),
		}
		pCount := int(binary.BigEndian.Uint16(body[pos+5 : pos+7]))
		pos += 7
		if pCount > 0 {
			e.Paths = make([]PathEntry, pCount)
			for j := 0; j < pCount; j++ {
				if pos+5 > len(body) {
					return status, nil, fmt.Errorf("truncated path %d in entry %d", j, i)
				}
				e.Paths[j] = PathEntry{
					Word:   binary.BigEndian.Uint16(body[pos : pos+2]),
					Offset: binary.BigEndian.Uint16(body[pos+2 : pos+4]),
					Flags:  body[pos+4],
				}
				pos += 5
			}
		}
		entries[i] = e
	}
	if pos != len(body) {
		return status, nil, fmt.Errorf("trailing %d bytes in OK response", len(body)-pos)
	}
	return status, entries, nil
}

func frameBytes(body []byte) []byte {
	out := make([]byte, 4+len(body))
	binary.BigEndian.PutUint32(out[:4], uint32(len(body)))
	copy(out[4:], body)
	return out
}

func cloneTable(t Table) Table {
	out := Table{
		VerbDirs: append([]string(nil), t.VerbDirs...),
		Nodes:    make([]Node, len(t.Nodes)),
	}
	for i, n := range t.Nodes {
		nc := n
		nc.Path = append([]string(nil), n.Path...)
		nc.Slots = make([]Arg, len(n.Slots))
		for j, s := range n.Slots {
			sc := s
			sc.Words = append([]string(nil), s.Words...)
			nc.Slots[j] = sc
		}
		nc.Options = make([]Option, len(n.Options))
		for j, o := range n.Options {
			oc := o
			oc.Arg.Words = append([]string(nil), o.Arg.Words...)
			nc.Options[j] = oc
		}
		out.Nodes[i] = nc
	}
	return out
}
