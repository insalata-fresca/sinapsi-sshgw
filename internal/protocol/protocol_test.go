package protocol

import (
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func must(t *testing.T) func([]byte, error) []byte {
	return func(b []byte, err error) []byte {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
}

// Every message survives a round trip, and every shorter or longer spelling
// of it is refused.
func TestRoundTrip(t *testing.T) {
	enc := must(t)
	rules := [32]byte{1}
	policy := WritePolicy{Prefixes: []string{}, Tokens: []string{"x"}, Units: []string{"demo"}, Roots: []string{"/srv/demo"}}
	commands := CommandsQuestion{"ls /srv", "/srv", []string{"/srv/**"}, nil, [][]string{{"ls", "/srv"}, {"head", ""}}}
	writes := WritesQuestion{"touch /srv/demo/a", "", Approval, nil, []string{"/x"}, policy}
	uploads := UploadsQuestion{"/srv/a", []string{"/srv/**"}, nil, []string{"w"}}
	parents := ParentsQuestion{"/srv/a/b", "/srv/a", []string{"/srv"}, nil}
	classes := CommandsAnswer{true, "/a", false, "", []StageAnswer{{ClassRead, ""}, {ClassSecret, "no"}}}
	changed := WritesAnswer{true, "", true, []ChangedPath{{"/srv/demo/a", true}}}
	hello := Hello{Version, "go", "1.0", rules, MaxFrame, Ops}

	for _, tc := range []struct {
		name   string
		body   []byte
		decode func([]byte) (any, error)
		want   any
	}{
		{"commands question", enc(commands.Encode())[1:], func(b []byte) (any, error) { return DecodeCommandsQuestion(b) }, commands},
		{"writes question", enc(writes.Encode())[1:], func(b []byte) (any, error) { return DecodeWritesQuestion(b) }, writes},
		{"uploads question", enc(uploads.Encode())[1:], func(b []byte) (any, error) { return DecodeUploadsQuestion(b) }, uploads},
		{"parents question", enc(parents.Encode())[1:], func(b []byte) (any, error) { return DecodeParentsQuestion(b) }, parents},
		{"commands answer", enc(classes.Encode()), func(b []byte) (any, error) { return DecodeCommands(b, 2) }, classes},
		{"writes answer", enc(changed.Encode()), func(b []byte) (any, error) { return DecodeWrites(b) }, changed},
		{"hello answer", enc(hello.Encode()), func(b []byte) (any, error) { return DecodeHello(b) }, hello},
		{"names answer", NamesAnswer(5), func(b []byte) (any, error) { return DecodeNames(b) }, byte(5)},
		{"flag answer", FlagAnswer(true), func(b []byte) (any, error) { return DecodeFlag(b) }, true},
	} {
		got, err := tc.decode(tc.body)
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: got %#v, %v", tc.name, got, err)
		}
		for n := range tc.body {
			if _, err := tc.decode(tc.body[:n:n]); err == nil {
				t.Errorf("%s: accepted %d of %d bytes", tc.name, n, len(tc.body))
			}
		}
		if _, err := tc.decode(append(bytes.Clone(tc.body), 0)); err == nil {
			t.Errorf("%s: accepted an extra byte", tc.name)
		}
	}
}

func TestLimits(t *testing.T) {
	long := strings.Repeat("a", MaxCommand+1)
	if _, err := WordsRequest(long); !errors.Is(err, ErrLimit) {
		t.Error("long command:", err)
	}
	if _, err := PathsRequest("/a", Lists{Deny: make([]string, MaxStage1Globs), Allow: []string{"/a"}}); !errors.Is(err, ErrLimit) {
		t.Error("too many globs:", err)
	}
	stage := make([]string, MaxWords+1)
	if _, err := (CommandsQuestion{Stages: [][]string{stage}}).Encode(); !errors.Is(err, ErrLimit) {
		t.Error("too many words:", err)
	}
	if _, err := (CommandsQuestion{Stages: [][]string{{}}}).Encode(); !errors.Is(err, ErrMalformed) {
		t.Error("empty stage:", err)
	}
}

// A verdict that contradicts itself never reaches the gateway.
func TestVerdictCombinations(t *testing.T) {
	accepted := 0
	for d := range byte(4) {
		for tier := range byte(5) {
			for kind := range byte(4) {
				for cause := range byte(6) {
					for _, lex := range []byte{0, 1, maxLexCode, maxLexCode + 1} {
						for _, stage := range [][]byte{{0, 0}, {0, MaxStages}, {0xFF, 0xFF}} {
							v, err := DecodeVerdict(append([]byte{0, d, tier, kind, cause, lex}, stage...))
							if err != nil {
								continue
							}
							accepted++
							if v.Decision == Allow && (v.Tier != TierRead || v.DenyKind != DenyNone || v.Cause != CauseStages || v.LexCode != 0 || v.Decisive != NoStage) {
								t.Errorf("accepted %+v", v)
							}
						}
					}
				}
			}
		}
	}
	// 1 allow, 2 approvals, 2 stage denials, 3 classification prechecks,
	// 2 kinds for lexer code 1 and only secret for code 11.
	if accepted != 11 {
		t.Errorf("%d combinations accepted", accepted)
	}
}

func TestCanonicalPath(t *testing.T) {
	for path, want := range map[string]bool{
		"/": true, "/a": true, "/a/b": true, "": false, "a": false, "//": false, "/a/": false, "/a//b": false, "/a/../b": false, "/.": false, "/\xff": false,
	} {
		if canonicalPath(path) != want {
			t.Errorf("%q", path)
		}
	}
}

func FuzzDecoders(f *testing.F) {
	f.Add([]byte{0, 0, 0}, 1)
	f.Fuzz(func(t *testing.T, b []byte, n int) {
		if q, err := DecodeCommandsQuestion(b); err == nil {
			if out, err := q.Encode(); err != nil || !bytes.Equal(out[1:], b) {
				t.Errorf("commands question: %x became %x, %v", b, out, err)
			}
		}
		if q, err := DecodeWritesQuestion(b); err == nil {
			if out, err := q.Encode(); err != nil || !bytes.Equal(out[1:], b) {
				t.Errorf("writes question: %x became %x, %v", b, out, err)
			}
		}
		if a, err := DecodeCommands(b, n); err == nil {
			if out, err := a.Encode(); err != nil || !bytes.Equal(out, b) {
				t.Errorf("commands answer: %x became %x, %v", b, out, err)
			}
		}
		if a, err := DecodeWrites(b); err == nil {
			if out, err := a.Encode(); err != nil || !bytes.Equal(out, b) {
				t.Errorf("writes answer: %x became %x, %v", b, out, err)
			}
		}
		if h, err := DecodeHello(b); err == nil {
			if out, err := h.Encode(); err != nil || !bytes.Equal(out, b) {
				t.Errorf("hello: %x became %x, %v", b, out, err)
			}
		}
		_, _, _ = DecodePaths(b)
		_, _ = DecodeWords(b)
		_, _ = DecodeVerdict(b)
		_, _ = DecodeNames(b)
		_, _ = DecodeFlag(b)
	})
}

func TestImpossibleReplies(t *testing.T) {
	for _, v := range [][]byte{
		{0, Deny, TierUnknown, DenySecretPath, CauseInvalidUTF8, 0, 255, 255},
		{0, Deny, TierUnknown, DenySecretPath, CauseBlank, 0, 255, 255},
		{0, Deny, TierUnknown, DenySecretPath, CauseNoStages, 0, 255, 255},
		{0, Deny, TierUnknown, DenyClassification, CauseWords, 11, 255, 255},
	} {
		if _, err := DecodeVerdict(v); err != ErrMalformed {
			t.Errorf("accepted verdict %x", v)
		}
	}
	for _, l := range [][]byte{{0, 1, 'x'}, {0, 2, 0}, {0, 2, 'x'}, {0, 8, 0}, {0, 8, 'x'}, {0, 11, 'x'}} {
		if _, err := DecodeWords(l); err != ErrMalformed {
			t.Errorf("accepted words %x", l)
		}
	}
	for _, l := range [][]byte{{0, 1, 0}, {0, 2, '$'}, {0, 2, 96}, {0, 8, '<'}, {0, 8, '\n'}} {
		if _, err := DecodeWords(l); err != nil {
			t.Errorf("refused words %x", l)
		}
	}
	for _, c := range []byte("*?[]") {
		if _, _, err := DecodePaths([]byte{0, 0, 0, 2, '/', c}); err != ErrMalformed {
			t.Errorf("accepted wildcard %c", c)
		}
	}
	for _, a := range []WritesAnswer{
		{IsWrite: true},
		{IsWrite: true, PathsKnown: true, Paths: []ChangedPath{{Path: ""}}},
		{IsWrite: true, PathsKnown: true, Paths: []ChangedPath{{Path: "/one"}, {Path: "two"}}},
	} {
		if _, err := DecodeWrites(must(t)(a.Encode())); err != ErrMalformed {
			t.Errorf("accepted writes %+v", a)
		}
	}
}
