package corev3

import "testing"

// Section 9.5, file: the order of the refusals around a control character.
func TestFileControlCharacters(t *testing.T) {
	policy := Policy{Protected: []string{"/srv/demo/closed/**"}, GlobalDeny: []string{"**/*.db"}}
	server := Server{Words: []string{"other"}}
	for _, tc := range []struct {
		path               string
		class, code, value byte
	}{
		{"/srv/demo/a\nb", Unknown, ControlCharacter, 0},
		{"/srv/demo/closed/a\nb", Unknown, ControlCharacter, 0},
		{"/srv/demo/a\x00", Unknown, ControlCharacter, 0},
		{"/srv/demo/a\x1f", Unknown, ControlCharacter, 0},
		{"/srv/demo/a\x7f", Unknown, ControlCharacter, 0},
		{"/srv/demo/a\u0080", Unknown, ControlCharacter, 0},
		{"/srv/demo/a\u009f", Unknown, ControlCharacter, 0},
		{"\n", Unknown, ControlCharacter, 0},
		{"/srv/demo/other\n", Unknown, ControlCharacter, 0},
		{"/srv/demo/other", Forbidden, ServerWord, 0},
		{"/srv/demo/a ", Read, Understood, 0},
		{"/srv/demo/a~", Read, Understood, 0},
		{"/srv/demo/a\u00a0", Read, Understood, 0},
	} {
		a, _ := Explain(Request{Op: File, Path: tc.path, Policy: policy, Server: server})
		if a.Class != tc.class || a.Code != tc.code || a.Detail != tc.value || (a.Decision == Allow) != (tc.class == Read) || (a.Canonical != "") != (tc.class == Read) {
			t.Errorf("%q: %+v", tc.path, a)
		}
	}
	bad, _ := Explain(Request{Op: File, Path: "/srv/demo/\xff\n", Policy: policy, Server: server})
	if bad.Class != Secret || bad.Code != PathRefused || bad.Detail != 2 {
		t.Errorf("invalid text comes first: %+v", bad)
	}
}
