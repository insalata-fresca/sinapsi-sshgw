package sshgw

import (
	"crypto/sha256"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/registry"
)

const sample = "fixture payload"
const dest = "/tmp/example"

func uploadFixture(t *testing.T, cloud *httptest.Server) (*Tools, http.Handler, *fakeTransport) {
	t.Helper()
	paths := []string{"/tmp/exampl?", "/tmp/9001.dat", "/tmp/DENIED-HOST.dat", "/tmp/blocked.dat", "/tmp/../tmp/example", "/tmp/./example", "/tmp/x;id", "/tmp/$(id)", "/tmp/x\ny", "/tmp/foo/*", "/tmp/a?", "/tmp/id_rsa", "/tmp/a.pem", "/tmp/config.env", "/tmp/secret", "/tmp/.ssh/key", "/tmp/secrets/nginx/a.conf"}
	regJSON, err := json.Marshal([]object{
		{"name": "default"},
		{"name": "fixture", "host": "Router.Example", "uploadEventTarget": "999", "uploadPaths": paths, "writeRoots": []string{"/tmp"}, "writeDenyTokens": []string{"blocked"}, "hostKeyFingerprint": strings.Repeat("a", 64), "readFilePolicy": object{"allow": []string{"/**"}, "deny": []string{"/tmp/secret"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	site, err := registry.ParseSite([]byte(`{"excludedServerNames":[],"excludedAddresses":[],"deniedWords":["9001","denied-host"]}`))
	if err != nil {
		t.Fatal(err)
	}
	reg, err := site.ParseJSON(regJSON)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeTransport{}
	tools, err := testGateway(t, reg, f, config.Defaults(), false, nil)
	if err != nil {
		t.Fatal(err)
	}
	o := config.UploadOptions{Limit: 4 << 20, TTL: 60, Peer: netip.MustParseAddr("192.0.2.1")}
	if cloud != nil {
		o.CloudHost = strings.TrimPrefix(cloud.URL, "https://")
		o.CloudRoots = x509.NewCertPool()
		o.CloudRoots.AddCert(cloud.Certificate())
	}
	data, err := tools.EnableUploads(o, &Publisher{queue: make(chan brokerEvent, queueCapacity)})
	if err != nil {
		t.Fatal(err)
	}
	serveUploads(t, tools, &uploadAudit{})
	return tools, data, f
}

// uploadAudits finds the worker of a fixture by its tools.
var uploadAudits sync.Map

func auditOf(tools *Tools) *uploadAudit {
	a, _ := uploadAudits.Load(tools)
	return a.(*uploadAudit)
}

// uploadAudit is the audit worker of an upload fixture.
type uploadAudit struct {
	noAck, noCompletion atomic.Bool
	configured          chan uploadEvent // the events that end each upload
	onIntent            func()           // runs before the intent is acknowledged
	mu                  sync.Mutex
	records             []object
}

func (a *uploadAudit) seen() []object {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.records)
}

// serveUploads gives the tools a new publisher that a answers for.
func serveUploads(t *testing.T, tools *Tools, a *uploadAudit) {
	t.Helper()
	a.configured = make(chan uploadEvent, queueCapacity)
	p := &Publisher{queue: make(chan brokerEvent, queueCapacity)}
	if old := tools.uploads.publisher; old != nil {
		old.StopAccepting()
	}
	tools.uploads.publisher = p
	uploadAudits.Store(tools, a)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for e := range p.queue {
			if x, ok := e.(uploadEvent); ok {
				a.configured <- x
				continue
			}
			a.mu.Lock()
			a.records = append(a.records, e.envelope("", ""))
			a.mu.Unlock()
			switch x := e.(type) {
			case writeIntent:
				if a.onIntent != nil {
					a.onIntent()
				}
				x.ready <- !a.noAck.Load()
			case writeCompletion:
				x.ready <- !a.noCompletion.Load()
			}
		}
	}()
	t.Cleanup(func() { p.StopAccepting(); <-done; uploadAudits.Delete(tools) })
}

func uploadArgs(overrides object) string {
	args := object{"server": "fixture", "remotePath": dest, "size": len(sample), "sha256": fmt.Sprintf("%x", sha256.Sum256([]byte(sample)))}
	for k, v := range overrides {
		args[k] = v
	}
	b, err := json.Marshal(args)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func issue(t *testing.T, tools *Tools, fields object) string {
	t.Helper()
	out, failed := callTool(t, tools, "upload", uploadArgs(fields))
	token, _ := out["ticket"].(string)
	if failed || out["ok"] != true || len(token) != 64 || out["expiresIn"] != float64(60) {
		t.Fatal("ticket issuance failed")
	}
	return token
}

func put(h http.Handler, token, endpoint, body string) int {
	r := httptest.NewRequest("PUT", endpoint, io.NopCloser(strings.NewReader(body)))
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Code
}

func putJSON(t *testing.T, h http.Handler, token, body string) (int, object) {
	t.Helper()
	r := httptest.NewRequest("PUT", "/upload", io.NopCloser(strings.NewReader(body)))
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	var out object
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return w.Code, out
}

func TestUploadAuthorization(t *testing.T) {
	tools, _, f := uploadFixture(t, nil)
	schema := catalog(false, false, false)[0]["inputSchema"].(object)
	props := schema["properties"].(object)
	if schema["additionalProperties"] != false || len(props) != 6 || props["localPath"] != nil || props["sha256"] == nil || props["size"] == nil {
		t.Fatal("unexpected upload schema")
	}
	for _, path := range append(tools.targets["fixture"].entry.UploadPaths[1:], "/tmp/unlisted", "relative", "/proc", "/sys", "/proc/version", "/sys/kernel", "/etc/shadow", "/dev/null") {
		out, _ := callTool(t, tools, "upload", uploadArgs(object{"remotePath": path}))
		if out["ticket"] != nil {
			t.Errorf("accepted %q", path)
		}
	}
	for _, bad := range []object{
		{"server": "default"}, {"server": "missing"}, {"connectionName": "bad\nselector"}, {"size": -1}, {"size": nil}, {"size": 4194305}, {"size": "1"}, {"sha256": "bad"},
		{"localPath": "/local"}, {"base64": "AA=="}, {"bytes": "x"}, {"opencloudUrl": "https://cloud.invalid/file"},
	} {
		out, _ := callTool(t, tools, "upload", uploadArgs(bad))
		if out["ticket"] != nil {
			t.Errorf("accepted %v", bad)
		}
	}
	for _, key := range []string{"Size", "s\\u0069ze"} {
		if _, err := toolDefinitions[0].bind([]byte(strings.TrimSuffix(uploadArgs(nil), "}") + `,"` + key + `":3}`)); err == nil {
			t.Fatal("ambiguous key accepted")
		}
	}
	issue(t, tools, object{"connectionName": "fixture", "server": "default"})
	issue(t, tools, object{"connectionName": nil})
	tools.uploads.opts.Peer = netip.MustParseAddr("192.0.2.2")
	out, _ := callTool(t, tools, "upload", uploadArgs(nil))
	if out["ticket"] != nil || len(f.calls) != 0 {
		t.Fatal("control plane bypass")
	}
}

func TestUploadTicket(t *testing.T) {
	tools, h, f := uploadFixture(t, nil)
	now := time.Now()
	tools.uploads.now = func() time.Time { return now }
	expired := issue(t, tools, nil)
	now = now.Add(time.Minute)
	if put(h, expired, "/upload", sample) != 401 {
		t.Fatal("expired ticket")
	}
	for _, endpoint := range []string{"/upload?", "/upload?server=default", "/upload?size=1", "/upload?remotePath=/other", "/mcp", "/upload/"} {
		token := issue(t, tools, nil)
		if put(h, token, endpoint, sample) != 400 || put(h, token, "/upload", sample) != 401 {
			t.Fatal(endpoint)
		}
		<-auditOf(tools).configured
	}
	token := issue(t, tools, nil)
	var wg sync.WaitGroup
	var wins atomic.Int32
	for range 40 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			switch code := put(h, token, "/upload", sample); code {
			case 200:
				wins.Add(1)
			case 401:
			default:
				t.Errorf("unexpected response %d", code)
			}
		}()
	}
	wg.Wait()
	if wins.Load() != 1 || len(f.calls) != 1 || f.path != dest || f.server != "fixture" {
		t.Fatal("ticket binding or replay failure")
	}
	event := <-auditOf(tools).configured
	subject := tools.uploads.publisher.subject(event.subjectSuffix())
	payload, _ := json.Marshal(event.envelope("fixture", "test."+subject))
	if subject != "sinapsi.config.999.file.upload" || strings.Contains(string(payload), token) || strings.Contains(string(payload), sample) || strings.Contains(string(payload), dest) {
		t.Fatal("config audit failure")
	}
	for _, body := range []string{sample[1:], sample + "!", strings.Repeat("x", len(sample))} {
		token := issue(t, tools, nil)
		if put(h, token, "/upload", body) != 400 || put(h, token, "/upload", sample) != 401 {
			t.Fatal("bad stream or replay accepted")
		}
		event := <-auditOf(tools).configured
		if tools.uploads.publisher.subject(event.subjectSuffix()) != "sinapsi.security.authz.q2.deny.upload" {
			t.Fatal("missing failure audit")
		}
	}
}

func TestOpenCloudUpload(t *testing.T) {
	var hits atomic.Int32
	cloud := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.Header.Get("Authorization") != "" || r.Method != "GET" {
			t.Error("unexpected credentials or method")
		}
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, "/file", 302)
		case "/encoded":
			w.Header().Add("Content-Encoding", "")
			w.Header().Add("Content-Encoding", "gzip")
			io.WriteString(w, sample)
		case "/long":
			w.(http.Flusher).Flush()
			io.WriteString(w, sample+"!")
		default:
			io.WriteString(w, sample)
		}
	}))
	defer cloud.Close()
	tools, h, _ := uploadFixture(t, cloud)
	host := tools.uploads.opts.CloudHost
	for _, bad := range []string{"http://" + host, "https://user@" + host, cloud.URL + "@other.invalid", cloud.URL + "#frag", "https://other.invalid", "https://127.0.0.1", "//" + host, "file:///tmp/x", ""} {
		out, _ := callTool(t, tools, "upload", uploadArgs(object{"opencloudUrl": bad}))
		if out["ticket"] != nil {
			t.Errorf("accepted %q", bad)
		}
	}
	for _, tc := range []struct {
		path, body string
		status     int
	}{
		{"/file", "x", 400}, {"/redirect", "", 502}, {"/long", "", 400}, {"/encoded", "", 502}, {"/file?download=fixture", "", 200},
	} {
		token := issue(t, tools, object{"opencloudUrl": cloud.URL + tc.path})
		if code := put(h, token, "/upload", tc.body); code != tc.status {
			t.Fatalf("%s returned %d", tc.path, code)
		}
	}
	// A matching name without a trusted issuer must not reach the handler.
	transport := tools.uploads.client.Transport.(*http.Transport).Clone()
	transport.TLSClientConfig.RootCAs = x509.NewCertPool()
	tools.uploads.client.Transport = transport
	if put(h, issue(t, tools, object{"opencloudUrl": cloud.URL + "/file"}), "/upload", "") != 502 {
		t.Fatal("untrusted cloud certificate accepted")
	}
	if hits.Load() != 4 {
		t.Fatal("unexpected download attempts")
	}
}

func TestUploadDataTLSLoopback(t *testing.T) {
	tools, h, _ := uploadFixture(t, nil)
	data := httptest.NewTLSServer(h)
	defer data.Close()
	token := issue(t, tools, nil)
	for _, body := range []string{"short", sample} {
		req, _ := http.NewRequest("PUT", data.URL+"/upload", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		res, err := data.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if body == "short" && res.StatusCode != 400 || body == sample && res.StatusCode != 401 {
			t.Fatal(res.Status)
		}
	}
}

func TestUploadAdmissionAndHeaders(t *testing.T) {
	tools, h, f := uploadFixture(t, nil)
	for _, key := range []string{"Authorization", "X-Remote-Path", "X-Sha256", "Content-Encoding", "Origin"} {
		token := issue(t, tools, nil)
		r := httptest.NewRequest("PUT", "/upload", strings.NewReader(sample))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Add(key, "unexpected")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code < 400 {
			t.Fatalf("accepted %s", key)
		}
	}
	unlock := tools.uploads.reserve(destination{"router.example", dest, 22})
	if unlock == nil {
		t.Fatal("reservation refused")
	}
	if put(h, issue(t, tools, nil), "/upload", sample) != 409 {
		t.Fatal("conflicting writer admitted")
	}
	unlock()
	tools.opts.CommandTimeoutMs = 1
	for range cap(tools.slots) {
		tools.slots <- struct{}{}
	}
	if put(h, issue(t, tools, nil), "/upload", sample) != 503 || len(f.calls) != 0 {
		t.Fatal("slot limit bypassed")
	}
}

func TestUploadNumericBoundaries(t *testing.T) {
	tools, _, _ := uploadFixture(t, nil)
	entry := tools.targets["fixture"].entry
	entry.UploadPaths[0] = "/tmp/nightrun_09001"
	if out, _ := callTool(t, tools, "upload", uploadArgs(object{"remotePath": entry.UploadPaths[0]})); out["ticket"] != nil {
		t.Fatal("padded numeric word accepted")
	}
	entry.UploadPaths[0] = "/tmp/1639001.dat"
	issue(t, tools, object{"remotePath": entry.UploadPaths[0]})
}

func TestRedeemRequiresCheckedServer(t *testing.T) {
	tools, h, f := uploadFixture(t, nil)
	token := issue(t, tools, nil)
	delete(tools.uploads.checked, "fixture")
	if put(h, token, "/upload", sample) != http.StatusUnauthorized || len(f.calls) != 0 {
		t.Fatal("expected refusal before transport")
	}
}
