// Package core says what each stage of a shell pipeline does, according to the
// table that comes with the question. Section numbers refer to commands-spec.md.
package core

import "encoding/binary"

// status is the first byte of a response (section 7.3).
type status = uint8

const (
	statusOK            status = 0x00
	statusMalformed     status = 0x01
	statusUnknownOpcode status = 0x02
	statusLimitExceeded status = 0x03
	statusBadTable      status = 0x04
)

const opClassify = 0x01

// noWord is the word index of an entry that no single word caused.
const noWord = 0xFFFF

const flagRecursive = 1 << 0

// entry is the answer for one stage (section 2).
type entry struct {
	class  class
	code   code
	detail uint8
	word   int
	paths  []path
}

// path names the bytes of a word from offset to its end.
type path struct {
	word, offset int
	flags        uint8
}

// Answer maps one request body to one response body. It is a pure function and
// is defined for every body.
func Answer(body []byte) []byte {
	if len(body) == 0 {
		return []byte{statusMalformed} // the wrapper never sends this
	}
	if body[0] != opClassify {
		return []byte{statusUnknownOpcode}
	}
	t, stages, ok := decode(string(body[1:]))
	switch {
	case !ok:
		return []byte{statusMalformed}
	case !withinLimits(t, stages):
		return []byte{statusLimitExceeded}
	case !t.valid():
		return []byte{statusBadTable}
	}
	response := appendCount([]byte{statusOK}, len(stages))
	for pos, words := range stages {
		response = classify(t, words, pos).appendTo(response)
	}
	return response
}

func (e entry) appendTo(b []byte) []byte {
	b = append(b, e.class, e.code, e.detail)
	b = appendCount(b, e.word)
	b = appendCount(b, len(e.paths))
	for _, p := range e.paths {
		b = appendCount(b, p.word)
		b = appendCount(b, p.offset)
		b = append(b, p.flags)
	}
	return b
}

// appendCount appends a u16. The limits of section 7.4 keep every number of a
// response below 0x10000.
func appendCount(b []byte, n int) []byte {
	return binary.BigEndian.AppendUint16(b, uint16(n))
}
