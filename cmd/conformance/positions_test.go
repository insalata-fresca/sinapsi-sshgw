//go:build linux

package main

import (
	"bytes"
	"testing"
)

func TestDecisiveEntries(t *testing.T) {
	for _, f := range fields() {
		v := repeat("/other", f.limit)
		neutral := reference(f.encode(v))
		if neutral[0] != 0 {
			t.Errorf("%s %s neutral status %d", f.op, f.name, neutral[0])
		}
		for _, i := range indices(f.limit) {
			v[i] = f.hit
			got := reference(f.encode(v))
			if got[0] != 0 || bytes.Equal(got, neutral) {
				t.Errorf("%s %s entry %d has no effect", f.op, f.name, i+1)
				break
			}
			v[i] = "/other"
		}
	}
}
