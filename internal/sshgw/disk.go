package sshgw

import (
	"errors"
	"path"

	v "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/diskcheck"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/sshclient"
)

var errDiskCheck = errors.New("disk preflight failed")

type diskWrite struct {
	alias     string
	change    diskcheck.Change
	expected  diskcheck.Snapshot
	confirmed bool
}

// An unsupported check still requires preflight, which will refuse it. A
// compound command can hide the mutation's exit status behind another stage.
func diskFor(d decision) *diskWrite {
	for _, check := range d.Checks {
		if !check.Disk {
			continue
		}
		stages, _, _ := v.Words(d.q.Command)
		if len(d.q.Server.Disks) == 0 || len(d.Checks) != 1 || len(stages) != 1 || d.Stage != 0 {
			return &diskWrite{}
		}
		change, ok := diskcheck.Mutation(stages[0], check.Path)
		if !ok {
			return &diskWrite{}
		}
		return &diskWrite{alias: check.Path, change: change}
	}
	// A missing check on a partition write cannot disable the preflight.
	if len(d.q.Server.Disks) > 0 {
		stages, _, _ := v.Words(d.q.Command)
		if int(d.Stage) < len(stages) && path.Base(stages[d.Stage][0]) == "sgdisk" {
			return &diskWrite{}
		}
	}
	return nil
}

func (d *diskWrite) preflight(read sshclient.ReadDisk) bool {
	if d.alias == "" || read == nil {
		return false
	}
	before, ok := read(d.alias)
	if !ok {
		return false
	}
	d.expected, ok = before.Expected(d.change)
	return ok
}

func (d *diskWrite) postflight(read sshclient.ReadDisk) {
	if read != nil {
		after, ok := read(d.alias)
		d.confirmed = ok && d.expected.Matches(after)
	}
}

func diskFailure(r sshclient.ExecResult) outputFailure {
	f := outputFailure{Outcome: outcomeUnknown, Error: "disk write attempted but not confirmed. Check the disk before continuing",
		StdoutTruncated: r.StdoutTruncated, StderrTruncated: r.StderrTruncated}
	if r.Phase == sshclient.Exited {
		f.Outcome, f.ExitSignal = outcomeExited, r.ExitSignal
		if !r.SignalOnly {
			f.ExitCode = &r.ExitCode
		}
	}
	return f
}
