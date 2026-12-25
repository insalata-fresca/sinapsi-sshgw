package sshgw

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"io"
	"log"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/core"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/hostkey"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/sshclient"
)

const maxTickets = 1024

type ticket struct {
	server  string
	file    sshclient.Upload
	source  string
	expires time.Time
	expiry  *time.Timer
}

type destination struct {
	host, path string
	port       int
}

type uploads struct {
	opts      config.UploadOptions
	client    *http.Client
	publisher *Publisher
	now       func() time.Time
	mu        sync.Mutex
	pending   map[[32]byte]ticket
	active    map[destination]bool
}

var eventTarget = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// EnableUploads is called before serving MCP. The returned listener handler
// exposes no control-plane methods, even to an authenticated data caller.
func (t *Tools) EnableUploads(o config.UploadOptions, p *Publisher) (http.Handler, error) {
	if p == nil || !o.Peer.IsValid() || o.Limit < 1 || o.Limit > config.MaxUploadBytes || o.TTL < 1 || o.TTL > 300 {
		return nil, errors.New("uploads require a publisher, policy peer and bounded limits")
	}
	for _, target := range t.targets {
		e := target.entry
		if len(e.UploadPaths) == 0 {
			continue
		}
		pins, err := hostkey.New(e.HostKeyFingerprints, true)
		if err != nil || !pins.HasPin() || !eventTarget.MatchString(e.UploadEventTarget) {
			return nil, errors.New("upload targets require an SSH pin and uploadEventTarget")
		}
	}
	t.uploads = &uploads{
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
	if !ok {
		return failure("unknown upload server")
	}
	file := sshclient.Upload{Path: stringValue(a.text["remotePath"]), SHA256: stringValue(a.text["sha256"])}
	size := a.number["size"]
	if size == nil {
		return failure("size required")
	}
	file.Size = *size
	policy := target.writePolicy()
	if target.policy == nil || !file.Valid(u.opts.Limit) {
		return failure("upload refused by policy")
	}
	answer := t.decider.Upload(r.Context(), file.Path, *target.policy, policy)
	if !answer.Allowed || !slices.Contains(target.entry.UploadPaths, file.Path) {
		t.emitFileDisagreement(target, "sshgw.upload", core.QuestionSHA256(answer.Err))
		if errors.Is(answer.Err, core.ErrBusy) {
			return failure(core.ErrBusy.Error())
		}
		return failure("upload refused by policy")
	}
	v := ticket{server: name, file: file}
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

func (t *Tools) redeem(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	auth := r.Header.Values("Authorization")
	if len(auth) != 1 || !strings.HasPrefix(auth[0], "Bearer ") || len(auth[0]) != 71 {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	u := t.uploads
	v, ok := u.consume(auth[0][7:])
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	e := t.targets[v.server].entry
	audit := uploadEvent{target: e.UploadEventTarget, id: uuid()}
	defer func() {
		if !audit.success {
			log.Printf("upload failed target=%s id=%s", audit.target, audit.id)
		}
		u.publisher.enqueue(audit)
	}()
	if !validDataRequest(r) {
		w.WriteHeader(http.StatusBadRequest)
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
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	release, err := t.admit(ctx, nil)
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	defer release()
	unlock := u.reserve(destination{strings.ToLower(e.Host), v.file.Path, e.Port})
	if unlock == nil {
		w.WriteHeader(http.StatusConflict)
		return
	}
	defer unlock()
	var src io.Reader = r.Body
	if v.source != "" {
		if n, err := io.Copy(io.Discard, io.LimitReader(r.Body, 1)); n != 0 || err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.source, nil)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		res, err := u.client.Do(req)
		if err != nil {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusOK || len(res.Header.Values("Content-Encoding")) != 0 || (res.ContentLength >= 0 && res.ContentLength != int64(v.file.Size)) {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		src = res.Body
	}
	backup, err := t.ssh.Upload(ctx, e, v.file, src)
	if errors.Is(err, sshclient.ErrInvalidStream) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	audit.success = true
	writeJSON(w, http.StatusOK, object{"ok": true, "bytes_sent": v.file.Size, "backup": backup, "id": audit.id})
}
