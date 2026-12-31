package approverserver

import (
	"database/sql"
	"errors"
	"time"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/approver"
)

type summary struct {
	ID, Server, Caller, Decision string
	Expiry                       int64
}

type review struct {
	summary
	Revision, TableID, Digest, Actor       string
	DecidedAt                              int64
	Steps                                  []reviewStep
	Expired, CanDecide, Waiting, Uncertain bool
}

type reviewStep struct {
	Index          int
	Command, State string
}

func (l *ledger) inbox() ([]summary, error) {
	rows, err := l.db.Query(`SELECT id,server,caller,decision,expiry FROM approvals
        WHERE expiry>? ORDER BY decision='pending' DESC, expiry, id LIMIT 128`, l.now().Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []summary
	for rows.Next() {
		var item summary
		if err := rows.Scan(&item.ID, &item.Server, &item.Caller, &item.Decision, &item.Expiry); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

// Read one snapshot and verify the displayed text before offering a decision.
func (l *ledger) review(id string) (*review, error) {
	rows, err := l.db.Query(`SELECT a.proposal,a.server,a.caller,a.revision,a.table_id,a.digest,a.expiry,
        a.decision,coalesce(a.actor,''),coalesce(a.decided_at,0),s.idx,s.digest,coalesce(s.command,''),
        c.receipt IS NOT NULL,coalesce(c.outcome,'')
        FROM approvals a JOIN steps s ON s.approval=a.id LEFT JOIN claims c USING(approval,idx)
        WHERE a.id=? ORDER BY s.idx`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	v := &review{}
	v.ID = id
	p := approver.Proposal{Action: approver.Action}
	for rows.Next() {
		var step approver.ProposalStep
		var claimed bool
		var outcome string
		err := rows.Scan(&p.ProposalID, &v.Server, &v.Caller, &v.Revision, &v.TableID, &v.Digest, &v.Expiry, &v.Decision,
			&v.Actor, &v.DecidedAt, &step.Index, &step.StepDigest, &step.Command, &claimed, &outcome)
		if err != nil {
			return nil, err
		}
		p.Steps = append(p.Steps, step)
		if step.Index == 0 && !claimed {
			v.Waiting = true
		}
		state := outcome
		switch {
		case !claimed:
			state = "Unclaimed"
		case outcome == "":
			state = "Claimed · awaiting result"
			if l.now().Unix() >= v.Expiry {
				v.Uncertain = true
			}
		case outcome == "unknown":
			v.Uncertain = true
		}
		v.Steps = append(v.Steps, reviewStep{step.Index, step.Command, state})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(v.Steps) == 0 {
		return nil, sql.ErrNoRows
	}
	v.Expired = l.now().Unix() >= v.Expiry
	v.CanDecide = !v.Expired && v.Decision == "pending"
	v.Waiting = !v.Expired && v.Decision == "approved" && v.Waiting
	p.Server, p.Caller, p.Revision, p.TableID, p.ValidUntil = v.Server, v.Caller, v.Revision, v.TableID, v.Expiry
	if digest, err := approver.RequestDigest(p); err != nil || digest != v.Digest {
		return nil, errors.New("invalid ledger binding")
	}
	for _, step := range p.Steps {
		if step.Command == "" && v.Expired {
			continue
		}
		if step.Command == "" || approver.StepDigest(step.Command) != step.StepDigest {
			return nil, errors.New("invalid command binding")
		}
	}
	return v, nil
}

var errStale = errors.New("decision unavailable")

func (s *Server) decide(sess session, id, digest, decision string) error {
	return s.ledger.write(func(tx *sql.Tx, now int64) error {
		if !s.valid(sess.id, time.Unix(now, 0)) {
			return errStale
		}
		res, err := tx.Exec(`UPDATE approvals SET decision=?,actor='operator',decided_at=?
            WHERE id=? AND digest=? AND decision='pending' AND expiry>?`, decision, now, id, digest, now)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return errStale
		}
		return nil
	})
}
