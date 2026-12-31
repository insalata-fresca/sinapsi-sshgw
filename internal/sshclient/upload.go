package sshclient

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"sync"
	"sync/atomic"

	"golang.org/x/crypto/ssh"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/hostkey"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/registry"
)

type Upload struct {
	Path   string
	Size   int
	SHA256 string
}

var digestPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)
var ErrInvalidStream = errors.New("upload length or digest mismatch")

// UploadPhase says how far an upload got. The zero value is the cautious answer.
type UploadPhase uint8

const (
	// UploadUnknown means the server may have received all it needs to put the
	// file in place, and did not confirm it with exit status 0.
	UploadUnknown UploadPhase = iota
	// UploadNotStarted means the exec request was never sent or explicitly refused.
	UploadNotStarted
	// UploadNotCommitted means the destination is unchanged: the last byte was
	// never attempted. A temporary file may remain.
	UploadNotCommitted
	// UploadCommitted means the server reported exit status 0.
	UploadCommitted
)

type UploadResult struct {
	Phase UploadPhase
	// Backup is the path of the prior file, or empty if there was none.
	Backup string
	// BackupUnknown means a committed upload lost the answer about its backup.
	BackupUnknown bool
}

func (u Upload) Valid(limit int) bool {
	return u.Size >= 0 && u.Size <= limit && u.Size <= config.MaxUploadBytes && digestPattern.MatchString(u.SHA256)
}

// A fixed exec request. Line-framed metadata travels on stdin, never in
// shell source. Pin the physical directory and use only relative names there.
// Noclobber protects staging. A hard link preserves the prior inode without
// creating a gap at the destination. The backup name is unique per attempt.
const uploadCommand = `sh -eu -c '
umask 077
IFS= read -r dir
IFS= read -r name
IFS= read -r nonce
IFS= read -r size
IFS= read -r expected
cd -P "$dir"
[ "$PWD" = "$dir" ]
dest="./$name"
tmp="./.sshgw-$nonce.tmp"
bak="./.sshgw-$nonce.bak"
promoted=0
backed=0
staged=0
cleanup() {
    if [ "$backed" -eq 1 ] && [ "$promoted" -eq 0 ]; then
        rm -f -- "$bak"
    fi
    if [ "$staged" -eq 1 ]; then
        rm -f -- "$tmp"
    fi
}
set -C
interrupted=0
trap "interrupted=1" HUP INT TERM
trap cleanup EXIT
exec 3>"$tmp"
staged=1
trap "exit 1" HUP INT TERM
[ "$interrupted" -eq 0 ]
cat >&3
exec 3>&-
[ "$(wc -c < "$tmp")" -eq "$size" ]
actual=$(sha256sum < "$tmp")
[ "${actual%% *}" = "$expected" ]
# Let each filesystem operation update its cleanup flag before acting
# on a pending signal. In particular preserve the backup after a rename.
trap "interrupted=1" HUP INT TERM
[ ! -L "$dest" ]
if [ -e "$dest" ]; then
    [ -f "$dest" ]
    ln -- "$dest" "$bak"
    backed=1
fi
[ "$interrupted" -eq 0 ]
[ ! -L "$dest" ]
[ ! -d "$dest" ]
mv -f -- "$tmp" "$dest"
promoted=1
if [ "$backed" -eq 1 ]; then
    printf "backup\n"
fi
'`

// CopyVerified withholds the last byte until an actual EOF and matching
// digest. Even if a broken stream hashes to the declared digest, the remote
// size check prevents a short prefix from being committed on channel close.
// beforeLast runs right before that byte is attempted.
func (u Upload) CopyVerified(ctx context.Context, dst io.Writer, src io.Reader, beforeLast func()) error {
	h := sha256.New()
	buf := make([]byte, 32<<10)
	remaining := u.Size
	var last byte
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := src.Read(buf[:min(len(buf), remaining+1)])
		if n > remaining {
			return ErrInvalidStream
		}
		if n > 0 {
			h.Write(buf[:n])
			remaining -= n
			if remaining == 0 {
				last = buf[n-1]
				n--
			}
			if n > 0 {
				written, e := dst.Write(buf[:n])
				if e != nil {
					return e
				}
				if written != n {
					return io.ErrShortWrite
				}
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
	}
	if remaining != 0 || hex.EncodeToString(h.Sum(nil)) != u.SHA256 {
		return ErrInvalidStream
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if u.Size > 0 {
		beforeLast()
		n, err := dst.Write([]byte{last})
		if n != 1 && err == nil {
			return io.ErrShortWrite
		}
		return err
	}
	return nil
}

// Upload sets UploadResult.Phase on every return. The error is nil exactly when
// the phase is UploadCommitted.
func (c *Client) Upload(ctx context.Context, entry registry.ServerEntry, u Upload, src io.Reader) (UploadResult, error) {
	r := UploadResult{Phase: UploadNotStarted}
	pins, err := hostkey.New(entry.HostKeyFingerprints, true)
	if err != nil || !pins.HasPin() || !u.Valid(config.MaxUploadBytes) {
		return r, errors.New("invalid upload or missing host key pin")
	}
	// An empty file has no last byte to hold back.
	if u.Size == 0 {
		if err := u.CopyVerified(ctx, io.Discard, src, nil); err != nil {
			return r, err
		}
	}
	_, err = withSSH(ctx, c, entry, c.opts.CommandTimeoutMs, func(conn *connection) (struct{}, error) {
		return struct{}{}, r.run(ctx, conn, u, src)
	})
	if r.Phase == UploadCommitted {
		// The client may be gone by now. The file is in place all the same.
		return r, nil
	}
	return r, err
}

// run moves the phase forward before each step that can change the outcome.
func (r *UploadResult) run(ctx context.Context, conn *connection, u Upload, src io.Reader) error {
	// Read the exit requests directly, as runCommand does.
	channel, requests, err := conn.OpenChannel("session", nil)
	if err != nil {
		return err
	}
	defer channel.Close()
	if err := ctx.Err(); err != nil {
		return err
	}
	r.Phase = UploadNotCommitted
	ok, err := channel.SendRequest("exec", true, ssh.Marshal(struct{ Command string }{uploadCommand}))
	if err != nil {
		// The script may run, but it ends without its first line of input.
		return fmt.Errorf("SSH exec reply lost: %w", err)
	}
	if !ok {
		r.Phase = UploadNotStarted
		return ErrExecRefused
	}

	var overflow atomic.Bool
	output := cappedOutput{limit: 32, abort: func() {
		overflow.Store(true)
		_ = conn.Close()
	}}
	var readers sync.WaitGroup
	readers.Add(2)
	go func() {
		defer readers.Done()
		output.capture(channel, &overflow)
	}()
	go func() {
		defer readers.Done()
		_, _ = io.Copy(io.Discard, channel.Stderr())
	}()

	var nonce [16]byte
	rand.Read(nonce[:])
	dir := path.Dir(u.Path)
	pointOfNoReturn := func() { r.Phase = UploadUnknown }
	if u.Size == 0 {
		// Nothing can be held back: with its metadata alone the script can
		// commit an empty file as soon as the input ends.
		pointOfNoReturn()
	}
	_, streamErr := fmt.Fprintf(channel, "%s\n%s\n%x\n%d\n%s\n", dir, path.Base(u.Path), nonce, u.Size, u.SHA256)
	if streamErr == nil && u.Size > 0 {
		streamErr = u.CopyVerified(ctx, channel, src, pointOfNoReturn)
	}
	closeErr := channel.CloseWrite()
	if errors.Is(closeErr, io.EOF) {
		// The server closed the channel first. Its exit decides.
		closeErr = nil
	}
	exit, exitErr := readExit(requests)
	var missing *ssh.ExitMissingError
	if exitErr != nil && !errors.As(exitErr, &missing) {
		_ = conn.Close()
	}
	readers.Wait()

	succeeded := exit.Phase == Exited && exit.ExitCode == 0 && exit.ExitSignal == ""
	if succeeded && r.Phase == UploadUnknown {
		r.Phase = UploadCommitted
		switch output.text() {
		case "backup\n":
			r.Backup = path.Join(dir, fmt.Sprintf(".sshgw-%x.bak", nonce))
		case "":
			// A lost connection also ends the output. A reply proves it is alive.
			_, _, lost := conn.SendRequest("keepalive@openssh.com", true, nil)
			r.BackupUnknown = lost != nil || !output.eof
		default:
			r.BackupUnknown = true
		}
		return nil
	}
	if exitErr == nil && !succeeded {
		// Also after the last byte: the script can fail once the file is in place.
		exitErr = fmt.Errorf("upload script ended with status %d, signal %q", exit.ExitCode, exit.ExitSignal)
	}
	if err := errors.Join(streamErr, closeErr, exitErr); err != nil {
		return err
	}
	return errors.New("upload ended early")
}
