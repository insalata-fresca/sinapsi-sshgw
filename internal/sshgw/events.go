package sshgw

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nkeys"

	v "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
)

const (
	defaultSubjectPrefix = "sinapsi"
	defaultUploadMarker  = "UPLOAD_EMIT_STATUS"
	authzSubjectSuffix   = "security.authz.q2."
	queueCapacity        = 128
)

var (
	validSubjectPrefix = regexp.MustCompile(`^[A-Za-z0-9_-]+(\.[A-Za-z0-9_-]+)*$`)
	validUploadMarker  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

type DecisionEvent struct {
	Answer                                                v.Answer
	Core, TableID                                         string
	Tool, QuestionSHA256                                  string
	Verdict, Reason, Server, Command, CorrelationID, Tier string
	Shadow                                                bool
	Enforced                                              *bool
	// Original is the command before any step shortened it, or empty when Command
	// is that text. It decides what the event hides and is never published.
	Original string
}

func (e DecisionEvent) subjectSuffix() string {
	verdict := e.Verdict
	if verdict == "requiresApproval" {
		verdict = "requires-approval"
	}
	return authzSubjectSuffix + verdict + ".cse"
}

func (e DecisionEvent) data() object {
	original := e.Original
	if original == "" {
		original = e.Command
	}
	command := hideCommand(Sanitize(e.Command), original)
	chars := 0
	for i, r := range command {
		width := 1
		if r > 0xffff {
			width = 2
		}
		if chars+width > 240 {
			replacement := ""
			if chars < 240 {
				replacement = "\uFFFD"
			}
			command = command[:i] + replacement + "\u2026"
			break
		}
		chars += width
	}

	verb := strings.TrimLeftFunc(e.Command, unicode.IsSpace)
	if end := strings.IndexAny(verb, " \t"); end >= 0 {
		verb = verb[:end]
	}
	if i := strings.LastIndexByte(verb, '/'); i >= 0 && i+1 < len(verb) {
		verb = verb[i+1:]
	}
	verb = hideVerb(verb, original)
	correlation := e.CorrelationID
	if correlation == "" {
		correlation = uuid()
	}
	tool, question := e.Tool, "command-safety"
	if tool == "" {
		tool = "sshgw.execute-command"
	}
	switch {
	case e.QuestionSHA256 != "":
		question = "core-comparison"
	case tool == "sshgw.read_file":
		question = "file-safety"
	case tool == "sshgw.upload":
		question = "upload-safety"
	}
	digest := sha256.Sum256([]byte(tool + "|" + e.Server + "|" + e.Command))
	tier := e.Tier
	if tier == "" {
		tier = "unknown"
	}
	enforced := !e.Shadow
	if e.Enforced != nil {
		enforced = *e.Enforced
	}
	data := object{
		"rules_sha256": e.TableID, "layer": "q2", "question": question, "surface": "in-mcp-authorizer",
		"tool": tool, "server": e.Server, "verb": verb, "verdict": e.Verdict,
		"tier": tier, "reason": e.Reason, "command": command, "correlation_id": correlation,
		"request_digest": fmt.Sprintf("%x", digest), "mode": modeLabel(e.Shadow), "enforced": enforced,
	}
	e.fields(data)
	return data
}

func (e DecisionEvent) fields(data object) {
	a := e.Answer
	data["class"], data["code"], data["detail"] = a.Class, v.CodeName(a.Code), a.Detail
	data["stage"], data["word"], data["core"], data["tableId"] = a.Stage, a.Word, e.Core, e.TableID
	if e.Command == decisionUnavailable {
		data["code"] = "GATEWAY_REFUSED"
	}
	if e.QuestionSHA256 != "" {
		data["question_sha256"] = e.QuestionSHA256
	}
}

func (e DecisionEvent) envelope(source, eventType string) object {
	return object{
		"specversion": "1.0", "type": eventType, "source": source, "id": uuid(),
		"time":            time.Now().UTC().Format("2006-01-02T15:04:05.000000Z"),
		"datacontenttype": "application/json", "data": e.data(),
	}
}

func uuid() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

type brokerEvent interface {
	subjectSuffix() string
	envelope(source, eventType string) object
}

type uploadEvent struct {
	target, id string
	success    bool
	details    object
}

func (e uploadEvent) subjectSuffix() string {
	if !e.success {
		return authzSubjectSuffix + "deny.upload"
	}
	return "config." + e.target + ".file.upload"
}
func (e uploadEvent) envelope(source, eventType string) object {
	data := object{"tool": "sshgw.upload", "target": e.target, "success": e.success}
	for k, val := range e.details {
		data[k] = val
	}
	return object{"specversion": "1.0", "type": eventType, "source": source, "id": e.id,
		"time": time.Now().UTC().Format("2006-01-02T15:04:05.000000Z"), "datacontenttype": "application/json",
		"data": data}
}

func (p *Publisher) dropped(event brokerEvent) {
	switch e := event.(type) {
	case writeIntent:
		e.ready <- false
	case writeCompletion:
		logDroppedWrite(e.writeEvent)
		e.ready <- false
	case writeEvent:
		logDroppedWrite(e)
	case uploadEvent:
		if e.success {
			marker := p.uploadMarker
			if marker == "" {
				marker = defaultUploadMarker
			}
			log.Printf("%s=NOT_EMITTED_BACKFILL_REQUIRED target=%s id=%s", marker, e.target, e.id)
		}
	}
}

type Publisher struct {
	mu                  sync.Mutex
	reserved            int
	auditEnabled        bool
	local               *fileAudit
	discardOnce         sync.Once
	closed              bool
	queue               chan brokerEvent
	url, source, prefix string
	subjectPrefix       string
	uploadMarker        string
	options             []nats.Option
	key                 nkeys.KeyPair
	timeout             time.Duration
	// completionWait overrides defaultCompletionWait when it is positive.
	completionWait time.Duration
}

func (p *Publisher) subject(suffix string) string {
	prefix := p.subjectPrefix
	if prefix == "" {
		prefix = defaultSubjectPrefix
	}
	return prefix + "." + suffix
}

func ShadowFromEnvironment() bool {
	return strings.ToLower(strings.TrimSpace(os.Getenv("SSHGW_AUTHZ_MODE"))) == "shadow"
}

// PublisherFromEnvironment validates scoped configuration without connecting.
func PublisherFromEnvironment() (*Publisher, error) {
	seedPath, public := os.Getenv("SSHGW_AUTHZ_NATS_SEED_PATH"), os.Getenv("SSHGW_AUTHZ_NATS_NKEY")
	sink, explicit := os.LookupEnv("SSHGW_AUDIT_SINK")
	path, file := os.LookupEnv("SSHGW_AUDIT_FILE")
	if explicit && sink != "nats" && sink != "file" {
		return nil, errors.New("SSHGW_AUDIT_SINK: expected nats or file")
	}
	if file && (seedPath != "" || public != "" || sink == "nats") {
		return nil, errors.New("SSHGW_AUDIT_FILE conflicts with NATS credentials or SSHGW_AUDIT_SINK=nats")
	}
	if file {
		if err := checkAuditFile(path); err != nil {
			return nil, err
		}
		return &Publisher{queue: make(chan brokerEvent, queueCapacity), local: &fileAudit{path: path}, timeout: 10 * time.Second}, nil
	}
	if sink == "file" {
		return nil, errors.New("SSHGW_AUDIT_SINK=file requires SSHGW_AUDIT_FILE")
	}
	if strings.TrimSpace(seedPath) == "" || strings.TrimSpace(public) == "" {
		if sink == "nats" {
			return nil, errors.New("SSHGW_AUDIT_SINK=nats requires SSHGW_AUTHZ_NATS_SEED_PATH and SSHGW_AUTHZ_NATS_NKEY")
		}
		return nil, nil
	}
	if !nkeys.IsValidPublicUserKey(public) {
		return nil, errors.New("invalid SSHGW_AUTHZ_NATS_NKEY")
	}
	// These generic bindings are read by Sinapsi.Nats before the publisher
	// overrides them with the scoped values and its fixed client name.
	_ = os.Getenv("NATS_NKEY_SEED_PATH")
	_ = os.Getenv("NATS_CLIENT_NAME")
	if key := os.Getenv("NATS_NKEY"); len(key) > 256 || strings.ContainsFunc(key, controlOrSpace) {
		return nil, errors.New("invalid NATS_NKEY")
	}
	broker := envOr("NATS_URL", "nats://127.0.0.1:4222")
	if len(broker) > 2048 || strings.ContainsFunc(broker, controlOrSpace) {
		return nil, errors.New("invalid NATS_URL")
	}
	tlsDisabled := os.Getenv("NATS_TLS_DISABLE")
	plaintext := tlsDisabled == "1" || strings.EqualFold(tlsDisabled, "true")
	for _, address := range strings.Split(broker, ",") {
		u, err := url.Parse(address)
		if err != nil || u.Hostname() == "" || u.User != nil {
			return nil, errors.New("invalid NATS_URL")
		}
		switch u.Scheme {
		case "nats", "ws":
		case "tls", "wss":
			if plaintext {
				return nil, errors.New("NATS_TLS_DISABLE conflicts with NATS_URL")
			}
		default:
			return nil, errors.New("invalid NATS_URL scheme")
		}
	}
	timeout := 10000
	if raw := os.Getenv("NATS_CONNECT_TIMEOUT_MS"); raw != "" {
		n, err := strconv.Atoi(strings.Trim(raw, " \t\r\n\v\f"))
		if err != nil || n < 1 || n > 120000 {
			return nil, errors.New("invalid NATS_CONNECT_TIMEOUT_MS")
		}
		timeout = n
	}
	source := envOr("SSHGW_AUTHZ_EVENT_SOURCE", "sshgw-mcp://authz/")
	if strings.TrimSpace(source) == "" || len(source) > 512 || strings.ContainsFunc(source, unicode.IsControl) {
		return nil, errors.New("invalid SSHGW_AUTHZ_EVENT_SOURCE")
	}
	subjectPrefix := envOr("SSHGW_SUBJECT_PREFIX", defaultSubjectPrefix)
	if len(subjectPrefix) > 128 || !validSubjectPrefix.MatchString(subjectPrefix) {
		return nil, errors.New("invalid SSHGW_SUBJECT_PREFIX")
	}
	uploadMarker := envOr("SSHGW_UPLOAD_EMIT_LOG_MARKER", defaultUploadMarker)
	if len(uploadMarker) > 128 || !validUploadMarker.MatchString(uploadMarker) {
		return nil, errors.New("invalid SSHGW_UPLOAD_EMIT_LOG_MARKER")
	}
	p := &Publisher{
		queue: make(chan brokerEvent, queueCapacity), url: broker, source: source,
		prefix: envOr("CLOUDEVENTS_TYPE_PREFIX", "com.example."), timeout: time.Duration(timeout) * time.Millisecond,
		subjectPrefix: subjectPrefix, uploadMarker: uploadMarker,
		options: []nats.Option{
			nats.Name("sshgw-mcp-authz"), nats.Timeout(time.Duration(timeout) * time.Millisecond),
			nats.NoReconnect(),
		},
	}
	if caFile := os.Getenv("NATS_TLS_CA_FILE"); !plaintext && caFile != "" {
		data, err := os.ReadFile(caFile)
		if err != nil {
			return nil, errors.New("cannot read NATS_TLS_CA_FILE")
		}
		roots := x509.NewCertPool()
		if !roots.AppendCertsFromPEM(data) {
			return nil, errors.New("invalid NATS_TLS_CA_FILE")
		}
		p.options = append(p.options, nats.Secure(&tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}))
	}

	seed, err := os.ReadFile(seedPath)
	if err != nil {
		return nil, errors.New("cannot read SSHGW_AUTHZ_NATS_SEED_PATH")
	}
	defer clear(seed)
	p.key, err = nkeys.FromSeed(bytes.TrimSpace(seed))
	if err != nil {
		return nil, errors.New("invalid SSHGW_AUTHZ_NATS_SEED_PATH")
	}
	actual, err := p.key.PublicKey()
	if err != nil || actual != public {
		p.key.Wipe()
		return nil, errors.New("SSHGW_AUTHZ_NATS_NKEY does not match scoped seed")
	}
	p.options = append(p.options, nats.Nkey(public, p.key.Sign))
	return p, nil
}

// Emit queues a decision without network I/O. Saturation and shutdown drop
// new events. The queue lock covers only the closed check and channel send.
func (p *Publisher) Emit(e DecisionEvent) { p.enqueue(e) }

func (p *Publisher) enqueue(e brokerEvent) {
	// Skip NATS-only telemetry before capacity and shutdown accounting.
	if p.local != nil {
		switch e.(type) {
		case DecisionEvent, uploadEvent:
			return
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed || len(p.queue)+p.reserved >= cap(p.queue) {
		p.dropped(e)
		return
	}
	p.queue <- e
}

// StopAccepting closes the input once all HTTP handlers have had a chance to
// finish. Run processes queued events in order before flushing.
func (p *Publisher) StopAccepting() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.closed {
		p.closed = true
		close(p.queue)
	}
}

// DiscardPending records backfill markers without waiting for broker I/O.
// If the canceled worker starts draining first, shutdown must wait for
// its final log write, even when the channel already looks empty.
func (p *Publisher) DiscardPending() {
	p.discardOnce.Do(func() {
		p.StopAccepting()
		for event := range p.queue {
			p.dropped(event)
		}
	})
}

type eventConnection interface {
	IsClosed() bool
	Publish(string, []byte) error
	FlushWithContext(context.Context) error
	Close()
}

// LocalAudit reports whether Run owns a local file that must be closed.
func (p *Publisher) LocalAudit() bool { return p != nil && p.local != nil }

// Run owns the file or the key and connection. Cancel ctx to abandon the
// drain. The caller calls StopAccepting for a graceful drain.
func (p *Publisher) Run(ctx context.Context) {
	if p.local != nil {
		p.runFile(ctx)
		return
	}
	defer p.key.Wipe()
	p.run(ctx, func(ctx context.Context) (eventConnection, error) {
		opts := append([]nats.Option(nil), p.options...)
		opts = append(opts, nats.SetCustomDialer(publisherDialer{ctx, p.timeout}))
		nc, err := nats.Connect(p.url, opts...)
		if err != nil {
			return nil, err
		}
		if p.auditEnabled {
			js, err := nc.JetStream()
			if err == nil {
				return &streamConnection{nc, js}, nil
			}
		}
		return nc, nil
	})
}

func (p *Publisher) run(ctx context.Context, connect func(context.Context) (eventConnection, error)) {
	ctx, cancel := context.WithCancel(ctx)
	var nc eventConnection
	var initial chan eventConnection
	var discovered chan string
	var warmDone chan struct{}
	defer func() {
		if ctx.Err() != nil {
			p.DiscardPending()
		}
		cancel()
		if warmDone != nil {
			// Join the startup worker before Run wipes the NKey signer.
			<-warmDone
		}
		if initial != nil {
			if unused := <-initial; unused != nil {
				unused.Close()
			}
		}
		if nc != nil {
			nc.Close()
		}
	}()
	if p.auditEnabled && ctx.Err() == nil {
		initial = make(chan eventConnection, 1)
		discovered = make(chan string, 1)
		warmDone = make(chan struct{})
		go func(connection chan<- eventConnection, stream chan<- string) {
			defer close(warmDone)
			warm, _ := connect(ctx)
			// The event loop can publish ordinary telemetry as soon as the
			// connection opens, while JetStream discovery runs on it.
			connection <- warm
			name := p.discoverWriteStream(ctx, warm)
			if name == "" && ctx.Err() == nil {
				log.Print("write audit stream unavailable; writes disabled until restart")
			}
			stream <- name
		}(initial, discovered)
	}
	var stream string
	var retryAt time.Time
	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
			return
		case event, ok := <-p.queue:
			if !ok {
				if nc != nil && !nc.IsClosed() {
					flush, cancel := context.WithTimeout(ctx, 2*time.Second)
					_ = nc.FlushWithContext(flush)
					cancel()
				}
				return
			}
			if initial != nil {
				select {
				case nc = <-initial:
					initial = nil
				case <-ctx.Done():
					p.dropped(event)
					return
				}
			}
			if nc == nil || nc.IsClosed() {
				if time.Now().Before(retryAt) {
					p.dropped(event)
					continue
				}
				var err error
				nc, err = connect(ctx)
				if err != nil {
					p.dropped(event)
					retryAt = time.Now().Add(time.Second)
					continue
				}
			}
			subject := p.subject(event.subjectSuffix())
			data, err := json.Marshal(event.envelope(p.source, p.prefix+subject))
			if err != nil || ctx.Err() != nil {
				p.dropped(event)
				continue
			}
			if auditReply(event) != nil {
				if discovered != nil {
					select {
					case stream = <-discovered:
						discovered = nil
					case <-ctx.Done():
						p.dropped(event)
						return
					}
				}
				p.confirmAudit(event, streamAudit{ctx, nc, stream}, subject, data)
				continue
			}
			if nc.Publish(subject, data) != nil {
				p.dropped(event)
				continue
			}
			upload, _ := event.(uploadEvent)
			_, isWrite := event.(writeEvent)
			if upload.success || isWrite {
				flush, cancel := context.WithTimeout(ctx, 2*time.Second)
				if nc.FlushWithContext(flush) != nil {
					p.dropped(event)
				}
				cancel()
			}
		}
	}
}

// Cancel the socket as well as the dial so a stalled broker handshake cannot
// hold the publisher after the shutdown deadline.
type publisherDialer struct {
	ctx     context.Context
	timeout time.Duration
}

func (d publisherDialer) Dial(network, address string) (net.Conn, error) {
	dialer := net.Dialer{Timeout: d.timeout}
	conn, err := dialer.DialContext(d.ctx, network, address)
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(d.ctx, func() { _ = conn.Close() })
	// nats.go compares net.Conn values. A pointer stays comparable even
	// though publisherSocket contains a function.
	return &publisherSocket{Conn: conn, stop: stop}, nil
}

type publisherSocket struct {
	net.Conn
	stop func() bool
}

func (s *publisherSocket) Close() error {
	s.stop()
	return s.Conn.Close()
}

func controlOrSpace(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }

func envOr(name, fallback string) string {
	if s := os.Getenv(name); s != "" {
		return s
	}
	return fallback
}
