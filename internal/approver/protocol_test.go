package approver_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/approver"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/approvertest"
)

const fixtureToken = "approver-test-token"

type digestVector struct {
	Name      string            `json:"name"`
	Proposal  approver.Proposal `json:"proposal"`
	Canonical string            `json:"canonical_hex"`
}

func vectors(t *testing.T) (int64, []digestVector) {
	t.Helper()
	raw, err := os.ReadFile("testdata/digests-v2.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Now     int64          `json:"now"`
		Vectors []digestVector `json:"vectors"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Vectors) == 0 {
		t.Fatal("digest vectors are empty")
	}
	return fixture.Now, fixture.Vectors
}

type client struct {
	base string
	http *http.Client
}

func newClient(t *testing.T, handler http.Handler) client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	hc := server.Client()
	hc.Timeout = 3 * time.Second
	return client{base: server.URL, http: hc}
}

type result struct {
	status int
	body   []byte
	err    error
}

func (c client) post(path string, body any) result {
	raw, ok := body.([]byte)
	if !ok {
		var err error
		raw, err = json.Marshal(body)
		if err != nil {
			return result{err: err}
		}
	}
	req, err := http.NewRequest(http.MethodPost, c.base+path, bytes.NewReader(raw))
	if err != nil {
		return result{err: err}
	}
	req.Header.Set("Authorization", "Bearer "+fixtureToken)
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return result{err: err}
	}
	defer res.Body.Close()
	reply, err := io.ReadAll(res.Body)
	return result{res.StatusCode, reply, err}
}

func (r result) want(t *testing.T, status int, code string) {
	t.Helper()
	if r.err != nil || r.status != status {
		t.Fatalf("response status=%d body=%s err=%v, want %d", r.status, r.body, r.err, status)
	}
	if code != "" && !bytes.Equal(bytes.TrimSpace(r.body), []byte(fmt.Sprintf(`{"error":%q}`, code))) {
		t.Fatalf("response body=%s, want error %q", r.body, code)
	}
}

func (r result) decode(t *testing.T, status int, dst any) {
	t.Helper()
	r.want(t, status, "")
	if err := json.Unmarshal(r.body, dst); err != nil {
		t.Fatalf("decode response: %v", err)
	}
}

func open(t *testing.T, c client, p approver.Proposal) string {
	t.Helper()
	var opened approver.Opened
	c.post(approver.OpenPath, p).decode(t, 201, &opened)
	if opened.ProposalID != p.ProposalID || opened.RequestDigest != p.RequestDigest || opened.ApprovalID == "" {
		t.Fatalf("unexpected Open response: %+v", opened)
	}
	return opened.ApprovalID
}

func lookup(t *testing.T, c client, req approver.LookupRequest) approver.Grant {
	t.Helper()
	var grant approver.Grant
	c.post(approver.LookupPath, req).decode(t, 200, &grant)
	if grant.LookupRequest != req {
		t.Fatalf("unexpected Lookup response: %+v", grant)
	}
	return grant
}

func use(t *testing.T, c client, req approver.UseRequest) approver.Receipt {
	t.Helper()
	var receipt approver.Receipt
	c.post(approver.UsePath, req).decode(t, 200, &receipt)
	if receipt.ApprovalID != req.ApprovalID || receipt.Step != req.Step || receipt.EventID != req.EventID || receipt.ReceiptID == "" {
		t.Fatalf("unexpected Use response: %+v", receipt)
	}
	return receipt
}

func TestDigestVectorsThroughHTTP(t *testing.T) {
	now, cases := vectors(t)
	for _, v := range cases {
		t.Run(v.Name, func(t *testing.T) {
			p := v.Proposal
			canonical, err := hex.DecodeString(v.Canonical)
			if err != nil {
				t.Fatal(err)
			}
			digest := sha256.Sum256(canonical)
			if hex.EncodeToString(digest[:]) != p.RequestDigest {
				t.Fatal("vector canonical bytes disagree with request digest")
			}
			actual, err := approver.RequestDigest(p)
			if err != nil || actual != p.RequestDigest {
				t.Fatalf("request digest = %s, %v, want %s", actual, err, p.RequestDigest)
			}
			for _, step := range p.Steps {
				if digest := approver.StepDigest(step.Command); digest != step.StepDigest {
					t.Fatalf("step %d digest = %s, want %s", step.Index, digest, step.StepDigest)
				}
			}
			s := approvertest.New(fixtureToken, func() time.Time { return time.Unix(now, 0) })
			c := newClient(t, s)
			id := open(t, c, p)
			c.post(approver.OpenPath, p).want(t, 409, "duplicate_proposal")
			req := approver.LookupRequest{ApprovalID: id, Caller: p.Caller}
			c.post(approver.LookupPath, req).want(t, 409, "approval_pending")
			if !s.Decide(id, true) {
				t.Fatal("fixture did not approve proposal")
			}
			wrongCaller := req
			wrongCaller.Caller += "-other"
			c.post(approver.LookupPath, wrongCaller).want(t, 404, "approval_not_found")

			for _, step := range p.Steps {
				req.Step = step.Index
				grant := lookup(t, c, req)
				if grant.ProposalID != p.ProposalID || grant.RequestDigest != p.RequestDigest ||
					grant.StepDigest != step.StepDigest || grant.ValidUntil != p.ValidUntil {
					t.Fatalf("unexpected grant binding: %+v", grant)
				}
				attempt := approver.UseRequest{Grant: grant, EventID: fmt.Sprintf("evt-%d", step.Index)}
				receipt := use(t, c, attempt)
				c.post(approver.UsePath, attempt).want(t, 409, "step_used")
				finish := approver.FinishRequest{Receipt: receipt, Outcome: approver.Succeeded}
				c.post(approver.FinishPath, finish).want(t, 204, "")
				c.post(approver.FinishPath, finish).want(t, 204, "")
				finish.Outcome = approver.Failed
				c.post(approver.FinishPath, finish).want(t, 409, "finish_conflict")
			}
		})
	}
}

func TestOpenRejectsChangesToDigestBinding(t *testing.T) {
	now, cases := vectors(t)
	s := approvertest.New(fixtureToken, func() time.Time { return time.Unix(now, 0) })
	c := newClient(t, s)
	original := cases[1].Proposal
	tests := []struct {
		name   string
		change func(*approver.Proposal)
	}{
		{"proposal ID", func(p *approver.Proposal) { p.ProposalID = strings.Repeat("1", 32) }},
		{"caller", func(p *approver.Proposal) { p.Caller += "x" }},
		{"server", func(p *approver.Proposal) { p.Server += "x" }},
		{"revision", func(p *approver.Proposal) { p.Revision += "x" }},
		{"table ID", func(p *approver.Proposal) { p.TableID = strings.Repeat("1", 64) }},
		{"expiry", func(p *approver.Proposal) { p.ValidUntil-- }},
		{"step count", func(p *approver.Proposal) { p.Steps = p.Steps[:1] }},
		{"step order", func(p *approver.Proposal) {
			p.Steps[0], p.Steps[1] = p.Steps[1], p.Steps[0]
			p.Steps[0].Index, p.Steps[1].Index = 0, 1
		}},
		{"command bytes", func(p *approver.Proposal) { p.Steps[0].Command = strings.TrimSpace(p.Steps[0].Command) }},
		{"command and step digest", func(p *approver.Proposal) {
			p.Steps[0].Command += " "
			p.Steps[0].StepDigest = approver.StepDigest(p.Steps[0].Command)
		}},
		{"request digest", func(p *approver.Proposal) { p.RequestDigest = strings.Repeat("1", 64) }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			p := original
			p.Steps = append([]approver.ProposalStep(nil), p.Steps...)
			test.change(&p)
			c.post(approver.OpenPath, p).want(t, 422, "digest_mismatch")
		})
	}
	t.Run("invalid requests", func(t *testing.T) {
		raw, err := json.Marshal(original)
		if err != nil {
			t.Fatal(err)
		}
		invalid := []string{
			strings.Replace(string(raw), `"tableId"`, `"tableID"`, 1),
			strings.Replace(string(raw), `"index":0`, `"index":0,"\u0069ndex":0`, 1),
			strings.Replace(string(raw), `"index":0`, `"index":null`, 1),
			strings.Replace(string(raw), `"index":0,`, "", 1),
			strings.Replace(string(raw), `"index":0`, `"index":1`, 1),
			strings.Replace(string(raw), `"index":0`, `"index":0e0`, 1),
			strings.Replace(string(raw), `"caller":"café"`, `"caller":"\ud800"`, 1),
			strings.Replace(string(raw), `"caller":"café"`, "\"caller\":\"\xff\"", 1),
			string(raw) + "{}",
		}
		for _, body := range invalid {
			c.post(approver.OpenPath, []byte(body)).want(t, 400, "invalid_request")
		}
		p := original
		p.RequestDigest = ""
		c.post(approver.OpenPath, p).want(t, 400, "invalid_request")
		p.Action = "ssh.batch"
		c.post(approver.OpenPath, p).want(t, 400, "unsupported_action")
		p = original
		p.Steps = []approver.ProposalStep{{Command: fixtureToken, StepDigest: approver.StepDigest(fixtureToken)}}
		c.post(approver.OpenPath, p).want(t, 400, "invalid_request")
	})
	open(t, c, original)
}

func TestUseIsAtomicAndBoundToExactGrant(t *testing.T) {
	now, cases := vectors(t)
	p := cases[1].Proposal
	s := approvertest.New(fixtureToken, func() time.Time { return time.Unix(now, 0) })
	c := newClient(t, s)
	id := open(t, c, p)
	if !s.Decide(id, true) {
		t.Fatal("fixture did not approve proposal")
	}
	next := approver.LookupRequest{ApprovalID: id, Caller: p.Caller, Step: 1}
	c.post(approver.LookupPath, next).want(t, 409, "step_blocked")
	grant := lookup(t, c, approver.LookupRequest{ApprovalID: id, Caller: p.Caller})
	mismatch := approver.UseRequest{Grant: grant, EventID: "evt-tampered"}
	mismatch.RequestDigest = strings.Repeat("0", 64)
	c.post(approver.UsePath, mismatch).want(t, 409, "approval_mismatch")

	const attempts = 16
	var ready sync.WaitGroup
	ready.Add(attempts)
	start := make(chan struct{})
	replies := make(chan result, attempts)
	for i := range attempts {
		go func() {
			ready.Done()
			<-start
			replies <- c.post(approver.UsePath, approver.UseRequest{Grant: grant, EventID: fmt.Sprintf("race-%d", i)})
		}()
	}
	ready.Wait()
	close(start)
	var receipt approver.Receipt
	wins := 0
	for range attempts {
		r := <-replies
		if r.status == 200 {
			r.decode(t, 200, &receipt)
			wins++
		} else {
			r.want(t, 409, "step_used")
		}
	}
	if wins != 1 {
		t.Fatalf("got %d successful uses, want one", wins)
	}
	c.post(approver.LookupPath, next).want(t, 409, "step_blocked")
	forgedReceipt := receipt
	forgedReceipt.EventID = "other"
	c.post(approver.FinishPath, approver.FinishRequest{Receipt: forgedReceipt, Outcome: approver.Succeeded}).want(t, 404, "receipt_not_found")
	c.post(approver.FinishPath, approver.FinishRequest{Receipt: receipt, Outcome: approver.Succeeded}).want(t, 204, "")
	lookup(t, c, next)
}

func TestLostUseReplyLeavesClaimRecorded(t *testing.T) {
	now, cases := vectors(t)
	p := cases[1].Proposal
	s := approvertest.New(fixtureToken, func() time.Time { return time.Unix(now, 0) })
	c := newClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == approver.UsePath {
			recorder := httptest.NewRecorder()
			s.ServeHTTP(recorder, r)
			if recorder.Code == http.StatusOK {
				panic(http.ErrAbortHandler)
			}
			w.Header().Set("Content-Type", recorder.Header().Get("Content-Type"))
			w.WriteHeader(recorder.Code)
			_, _ = w.Write(recorder.Body.Bytes())
			return
		}
		s.ServeHTTP(w, r)
	}))
	id := open(t, c, p)
	if !s.Decide(id, true) {
		t.Fatal("fixture did not approve proposal")
	}
	req := approver.LookupRequest{ApprovalID: id, Caller: p.Caller}
	grant := lookup(t, c, req)
	if r := c.post(approver.UsePath, approver.UseRequest{Grant: grant, EventID: "lost"}); r.err == nil {
		t.Fatalf("expected a lost reply, got %d %s", r.status, r.body)
	}
	c.post(approver.LookupPath, req).want(t, 409, "step_used")
	req.Step = 1
	c.post(approver.LookupPath, req).want(t, 409, "step_blocked")
}

func TestFinishHaltsBatchAndReleasesOpenSlot(t *testing.T) {
	now, cases := vectors(t)
	for _, outcome := range []approver.Outcome{approver.Failed, approver.Unknown} {
		t.Run(string(outcome), func(t *testing.T) {
			var clock atomic.Int64
			clock.Store(now)
			s := approvertest.New(fixtureToken, func() time.Time { return time.Unix(clock.Load(), 0) })
			c := newClient(t, s)
			p := cases[1].Proposal
			p.ValidUntil = now + 120
			p.RequestDigest, _ = approver.RequestDigest(p)
			id := open(t, c, p)
			if !s.Decide(id, true) {
				t.Fatal("fixture did not approve proposal")
			}
			req := approver.LookupRequest{ApprovalID: id, Caller: p.Caller}
			grant := lookup(t, c, req)
			receipt := use(t, c, approver.UseRequest{Grant: grant, EventID: "finish-event"})

			submit := func(i int) result {
				p := p
				p.ProposalID = fmt.Sprintf("%032x", i)
				p.RequestDigest, _ = approver.RequestDigest(p)
				return c.post(approver.OpenPath, p)
			}
			for i := 1; i < approver.MaxOpenPerCaller; i++ {
				submit(i).want(t, 201, "")
			}
			submit(approver.MaxOpenPerCaller).want(t, 429, "too_many_open")
			finish := approver.FinishRequest{Receipt: receipt, Outcome: outcome}
			c.post(approver.FinishPath, finish).want(t, 204, "")
			req.Step = 1
			c.post(approver.LookupPath, req).want(t, 409, "step_blocked")
			submit(approver.MaxOpenPerCaller).want(t, 201, "")

			clock.Store(p.ValidUntil)
			c.post(approver.LookupPath, req).want(t, 410, "approval_expired")
			c.post(approver.FinishPath, finish).want(t, 204, "")
		})
	}
}

func TestApproverDenialAndExpiry(t *testing.T) {
	now, cases := vectors(t)
	p := cases[0].Proposal
	var clock atomic.Int64
	clock.Store(now)
	s := approvertest.New(fixtureToken, func() time.Time { return time.Unix(clock.Load(), 0) })
	c := newClient(t, s)

	badAuth, err := c.http.Post(c.base+approver.OpenPath, "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	defer badAuth.Body.Close()
	raw, err := io.ReadAll(badAuth.Body)
	result{badAuth.StatusCode, raw, err}.want(t, 401, "unauthorized")
	c.post(approver.OpenPath, bytes.Repeat([]byte(" "), approver.MaxBodyBytes+1)).want(t, 413, "body_too_large")

	rejected := p
	rejected.ProposalID = strings.Repeat("a", 32)
	rejected.RequestDigest, err = approver.RequestDigest(rejected)
	if err != nil {
		t.Fatal(err)
	}
	denied := open(t, c, rejected)
	if !s.Decide(denied, false) || s.Decide(denied, true) {
		t.Fatal("fixture failed to preserve denial")
	}
	c.post(approver.LookupPath, approver.LookupRequest{ApprovalID: denied, Caller: p.Caller}).want(t, 403, "approval_denied")

	id := open(t, c, p)
	if !s.Decide(id, true) {
		t.Fatal("fixture did not approve proposal")
	}
	grant := lookup(t, c, approver.LookupRequest{ApprovalID: id, Caller: p.Caller})
	clock.Store(p.ValidUntil)
	c.post(approver.UsePath, approver.UseRequest{Grant: grant, EventID: "after-expiry"}).want(t, 410, "approval_expired")
}
