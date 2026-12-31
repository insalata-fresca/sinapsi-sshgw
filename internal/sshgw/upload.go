package sshgw

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
	protocol "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/hostkey"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/sshclient"
)

const maxTickets = 1024

type ticket struct {
	server string
	file   sshclient.Upload
	source string
	// hint is the unverified caller named when the ticket was issued.
	hint    string
	expires time.Time
	expiry  *time.Timer
}

type destination struct {
	host, path string
	port       int
}

type uploads struct {
	checked   map[string]bool
	opts      config.UploadOptions
	client    *http.Client
	publisher *Publisher
	now       func() time.Time
	mu        sync.Mutex
	pending   map[[32]byte]ticket
	active    map[destination]bool
}

var eventTarget = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// EnableUploads is called before the publisher runs and before serving MCP.
// The returned listener handler exposes no control-plane methods, even to an
// authenticated data caller.
func (t *Tools) EnableUploads(o config.UploadOptions, p *Publisher) (http.Handler, error) {
	if p == nil || !o.Peer.IsValid() || o.Limit < 1 || o.Limit > config.MaxUploadBytes || o.TTL < 1 || o.TTL > 300 {
		return nil, errors.New("uploads require a publisher, policy peer and bounded limits")
	}
	checked := make(map[string]bool)
	for _, target := range t.targets {
		e := target.entry
		if len(e.UploadPaths) == 0 {
			continue
		}
		pins, err := hostkey.New(e.HostKeyFingerprints, true)
		if err != nil || !pins.HasPin() || !eventTarget.MatchString(e.UploadEventTarget) {
			return nil, fmt.Errorf("server %q uploadPaths: supply a verified hostKeyFingerprint and a valid uploadEventTarget", e.Name)
		}
		// The write audit names the server in its subject.
		if !eventTarget.MatchString(e.Name) {
			return nil, fmt.Errorf("server %q uploadPaths: invalid write audit subject token. Use a name with 1 to 128 letters, digits, dashes or underscores", e.Name)
		}
		checked[e.Name] = true
	}
	t.uploads = &uploads{checked: checked,
		opts: o, publisher: p, now: time.Now,
		pending: make(map[[32]byte]ticket),
		active:  make(map[destination]bool),
		client: &http.Client{
			Transport: &http.Transport{
				DisableCompression:     true,
				DisableKeepAlives:      true,
				MaxResponseHeaderBytes: 64 << 10,
				TLSClientConfig:        &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: o.CloudRoots}},
			Timeout:       time.Duration(t.opts.CommandTimeoutMs) * time.Millisecond,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
	p.auditEnabled = t.needsAuditStream()
	return http.HandlerFunc(t.redeem), nil
}

func (u *uploads) issue(v ticket) string {
	var b [32]byte
	rand.Read(b[:])
	token := hex.EncodeToString(b[:])
	u.mu.Lock()
	defer u.mu.Unlock()
	now := u.now()
	if len(u.pending) >= maxTickets {
		return ""
	}
	ttl := time.Duration(u.opts.TTL) * time.Second
	v.expires = now.Add(ttl)
	key := sha256.Sum256([]byte(token))
	// Release signed URLs on expiry even if no more requests arrive.
	v.expiry = time.AfterFunc(ttl, func() {
		u.mu.Lock()
		delete(u.pending, key)
		u.mu.Unlock()
	})
	u.pending[key] = v
	return token
}

func (u *uploads) consume(token string) (ticket, bool) {
	key := sha256.Sum256([]byte(token))
	u.mu.Lock()
	defer u.mu.Unlock()
	v, ok := u.pending[key]
	if ok {
		v.expiry.Stop()
		delete(u.pending, key)
	}
	return v, ok && u.now().Before(v.expires)
}

func (t *Tools) issueUpload(r *http.Request, a arguments) any {
	u := t.uploads
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	if u == nil || err != nil || peer.Addr().Unmap() != u.opts.Peer {
		return failure("upload unavailable for this peer")
	}
	name, refusal := selectServer(a, "default")
	if refusal != "" {
		return failure(refusal)
	}
	target, ok := t.targets[name]
	if !ok || !u.checked[name] {
		return failure("unknown upload server")
	}
	file := sshclient.Upload{Path: stringValue(a.text["remotePath"]), SHA256: stringValue(a.text["sha256"])}
	size := a.number["size"]
	if size == nil {
		return failure("size required")
	}
	file.Size = *size
	if !file.Valid(u.opts.Limit) {
		return failure("upload refused by policy")
	}
	answer := t.checkUpload(r.Context(), target, file)
	if answer.Decision != protocol.Allow {
		return answer.refusal()
	}
	v := ticket{server: name, file: file, hint: a.callerHint}
	if raw := a.text["opencloudUrl"]; raw != nil {
		if !cloudAllowed(*raw, u.opts.CloudHost) {
			return failure("invalid OpenCloud source")
		}
		v.source = *raw
	}
	token := u.issue(v)
	if token == "" {
		return failure("upload ticket capacity reached")
	}
	return object{"ok": true, "ticket": token, "expiresIn": u.opts.TTL}
}

// checkUpload answers Allow only for a path that uploadPaths lists. The core
// would let other paths ask for an approval. Here that is a refusal.
func (t *Tools) checkUpload(ctx context.Context, s target, file sshclient.Upload) decision {
	q := s.question(protocol.Upload, t.rules.TableID)
	q.Path, q.Content = file.Path, fmt.Sprintf("%d:%s", file.Size, file.SHA256)
	d := t.ask(ctx, s, q)
	if d.err == nil && (d.Decision == protocol.Approval || d.Decision == protocol.Allow && d.Code != protocol.RunsUnasked) {
		d.Decision, d.unlisted = protocol.Deny, true
	}
	if d.Decision != protocol.Allow && t.emit != nil {
		t.emit(t.event(s, d, "", "", "sshgw.upload"))
	}
	return d
}

func cloudAllowed(raw, host string) bool {
	if host == "" || len(raw) > 8192 || strings.ContainsAny(raw, "#\\") {
		return false
	}
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.User == nil && u.Host == host && u.Hostname() != "" && u.Opaque == ""
}

// Serialize promotion per destination across registry aliases. Different
// tickets may race. The second writer must not back up a stale version.
func (u *uploads) reserve(d destination) func() {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.active[d] {
		return nil
	}
	u.active[d] = true
	return func() {
		u.mu.Lock()
		delete(u.active, d)
		u.mu.Unlock()
	}
}

func validDataRequest(r *http.Request) bool {
	if r.Method != http.MethodPut || r.URL.EscapedPath() != "/upload" || r.URL.RawQuery != "" || r.URL.ForceQuery || len(r.Trailer) != 0 {
		return false
	}
	for name := range r.Header {
		switch http.CanonicalHeaderKey(name) {
		case "Authorization", "Content-Length", "Content-Type", "User-Agent", "Accept", "Accept-Encoding", "Expect", "Connection":
		default:
			return false
		}
	}
	return true
}

// Two outcomes that only an upload has, next to those of a write.
const (
	outcomeNotCommitted = "not_committed"
	outcomeCommitted    = "committed"
)

func uploadOutcome(p sshclient.UploadPhase) string {
	switch p {
	case sshclient.UploadNotStarted:
		return outcomeNotStarted
	case sshclient.UploadNotCommitted:
		return outcomeNotCommitted
	case sshclient.UploadCommitted:
		return outcomeCommitted
	}
	return outcomeUnknown
}

var errUploadAudit = errors.New("write audit unavailable")

// uploadFailure is a fixed text. A transport error may name the address.
func uploadFailure(p sshclient.UploadPhase, err error) string {
	switch {
	case errors.Is(err, errUploadAudit):
		return errUploadAudit.Error()
	case p == sshclient.UploadUnknown:
		return "the file may be in place. Do not repeat the upload. Read the file on the server first"
	case p == sshclient.UploadNotCommitted && errors.Is(err, sshclient.ErrInvalidStream):
		return "upload length or digest mismatch. The destination is unchanged. A temporary file may remain"
	case p == sshclient.UploadNotCommitted:
		return "upload stopped before its last byte. The destination is unchanged. A temporary file may remain"
	case errors.Is(err, sshclient.ErrInvalidStream):
		return sshclient.ErrInvalidStream.Error()
	}
	return startRefusal(err)
}

type uploadOutput struct {
	OK            bool    `json:"ok"`
	Error         string  `json:"error,omitempty"`
	Outcome       string  `json:"outcome"`
	ID            string  `json:"id"`
	BytesSent     *int    `json:"bytes_sent,omitempty"`
	Backup        *string `json:"backup,omitempty"`
	BackupUnknown bool    `json:"backup_unknown,omitempty"`
	auditFlag
}

func newUploadRecord(s target, v ticket, peer, id string, e DecisionEvent) writeEvent {
	start := time.Now()
	data := object{
		"tool": "sshgw.upload", "id": id, "rules_sha256": e.TableID, "revision": s.revision,
		"ts": start.UTC().Format(time.RFC3339Nano), "peer": peer, "caller": peer, "target": s.entry.Name,
		"path": v.file.Path, "size": v.file.Size, "sha256": v.file.SHA256,
	}
	e.fields(data)
	if v.hint != "" {
		data["caller_hint"] = v.hint
		data["caller_hint_trust"] = "unverified"
	}
	return writeEvent{start, s.entry.Name, data}
}

// storeAndUpload connects only after the intent is acknowledged. It reports
// whether the completion of an upload with a stored intent is confirmed.
func (t *Tools) storeAndUpload(ctx context.Context, s target, file sshclient.Upload, src io.Reader, record writeEvent) (r sshclient.UploadResult, confirmed bool, err error) {
	p := t.uploads.publisher
	if !p.beginWrite(ctx, record) {
		record.data["outcome"] = outcomeNotStarted
		p.finishWrite(record, false, errUploadAudit.Error())
		return sshclient.UploadResult{Phase: sshclient.UploadNotStarted}, true, errUploadAudit
	}
	record.data["phase"] = "completion"
	record.data["decision"] = "allow"
	record.data["outcome"] = outcomeUnknown
	defer func() { confirmed = p.finishWrite(record, true, "") }()
	r, err = t.ssh.Upload(ctx, s.entry, file, src)
	record.data["outcome"] = uploadOutcome(r.Phase)
	if r.Phase != sshclient.UploadCommitted {
		record.data["reason"] = uploadFailure(r.Phase, err)
		return r, false, err
	}
	record.data["backup"] = r.Backup
	if r.BackupUnknown {
		record.data["backup_unknown"] = true
	}
	return r, false, nil
}

func (t *Tools) redeem(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	auth := r.Header.Values("Authorization")
	if len(auth) != 1 || !strings.HasPrefix(auth[0], "Bearer ") || len(auth[0]) != 71 {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	u := t.uploads
	v, ok := u.consume(auth[0][7:])
	if !ok || !u.checked[v.server] {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	e := t.targets[v.server].entry
	audit := uploadEvent{target: e.UploadEventTarget, id: uuid(), details: object{"outcome": outcomeNotStarted}}
	defer func() {
		if !audit.success {
			log.Printf("upload failed target=%s id=%s outcome=%s", audit.target, audit.id, audit.details["outcome"])
		}
		u.publisher.enqueue(audit)
	}()
	// Until the SSH client reports a phase, nothing has started.
	refuse := func(status int, msg string) {
		writeJSON(w, status, uploadOutput{Error: msg, Outcome: outcomeNotStarted, ID: audit.id})
	}
	if !validDataRequest(r) {
		refuse(http.StatusBadRequest, "invalid upload request")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Duration(t.opts.CommandTimeoutMs)*time.Millisecond)
	defer cancel()
	deadline, _ := ctx.Deadline()
	_ = http.NewResponseController(w).SetReadDeadline(deadline)
	expected := int64(v.file.Size)
	if v.source != "" {
		expected = 0
	}
	if r.ContentLength >= 0 && r.ContentLength != expected {
		refuse(http.StatusBadRequest, "the body does not have the announced length")
		return
	}
	release, err := t.admit(ctx, nil)
	if err != nil {
		refuse(http.StatusServiceUnavailable, "no upload slot before the deadline")
		return
	}
	defer release()
	unlock := u.reserve(destination{strings.ToLower(e.Host), v.file.Path, e.Port})
	if unlock == nil {
		refuse(http.StatusConflict, "another upload to this destination is running")
		return
	}
	defer unlock()
	s := t.targets[v.server]
	answer := t.checkUpload(ctx, s, v.file)
	audit.details["revision"] = s.revision
	event := t.event(s, answer, "", "", "sshgw.upload")
	event.fields(audit.details)
	if answer.Decision != protocol.Allow {
		refuse(http.StatusForbidden, answer.reason())
		return
	}
	var src io.Reader = r.Body
	if v.source != "" {
		if n, err := io.Copy(io.Discard, io.LimitReader(r.Body, 1)); n != 0 || err != nil {
			refuse(http.StatusBadRequest, "the body must be empty for an OpenCloud source")
			return
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.source, nil)
		if err != nil {
			refuse(http.StatusBadRequest, "invalid OpenCloud source")
			return
		}
		res, err := u.client.Do(req)
		if err != nil {
			refuse(http.StatusBadGateway, "OpenCloud source unavailable")
			return
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusOK || len(res.Header.Values("Content-Encoding")) != 0 || (res.ContentLength >= 0 && res.ContentLength != int64(v.file.Size)) {
			refuse(http.StatusBadGateway, "unexpected answer from the OpenCloud source")
			return
		}
		src = res.Body
	}
	if err := t.permission(s, answer, audit.details); err != nil {
		refuse(http.StatusForbidden, uploadReason)
		return
	}
	record := newUploadRecord(s, v, peerIP(r.RemoteAddr), audit.id, event)
	record.data["permission"] = audit.details["permission"]
	audit.details["outcome"] = outcomeUnknown
	result, confirmed, err := t.storeAndUpload(ctx, s, v.file, src, record)
	out := uploadOutput{Outcome: uploadOutcome(result.Phase), ID: audit.id, auditFlag: auditFlag{CompletionAuditUnconfirmed: !confirmed}}
	audit.details["outcome"] = out.Outcome
	if result.Phase != sshclient.UploadCommitted {
		out.Error = uploadFailure(result.Phase, err)
		status := http.StatusBadGateway
		switch {
		case errors.Is(err, errUploadAudit):
			status = http.StatusServiceUnavailable
		case errors.Is(err, sshclient.ErrInvalidStream):
			status = http.StatusBadRequest
		}
		writeJSON(w, status, out)
		return
	}
	audit.success = true
	out.OK, out.BytesSent, out.Backup, out.BackupUnknown = true, &v.file.Size, &result.Backup, result.BackupUnknown
	if result.BackupUnknown {
		out.Backup = nil
	}
	writeJSON(w, http.StatusOK, out)
}
