package sshclient

import (
	"context"
	"errors"
	"io"
	"io/fs"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/registry"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

type ReadResult struct {
	Bytes       []byte
	TotalSize   int64
	Truncated   bool
	NotFound    bool
	IsDirectory bool
}

func (c *Client) ReadFile(ctx context.Context, entry registry.ServerEntry, path string, maxBytes *int) (ReadResult, error) {
	capBytes := c.opts.ReadFileDefaultMaxBytes
	if maxBytes != nil {
		capBytes = min(max(*maxBytes, 1), c.opts.ReadFileHardMaxBytes)
	}
	return withSFTP(ctx, c, entry, func(client *sftp.Client) (ReadResult, error) {
		info, err := client.Stat(path)
		if errors.Is(err, fs.ErrNotExist) {
			return ReadResult{NotFound: true}, nil
		}
		if err != nil {
			return ReadResult{}, err
		}
		if info.IsDir() {
			return ReadResult{IsDirectory: true}, nil
		}
		remote, err := client.Open(path)
		if errors.Is(err, fs.ErrNotExist) {
			return ReadResult{NotFound: true}, nil
		}
		if err != nil {
			return ReadResult{}, err
		}
		// One extra byte distinguishes an exact-cap file from truncation, even
		// when the size reported by Stat has changed.
		data, readErr := io.ReadAll(io.LimitReader(remote, int64(capBytes)+1))
		closeErr := remote.Close()
		if err := errors.Join(readErr, closeErr); err != nil {
			return ReadResult{}, err
		}
		truncated := len(data) > capBytes
		if truncated {
			data = data[:capBytes:capBytes]
		}
		return ReadResult{Bytes: data, TotalSize: info.Size(), Truncated: truncated}, nil
	})
}

func withSFTP[T any](ctx context.Context, c *Client, entry registry.ServerEntry, run func(*sftp.Client) (T, error)) (T, error) {
	return withSSH(ctx, c, entry, c.opts.CommandTimeoutMs, func(sshConn *ssh.Client) (T, error) {
		var zero T
		client, err := sftp.NewClient(sshConn)
		if err != nil {
			return zero, err
		}
		defer client.Close()
		return run(client)
	})
}
