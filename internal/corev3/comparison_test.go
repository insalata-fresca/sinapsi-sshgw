package corev3

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

// Responses from 407665d, with empty runs and uploads inserted in the requests.
// Include both directions of the wire so changes to the generator are visible.
// Questions for a file with a control character are left out: the third issue of the text refuses them.
func TestRandomPolicyQuestions(t *testing.T) {
	if testing.Short() {
		t.Skip("long differential corpus")
	}
	h, refused := sha256.New(), 0
	randomPolicyQuestions(t, 300000, func(body []byte) {
		answer := Core(body)
		if !bytes.Equal(answer, Core(body)) {
			t.Fatal("Q7: repeated question changed the answer")
		}
		if answer[0] != OK {
			t.Fatalf("status %d", answer[0])
		}
		if q, _ := DecodeRequest(body); q.Op == File && control(q.Path) {
			refused++
			if answer[33] != Deny || answer[34] != Unknown || answer[35] != ControlCharacter {
				t.Fatalf("control character: % x", answer[33:])
			}
			return
		}
		for _, v := range [][]byte{body, answer} {
			h.Write(binary.BigEndian.AppendUint32(nil, uint32(len(v))))
			h.Write(v)
		}
	})
	if refused < 50000 {
		t.Fatal(refused)
	}
	got := fmt.Sprintf("%x", h.Sum(nil))
	if got != "5f7b8b1ba3d597e7765a554fc593e47df44ce1ac1ceaa0eaedac5793ebd816c9" {
		t.Fatalf("407665d corpus differs: %s", got)
	}
}

func randomPolicyQuestions(t *testing.T, count int, visit func([]byte)) {
	rng := rand.New(rand.NewSource(6182026))
	pick := func(a ...string) string { return a[rng.Intn(len(a))] }
	random := func(n int, alphabet []string) string {
		var b strings.Builder
		for i := 0; i < n; i++ {
			b.WriteString(pick(alphabet...))
		}
		return b.String()
	}
	letters := []string{"a", "B", "K", "K", "İ", "Σ", "𐐀", "😀", ".", "z", "9", "U", "u", "é"}
	pieces := append([]string{"*", "?", "**", "*?**", "**?*", "***", "/", "/", "\n"}, letters...)
	for i := 0; i < count; i++ {
		word := random(1+rng.Intn(8), letters)
		dir := pick("", "/", "/Area", "/K/😀", "/Area/B")
		path := pick("/", "/Area/", "/Area/../", "/Area/./", "/Area//", "/d/") + word + pick("", "/x", "", ".", "/../B")
		glob := func() string {
			switch rng.Intn(8) {
			case 0:
				return random(rng.Intn(7), []string{"*", "?", "**"})
			case 1:
				return pick("**", "**/", "/~/", "/Area/", "*?**") + word + pick("", "**", "?*", "*?**", "/*")
			case 2:
				return path
			case 3:
				return "**" + random(rng.Intn(4), pieces) + "**"
			default:
				return random(rng.Intn(10), pieces)
			}
		}
		p := Policy{Protected: []string{glob(), glob()}, GlobalDeny: []string{glob()}, Deny: []string{glob()}, GlobalAllowOverride: []string{glob()}}
		if rng.Intn(4) == 0 {
			p.Allow = []string{glob()}
		}
		if rng.Intn(4) == 0 {
			p.Safe = []string{"/area/b", "/~/a", "/k"}
		}
		q := Request{Policy: p, Op: Decide}
		switch i % 10 {
		case 0, 1, 2:
			q.Op = File
			q.Path = path + pick("", "\n", "\n\n", "\nX")
		case 3:
			q.Op = Upload
			q.Path = "/Area/" + pick("a", "B", "z9", word)
			q.Policy.NoUpload = []string{glob()}
		case 4:
			q.Op = Parent
			q.File = "/Area/" + pick("a", "B", "z9", word)
			q.Parent = "/Area"
			q.Server.Roots = []string{"/Area"}
			q.Policy.Writable = []string{glob()}
			q.Policy.NoWrite = []string{glob()}
		default:
			n := leaf("demo", Arg{Kind: Path, Flags: Target})
			n.Flags = DashDash
			if i%10 == 5 {
				n.Flags |= Recurses
				q.Policy.Walk = []string{glob()}
			}
			q.Table.Nodes = []Node{n}
			q.Directory = dir
			q.Command = "demo -- '" + pick(word, path, "./"+word, "../"+word, word+"="+path, word+"@"+word, "-a"+word+":"+path, "-K"+word, "X://"+word, "X:///"+word, word+"/./"+word) + "'"
			if rng.Intn(4) == 0 {
				q.Server.Words = []string{pick("k", "é", "a", "aB", word)}
			}
		}
		body, err := EncodeRequest(q)
		if err != nil {
			t.Fatal(err)
		}
		visit(body)
	}
}

// The required literal can cross a join, including one created by cleaning.
func joinedQuestions(t *testing.T, visit func([]byte)) {
	t.Helper()
	for _, tc := range []struct{ dir, word, glob string }{
		{"/Area/B", "file", "**ea/b/FI**"},
		{"/Area/K", "Σ", "**K/σ"},
		{"/Area/B", "../file", "**ea/FI**"},
		{"/Area", "K=name", "**ea/nam?"},
		{"", "part/file", "/PART/**"},
		{"", "leaf", "/~/*eaf"},
		{"", "leaf", "**~/le**"},
		{"", "K=name", "/~/name"},
		{"", "abc", "**?*"},
	} {
		q := Request{Op: Decide, Directory: tc.dir, Command: "demo " + tc.word, Policy: Policy{Protected: []string{tc.glob}}, Table: Table{Nodes: []Node{leaf("demo", Arg{Kind: Text})}}}
		b, err := EncodeRequest(q)
		if err != nil {
			t.Fatal(err)
		}
		visit(b)
	}
}
func TestJoinedLiterals(t *testing.T) {
	joinedQuestions(t, func(b []byte) {
		r, err := DecodeResponse(Decide, Core(b))
		if err != nil || r.Status != OK || r.Code != NetRefused || r.Word != 1 {
			q, _ := DecodeRequest(b)
			t.Fatalf("%q %q %q: %+v %v", q.Directory, q.Command, q.Policy.Protected, r, err)
		}
	})
}
