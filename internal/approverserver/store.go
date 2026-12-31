// Package approverserver implements the optional durable ssh.batch.v2 service.
package approverserver

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/approver"
	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS approvals (
    id TEXT PRIMARY KEY NOT NULL,
    proposal TEXT NOT NULL UNIQUE,
    digest TEXT NOT NULL,
    caller TEXT NOT NULL,
    server TEXT NOT NULL,
    revision TEXT NOT NULL,
    table_id TEXT NOT NULL,
    expiry INTEGER NOT NULL,
    decision TEXT NOT NULL DEFAULT 'pending' CHECK(decision IN ('pending','approved','denied')),
    actor TEXT,
    decided_at INTEGER
);
CREATE INDEX IF NOT EXISTS caller_expiry ON approvals(caller,expiry);
CREATE INDEX IF NOT EXISTS expiry ON approvals(expiry);
CREATE TABLE IF NOT EXISTS steps (
    approval TEXT NOT NULL REFERENCES approvals(id),
    idx INTEGER NOT NULL,
    digest TEXT NOT NULL,
    command TEXT,
    PRIMARY KEY (approval,idx)
);
CREATE TABLE IF NOT EXISTS claims (
    approval TEXT NOT NULL,
    idx INTEGER NOT NULL,
    receipt TEXT NOT NULL UNIQUE,
    event TEXT NOT NULL,
    claimed_at INTEGER NOT NULL,
    outcome TEXT CHECK(outcome IN ('succeeded','failed','unknown')),
    finished_at INTEGER,
    PRIMARY KEY (approval,idx),
    FOREIGN KEY (approval,idx) REFERENCES steps(approval,idx)
);`

type ledger struct {
	db     *sql.DB
	now    func() time.Time
	origin string
	notify func(link string, expiry int64)
}

func openLedger(path, origin string, now func() time.Time) (*ledger, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if info, err := os.Stat(filepath.Dir(path)); err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return nil, errors.New("ledger requires a private directory")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err == nil {
		err = f.Close()
	}
	if err != nil && !errors.Is(err, os.ErrExist) {
		return nil, err
	}
	if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return nil, errors.New("ledger must be a private regular file")
	}
	// Use an escaped path and never silently create a replacement on reconnect.
	u := url.URL{Scheme: "file", Path: path}
	db, err := sql.Open("sqlite", u.String()+"?mode=rw&_txlock=immediate&_pragma=busy_timeout(4000)&_pragma=foreign_keys(ON)&_pragma=synchronous(EXTRA)&_pragma=secure_delete(ON)")
	if err != nil {
		return nil, err
	}
	// A failed COMMIT can leave a SQLite transaction open. Never reuse that
	// connection. This is a low-volume operator service on local storage.
	db.SetMaxIdleConns(0)
	db.SetMaxOpenConns(8)
	l := &ledger{db: db, now: now, origin: origin}
	var mode string
	if err = db.QueryRow("PRAGMA journal_mode=DELETE").Scan(&mode); err == nil && mode != "delete" {
		err = errors.New("cannot select rollback journal")
	}
	if err == nil {
		err = l.write(func(tx *sql.Tx, _ int64) error { _, err := tx.Exec(schema); return err })
	}
	if err == nil {
		err = l.prune()
	}
	if err != nil {
		db.Close()
		return nil, err
	}
	return l, nil
}

// The driver starts BEGIN IMMEDIATE. Sample time only after the writer lock.
// No successful answer leaves this process before Commit returns successfully.
func (l *ledger) write(fn func(*sql.Tx, int64) error) error {
	tx, err := l.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = fn(tx, l.now().Unix()); err != nil {
		return err
	}
	return tx.Commit()
}

func (l *ledger) prune() error {
	_, err := l.db.Exec(`UPDATE steps SET command=NULL WHERE command IS NOT NULL AND approval IN
        (SELECT id FROM approvals WHERE expiry<=?)`, l.now().Add(-24*time.Hour).Unix())
	return err
}

func randomID() string {
	var b [32]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func (l *ledger) Open(p approver.Proposal) (approver.Opened, error) {
	id := randomID()
	err := l.write(func(tx *sql.Tx, now int64) error {
		if p.ValidUntil < now+approver.MinLifetimeSeconds || p.ValidUntil > now+approver.MaxLifetimeSeconds {
			return approver.Refusal("invalid_request")
		}
		var duplicate bool
		if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM approvals WHERE proposal=?)", p.ProposalID).Scan(&duplicate); err != nil {
			return err
		}
		if duplicate {
			return approver.Refusal("duplicate_proposal")
		}
		var count int
		err := tx.QueryRow(`SELECT count(*) FROM approvals a WHERE caller=? AND expiry>? AND decision!='denied'
            AND NOT EXISTS (SELECT 1 FROM claims WHERE approval=a.id AND outcome IN ('failed','unknown'))
            AND EXISTS (SELECT 1 FROM steps s LEFT JOIN claims c USING(approval,idx)
                WHERE s.approval=a.id AND c.outcome IS NULL)`, p.Caller, now).Scan(&count)
		if err != nil {
			return err
		}
		if count >= approver.MaxOpenPerCaller {
			return approver.TooManyOpen
		}
		_, err = tx.Exec(`INSERT INTO approvals(id,proposal,digest,caller,server,revision,table_id,expiry)
            VALUES(?,?,?,?,?,?,?,?)`, id, p.ProposalID, p.RequestDigest, p.Caller, p.Server, p.Revision, p.TableID, p.ValidUntil)
		if err != nil {
			return err
		}
		for _, step := range p.Steps {
			if _, err = tx.Exec("INSERT INTO steps(approval,idx,digest,command) VALUES(?,?,?,?)", id, step.Index, step.StepDigest, step.Command); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return approver.Opened{}, err
	}
	link := l.origin + "/approvals/" + id
	if l.notify != nil {
		l.notify(link, p.ValidUntil)
	}
	return approver.Opened{ProposalID: p.ProposalID, RequestDigest: p.RequestDigest, ApprovalID: id, ApprovalURL: link}, nil
}

type queryer interface{ QueryRow(string, ...any) *sql.Row }

func (l *ledger) grant(q queryer, req approver.LookupRequest) (approver.Grant, error) {
	var g approver.Grant
	var decision string
	var claimed, unlocked bool
	err := q.QueryRow(`SELECT a.proposal,a.digest,s.digest,a.expiry,a.decision,
        c.receipt IS NOT NULL, s.idx=0 OR coalesce(prev.outcome='succeeded',0)
        FROM approvals a JOIN steps s ON s.approval=a.id
        LEFT JOIN claims c ON c.approval=a.id AND c.idx=s.idx
        LEFT JOIN claims prev ON prev.approval=a.id AND prev.idx=s.idx-1
        WHERE a.id=? AND a.caller=? AND s.idx=?`, req.ApprovalID, req.Caller, req.Step).
		Scan(&g.ProposalID, &g.RequestDigest, &g.StepDigest, &g.ValidUntil, &decision, &claimed, &unlocked)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return approver.Grant{}, approver.NotFound
	case err != nil:
		return approver.Grant{}, err
	case l.now().Unix() >= g.ValidUntil:
		return approver.Grant{}, approver.Expired
	case decision == "pending":
		return approver.Grant{}, approver.Pending
	case decision != "approved":
		return approver.Grant{}, approver.Denied
	case claimed:
		return approver.Grant{}, approver.StepUsed
	case !unlocked:
		return approver.Grant{}, approver.StepBlocked
	}
	g.LookupRequest = req
	return g, nil
}

func (l *ledger) Lookup(req approver.LookupRequest) (approver.Grant, error) {
	return l.grant(l.db, req)
}

func (l *ledger) Use(req approver.UseRequest) (approver.Receipt, error) {
	r := approver.Receipt{ApprovalID: req.ApprovalID, Step: req.Step, EventID: req.EventID, ReceiptID: randomID()}
	err := l.write(func(tx *sql.Tx, now int64) error {
		g, err := l.grant(tx, req.LookupRequest)
		if err != nil {
			return err
		}
		if req.Grant != g {
			return approver.Refusal("approval_mismatch")
		}
		_, err = tx.Exec("INSERT INTO claims(approval,idx,receipt,event,claimed_at) VALUES(?,?,?,?,?)", r.ApprovalID, r.Step, r.ReceiptID, r.EventID, now)
		return err
	})
	if err != nil {
		return approver.Receipt{}, err
	}
	return r, nil
}

func (l *ledger) Finish(req approver.FinishRequest) error {
	return l.write(func(tx *sql.Tx, now int64) error {
		var outcome sql.NullString
		err := tx.QueryRow(`SELECT outcome FROM claims WHERE approval=? AND idx=? AND receipt=? AND event=?`,
			req.ApprovalID, req.Step, req.ReceiptID, req.EventID).Scan(&outcome)
		if errors.Is(err, sql.ErrNoRows) {
			return approver.Refusal("receipt_not_found")
		}
		if err != nil {
			return err
		}
		if outcome.Valid {
			if outcome.String != string(req.Outcome) {
				return approver.Refusal("finish_conflict")
			}
			return nil
		}
		_, err = tx.Exec("UPDATE claims SET outcome=?,finished_at=? WHERE approval=? AND idx=?", req.Outcome, now, req.ApprovalID, req.Step)
		return err
	})
}
