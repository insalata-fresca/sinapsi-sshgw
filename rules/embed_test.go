package rules

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	v "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
)

func TestSnapshot(t *testing.T) {
	s, err := Builtin()
	if err != nil || len(s.Sources) != 4 || len(s.Table.Nodes) == 0 {
		t.Fatal(err)
	}
	files, err := filepath.Glob("table/*.txt")
	if err != nil {
		t.Fatal(err)
	}
	extra := filepath.Join(t.TempDir(), "extra")
	if err := os.WriteFile(extra, []byte("# demo\n"), 0600); err != nil {
		t.Fatal(err)
	}
	files = append(files, extra)
	t.Setenv("SSHGW_RULES", strings.Join(files, ":"))
	got, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.New()
	for i, name := range files {
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		h.Write(b)
		if !strings.Contains(got.Sources[i], fmt.Sprintf("%x", sha256.Sum256(b))) {
			t.Fatal(name)
		}
	}
	if got.ID() != fmt.Sprintf("%x", h.Sum(nil)) || got.ID() == s.ID() {
		t.Fatal("wrong tableId")
	}
	t.Setenv("SSHGW_RULES", extra+":")
	if _, err := Load(); err == nil {
		t.Fatal("empty name accepted")
	}
}

// Compare the complete reply for every public example. The full-table
// interpreter is independent of the frame size and the gateway row selector.
func TestExampleRows(t *testing.T) {
	snapshot, err := Builtin()
	if err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob("table/*.txt")
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(data), "\n") {
			keyword, cmd, _ := strings.Cut(strings.TrimLeft(line, " "), " ")
			if keyword != "pass" && keyword != "refuse" {
				continue
			}
			q := v.Request{Op: v.Decide, Table: snapshot.Table, TableID: snapshot.TableID, Policy: snapshot.Policy, Command: cmd}
			a, _ := v.Explain(q)
			whole, err := v.EncodeResponse4(v.Decide, v.Response{TableID: q.TableID, Answer: a})
			if err != nil {
				t.Fatal(file, i+1, err)
			}
			q.Table = snapshot.Table.RowsFor(cmd)
			body, err := v.EncodeRequest4(q)
			if err != nil {
				t.Fatal(file, i+1, err)
			}
			if !bytes.Equal(whole, v.Core4(body)) {
				t.Errorf("%s:%d: selected rows changed the reply", file, i+1)
			}
			// Compare all answer fields across versions for every row that
			// protocol 3 can express. File checks gained a tag on the wire.
			if old, err := v.EncodeRequest(q); err == nil {
				legacy, err := v.DecodeResponse(v.Decide, v.Core(old))
				if err != nil {
					t.Fatal(file, i+1, err)
				}
				upgraded, err := v.EncodeResponse4(v.Decide, legacy)
				if err != nil || !bytes.Equal(upgraded, whole) {
					t.Errorf("%s:%d: protocol 4 changed a disk-free answer", file, i+1)
				}
				count++
			}
		}
	}
	if count == 0 {
		t.Fatal("no examples")
	}
	t.Logf("%d disk-free example replies compared across protocol versions", count)
}
