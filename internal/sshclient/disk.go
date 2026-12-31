package sshclient

import (
	"context"
	"regexp"
	"time"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/diskcheck"
)

// ReadDisk is only valid inside a dispatch hook. It cannot run arbitrary text
// or reconnect to a different server.
type ReadDisk func(alias string) (diskcheck.Snapshot, bool)

var wholeDisk = regexp.MustCompile(`^disk [0-9]+:[0-9]+ 512 512\n$`)

// Bound the entire observation, including channel opens. Use the same SSH
// transport, but a fresh non-PTY channel for every fixed command.
func diskReader(ctx context.Context, conn *connection, limit int) ReadDisk {
	return func(alias string) (diskcheck.Snapshot, bool) {
		deadline := deadlineFor(ctx, 10000)
		if ctx.Err() != nil || conn.setDeadline(deadline) != nil {
			return diskcheck.Snapshot{}, false
		}
		read := func(command string) (string, bool) {
			ch, requests, err := conn.OpenChannel("session", nil)
			if err != nil {
				return "", false
			}
			defer ch.Close()
			r, err := sendCommand(conn, ch, requests, "LC_ALL=C "+command+" "+shellSingleQuote(alias), min(limit, 1<<20))
			return r.Stdout, err == nil && r.Phase == Exited && r.ExitCode == 0 && r.ExitSignal == "" &&
				r.Stderr == "" && !r.StdoutTruncated && !r.StderrTruncated
		}
		// MAJ:MIN identifies the block device behind the by-id link. Bracket
		// both reads so a replacement between them also fails closed.
		const identify = "/usr/bin/lsblk --nodeps --noheadings --raw --output TYPE,MAJ:MIN,LOG-SEC,PHY-SEC --"
		device, ok := read(identify)
		if !ok || !wholeDisk.MatchString(device) {
			return diskcheck.Snapshot{}, false
		}
		same := func() bool {
			current, ok := read(identify)
			return ok && current == device
		}
		printed, ok := read("/usr/sbin/sgdisk --print")
		if !ok || !same() {
			return diskcheck.Snapshot{}, false
		}
		verified, ok := read("/usr/sbin/sgdisk --verify")
		if !ok || !same() || ctx.Err() != nil || !time.Now().Before(deadline) || conn.setDeadline(time.Time{}) != nil {
			return diskcheck.Snapshot{}, false
		}
		return diskcheck.Parse(device, alias, printed, verified)
	}
}
