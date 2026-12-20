package sshclient

import (
	"errors"
	"io"
	"testing"
)

func TestShellSingleQuote(t *testing.T) {
	for _, tt := range []struct{ input, want string }{
		{"/srv/plain", "'/srv/plain'"},
		{"/srv/a b", "'/srv/a b'"},
		{"/srv/$(printf sentinel)", "'/srv/$(printf sentinel)'"},
		{"/srv/`printf sentinel`", "'/srv/`printf sentinel`'"},
		{"/srv/a; printf sentinel", "'/srv/a; printf sentinel'"},
		{"a'b", "'a'\\''b'"},
		{"/srv/x'; printf sentinel #", "'/srv/x'\\''; printf sentinel #'"},
	} {
		t.Run(tt.input, func(t *testing.T) {
			if got := shellSingleQuote(tt.input); got != tt.want {
				t.Errorf("shellSingleQuote() = %q; want %q", got, tt.want)
			}
		})
	}
}

func TestCappedOutputStorage(t *testing.T) {
	const limit = 8192
	aborted := false
	output := cappedOutput{limit: limit, abort: func() { aborted = true }}
	chunk := make([]byte, 513)
	for i := 0; i < limit/len(chunk); i++ {
		if n, err := output.Write(chunk); n != len(chunk) || err != nil {
			t.Fatalf("write before cap accepted %d bytes: %v", n, err)
		}
	}
	n, err := output.Write(chunk)
	if n == len(chunk) || !errors.Is(err, io.ErrShortWrite) || !aborted {
		t.Fatalf("crossing cap accepted %d bytes, aborted=%v, error=%v", n, aborted, err)
	}
	if output.data.Len() != limit || output.data.Cap() != limit {
		t.Fatalf("captured len=%d cap=%d; want both equal to %d", output.data.Len(), output.data.Cap(), limit)
	}
}
