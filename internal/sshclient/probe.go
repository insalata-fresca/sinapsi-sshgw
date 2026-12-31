package sshclient

import (
	"context"
	"errors"
	"os"
	"strings"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/hostkey"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/registry"
)

// CheckCredentials checks local prerequisites for a pinned probe without dialing.
// Keep key material and parser diagnostics out of the report.
func (c *Client) CheckCredentials(entry registry.ServerEntry) error {
	pins, err := hostkey.New(entry.HostKeyFingerprints, true)
	if err != nil || !pins.HasPin() {
		return errors.New("fingerprint missing or invalid: supply a verified hostKeyFingerprint from the server console or administrator")
	}
	info, err := os.Stat(entry.PrivateKey)
	switch {
	case entry.PrivateKey == "" || errors.Is(err, os.ErrNotExist):
		return errors.New("private key missing: check the privateKey file path")
	case err != nil || !info.Mode().IsRegular():
		return errors.New("private key inaccessible: check that privateKey names a readable regular file")
	case info.Mode().Perm() != 0400 && info.Mode().Perm() != 0600:
		return errors.New("private key permissions: use mode 0400 or 0600")
	}
	if _, err := c.loadSigner(entry); err != nil {
		return errors.New("credentials: check the readable, unencrypted SSH private key and any user certificate")
	}
	return nil
}

// Probe authenticates with the same transport as a command, then immediately
// closes the connection. Never open a session or accept an unpinned host.
func (c *Client) Probe(ctx context.Context, entry registry.ServerEntry) error {
	if err := c.CheckCredentials(entry); err != nil {
		return err
	}
	if err := entry.Resolve(); err != nil {
		return errors.New("network: check DNS and the site's address exclusions")
	}
	_, err := withSSH(ctx, c, entry, c.opts.ConnectTimeoutMs, func(*connection) (struct{}, error) {
		return struct{}{}, nil
	})
	if err == nil {
		return nil
	}
	var rejected *HostKeyRejectedError
	if errors.As(err, &rejected) {
		return errors.New("fingerprint mismatch: stop and verify the host key independently before changing the pin")
	}
	// x/crypto/ssh does not export a client authentication rejection type.
	// Classify the local error without relaying arbitrary remote messages.
	for cause := err; cause != nil; cause = errors.Unwrap(cause) {
		if strings.HasPrefix(cause.Error(), "ssh: unable to authenticate,") {
			return errors.New("credentials rejected: check the SSH username and authorized public key or certificate")
		}
	}
	return errors.New("network or SSH handshake failed: check the host, port, reachability and SSH service")
}
