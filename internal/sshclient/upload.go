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

	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/gate"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/hostkey"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/registry"
	"golang.org/x/crypto/ssh"
)

type Upload struct {
	Path   string
	Size   int
	SHA256 string
}

var digestPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)
var ErrInvalidStream = errors.New("upload length or digest mismatch")

func (u Upload) Valid(policy *gate.ReadFilePolicy, limit int) bool {
	return u.Size >= 0 && u.Size <= limit && u.Size <= config.MaxUploadBytes && digestPattern.MatchString(u.SHA256) && policy.AllowsUpload(u.Path)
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
func (u Upload) CopyVerified(ctx context.Context, dst io.Writer, src io.Reader) error {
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
		n, err := dst.Write([]byte{last})
		if n != 1 && err == nil {
			return io.ErrShortWrite
		}
		return err
	}
	return nil
}

func (c *Client) Upload(ctx context.Context, entry registry.ServerEntry, u Upload, src io.Reader) (string, error) {
	pins, err := hostkey.New(entry.HostKeyFingerprints, true)
	if err != nil || !pins.HasPin() || !u.Valid(&gate.ReadFilePolicy{}, config.MaxUploadBytes) {
		return "", errors.New("invalid upload or missing host key pin")
	}
	// An empty file has no last byte to hold back.
	if u.Size == 0 {
		if err := u.CopyVerified(ctx, io.Discard, src); err != nil {
			return "", err
		}
	}
	return withSSH(ctx, c, entry, c.opts.CommandTimeoutMs, func(conn *ssh.Client) (string, error) {
		s, err := conn.NewSession()
		if err != nil {
			return "", err
		}
		defer s.Close()
		stdin, err := s.StdinPipe()
		if err != nil {
			return "", err
		}
		var output cappedOutput
		output.limit = 32
		output.abort = func() { _ = conn.Close() }
		s.Stdout = &output
		if err = s.Start(uploadCommand); err != nil {
			return "", err
		}
		var nonce [16]byte
		rand.Read(nonce[:])
		dir := path.Dir(u.Path)
		_, streamErr := fmt.Fprintf(stdin, "%s\n%s\n%x\n%d\n%s\n", dir, path.Base(u.Path), nonce, u.Size, u.SHA256)
		if streamErr == nil && u.Size > 0 {
			streamErr = u.CopyVerified(ctx, stdin, src)
		}
		closeErr := stdin.Close()
		waitErr := s.Wait()
		if err := errors.Join(streamErr, closeErr, waitErr); err != nil {
			return "", err
		}
		if output.text() == "backup\n" {
			return path.Join(dir, fmt.Sprintf(".sshgw-%x.bak", nonce)), nil
		}
		return "", nil
	})
}
