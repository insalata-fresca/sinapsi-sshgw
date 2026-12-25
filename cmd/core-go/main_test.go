package main

import (
	"bytes"
	"encoding/binary"
	"testing"

	p "github.com/insalata-fresca/sinapsi-sshgw/internal/protocol"
	"github.com/insalata-fresca/sinapsi-sshgw/rules"
)

func TestServe(t *testing.T) {
	frame := func(b []byte) []byte { return append(binary.BigEndian.AppendUint32(nil, uint32(len(b))), b...) }
	h := p.HelloRequest(rules.Digest)
	reply, err := (p.Hello{Protocol: p.Version, Name: "go", Version: "1", Rules: rules.Digest, MaxFrame: p.MaxFrame, Ops: p.Ops}).Encode()
	if err != nil {
		t.Fatal(err)
	}
	valid := append(frame([]byte{byte(p.OpNames)}), frame(h)...)
	want := append(frame([]byte{byte(p.StatusMalformed)}), frame(reply)...)
	for _, tail := range [][]byte{nil, {0}, {0, 0, 0, 0}, {0, 4, 0, 1}, frame(h)[:10]} {
		code := 0
		if tail != nil {
			code = 2
		}
		var out bytes.Buffer
		if got := serve(bytes.NewReader(append(valid, tail...)), &out); got != code || !bytes.Equal(out.Bytes(), want) {
			t.Fatalf("tail size %d, exit %d, output size %d", len(tail), got, out.Len())
		}
	}
}
