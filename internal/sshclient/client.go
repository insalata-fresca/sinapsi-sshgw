// Package sshclient implements SSH and SFTP transport. Callers authorize commands
// and paths before calling the transport.
package sshclient

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/hostkey"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/registry"
	"golang.org/x/crypto/ssh"
)

type Client struct {
	opts       config.Options
	loadSigner func(registry.ServerEntry) (ssh.Signer, error)
}

func New(opts config.Options) (*Client, error) {
	if err := opts.Validate(); err != nil {
		return nil, err
	}
	return &Client{opts: opts, loadSigner: privateKeySigner}, nil
}

type HostKeyRejectedError struct {
	ServerName           string
	PresentedFingerprint string
}

func (e *HostKeyRejectedError) Error() string {
	return fmt.Sprintf("host-key verification failed for '%s': presented %s is not trusted",
		e.ServerName, e.PresentedFingerprint)
}

func (c *Client) Execute(ctx context.Context, entry registry.ServerEntry, command string, timeoutMs *int, directory string) (ExecResult, error) {
	return c.ExecuteDispatch(ctx, entry, command, timeoutMs, directory, Dispatch{})
}

// ExecuteDispatch is Execute with a start limit and a last check before the
// command is sent. ExecResult.Phase is set on every return, also with an error.
func (c *Client) ExecuteDispatch(ctx context.Context, entry registry.ServerEntry, command string, timeoutMs *int, directory string, d Dispatch) (ExecResult, error) {
	return c.execute(ctx, entry, corev3.Run(directory, command), timeoutMs, d)
}

// ResolveRealPath returns an empty string when readlink cannot resolve the path.
func (c *Client) ResolveRealPath(ctx context.Context, entry registry.ServerEntry, path string) (string, error) {
	result, err := c.execute(ctx, entry, "readlink -f -- "+shellSingleQuote(path), nil, Dispatch{})
	if err != nil || result.ExitCode != 0 {
		return "", err
	}
	if result.StdoutTruncated || result.StderrTruncated {
		return "", errors.New("path resolution truncated")
	}
	return strings.TrimSuffix(result.Stdout, "\n"), nil
}

// ResolveWriteParent requires an existing physical parent. Refuse final
// symlinks because the parent alone cannot verify their destinations.
func (c *Client) ResolveWriteParent(ctx context.Context, entry registry.ServerEntry, target string, allowDirectory bool, timeout *int) (string, error) {
	check := `test ! -d "$1" && `
	if allowDirectory {
		check = ""
	}
	cmd := "set -- " + shellSingleQuote(target) + " " + shellSingleQuote(path.Dir(target)) + `; test ! -L "$1" && ` + check + `test -d "$2" && realpath -e -- "$2"`
	result, err := c.execute(ctx, entry, cmd, timeout, Dispatch{})
	if err != nil || result.ExitCode != 0 || result.StdoutTruncated || result.StderrTruncated {
		return "", errors.New("cannot verify file mutation parent")
	}
	return strings.TrimSuffix(result.Stdout, "\n"), nil
}

func shellSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}

func privateKeySigner(entry registry.ServerEntry) (ssh.Signer, error) {
	if strings.TrimSpace(entry.PrivateKey) == "" {
		return nil, fmt.Errorf("server %q has no privateKey", entry.Name)
	}
	key, err := os.ReadFile(entry.PrivateKey)
	if err != nil {
		return nil, fmt.Errorf("read privateKey for server %q: %w", entry.Name, err)
	}
	defer clear(key)
	signer, err := ssh.ParsePrivateKey(key)
	if err != nil {
		return nil, fmt.Errorf("parse privateKey for server %q: %w", entry.Name, err)
	}
	if entry.Certificate == "" {
		return signer, nil
	}
	return userCertSigner(entry, signer)
}

func userCertSigner(entry registry.ServerEntry, signer ssh.Signer) (ssh.Signer, error) {
	data, err := os.ReadFile(entry.Certificate)
	if err != nil {
		return nil, fmt.Errorf("cannot read SSH certificate for server %q", entry.Name)
	}
	// ParseAuthorizedKey skips malformed lines and ignores the textual key type.
	// Require one OpenSSH record, allowing its optional inline comment.
	line := bytes.TrimSpace(data)
	typeEnd := bytes.IndexAny(line, " \t")
	key, _, options, rest, err := ssh.ParseAuthorizedKey(line)
	if err != nil || len(rest) != 0 || len(options) != 0 || bytes.ContainsAny(line, "\r\n") ||
		typeEnd < 0 || string(line[:typeEnd]) != key.Type() {
		return nil, fmt.Errorf("invalid SSH certificate file for server %q", entry.Name)
	}
	cert, ok := key.(*ssh.Certificate)
	if !ok || cert.CertType != ssh.UserCert {
		return nil, fmt.Errorf("expected SSH user certificate for server %q", entry.Name)
	}
	now := uint64(time.Now().Unix())
	if now < cert.ValidAfter {
		return nil, fmt.Errorf("SSH certificate for server %q is not yet valid", entry.Name)
	}
	if now >= cert.ValidBefore {
		return nil, fmt.Errorf("SSH certificate for server %q has expired", entry.Name)
	}
	if len(cert.ValidPrincipals) != 0 && !slices.Contains(cert.ValidPrincipals, entry.Username) {
		return nil, fmt.Errorf("SSH certificate for server %q lacks the configured principal", entry.Name)
	}
	bound, err := ssh.NewCertSigner(cert, signer)
	if err != nil {
		return nil, fmt.Errorf("SSH certificate for server %q does not match privateKey", entry.Name)
	}
	return bound, nil
}

// connection lets an operation replace the deadline withSSH gave it.
type connection struct {
	*ssh.Client
	raw      net.Conn
	deadline time.Time
}

func (c *connection) setDeadline(deadline time.Time) error {
	c.deadline = deadline
	return c.raw.SetDeadline(deadline)
}

// withSSH returns whatever run returned, also next to an error: run alone
// knows which part of its result is still valid.
func withSSH[T any](ctx context.Context, c *Client, entry registry.ServerEntry, timeoutMs int, run func(*connection) (T, error)) (T, error) {
	var zero T
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	if strings.TrimSpace(entry.Host) == "" || strings.TrimSpace(entry.Username) == "" {
		return zero, fmt.Errorf("server %q requires a host and username", entry.Name)
	}
	if entry.Port < 1 || entry.Port > 65535 {
		return zero, fmt.Errorf("server %q requires a port in 1..65535", entry.Name)
	}
	policy, err := hostkey.New(entry.HostKeyFingerprints, c.opts.RequireHostKeyPin)
	if err != nil {
		return zero, fmt.Errorf("server %q: %w", entry.Name, err)
	}
	signer, err := c.loadSigner(entry)
	if err != nil {
		return zero, err
	}
	settings := &ssh.ClientConfig{
		User:              entry.Username,
		Auth:              []ssh.AuthMethod{ssh.PublicKeys(signer)},
		HostKeyAlgorithms: hostKeyAlgorithms(),
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			if _, isCertificate := key.(*ssh.Certificate); isCertificate {
				return errors.New("SSH host certificates are unsupported")
			}
			blob := key.Marshal()
			if policy.IsTrusted(blob) {
				return nil
			}
			return &HostKeyRejectedError{entry.Name, hostkey.FingerprintOf(blob)}
		},
	}

	addr := net.JoinHostPort(entry.Host, strconv.Itoa(entry.Port))
	connectDeadline := deadlineFor(ctx, c.opts.ConnectTimeoutMs)
	// Check the actual dial address before connect in case DNS changes
	// between registry load and use.
	dialer := net.Dialer{Deadline: connectDeadline, Control: func(_, address string, _ syscall.RawConn) error {
		peer, err := netip.ParseAddrPort(address)
		if err != nil || entry.ExcludedAddress(peer.Addr()) {
			return errors.New("blocked SSH address")
		}
		return nil
	}}
	raw, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return zero, fmt.Errorf("dial SSH server %q: %w", entry.Name, deadlineError(ctx, connectDeadline, err))
	}
	defer raw.Close()
	stop := context.AfterFunc(ctx, func() { _ = raw.Close() })
	defer stop()
	if err := raw.SetDeadline(connectDeadline); err != nil {
		return zero, deadlineError(ctx, connectDeadline, err)
	}
	conn, chans, reqs, err := ssh.NewClientConn(raw, addr, settings)
	if err != nil {
		var rejected *HostKeyRejectedError
		if errors.As(err, &rejected) {
			return zero, rejected
		}
		return zero, fmt.Errorf("SSH handshake with %q: %w", entry.Name, deadlineError(ctx, connectDeadline, err))
	}
	client := ssh.NewClient(conn, chans, reqs)
	defer func() {
		_ = client.Close()
		_ = client.Wait()
	}()

	operation := &connection{Client: client, raw: raw}
	if err := operation.setDeadline(deadlineFor(ctx, timeoutMs)); err != nil {
		return zero, deadlineError(ctx, operation.deadline, err)
	}
	result, err := run(operation)
	if errors.Is(err, ErrOutputLimitExceeded) {
		// The operation already closed its connection and reported why.
		return result, err
	}
	return result, deadlineError(ctx, operation.deadline, err)
}

// SSH.NET 2024.2.0 preference order for plain host keys:
// https://github.com/sshnet/SSH.NET/blob/2024.2.0/src/Renci.SshNet/ConnectionInfo.cs#L369-L376
func hostKeyAlgorithms() []string {
	return []string{
		ssh.KeyAlgoED25519,
		ssh.KeyAlgoECDSA256, ssh.KeyAlgoECDSA384, ssh.KeyAlgoECDSA521,
		ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256, ssh.KeyAlgoRSA, ssh.InsecureKeyAlgoDSA,
	}
}

func deadlineFor(ctx context.Context, timeoutMs int) time.Time {
	deadline := time.Now().Add(time.Duration(timeoutMs) * time.Millisecond)
	if parent, ok := ctx.Deadline(); ok && parent.Before(deadline) {
		return parent
	}
	return deadline
}

func deadlineError(ctx context.Context, deadline time.Time, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var networkErr net.Error
	if (!deadline.IsZero() && !time.Now().Before(deadline)) || (errors.As(err, &networkErr) && networkErr.Timeout()) {
		return context.DeadlineExceeded
	}
	return err
}
