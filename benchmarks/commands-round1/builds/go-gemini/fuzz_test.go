package commands

import (
	"bytes"
	"encoding/binary"
	"math/rand"
	"reflect"
	"testing"
)

func FuzzProcess(f *testing.F) {
	f.Add([]byte{0x00})
	f.Add([]byte{0x01})
	f.Add([]byte{0x02})
	f.Add(encodeRequest(Table{}, nil))
	f.Add(encodeRequest(specTable(), [][]string{{"demo", "-ab", "--mode=fast", "/a"}, {"scan", "-r", "p", "d"}}))
	f.Add(encodeRequest(specTable(), [][]string{{"tool", "-C", "/a", "show", "--brief"}}))

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) == 0 || len(data) > MaxFrameLen {
			return
		}
		r1 := Process(data)
		r2 := Process(data)
		if !bytes.Equal(r1, r2) {
			t.Fatalf("nondeterministic Process output")
		}
		status, entries, err := decodeResponse(r1)
		if err != nil {
			t.Fatalf("invalid response frame: %v (resp=%x)", err, r1)
		}
		if status > StatusBadTable {
			t.Fatalf("invalid status %d", status)
		}
		if status == StatusOK {
			for _, e := range entries {
				if e.Class > ClassUnknown {
					t.Fatalf("invalid class %d", e.Class)
				}
				if e.Class <= ClassIrreversible && (e.Code != CodeUnderstood || e.Detail != 0 || e.Word != WordNone) {
					t.Fatalf("possible entry bad fields: %+v", e)
				}
				if e.Class >= ClassForbidden && len(e.Paths) != 0 {
					t.Fatalf("non-possible entry has paths: %+v", e)
				}
			}
		}
	})
}

func FuzzRun(f *testing.F) {
	f.Add([]byte{})
	f.Add(frameBytes([]byte{0x02}))
	f.Add(frameBytes(encodeRequest(Table{}, nil)))
	f.Add([]byte{0, 0, 0, 0})

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 65536 {
			return
		}
		var out bytes.Buffer
		code := Run(bytes.NewReader(data), &out)
		if code != 0 && code != 2 {
			t.Fatalf("unexpected exit code %d", code)
		}
		// Verify output consists solely of valid complete frames
		b := out.Bytes()
		pos := 0
		for pos < len(b) {
			if pos+4 > len(b) {
				t.Fatalf("truncated output frame length")
			}
			n := int(binary.BigEndian.Uint32(b[pos : pos+4]))
			pos += 4
			if n == 0 || pos+n > len(b) {
				t.Fatalf("invalid output frame body len=%d rem=%d", n, len(b)-pos)
			}
			if _, _, err := decodeResponse(b[pos : pos+n]); err != nil {
				t.Fatalf("invalid output frame payload: %v", err)
			}
			pos += n
		}
	})
}

func FuzzStructuredPromises(f *testing.F) {
	f.Add(int64(1), uint8(0))
	f.Add(int64(42), uint8(1))
	f.Add(int64(999), uint8(2))

	f.Fuzz(func(t *testing.T, seed int64, pos uint8) {
		rng := rand.New(rand.NewSource(seed))
		tbl := genValidTable(rng)
		stagePos := int(pos % 4)
		stages := make([][]string, stagePos+1)
		for i := range stages {
			stages[i] = genStageForTable(rng, tbl)
		}
		resp := Process(encodeRequest(tbl, stages))
		st, entries, err := decodeResponse(resp)
		if err != nil || st != StatusOK || len(entries) != len(stages) {
			t.Fatalf("invalid OK response: st=%d err=%v", st, err)
		}
		verifyStagePromises(t, tbl, stages[stagePos], stagePos, entries[stagePos])

		smaller := shrinkTable(rng, tbl)
		respS := Process(encodeRequest(smaller, stages))
		stS, entriesS, errS := decodeResponse(respS)
		if errS == nil && stS == StatusOK && entriesS[stagePos].Class != ClassUnknown {
			if !reflect.DeepEqual(entriesS[stagePos], entries[stagePos]) {
				t.Fatalf("P4 violation: T'=%+v T=%+v", entriesS[stagePos], entries[stagePos])
			}
		}
	})
}

func BenchmarkProcessSpecTable(b *testing.B) {
	req := encodeRequest(specTable(), [][]string{
		{"demo", "-ab", "--mode=fast", "--head=k=@/a", "/demo/a"},
		{"scan", "-r", "-e", "pat", "/demo/log", "/demo/etc"},
		{"tool", "-C", "/demo/a", "show", "--brief", "x"},
	})
	b.SetBytes(int64(len(req)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = Process(req)
	}
}

