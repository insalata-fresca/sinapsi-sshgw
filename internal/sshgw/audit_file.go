package sshgw

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"os"
)

// A single queue worker owns the descriptor, including sync and close.
type auditFileHandle interface {
	io.WriteCloser
	Stat() (os.FileInfo, error)
	Sync() error
}

type fileAudit struct {
	path string
	file auditFileHandle
}

func (a *fileAudit) close() {
	if a.file != nil {
		syncErr := a.file.Sync()
		if err := a.file.Close(); err != nil || syncErr != nil {
			log.Print("SSHGW_AUDIT_FILE: sync or close failed")
		}
		a.file = nil
	}
}

func privateFile(info os.FileInfo) bool {
	return info.Mode().IsRegular() && info.Mode().Perm() == 0600
}

// Do not acknowledge writes to an unlinked, replaced or newly exposed file.
func (a *fileAudit) current() bool {
	info, err := a.file.Stat()
	if err != nil || !privateFile(info) {
		return false
	}
	named, err := os.Lstat(a.path)
	return err == nil && os.SameFile(info, named)
}

func (a *fileAudit) record(_ string, line []byte) bool {
	if a.file == nil {
		f, err := openAuditFile(a.path)
		if err != nil {
			// openAuditFile returns fixed diagnostics without path values.
			log.Print(err)
			return false
		}
		a.file = f
	}
	if !a.current() {
		return false
	}
	line = append(line, '\n')
	n, err := a.file.Write(line)
	return err == nil && n == len(line) && a.file.Sync() == nil && a.current()
}

func (p *Publisher) runFile(ctx context.Context) {
	defer p.local.close()
	defer p.DiscardPending()
	for {
		select {
		case <-ctx.Done():
			return
		case event, ok := <-p.queue:
			if !ok {
				return
			}
			data, err := json.Marshal(event.envelope("", ""))
			if err != nil || ctx.Err() != nil {
				p.dropped(event)
				return
			}
			if !p.confirmAudit(event, p.local, "", data) {
				// After a partial write or I/O error the log may need repair.
				// Stop accepting new intents until the operator restarts.
				log.Print("SSHGW_AUDIT_FILE: persistence failed; writes disabled until restart")
				return
			}
		}
	}
}
