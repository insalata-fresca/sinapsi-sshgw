package sshclient

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"testing"
	"testing/iotest"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
	"golang.org/x/crypto/ssh"
)

type readerFunc func([]byte) (int, error)

func (f readerFunc) Read(p []byte) (int, error) { return f(p) }

// The phase must follow what was attempted, not what a write or the connection
// reported afterwards.
func TestUploadOutcome(t *testing.T) {
	// More than the SSH window, so that a write stops before the last byte.
	large := make([]byte, 8<<20)
	header := func(ch ssh.Channel) *bufio.Reader {
		r := bufio.NewReader(ch)
		for range 5 {
			_, _ = r.ReadString('\n')
		}
		return r
	}
	accept := func(req *ssh.Request) { _ = req.Reply(true, nil) }
	type server func(*ssh.ServerConn, ssh.Channel, *ssh.Request)
	refused := func(_ *ssh.ServerConn, _ ssh.Channel, req *ssh.Request) { _ = req.Reply(false, nil) }
	replyLost := func(conn *ssh.ServerConn, _ ssh.Channel, _ *ssh.Request) { _ = conn.Close() }
	afterInput := func(end func(*ssh.ServerConn, ssh.Channel)) server {
		return func(conn *ssh.ServerConn, ch ssh.Channel, req *ssh.Request) {
			accept(req)
			_, _ = io.Copy(io.Discard, ch)
			end(conn, ch)
		}
	}
	hangUp := func(conn *ssh.ServerConn, _ ssh.Channel) { _ = conn.Close() }
	for _, tt := range []struct {
		name    string
		payload []byte
		src     io.Reader // nil sends the payload
		serve   server
		want    UploadResult
	}{
		{"exec refused", []byte("abc"), nil, refused, UploadResult{Phase: UploadNotStarted}},
		{"exec refused, empty", nil, nil, refused, UploadResult{Phase: UploadNotStarted}},
		{"exec reply lost", []byte("abc"), nil, replyLost, UploadResult{Phase: UploadNotCommitted}},
		{"exec reply lost, empty", nil, nil, replyLost, UploadResult{Phase: UploadNotCommitted}},
		{"source fails", []byte("abc"), io.MultiReader(bytes.NewReader([]byte("ab")), iotest.ErrReader(io.ErrUnexpectedEOF)),
			afterInput(func(_ *ssh.ServerConn, ch ssh.Channel) { sendExit(ch, 1) }), UploadResult{Phase: UploadNotCommitted}},
		{"lost before the last byte", large, nil, func(conn *ssh.ServerConn, ch ssh.Channel, req *ssh.Request) {
			accept(req)
			header(ch)
			_ = conn.Close()
		}, UploadResult{Phase: UploadNotCommitted}},
		{"exit 0 before the last byte", large, nil, func(_ *ssh.ServerConn, ch ssh.Channel, req *ssh.Request) {
			accept(req)
			header(ch)
			sendExit(ch, 0)
		}, UploadResult{Phase: UploadNotCommitted}},
		{"lost after the last byte", []byte("abc"), nil, afterInput(hangUp), UploadResult{}},
		{"lost after the metadata, empty", nil, nil, func(conn *ssh.ServerConn, ch ssh.Channel, req *ssh.Request) {
			accept(req)
			header(ch)
			_ = conn.Close()
		}, UploadResult{}},
		{"failure after the last byte", []byte("abc"), nil, afterInput(func(_ *ssh.ServerConn, ch ssh.Channel) { sendExit(ch, 1) }), UploadResult{}},
		{"failure, empty", nil, nil, afterInput(func(_ *ssh.ServerConn, ch ssh.Channel) { sendExit(ch, 1) }), UploadResult{}},
		{"signal", []byte("abc"), nil, afterInput(func(_ *ssh.ServerConn, ch ssh.Channel) { sendSignal(ch, "KILL") }), UploadResult{}},
		{"no exit", []byte("abc"), nil, afterInput(func(*ssh.ServerConn, ssh.Channel) {}), UploadResult{}},
		{"committed", []byte("abc"), nil, afterInput(func(_ *ssh.ServerConn, ch ssh.Channel) { sendExit(ch, 0) }), UploadResult{Phase: UploadCommitted}},
		{"committed, then lost", []byte("abc"), nil, afterInput(func(conn *ssh.ServerConn, ch ssh.Channel) {
			sendExit(ch, 0)
			hangUp(conn, ch)
		}), UploadResult{Phase: UploadCommitted, BackupUnknown: true}},
		{"committed, other output", []byte("abc"), nil, afterInput(func(_ *ssh.ServerConn, ch ssh.Channel) {
			_, _ = io.WriteString(ch, "hello\n")
			sendExit(ch, 0)
		}), UploadResult{Phase: UploadCommitted, BackupUnknown: true}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			entry := loopbackServer(t, func(conn *ssh.ServerConn, ch ssh.Channel, reqs <-chan *ssh.Request) { tt.serve(conn, ch, <-reqs) })
			src := tt.src
			if src == nil {
				src = bytes.NewReader(tt.payload)
			}
			file := Upload{"/srv/demo/note", len(tt.payload), fmt.Sprintf("%x", sha256.Sum256(tt.payload))}
			got, err := testClient(t, config.Defaults()).Upload(t.Context(), entry, file, src)
			if got != tt.want || (err == nil) != (tt.want.Phase == UploadCommitted) {
				t.Fatalf("%+v, %v, want %+v", got, err, tt.want)
			}
		})
	}
}

// The write of the last byte fails here. It was attempted, so the answer stays open.
func TestUploadLastWriteFails(t *testing.T) {
	gone := make(chan struct{})
	entry := loopbackServer(t, func(conn *ssh.ServerConn, ch ssh.Channel, reqs <-chan *ssh.Request) {
		_ = (<-reqs).Reply(true, nil)
		_ = conn.Close()
		close(gone)
	})
	reads := 0
	src := readerFunc(func(p []byte) (int, error) {
		if reads++; reads > 1 {
			return 0, io.EOF
		}
		<-gone
		return copy(p, "a"), nil
	})
	file := Upload{"/srv/demo/note", 1, fmt.Sprintf("%x", sha256.Sum256([]byte("a")))}
	attempted := false
	if err := file.CopyVerified(t.Context(), writerFunc(func([]byte) (int, error) { return 0, io.EOF }), bytes.NewReader([]byte("a")), func() { attempted = true }); !errors.Is(err, io.EOF) || !attempted {
		t.Fatal(err, attempted)
	}
	got, err := testClient(t, config.Defaults()).Upload(t.Context(), entry, file, src)
	// The metadata may already have failed. Then the byte was never attempted.
	if err == nil || got.Phase != UploadUnknown && !(got.Phase == UploadNotCommitted && reads == 0) {
		t.Fatalf("%+v, %v", got, err)
	}
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

// Nothing connects for a source that does not match, or without a pin.
func TestUploadNotStarted(t *testing.T) {
	entry := fixtureEntry(t, nil)
	entry.Port = 1
	file := Upload{"/srv/demo/note", 0, fmt.Sprintf("%x", sha256.Sum256(nil))}
	client := testClient(t, config.Defaults())
	for name, src := range map[string]string{"wrong source": "x", "nobody listens": ""} {
		target := entry
		target.Host, target.HostKeyFingerprints = "127.0.0.1", []string{fmt.Sprintf("%064x", 1)}
		if got, err := client.Upload(t.Context(), target, file, bytes.NewReader([]byte(src))); err == nil || got.Phase != UploadNotStarted {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
		target.HostKeyFingerprints = nil
		if got, err := client.Upload(t.Context(), target, file, bytes.NewReader([]byte(src))); err == nil || got.Phase != UploadNotStarted {
			t.Errorf("%s without a pin: %+v, %v", name, got, err)
		}
	}
}
