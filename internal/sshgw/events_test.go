package sshgw

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/insalata-fresca/sinapsi-sshgw/rules"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nkeys"
)

func TestCSharpEventContract(t *testing.T) {
	var captures []struct {
		Command, Subject string
		Envelope         json.RawMessage
	}
	loadFixture(t, "testdata/events.json", &captures)
	for _, c := range captures {
		var fixture struct {
			Source, Type string
			Data         struct {
				Mode          string
				CorrelationID string `json:"correlation_id"`
			}
		}
		if err := json.Unmarshal(c.Envelope, &fixture); err != nil {
			t.Fatal(err)
		}
		t.Run(fixture.Data.CorrelationID, func(t *testing.T) {
			var actual DecisionEvent
			tools := fixtureTools(t, &fakeTransport{}, fixture.Data.Mode == "shadow", func(event DecisionEvent) { actual = event })
			callTool(t, tools, "execute-command", `{"cmdString":`+quote(c.Command)+`}`)
			actual.CorrelationID = fixture.Data.CorrelationID
			// The shared disclosure rule now blocks this formerly allowed
			// operand in both enforce and shadow mode. Preserve the original capture.
			if c.Command == "/bin/ls token=fixture-value" {
				if actual.subject() != subjectBase+"deny.cse" || actual.Enforced == nil || !*actual.Enforced || actual.Reason != "sensitive command or operand" || strings.Contains(actual.data()["command"].(string), "fixture-value") {
					t.Fatal("sensitive operand was not blocked and redacted")
				}
				return
			}
			if actual.subject() != c.Subject {
				t.Fatalf("subject = %s, want %s", actual.subject(), c.Subject)
			}
			envelope := actual.envelope(fixture.Source, strings.TrimSuffix(fixture.Type, c.Subject))
			if !uuidPattern.MatchString(envelope["id"].(string)) {
				t.Fatalf("invalid event id: %v", envelope["id"])
			}
			if _, err := time.Parse("2006-01-02T15:04:05.000000Z", envelope["time"].(string)); err != nil {
				t.Fatal(err)
			}
			delete(envelope, "id")
			delete(envelope, "time")
			data := envelope["data"].(object)
			if data["rules_sha256"] != rules.Checksum {
				t.Fatal("missing rules digest")
			}
			delete(data, "rules_sha256")
			got, err := json.Marshal(envelope)
			if err != nil {
				t.Fatal(err)
			}
			assertJSONEqual(t, got, c.Envelope)
		})
	}
	t.Logf("%d C# decision event captures", len(captures))
}

var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func TestPublisherSocketComparable(t *testing.T) {
	listener := listenPublisherLoopback(t)
	dialer := publisherDialer{ctx: t.Context(), timeout: 5 * time.Second}
	dial := func() net.Conn {
		conn, err := dialer.Dial("tcp", listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.Close() })
		return conn
	}
	a, b := dial(), dial()
	alias := a
	if a != alias || a == b {
		t.Fatal("net.Conn comparison must preserve publisher socket identity")
	}
}

func TestPublisherRunLoopback(t *testing.T) {
	p, conn, reader, _, done := startPublisherHandshake(t, DecisionEvent{
		Verdict: "requiresApproval", Reason: "fixture policy", Server: "fixture",
		Command: "systemctl restart nats", CorrelationID: "loopback-42", Tier: "write-reversible",
	})
	p.StopAccepting()
	writeNATSLine(t, conn, "PONG\r\n")

	const subject = "sinapsi.security.authz.q2.requires-approval.cse"
	header := readNATSLine(t, reader)
	fields := strings.Fields(header)
	if len(fields) != 3 || fields[0] != "PUB" || fields[1] != subject {
		t.Fatalf("expected PUB for %s, got %q", subject, header)
	}
	size, err := strconv.Atoi(fields[2])
	if err != nil || size < 1 || size > 4096 {
		t.Fatalf("invalid PUB payload size: %q", fields[2])
	}
	payload := make([]byte, size+2)
	if _, err := io.ReadFull(reader, payload); err != nil {
		t.Fatalf("read PUB payload: %v", err)
	}
	if string(payload[size:]) != "\r\n" {
		t.Fatal("PUB payload missing CRLF terminator")
	}
	var envelope struct {
		SpecVersion, Type, Source, ID, Time, DataContentType string
		Data                                                 struct {
			Verdict, Reason, Server, Command, Tier, Mode, Tool string
			CorrelationID                                      string `json:"correlation_id"`
			Enforced                                           bool
		}
	}
	if err := json.Unmarshal(payload[:size], &envelope); err != nil {
		t.Fatalf("decode decision envelope: %v", err)
	}
	if envelope.SpecVersion != "1.0" || envelope.Type != "test."+subject ||
		envelope.Source != "sshgw-mcp://loopback/" || envelope.DataContentType != "application/json" ||
		!uuidPattern.MatchString(envelope.ID) {
		t.Fatalf("unexpected envelope metadata: %s", payload[:size])
	}
	if _, err := time.Parse(time.RFC3339Nano, envelope.Time); err != nil {
		t.Fatalf("invalid envelope timestamp: %v", err)
	}
	data := envelope.Data
	if data.Verdict != "requiresApproval" || data.Reason != "fixture policy" || data.Server != "fixture" ||
		data.Command != "systemctl restart nats" || data.Tier != "write-reversible" || data.Mode != "enforce" ||
		data.Tool != "sshgw.execute-command" || data.CorrelationID != "loopback-42" || !data.Enforced {
		t.Fatalf("unexpected decision data: %+v", data)
	}
	if line := readNATSLine(t, reader); line != "PING\r\n" {
		t.Fatalf("expected a flush PING after PUB, got %q", line)
	}
	writeNATSLine(t, conn, "PONG\r\n")
	if _, err := reader.ReadByte(); err != io.EOF {
		t.Fatalf("expected the publisher to close after flush, got %v", err)
	}
	waitForPublisher(t, done)
}

func TestPublisherRunCancelsStalledHandshake(t *testing.T) {
	_, _, reader, cancel, done := startPublisherHandshake(t, DecisionEvent{Verdict: "deny"})
	// Withhold the handshake PONG. The socket must close before the NATS
	// connect timeout, even though the server sends nothing further.
	cancel()
	if _, err := reader.ReadByte(); err != io.EOF {
		t.Fatalf("expected cancellation to close the stalled connection, got %v", err)
	}
	waitForPublisher(t, done)
}

func listenPublisherLoopback(t *testing.T) *net.TCPListener {
	t.Helper()
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	if err := listener.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	return listener
}

// startPublisherHandshake reads the client's handshake through PING. The caller
// controls when the fake broker sends PONG.
func startPublisherHandshake(t *testing.T, event brokerEvent) (*Publisher, net.Conn, *bufio.Reader, context.CancelFunc, <-chan struct{}) {
	t.Helper()
	listener := listenPublisherLoopback(t)
	key, err := nkeys.CreateUser()
	if err != nil {
		t.Fatal(err)
	}
	const connectTimeout = 30 * time.Second
	p := &Publisher{
		queue: make(chan brokerEvent, queueCapacity), url: "nats://" + listener.Addr().String(),
		source: "sshgw-mcp://loopback/", prefix: "test.", timeout: connectTimeout, key: key,
		options: []nats.Option{nats.NoReconnect(), nats.Timeout(connectTimeout)},
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	t.Cleanup(func() {
		cancel()
		waitForPublisher(t, done)
	})
	go func() {
		defer close(done)
		p.Run(ctx)
	}()
	p.enqueue(event)

	conn, err := listener.AcceptTCP()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(conn)
	writeNATSLine(t, conn, "INFO {\"server_id\":\"loopback\",\"proto\":1,\"max_payload\":4096}\r\n")
	line := readNATSLine(t, reader)
	params, ok := strings.CutPrefix(line, "CONNECT ")
	if !ok || !json.Valid([]byte(params)) {
		t.Fatalf("expected a JSON CONNECT frame, got %q", line)
	}
	if line := readNATSLine(t, reader); line != "PING\r\n" {
		t.Fatalf("expected a handshake PING, got %q", line)
	}
	return p, conn, reader, cancel, done
}

func writeNATSLine(t *testing.T, conn net.Conn, line string) {
	t.Helper()
	if _, err := io.WriteString(conn, line); err != nil {
		t.Fatalf("write %q: %v", line, err)
	}
}

func readNATSLine(t *testing.T, reader *bufio.Reader) string {
	t.Helper()
	line, err := reader.ReadString('\n')
	if err != nil {
		t.Fatalf("read NATS line: %v", err)
	}
	return line
}

func waitForPublisher(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("publisher did not stop")
	}
}

func TestDecisionPublisher(t *testing.T) {
	for _, verdict := range []string{"allow", "requiresApproval", "deny"} {
		d := (DecisionEvent{Verdict: verdict, Reason: "because", Server: "fixture", Command: "systemctl status nats"}).data()
		if d["verdict"] != verdict || d["layer"] != "q2" || d["tool"] != "sshgw.execute-command" ||
			d["server"] != "fixture" || d["reason"] != "because" {
			t.Fatalf("unexpected decision data: %v", d)
		}
	}
	for cmd, want := range map[string]string{
		"systemctl restart x": "systemctl", "/usr/bin/uptime": "uptime", "  journalctl -u foo": "journalctl",
	} {
		if got := (DecisionEvent{Command: cmd}).data()["verb"]; got != want {
			t.Errorf("verb = %v, want %s", got, want)
		}
	}
	raw := "grep " + strings.Repeat("x", 500) + " /var/log/app.log"
	d := (DecisionEvent{Command: raw, CorrelationID: "req-abc-123"}).data()
	if d["command"] != raw[:240]+"\u2026" || d["correlation_id"] != "req-abc-123" || d["tier"] != "unknown" {
		t.Fatalf("long command event: %v", d)
	}
	if got := (DecisionEvent{Command: "echo password=fixture-value"}).data()["command"]; got != "echo password= [redacted]" {
		t.Fatalf("scrubbed command = %v", got)
	}
	if got := (DecisionEvent{}).data()["correlation_id"]; !uuidPattern.MatchString(got.(string)) {
		t.Fatalf("correlation id = %v", got)
	}
	for _, tier := range []string{"read", "write-reversible", "write-irreversible", "unknown"} {
		if got := (DecisionEvent{Tier: tier}).data()["tier"]; got != tier {
			t.Errorf("tier = %v, want %s", got, tier)
		}
	}
	t.Setenv("SSHGW_AUTHZ_NATS_SEED_PATH", "")
	t.Setenv("SSHGW_AUTHZ_NATS_NKEY", "")
	if p, err := PublisherFromEnvironment(); p != nil || err != nil {
		t.Fatalf("unconfigured publisher = %v, %v", p, err)
	}
}

func TestShadowPostureAndDigest(t *testing.T) {
	for _, c := range []struct {
		raw    string
		shadow bool
	}{
		{"", false}, {" ", false}, {"Shadow ", true}, {"shadowy", false}, {"observe", false}, {"off", false}, {"true", false}, {"1", false},
	} {
		t.Setenv("SSHGW_AUTHZ_MODE", c.raw)
		if ShadowFromEnvironment() != c.shadow {
			t.Errorf("unexpected mode for %q", c.raw)
		}
	}
	for _, shadow := range []bool{false, true} {
		d := (DecisionEvent{Shadow: shadow, Verdict: "deny"}).data()
		if d["enforced"] != !shadow || d["mode"] != modeLabel(shadow) || d["verdict"] != "deny" {
			t.Fatalf("unexpected fallback posture: %v", d)
		}
	}
	event := DecisionEvent{Server: "example-gateway", Command: "grep -n connectionName /srv/example/policy.txt"}
	if got := event.data()["request_digest"]; got != "067cb66460d149997f35aaf64de6d2431ed768d5e800d972581170a2b4f7f2e0" {
		t.Fatalf("request_digest = %v", got)
	}
	event.Command = "echo " + strings.Repeat("x", 400)
	truncated := event.data()["command"].(string)
	if event.data()["request_digest"] == (DecisionEvent{Server: event.Server, Command: truncated}).data()["request_digest"] {
		t.Fatal("request digest hashed the truncated command")
	}
}

func TestDecisionEnvelopeConformance(t *testing.T) {
	for _, c := range []struct{ verdict, reason, command string }{
		{"allow", "whitelist match", "systemctl status nats"},
		{"requiresApproval", "systemctl restart = mutating", "systemctl restart nats"},
		{"deny", "reads a secret path", "cat /etc/nats/admin.seed"},
	} {
		for _, tier := range []string{"read", "write-reversible", "write-irreversible", "unknown"} {
			event := DecisionEvent{Verdict: c.verdict, Reason: c.reason, Command: c.command, Server: "fixture", CorrelationID: "req-42", Tier: tier}
			data := event.data()
			for _, name := range []string{"layer", "question", "surface", "tool", "server", "verb", "verdict", "reason", "command", "correlation_id"} {
				if _, ok := data[name].(string); !ok {
					t.Errorf("%s: field %s is missing or non-string", c.verdict, name)
				}
			}
			for k, want := range map[string]any{
				"layer": "q2", "question": "command-safety", "surface": "in-mcp-authorizer", "tool": "sshgw.execute-command",
				"verdict": c.verdict, "reason": c.reason, "server": "fixture", "correlation_id": "req-42", "tier": tier,
			} {
				if data[k] != want {
					t.Errorf("%s: %s = %v; want %v", c.verdict, k, data[k], want)
				}
			}
		}
	}
}

func TestUploadConfigEventLoopback(t *testing.T) {
	event := uploadEvent{target: "999", id: uuid(), success: true}
	p, conn, reader, _, done := startPublisherHandshake(t, event)
	p.StopAccepting()
	writeNATSLine(t, conn, "PONG\r\n")
	header := strings.Fields(readNATSLine(t, reader))
	if len(header) != 3 || header[0] != "PUB" || header[1] != "sinapsi.config.999.file.upload" {
		t.Fatal(header)
	}
	n, err := strconv.Atoi(header[2])
	if err != nil || n < 1 || n > 1024 {
		t.Fatal(header)
	}
	body := make([]byte, n+2)
	if _, err := io.ReadFull(reader, body); err != nil {
		t.Fatal(err)
	}
	var got struct {
		ID, Type string
		Data     object
	}
	if json.Unmarshal(body, &got) != nil || got.ID != event.id || got.Type != "test."+header[1] || len(got.Data) != 3 || got.Data["success"] != true || got.Data["tool"] != "sshgw.upload" || got.Data["target"] != "999" {
		t.Fatal("unexpected config event")
	}
	for range 2 {
		if readNATSLine(t, reader) != "PING\r\n" {
			t.Fatal("expected upload and shutdown flush")
		}
		writeNATSLine(t, conn, "PONG\r\n")
	}
	waitForPublisher(t, done)
}

// Captured from DecisionEvent.data at 13cd5ad5 with synthetic inputs.
func TestPublishedEventFields(t *testing.T) {
	for _, tc := range []struct{ input, command, verb, digest string }{
		{"  /usr/bin/ls -l  ", "/usr/bin/ls -l", "ls", "cc3edb9f3d193b4cbde18be0f2a9b82fb381129ad5095683500be625224b1eb3"},
		{"demo password=sample extra", "demo password= [redacted]", "demo", "1bb033d2a962c81f4e1e09faa8d4619dbbb5e0918e7cd30ba11b0ff57d0e6352"},
		{"NAME=sample demo", "NAME=sample demo", "NAME=sample", "75aad3ab12d828e25d3c4ef667fa85d3630f551b1412cc2b34395a6c6827efb3"},
		{"demo https://example:sample@host.example/", "demo https://example:sample@host.example/", "demo", "280b7946b78238ecb56c6bca8b7b9aa6b4b876811062a9c707612451a3153c66"},
		{"demo --pass sample", "demo --pass sample", "demo", "862641cd650c3be50e86ad9424a1f6e95ac689cb7c51be19ec645fafa9f2b12e"},
		{"demo 'KEY=-----BEGIN TEST PRIVATE KEY----- sample -----END TEST PRIVATE KEY-----'", "demo 'KEY=[redacted]'", "demo", "4aeff40d8e84bfaec96e905e8ed492b308b05f272ffefa9e821e700ed54d14bd"},
	} {
		e := DecisionEvent{Server: "demo", Command: tc.input, Reason: "NAME=sample", Verdict: "deny"}
		data := e.data()
		if data["command"] != tc.command || data["verb"] != tc.verb || data["reason"] != "NAME=sample" || data["request_digest"] != tc.digest {
			t.Errorf("published fields changed for %q", tc.input)
		}
	}
}
