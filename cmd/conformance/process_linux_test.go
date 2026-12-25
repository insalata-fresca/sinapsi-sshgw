//go:build linux

package main

import (
	"bytes"
	"os"
	"testing"
	"time"

	p "github.com/insalata-fresca/sinapsi-sshgw/internal/protocol"
	"github.com/insalata-fresca/sinapsi-sshgw/rules"
)

func TestStreams(t *testing.T) {
	if _, err := os.Stat("../../dist/core-go"); err != nil {
		t.Skip("build core-go in dist first")
	}
	if err := adopt(); err != nil {
		t.Fatal(err)
	}
	x, err := openCore("../../dist/core-go", "")
	if err != nil {
		t.Fatal(err)
	}
	defer x.file.Close()
	for _, tail := range [][]byte{nil, {0, 0}, {0, 0, 0, 0}, {0, 0, 0, 2, 1}} {
		c, err := x.start(time.Now().Add(5 * time.Second))
		if err != nil {
			t.Fatal(err)
		}
		q := p.HelloRequest(rules.Digest)
		got, err := c.exchange(q, true)
		h, e := p.DecodeHello(got)
		if err != nil || e != nil || h.Rules != rules.Digest {
			c.stop()
			t.Fatalf("hello: %v %v", err, e)
		}
		again, err := c.exchange(q, false)
		code := 0
		if tail != nil {
			code = 2
		}
		ok := err == nil && bytes.Equal(again, got) && c.finish(tail, code, true)
		if !c.stop() || !ok {
			t.Fatal("stream failure")
		}
	}
}
